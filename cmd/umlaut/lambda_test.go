package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBehindFunctionURL_UsesTheAdapterSourceAddress(t *testing.T) {
	var got *http.Request
	h := behindFunctionURL(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r }))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	req.Header.Set(requestContextHeader, `{"http":{"sourceIp":"198.51.100.7"}}`)
	h.ServeHTTP(httptest.NewRecorder(), req)
	if got.RemoteAddr != "198.51.100.7" || got.Header.Get("X-Forwarded-For") != "" || got.TLS == nil {
		t.Fatalf("RemoteAddr = %q, XFF = %q, TLS = %v", got.RemoteAddr, got.Header.Get("X-Forwarded-For"), got.TLS != nil)
	}
}
