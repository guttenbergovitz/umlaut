package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 specifies HMAC-SHA1; it is not used for collision resistance here.
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Second factor (ADR 0048). A TOTP code is RFC 6238: HMAC-SHA1, six digits, thirty-second steps,
// accepted one step either side of now. A secret is sealed with AES-256-GCM under the key the
// operator supplies (UMLAUT_TOTP_KEY), never stored in clear. Recovery codes are kept as digests.

const (
	totpStep        = 30 * time.Second
	totpDigits      = 6
	totpSkew        = 1
	totpSecretBytes = 20
	recoveryCount   = 10
	recoveryChars   = "abcdefghijklmnopqrstuvwxyz234567"
)

var (
	ErrInvalidCode       = errors.New("invalid or already used code")
	ErrTOTPNotEnrolled   = errors.New("second factor is not set up")
	ErrTOTPAlreadyOn     = errors.New("second factor is already set up")
	ErrTOTPKeyLength     = errors.New("UMLAUT_TOTP_KEY must decode to 32 bytes")
	ErrNoSecondFactorKey = errors.New("second factor needs UMLAUT_TOTP_KEY")
	// ErrSecondFactorRequired means the account has a confirmed second factor and no code was given.
	ErrSecondFactorRequired = errors.New("a second factor code is required")
)

// TOTPCredential is one user's second factor. Confirmed is false until the first correct code.
type TOTPCredential struct {
	Sealed    string // base64 of nonce and AES-GCM ciphertext of the raw secret
	Confirmed bool
	LastStep  int64 // the last time step a code was accepted for; codes at or before it are refused
}

// WithTOTPKey sets the key that seals TOTP secrets. Without it the second factor cannot be set up.
func WithTOTPKey(key []byte) Option {
	return func(s *Service) { s.totpKey = key }
}

// EnrolTOTP starts setting up a second factor for u. It returns the secret as base32 for an
// authenticator app. The factor is not active until ConfirmTOTP accepts a code.
func (s *Service) EnrolTOTP(ctx context.Context, u User) (string, error) {
	aead, err := s.aead()
	if err != nil {
		return "", err
	}
	if cred, err := s.repo.GetTOTP(ctx, u.ID); err == nil && cred.Confirmed {
		return "", ErrTOTPAlreadyOn
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	raw := make([]byte, totpSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, raw, nil))
	if err := s.repo.PutTOTP(ctx, u.ID, TOTPCredential{Sealed: sealed}); err != nil {
		return "", err
	}
	_ = s.Record(ctx, AuditEvent{Actor: u.Login, Action: "totp.enrol_started", Target: u.Login})
	return secretText(raw), nil
}

