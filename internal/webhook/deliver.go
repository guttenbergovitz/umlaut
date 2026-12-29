package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// Headers sent on every webhook POST.
const (
	SignatureHeader = "X-Umlaut-Signature"
	DeliveryHeader  = "X-Umlaut-Delivery"
)

const defaultRequestTimeout = 5 * time.Second

// Payload is the small signal JSON sent to a receiver (ADR 0074). Receivers re-fetch fresh public
// state for type+id and deduplicate on version.
type Payload struct {
	Event   string `json:"event"`
	Type    string `json:"type"`
	ID      string `json:"id"`
	Version string `json:"version"`
	At      string `json:"at"`
	Reason  string `json:"reason,omitempty"`
}

func payloadBytes(ev content.PublicChange) ([]byte, error) {
	p := Payload{Event: ev.Event, Type: ev.Type, ID: ev.ID, Version: ev.Version, At: ev.At.UTC().Format(time.RFC3339), Reason: ev.Reason}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("encode webhook payload: %w", err)
	}
	return b, nil
}

// Sign returns the value of the X-Umlaut-Signature header for body.
func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func postOnce(ctx context.Context, client *http.Client, target Target, body []byte, deliveryID string) error {
	timeout := client.Timeout
	if timeout <= 0 {
		timeout = defaultRequestTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, target.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(SignatureHeader, Sign(target.Secret, body))
	req.Header.Set(DeliveryHeader, deliveryID)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("receiver returned HTTP %d", resp.StatusCode)
	}
	return nil
}
