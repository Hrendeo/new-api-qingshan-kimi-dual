package main

import (
	"bufio"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	delta   = `data: {"choices":[{"delta":{"content":"你"}}]}` + "\n\n"
	finish  = `data: {"id":"x","choices":[{"index":0,"delta":{"tool_calls":[{"id":"tool_0"}]},"finish_reason":"tool_calls","usage":{"prompt_tokens":5}}],"usage":{"prompt_tokens":7}}` + "\n\n"
	summary = `data: {"id":"x","choices":[],"usage":{"prompt_tokens":11,"completion_tokens":3,"prompt_tokens_details":{"cached_tokens":4}}}` + "\n\n"
	end     = "data: [DONE]\n\n"
)

func TestUsageSummary(t *testing.T) {
	out, err := io.ReadAll(newChatStream(strings.NewReader(delta + finish + summary + end)))
	require.NoError(t, err)
	got := string(out)
	require.Equal(t, 1, strings.Count(got, `"usage"`))
	require.True(t, strings.HasPrefix(got, delta))
	require.Contains(t, got, `"delta":{"tool_calls":[{"id":"tool_0"}]},"finish_reason":"tool_calls"`)
	require.True(t, strings.HasSuffix(got, summary+end), got)
}

func TestChoiceWithoutSummaryOrDone(t *testing.T) {
	in := `data: {"id":"x","choices":[{"index":0,"finish_reason":"stop","usage":{"prompt_tokens":10,"total_tokens":12}}]}`
	out, err := io.ReadAll(newChatStream(strings.NewReader(in)))
	require.NoError(t, err)
	require.Equal(t, `data: {"id":"x","choices":[{"index":0,"finish_reason":"stop"}]}`+"\n\n"+`data: {"id":"x","choices":[],"usage":{"prompt_tokens":10,"total_tokens":12}}`+"\n\n", string(out))
}

func TestPassthroughOtherEvents(t *testing.T) {
	in := ": keepalive\n\n" + `data: {"error":{"message":"incomplete"},"usage":{"prompt_tokens":1}}` + "\n\n" +
		`data: {"type":"response.completed","usage":{"input_tokens":1}}` + "\n\ndata: malformed\n\n" + delta + end
	out, err := io.ReadAll(newChatStream(strings.NewReader(in)))
	require.NoError(t, err)
	require.Equal(t, in, string(out))
}

func TestHTTPProxy(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != chatPath || r.Method != "POST" || r.Header.Get("Accept-Encoding") != "identity" {
			http.Error(w, "wrong route", 500)
			return
		}
		switch r.URL.Query().Get("mode") {
		case "redirect":
			http.Redirect(w, r, "/nothing", 307)
		case "error":
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(400)
			_, _ = io.WriteString(w, finish)
		case "plain":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"usage":{"prompt_tokens":21}}`)
		default:
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			_, _ = io.WriteString(z, finish+summary+end)
			_ = z.Close()
		}
	}))
	defer up.Close()
	handler, err := newHandler(up.URL+"/v1/", up.Client().Transport)
	require.NoError(t, err)
	for _, tt := range []struct {
		method string
		path   string
		code   int
		want   string
	}{
		{"GET", "/healthz", 200, "ok\n"},
		{"GET", chatPath, 405, ""},
		{"POST", "/v1/responses", 404, ""},
		{"POST", chatPath + "?mode=redirect", 502, ""},
		{"POST", chatPath + "?mode=error", 400, finish},
		{"POST", chatPath + "?mode=plain", 200, `{"usage":{"prompt_tokens":21}}`},
		{"POST", chatPath, 200, summary + end},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, nil))
		require.Equal(t, tt.code, w.Code, tt.path)
		require.Empty(t, w.Header().Get("Location"))
		require.Empty(t, w.Header().Get("Content-Encoding"))
		require.Contains(t, w.Body.String(), tt.want)
	}
}

func TestFirstDeltaBeforeDone(t *testing.T) {
	resume := make(chan struct{})
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, delta)
		w.(http.Flusher).Flush()
		select {
		case <-resume:
			_, _ = io.WriteString(w, finish+summary+end)
		case <-r.Context().Done():
		}
	}))
	defer up.Close()
	handler, err := newHandler(up.URL, up.Client().Transport)
	require.NoError(t, err)
	proxy := httptest.NewServer(handler)
	defer proxy.Close()
	client := proxy.Client()
	client.Timeout = 3 * time.Second
	resp, err := client.Post(proxy.URL+chatPath, "application/json", strings.NewReader("{}"))
	require.NoError(t, err)
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	first, err := reader.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, strings.TrimSuffix(delta, "\n"), first)
	close(resume)
	tail, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(string(tail), summary+end))
}
