package service

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
)

// Exercise the actual Set-Cookie headers through an HTTP cookie jar: the HTTP
// login must survive a new request and logout must delete both host-only cookies.
func TestAuthCookiesSupportExplicitHTTPAndSecureHTTPS(t *testing.T) {
	oldSecure, oldOrigins := common.SessionCookieSecure, common.SessionCookieInsecureOrigins
	common.SessionCookieSecure = true
	common.SessionCookieInsecureOrigins = []string{"http://103.236.87.139:3000"}
	t.Cleanup(func() { common.SessionCookieSecure, common.SessionCookieInsecureOrigins = oldSecure, oldOrigins })
	for _, tc := range []struct {
		name, backend, browser string
		secure                 bool
	}{
		{"direct HTTP IP", "http://103.236.87.139:3000", "http://103.236.87.139:3000", false},
		{"TLS domain", "https://miao.yooyo.asia", "https://miao.yooyo.asia", true},
		{"domain TLS termination", "http://miao.yooyo.asia", "https://miao.yooyo.asia", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint := "/api/user/auth/refresh"
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodPost, tc.backend+endpoint, nil)
			c.Request.Header.Set("X-Forwarded-Host", "103.236.87.139:3000")
			c.Request.Header.Set("X-Forwarded-Proto", "http")
			// An opaque test token avoids touching the DB while testing cookie issuance.
			WriteRefreshCookie(c, "transport-test-token")
			cookies := response.Result().Cookies()
			require.Len(t, cookies, 2)
			for _, cookie := range cookies {
				assert.Equal(t, tc.secure, cookie.Secure)
				assert.Empty(t, cookie.Domain, "cookies must remain host-only")
				assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
			}
			assert.True(t, cookies[0].HttpOnly)
			assert.False(t, cookies[1].HttpOnly)
			jar, err := cookiejar.New(nil)
			require.NoError(t, err)
			browserURL, err := url.Parse(tc.browser + endpoint)
			require.NoError(t, err)
			jar.SetCookies(browserURL, cookies)
			require.Len(t, jar.Cookies(browserURL), 2, "next refresh must carry session and hint")
			response = httptest.NewRecorder()
			c, _ = gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodPost, tc.backend+endpoint, nil)
			ClearRefreshCookie(c)
			deleted := response.Result().Cookies()
			require.Len(t, deleted, 2)
			for _, cookie := range deleted {
				assert.Equal(t, tc.secure, cookie.Secure)
				assert.Equal(t, -1, cookie.MaxAge)
			}
			jar.SetCookies(browserURL, deleted)
			assert.Empty(t, jar.Cookies(browserURL), "logout must clear session and hint")
		})
	}
}
