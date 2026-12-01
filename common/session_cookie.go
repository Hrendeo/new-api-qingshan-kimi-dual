package common

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// NormalizeOrigin validates and canonicalizes a browser origin. Only an exact
// scheme/host/effective-port match is meaningful; paths and wildcards are not
// accepted for authentication cookie endpoints.
func NormalizeOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" || strings.ContainsAny(raw, "\r\n") {
		return "", fmt.Errorf("origin is empty or invalid")
	}
	parsedURL, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid origin: %w", err)
	}
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return "", fmt.Errorf("origin scheme must be http or https")
	}
	if parsedURL.Host == "" || parsedURL.User != nil || parsedURL.RawQuery != "" || parsedURL.Fragment != "" || (parsedURL.Path != "" && parsedURL.Path != "/") {
		return "", fmt.Errorf("origin must contain only scheme and host")
	}
	hostname := strings.ToLower(parsedURL.Hostname())
	if hostname == "" || strings.Contains(hostname, "*") {
		return "", fmt.Errorf("origin host is empty")
	}
	port := parsedURL.Port()
	normalizedHost := hostname
	if strings.Contains(hostname, ":") {
		normalizedHost = "[" + hostname + "]"
	}
	if port == "" || (parsedURL.Scheme == "http" && port == "80") || (parsedURL.Scheme == "https" && port == "443") {
		return parsedURL.Scheme + "://" + normalizedHost, nil
	}
	return parsedURL.Scheme + "://" + net.JoinHostPort(hostname, port), nil
}

// SessionCookieInsecureOrigins is an explicit HTTP-only exception list.
// It does not disable the Origin guard or trust client-supplied proxy headers.
var SessionCookieInsecureOrigins []string

func SessionCookieSecureForRequest(request *http.Request) bool {
	if !SessionCookieSecure {
		return false
	}
	if request == nil || request.TLS != nil {
		return true
	}
	origin, err := NormalizeOrigin("http://" + request.Host)
	if err != nil {
		return true
	}
	for _, allowedOrigin := range SessionCookieInsecureOrigins {
		if origin == allowedOrigin {
			return false
		}
	}
	return true
}

func InitSessionCookieSettings() error {
	secureRaw := strings.TrimSpace(os.Getenv("SESSION_COOKIE_SECURE"))
	trustedURLsRaw := strings.TrimSpace(os.Getenv("SESSION_COOKIE_TRUSTED_URL"))
	insecureOriginsRaw := strings.TrimSpace(os.Getenv("SESSION_COOKIE_INSECURE_ORIGINS"))

	SessionCookieSecure = false
	SessionCookieTrustedURLs = nil
	SessionCookieInsecureOrigins = nil

	if secureRaw == "" || strings.EqualFold(secureRaw, "false") {
		if insecureOriginsRaw != "" {
			return fmt.Errorf("SESSION_COOKIE_INSECURE_ORIGINS requires SESSION_COOKIE_SECURE=true")
		}
		if trustedURLsRaw != "" {
			return fmt.Errorf("SESSION_COOKIE_TRUSTED_URL requires SESSION_COOKIE_SECURE=true")
		}
		return nil
	}

	if !strings.EqualFold(secureRaw, "true") {
		return fmt.Errorf("SESSION_COOKIE_SECURE must be true or false")
	}

	if trustedURLsRaw == "" {
		return fmt.Errorf("SESSION_COOKIE_SECURE=true requires SESSION_COOKIE_TRUSTED_URL")
	}

	trustedURLs := strings.SplitSeq(trustedURLsRaw, ",")
	for trustedURL := range trustedURLs {
		trustedURL = strings.TrimSpace(trustedURL)
		if trustedURL == "" {
			return fmt.Errorf("SESSION_COOKIE_TRUSTED_URL contains an empty URL")
		}
		normalizedOrigin, err := NormalizeOrigin(trustedURL)
		if err != nil {
			return fmt.Errorf("invalid SESSION_COOKIE_TRUSTED_URL: %w", err)
		}
		if !strings.HasPrefix(normalizedOrigin, "https://") {
			return fmt.Errorf("SESSION_COOKIE_TRUSTED_URL must contain only https URLs with hosts")
		}
		SessionCookieTrustedURLs = append(SessionCookieTrustedURLs, normalizedOrigin)
	}

	if insecureOriginsRaw != "" {
		for rawOrigin := range strings.SplitSeq(insecureOriginsRaw, ",") {
			origin, err := NormalizeOrigin(rawOrigin)
			if err != nil || !strings.HasPrefix(origin, "http://") {
				return fmt.Errorf("SESSION_COOKIE_INSECURE_ORIGINS must contain only exact http origins")
			}
			SessionCookieInsecureOrigins = append(SessionCookieInsecureOrigins, origin)
		}
	}

	SessionCookieSecure = true
	return nil
}
