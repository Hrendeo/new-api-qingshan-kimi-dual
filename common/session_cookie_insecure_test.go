package common

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestSessionCookieExplicitHTTPExceptions(t *testing.T) {
	previousSecure, previousTrusted, previousInsecure := SessionCookieSecure, SessionCookieTrustedURLs, SessionCookieInsecureOrigins
	t.Cleanup(func() {
		SessionCookieSecure, SessionCookieTrustedURLs, SessionCookieInsecureOrigins = previousSecure, previousTrusted, previousInsecure
	})
	t.Setenv("SESSION_COOKIE_SECURE", "true")
	t.Setenv("SESSION_COOKIE_TRUSTED_URL", "https://miao.yooyo.asia")
	t.Setenv("SESSION_COOKIE_INSECURE_ORIGINS", "http://103.236.87.139:3000,http://LOCALHOST:80/")
	require.NoError(t, InitSessionCookieSettings())
	assert.True(t, SessionCookieSecure, "Origin guard must remain enabled")
	assert.Equal(t, []string{"http://103.236.87.139:3000", "http://localhost"}, SessionCookieInsecureOrigins)
	for _, tc := range []struct {
		name, target string
		secure       bool
	}{
		{"explicit HTTP IP", "http://103.236.87.139:3000/api/user/auth/refresh", false},
		{"HTTPS same IP", "https://103.236.87.139:3000/api/user/auth/refresh", true},
		{"HTTPS domain", "https://miao.yooyo.asia/api/user/auth/refresh", true},
		{"domain behind TLS proxy", "http://miao.yooyo.asia/api/user/auth/refresh", true},
		{"different port", "http://103.236.87.139:3001/api/user/auth/refresh", true},
		{"unlisted host", "http://evil.example/api/user/auth/refresh", true},
		{"default port normalized", "http://localhost:80/api/user/auth/refresh", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", tc.target, nil)
			r.Header.Set("X-Forwarded-Host", "103.236.87.139:3000")
			r.Header.Set("X-Forwarded-Proto", "http")
			r.Header.Set("Forwarded", "host=103.236.87.139:3000;proto=http")
			assert.Equal(t, tc.secure, SessionCookieSecureForRequest(r))
		})
	}
	t.Setenv("SESSION_COOKIE_INSECURE_ORIGINS", "")
	require.NoError(t, InitSessionCookieSettings())
	assert.True(t, SessionCookieSecureForRequest(httptest.NewRequest("POST", "http://103.236.87.139:3000/", nil)))
}

func TestSessionCookieRejectsInvalidHTTPExceptions(t *testing.T) {
	previousSecure, previousTrusted, previousInsecure := SessionCookieSecure, SessionCookieTrustedURLs, SessionCookieInsecureOrigins
	t.Cleanup(func() {
		SessionCookieSecure, SessionCookieTrustedURLs, SessionCookieInsecureOrigins = previousSecure, previousTrusted, previousInsecure
	})
	t.Setenv("SESSION_COOKIE_SECURE", "true")
	t.Setenv("SESSION_COOKIE_TRUSTED_URL", "https://miao.yooyo.asia")
	for _, raw := range []string{"https://example.com", "http://*.example.com", "http://user@example.com", "http://example.com/path", "http://example.com?q=x", "http://example.com,", "null"} {
		t.Run(raw, func(t *testing.T) {
			t.Setenv("SESSION_COOKIE_INSECURE_ORIGINS", raw)
			require.Error(t, InitSessionCookieSettings())
		})
	}
	t.Setenv("SESSION_COOKIE_SECURE", "false")
	t.Setenv("SESSION_COOKIE_TRUSTED_URL", "")
	t.Setenv("SESSION_COOKIE_INSECURE_ORIGINS", "http://103.236.87.139:3000")
	require.Error(t, InitSessionCookieSettings())
}
