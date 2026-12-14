// Command kimi-usage-normalizer is an internal, single-upstream Chat relay.
package main

import (
	"compress/gzip"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

const chatPath = "/v1/chat/completions"

var silent = log.New(io.Discard, "", 0)

func main() {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DisableCompression = true
	transport.MaxIdleConnsPerHost = 64
	transport.ResponseHeaderTimeout = 10 * time.Minute
	handler, err := newHandler(os.Getenv("UPSTREAM_BASE_URL"), transport)
	if err != nil {
		log.Fatal("Invalid UPSTREAM_BASE_URL")
	}
	server := &http.Server{
		Addr: ":8090", Handler: handler, ErrorLog: silent,
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil {
		log.Fatal("Usage normalizer stopped")
	}
}

func newHandler(base string, transport http.RoundTripper) (http.Handler, error) {
	target, err := url.Parse(base)
	if err != nil || (target.Scheme != "https" && target.Scheme != "http") || target.Hostname() == "" || target.User != nil ||
		target.RawQuery != "" || target.ForceQuery || target.Fragment != "" || target.RawPath != "" {
		return nil, errors.New("expected HTTP(S) origin or API base")
	}
	target.Path = strings.TrimSuffix(strings.TrimRight(target.Path, "/"), "/v1") + chatPath
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		ErrorLog:  silent,
		Rewrite: func(req *httputil.ProxyRequest) {
			dest := *target
			dest.RawQuery = req.Out.URL.RawQuery
			req.Out.URL = &dest
			req.Out.Host = dest.Host
			req.Out.Header.Set("Accept-Encoding", "identity")
			req.Out.Header.Del("Upgrade")
			req.Out.Header.Del("Connection")
		},
		ModifyResponse: normalizeResponse,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Bad Gateway", http.StatusBadGateway)
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	mux.Handle("POST "+chatPath, proxy)
	return mux, nil
}

func normalizeResponse(resp *http.Response) error {
	if resp.StatusCode/100 == 3 || resp.StatusCode == http.StatusSwitchingProtocols {
		// A downstream HTTP client must not follow an upstream redirect either.
		return errors.New("redirect or protocol switch rejected")
	}
	media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || media != "text/event-stream" {
		return nil
	}
	var source io.Reader = resp.Body
	switch strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))) {
	case "gzip":
		reader, err := gzip.NewReader(resp.Body)
		if err != nil {
			return err
		}
		source = reader
		resp.Header.Del("Content-Encoding")
	case "", "identity":
	default:
		return nil
	}
	resp.ContentLength = -1
	for _, key := range []string{"Content-Length", "ETag", "Content-MD5", "Digest", "Content-Digest"} {
		resp.Header.Del(key)
	}
	resp.Body = struct {
		io.Reader
		io.Closer
	}{newChatStream(source), resp.Body}
	return nil
}