// ConfirmTOTP accepts the first correct code for a pending enrolment, switches the second factor on
// and returns the recovery codes. They are shown once. A wrong code leaves the enrolment pending.
func (s *Service) ConfirmTOTP(ctx context.Context, u User, code string, now time.Time) ([]string, error) {
	raw, cred, err := s.openCredential(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if cred.Confirmed {
		return nil, ErrTOTPAlreadyOn
	}
	step, ok := matchStep(raw, code, now)
	if !ok {
		_ = s.Record(ctx, AuditEvent{Actor: u.Login, Action: "totp.failed", Target: u.Login})
		return nil, ErrInvalidCode
	}
	accepted, err := s.repo.RecordTOTPUse(ctx, u.ID, step)
	if err != nil {
		return nil, err
	}
	if !accepted {
		return nil, ErrInvalidCode
	}
	codes, err := s.replaceRecoveryCodes(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	_ = s.Record(ctx, AuditEvent{Actor: u.Login, Action: "totp.enabled", Target: u.Login})
	return codes, nil
}

// VerifyTOTP checks a sign-in code for u. A code is refused when it is wrong, outside the window,
// or from a step that a code has already been accepted for.
func (s *Service) VerifyTOTP(ctx context.Context, u User, code string, now time.Time) error {
	raw, cred, err := s.openCredential(ctx, u.ID)
	if err != nil {
		return err
	}
	if !cred.Confirmed {
		return ErrTOTPNotEnrolled
	}
	step, ok := matchStep(raw, code, now)
	if !ok {
		_ = s.Record(ctx, AuditEvent{Actor: u.Login, Action: "totp.failed", Target: u.Login})
		return ErrInvalidCode
	}
	accepted, err := s.repo.RecordTOTPUse(ctx, u.ID, step)
	if err != nil {
		return err
	}
	if !accepted {
		_ = s.Record(ctx, AuditEvent{Actor: u.Login, Action: "totp.reused", Target: u.Login})
		return ErrInvalidCode
	}
	_ = s.Record(ctx, AuditEvent{Actor: u.Login, Action: "totp.verified", Target: u.Login})
	return nil
}

// CheckSecondFactor accepts u when it has no confirmed second factor. Otherwise code must be a TOTP
// code (six digits) or an unused recovery code. An empty code is ErrSecondFactorRequired.
func (s *Service) CheckSecondFactor(ctx context.Context, u User, code string) error {
	cred, err := s.repo.GetTOTP(ctx, u.ID)
	if errors.Is(err, ErrNotFound) || (err == nil && !cred.Confirmed) {
		return nil
	}
	if err != nil {
		return err
	}
	code = strings.TrimSpace(code)
	switch {
	case code == "":
		return ErrSecondFactorRequired
	case len(code) == totpDigits && isDigits(code):
		return s.VerifyTOTP(ctx, u, code, time.Now())
	default:
		return s.UseRecoveryCode(ctx, u, code)
	}
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// UseRecoveryCode spends one recovery code of u. Each code works once.
func (s *Service) UseRecoveryCode(ctx context.Context, u User, code string) error {
	ok, err := s.repo.UseRecoveryCode(ctx, u.ID, digest(normaliseRecovery(code)))
	if err != nil {
		return err
	}
	if !ok {
		_ = s.Record(ctx, AuditEvent{Actor: u.Login, Action: "totp.failed", Target: u.Login})
		return ErrInvalidCode
	}
	_ = s.Record(ctx, AuditEvent{Actor: u.Login, Action: "totp.recovery_used", Target: u.Login})
	return nil
}

// replaceRecoveryCodes makes a new set of recovery codes for u and returns them in plain text.
func (s *Service) replaceRecoveryCodes(ctx context.Context, userID string) ([]string, error) {
	codes := make([]string, recoveryCount)
	digests := make([]string, recoveryCount)
	for i := range codes {
		c, err := randomRecovery()
		if err != nil {
			return nil, err
		}
		codes[i] = c
		digests[i] = digest(normaliseRecovery(c))
	}
	if err := s.repo.ReplaceRecoveryCodes(ctx, userID, digests); err != nil {
		return nil, err
	}
	return codes, nil
}

// openCredential loads the sealed secret of u and opens it.
func (s *Service) openCredential(ctx context.Context, userID string) ([]byte, TOTPCredential, error) {
	cred, err := s.repo.GetTOTP(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, TOTPCredential{}, ErrTOTPNotEnrolled
		}
		return nil, TOTPCredential{}, err
	}
	aead, err := s.aead()
	if err != nil {
		return nil, TOTPCredential{}, err
	}
	blob, err := base64.StdEncoding.DecodeString(cred.Sealed)
	if err != nil || len(blob) < aead.NonceSize() {
		return nil, TOTPCredential{}, errors.New("stored second factor is damaged")
	}
	raw, err := aead.Open(nil, blob[:aead.NonceSize()], blob[aead.NonceSize():], nil)
	if err != nil {
		return nil, TOTPCredential{}, errors.New("stored second factor cannot be opened with this key")
	}
	return raw, cred, nil
}

func (s *Service) aead() (cipher.AEAD, error) {
	if s.totpKey == nil {
		return nil, ErrNoSecondFactorKey
	}
	if len(s.totpKey) != 32 {
		return nil, ErrTOTPKeyLength
	}
	block, err := aes.NewCipher(s.totpKey)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// matchStep finds the step within the skew window whose code equals code. It returns the step.
func matchStep(secret []byte, code string, now time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return 0, false
	}
	base := now.Unix() / int64(totpStep/time.Second)
	found, ok := int64(0), false
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		step := base + d
		if subtle.ConstantTimeCompare([]byte(codeAt(secret, step)), []byte(code)) == 1 {
			found, ok = step, true
		}
	}
	return found, ok
}

// codeAt is the RFC 6238 code for one time step.
func codeAt(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, v%1000000)
}

func secretText(raw []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
}

// randomRecovery is a recovery code shown as two groups of five characters.
func randomRecovery() (string, error) {
	buf := make([]byte, 10)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, 0, 11)
	for i, b := range buf {
		if i == 5 {
			out = append(out, '-')
		}
		out = append(out, recoveryChars[int(b)%len(recoveryChars)])
	}
	return string(out), nil
}

func normaliseRecovery(code string) string {
	return strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(code))
}
