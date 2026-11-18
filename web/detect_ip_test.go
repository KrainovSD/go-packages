package web

import (
	"net/http/httptest"
	"testing"
)

func TestDetectIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		want       string
	}{
		{
			name:       "cf connecting ip wins over xff",
			remoteAddr: "192.0.2.1:1234",
			headers: map[string]string{
				"CF-Connecting-IP": "203.0.113.7",
				"X-Forwarded-For":  "10.0.0.1, 10.0.0.2",
			},
			want: "203.0.113.7",
		},
		{
			name:       "true client ip",
			remoteAddr: "192.0.2.1:1234",
			headers:    map[string]string{"True-Client-IP": "203.0.113.9"},
			want:       "203.0.113.9",
		},
		{
			name:       "x real ip",
			remoteAddr: "192.0.2.1:1234",
			headers:    map[string]string{"X-Real-IP": "203.0.113.10"},
			want:       "203.0.113.10",
		},
		{
			name:       "xff first entry",
			remoteAddr: "192.0.2.1:1234",
			headers:    map[string]string{"X-Forwarded-For": "203.0.113.11, 10.0.0.1"},
			want:       "203.0.113.11",
		},
		{
			name:       "rfc7239 forwarded",
			remoteAddr: "192.0.2.1:1234",
			headers:    map[string]string{"Forwarded": `for=203.0.113.12;proto=https, for=10.0.0.1`},
			want:       "203.0.113.12",
		},
		{
			name:       "no proxy headers falls back to remote addr",
			remoteAddr: "198.51.100.5:44444",
			headers:    map[string]string{},
			want:       "198.51.100.5",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req = httptest.NewRequest("GET", "http://example.com/", nil)
			req.RemoteAddr = tt.remoteAddr
			for key, value := range tt.headers {
				req.Header.Set(key, value)
			}
			var got = DetectIP(req)
			if got != tt.want {
				t.Errorf("DetectIP() = %q, want %q", got, tt.want)
			}
		})
	}
}
