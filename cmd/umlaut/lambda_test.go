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

func TestBehindFunctionURLWithSecret_UsesTheViewerAddressCloudFrontWrote(t *testing.T) {
	const edge = "198.51.100.7"
	for name, tc := range map[string]struct {
		forwarded []string
		want      string
	}{
		"viewer only":                      {[]string{"203.0.113.9"}, "203.0.113.9"},
		"edge address appended":            {[]string{"203.0.113.9, " + edge}, "203.0.113.9"},
		"client cannot choose its address": {[]string{"192.0.2.1, 203.0.113.9"}, "203.0.113.9"},
		"client header on a separate line": {[]string{"192.0.2.1", "203.0.113.9, " + edge}, "203.0.113.9"},
		"IPv6 viewer":                      {[]string{"2001:db8::1"}, "2001:db8::1"},
		"no forwarded address":             {nil, edge},
		"unreadable forwarded address":     {[]string{"203.0.113.9, junk"}, edge},
		"nothing but the edge address":     {[]string{edge}, edge},
	} {
		t.Run(name, func(t *testing.T) {
			var got *http.Request
			h := behindFunctionURLWithSecret("s3cret", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r }))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/admin/login", nil)
			req.Header.Set(originSecretHeader, "s3cret")
			req.Header.Set(requestContextHeader, `{"http":{"sourceIp":"`+edge+`"}}`)
			for _, v := range tc.forwarded {
				req.Header.Add("X-Forwarded-For", v)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got.RemoteAddr != tc.want || got.Header.Get("X-Forwarded-For") != "" {
				t.Fatalf("RemoteAddr = %q, want %q (X-Forwarded-For %q)", got.RemoteAddr, tc.want, got.Header.Get("X-Forwarded-For"))
			}
		})
	}
}
