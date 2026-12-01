package channel

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"
)

// Hooks can run concurrently, even after Do returns. Keep the first observed
// offsets for this call and count connection assignments and writes across retries.
type relayHTTPTiming struct {
	mu                                                                       sync.Mutex
	start, outbound                                                          time.Time
	getConn, gotConn, dnsStart, dnsDone, tlsStart, tlsDone, wrote, firstByte time.Time
	gotCount, wroteCount                                                     int
	firstReused, writeFailed                                                 bool
}

func traceRelayHTTP(req *http.Request, start time.Time) (*http.Request, *relayHTTPTiming) {
	now := time.Now()
	if start.IsZero() {
		start = now
	}
	t := &relayHTTPTiming{start: start, outbound: now}
	trace := &httptrace.ClientTrace{
		GetConn:           func(string) { t.first(&t.getConn) },
		DNSStart:          func(httptrace.DNSStartInfo) { t.first(&t.dnsStart) },
		DNSDone:           func(httptrace.DNSDoneInfo) { t.first(&t.dnsDone) },
		TLSHandshakeStart: func() { t.first(&t.tlsStart) },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { t.first(&t.tlsDone) },
		GotConn: func(info httptrace.GotConnInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if t.gotCount == 0 {
				t.gotConn = time.Now()
				t.firstReused = info.Reused
			}
			t.gotCount++
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if t.wroteCount == 0 {
				t.wrote = time.Now()
			}
			t.wroteCount++
			t.writeFailed = t.writeFailed || info.Err != nil
		},
		GotFirstResponseByte: func() { t.first(&t.firstByte) },
	}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace)), t
}

func (t *relayHTTPTiming) first(field *time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if field.IsZero() {
		*field = time.Now()
	}
}

func (t *relayHTTPTiming) line(channel int, size int64, resp *http.Response, failed bool) string {
	returned := time.Now()
	offset := func(v time.Time) int64 {
		if v.IsZero() {
			return -1
		}
		return v.Sub(t.start).Milliseconds()
	}
	major, minor, status := 0, 0, 0
	headers := int64(-1)
	if resp != nil {
		major, minor, status = resp.ProtoMajor, resp.ProtoMinor, resp.StatusCode
		headers = offset(returned)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return fmt.Sprintf("relay_http_timing channel=%d body_bytes=%d outbound_ms=%d getconn_ms=%d gotconn_ms=%d reused=%t gotconn_count=%d dns_start_ms=%d dns_done_ms=%d tls_start_ms=%d tls_done_ms=%d wrote_ms=%d wrote_count=%d write_failed=%t first_byte_ms=%d headers_ms=%d return_ms=%d http=%d.%d status=%d failed=%t",
		channel, size, offset(t.outbound), offset(t.getConn), offset(t.gotConn), t.firstReused, t.gotCount,
		offset(t.dnsStart), offset(t.dnsDone), offset(t.tlsStart), offset(t.tlsDone), offset(t.wrote), t.wroteCount,
		t.writeFailed, offset(t.firstByte), headers, offset(returned), major, minor, status, failed)
}
