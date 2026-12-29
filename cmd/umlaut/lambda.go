package main

import (
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
)

// requestContextHeader is set by AWS Lambda Web Adapter from the Lambda event. The adapter replaces
// any value the client sent.
const requestContextHeader = "X-Amzn-Request-Context"

// originSecretHeader is the custom header CloudFront adds via Origin Custom Headers (ADR 0072).
const originSecretHeader = "X-Umlaut-Origin-Secret"

// behindFunctionURL restores what the adapter hides (client address and HTTPS) without an origin
// secret requirement. Used by tests; production Lambda passes UMLAUT_ORIGIN_SECRET.
func behindFunctionURL(next http.Handler) http.Handler {
	return behindFunctionURLWithSecret("", next)
}

// behindFunctionURLWithSecret requires X-Umlaut-Origin-Secret to equal secret (constant-time compare)
// when secret is non-empty: direct Function URL requests missing it get 403 before any app handler runs,
// so CloudFront/WAF cannot be bypassed. On success the header is stripped from the cloned request before
// calling next, and HTTPS and the client address are restored. Behind CloudFront the request context holds
// the address of the CloudFront server, so the viewer address comes from X-Forwarded-For.
func behindFunctionURLWithSecret(secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if secret != "" {
			got := r.Header.Get(originSecretHeader)
			if subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		r = r.Clone(r.Context())
		r.Header.Del(originSecretHeader)
		var rc struct {
			HTTP struct {
				SourceIP string `json:"sourceIp"`
			} `json:"http"`
		}
		if json.Unmarshal([]byte(r.Header.Get(requestContextHeader)), &rc) == nil && rc.HTTP.SourceIP != "" {
			r.RemoteAddr = rc.HTTP.SourceIP
			if secret != "" {
				r.RemoteAddr = viewerAddress(r.Header.Values("X-Forwarded-For"), rc.HTTP.SourceIP)
			}
		}
		r.Header.Del("X-Forwarded-For")
		r.Header.Del("X-Real-Ip")
		r.TLS = &tls.ConnectionState{}
		next.ServeHTTP(w, r)
	})
}

// viewerAddress returns the address CloudFront appended to X-Forwarded-For, or edge when there is none.
// Entries to its left may be sent by the client. A hop after CloudFront may have appended edge itself.
// Call it only when the origin secret proved that the request came through CloudFront.
func viewerAddress(forwarded []string, edge string) string {
	hops := strings.Split(strings.Join(forwarded, ","), ",")
	last := strings.TrimSpace(hops[len(hops)-1])
	if last == edge && len(hops) > 1 {
		last = strings.TrimSpace(hops[len(hops)-2])
	}
	addr, err := netip.ParseAddr(last)
	if err != nil {
		return edge
	}
	return addr.String()
}
