package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

// The bulk image reader has no ambient credentials or proxy. The shared
// protected dialer resolves and dials the same validated public IP, including
// after redirects. Operator domain, IP and port filters still apply.
var kimiImageClient = http.Client{
	Transport: &http.Transport{
		DialContext: (&protectedFetchDialer{
			resolver:    &rotatingKimiImageResolver{resolver: net.DefaultResolver},
			dialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			getProtection: func() (*common.SSRFProtection, bool, error) {
				s := system_setting.GetFetchSetting()
				p, err := common.NewSSRFProtectionFromFetchSetting(false, s.DomainFilterMode, s.IpFilterMode, s.DomainList, s.IpList, s.AllowedPorts, true)
				return p, true, err
			},
		}).DialContext,
		ForceAttemptHTTP2: true, MaxIdleConns: 32, MaxIdleConnsPerHost: 12,
		IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
	},
	Timeout: 25 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !validImageURL(req.URL) {
			return errors.New("invalid image redirect")
		}
		req.Header.Del("Referer")
		return nil
	},
}

type rotatingKimiImageResolver struct {
	resolver ssrfResolver
	sequence atomic.Uint64
}

func (r *rotatingKimiImageResolver) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	addresses, err := r.resolver.LookupIPAddr(ctx, host)
	if err != nil || len(addresses) < 2 {
		return addresses, err
	}
	start := int(r.sequence.Add(1)-1) % len(addresses)
	rotated := make([]net.IPAddr, 0, len(addresses))
	rotated = append(rotated, addresses[start:]...)
	rotated = append(rotated, addresses[:start]...)
	return rotated, nil
}

func validImageURL(u *url.URL) bool {
	return u != nil && u.User == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http")
}

func FetchKimiImage(ctx context.Context, rawURL string) (mime, encoded string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil || !validImageURL(u) {
		return "", "", errors.New("invalid HTTP image URL")
	}
	resp, err := fetchKimiImageResponse(ctx, u.String(), kimiImageClient.Do)
	if err != nil {
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		return "", "", errors.New("image URL unavailable or denied by download policy")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("image origin returned HTTP %d", resp.StatusCode)
	}
	// Bound in-flight buffers even where individual file downloads have a
	// much larger operator limit. The relay also limits the aggregate body.
	limit := int64(8 << 20)
	if constant.MaxFileDownloadMB > 0 {
		limit = min(limit, int64(constant.MaxFileDownloadMB)<<20)
	}
	if resp.ContentLength > limit {
		return "", "", common.ErrRequestBodyTooLarge
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return "", "", errors.New("could not read image")
	}
	if int64(len(raw)) > limit {
		return "", "", common.ErrRequestBodyTooLarge
	}
	mime = http.DetectContentType(raw)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp":
	default:
		mime = detectHEIF(raw)
		if mime == "" {
			return "", "", errors.New("URL did not return a supported raster image")
		}
	}
	return mime, base64.StdEncoding.EncodeToString(raw), nil
}

func fetchKimiImageResponse(ctx context.Context, rawURL string, do func(*http.Request) (*http.Response, error)) (*http.Response, error) {
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, errors.New("invalid image URL")
		}
		resp, err := do(req)
		if ctx.Err() != nil {
			if err != nil {
				return nil, ctx.Err()
			}
			return resp, ctx.Err()
		}
		if attempt == 1 || !retryableKimiImageFetch(resp, err) {
			return resp, err
		}
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		kimiImageClient.CloseIdleConnections()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return nil, errors.New("image URL unavailable")
}

func retryableKimiImageFetch(resp *http.Response, err error) bool {
	if err != nil || resp == nil {
		return true
	}
	return resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError
}
