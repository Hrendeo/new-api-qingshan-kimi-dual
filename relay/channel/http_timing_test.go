package channel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRelayHTTPTimingStages(t *testing.T) {
	const marker = "private-timing-test-marker"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		time.Sleep(20 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := server.Client()
	transport := client.Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		time.Sleep(20 * time.Millisecond)
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	defer transport.CloseIdleConnections()
	client = &http.Client{Transport: transport}
	var inherited atomic.Bool
	parent := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { inherited.Store(true) }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(context.Background(), parent), "POST",
		server.URL+"/"+marker+"?token="+marker, strings.NewReader(marker))
	require.NoError(t, err)
	req.Header.Set("Authorization", marker)
	req, record := traceRelayHTTP(req, time.Now())
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	line := record.line(8, req.ContentLength, resp, false)
	require.True(t, inherited.Load())
	require.NotContains(t, line, marker)
	require.Contains(t, line, "status=204 failed=false")
	record.mu.Lock()
	defer record.mu.Unlock()
	require.Equal(t, 1, record.gotCount)
	require.Equal(t, 1, record.wroteCount)
	require.GreaterOrEqual(t, record.gotConn.Sub(record.getConn), 15*time.Millisecond)
	require.GreaterOrEqual(t, record.firstByte.Sub(record.wrote), 15*time.Millisecond)
	require.False(t, record.tlsStart.IsZero())
	require.False(t, record.tlsDone.IsZero())
}

func TestRelayHTTPTimingFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1/private-failure", nil)
	require.NoError(t, err)
	req, record := traceRelayHTTP(req, time.Now())
	resp, err := http.DefaultClient.Do(req)
	require.ErrorIs(t, err, context.Canceled)
	line := record.line(11, 0, resp, true)
	require.NotContains(t, line, "private-failure")
	require.Contains(t, line, "headers_ms=-1")
	require.Contains(t, line, "status=0 failed=true")
}

func TestRelayHTTPTimingConcurrentCallbacks(t *testing.T) {
	req, err := http.NewRequest("GET", "http://localhost", nil)
	require.NoError(t, err)
	req, record := traceRelayHTTP(req, time.Now())
	trace := httptrace.ContextClientTrace(req.Context())
	var work sync.WaitGroup
	for range 8 {
		work.Go(func() {
			trace.GetConn("sensitive-host")
			trace.GotConn(httptrace.GotConnInfo{})
			trace.WroteRequest(httptrace.WroteRequestInfo{Err: errors.New("sensitive-error")})
			trace.GotFirstResponseByte()
			_ = record.line(11, -1, nil, true)
		})
	}
	work.Wait()
	line := record.line(11, -1, nil, true)
	require.NotContains(t, line, "sensitive")
	require.Contains(t, line, "gotconn_count=8")
	require.Contains(t, line, "wrote_count=8 write_failed=true")
}
