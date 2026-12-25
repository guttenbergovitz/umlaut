package main

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
)

// requestContextHeader is set by AWS Lambda Web Adapter from the Lambda event. The adapter replaces
// any value the client sent.
const requestContextHeader = "X-Amzn-Request-Context"

// behindFunctionURL restores what the adapter hides: the client address and that the request came
// over HTTPS, which a function URL always does. Without it every visitor would share one sign-in
// limit and the session cookie would not be Secure. Use it only on Lambda: elsewhere a client could
// send the header itself.
func behindFunctionURL(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rc struct {
			HTTP struct {
				SourceIP string `json:"sourceIp"`
			} `json:"http"`
		}
		r = r.Clone(r.Context())
		if json.Unmarshal([]byte(r.Header.Get(requestContextHeader)), &rc) == nil && rc.HTTP.SourceIP != "" {
			r.RemoteAddr = rc.HTTP.SourceIP
		}
		r.Header.Del("X-Forwarded-For")
		r.Header.Del("X-Real-Ip")
		r.TLS = &tls.ConnectionState{}
		next.ServeHTTP(w, r)
	})
}
