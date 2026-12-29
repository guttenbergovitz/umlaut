package main

import (
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"net/http"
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
// calling next, and request context IP and HTTPS are restored.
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
		}
		r.Header.Del("X-Forwarded-For")
		r.Header.Del("X-Real-Ip")
		r.TLS = &tls.ConnectionState{}
		next.ServeHTTP(w, r)
	})
}
