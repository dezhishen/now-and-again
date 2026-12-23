package handler

import (
	"crypto/tls"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRefreshCookieSecureFlag(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name       string
		tls        bool
		forwarded  string
		wantSecure bool
	}{
		{name: "plain http", wantSecure: false},
		{name: "direct tls", tls: true, wantSecure: true},
		{name: "forwarded https", forwarded: "https", wantSecure: true},
		{name: "forwarded http", forwarded: "http", wantSecure: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req := httptest.NewRequest("POST", "/", nil)
			if tc.tls {
				req.TLS = &tls.ConnectionState{}
			}
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-Proto", tc.forwarded)
			}
			c.Request = req

			setRefreshCookie(c, "token")
			cookies := w.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("expected one cookie, got %d", len(cookies))
			}
			cookie := cookies[0]
			if cookie.Name != "refresh_token" {
				t.Fatalf("cookie name = %q", cookie.Name)
			}
			if cookie.Secure != tc.wantSecure {
				t.Fatalf("Secure = %v, want %v", cookie.Secure, tc.wantSecure)
			}
			if !cookie.HttpOnly {
				t.Fatal("expected HttpOnly cookie")
			}
		})
	}
}
