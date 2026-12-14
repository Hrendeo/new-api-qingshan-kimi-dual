package openai

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/stretchr/testify/require"
)

func TestKimiReferencePrefetchBeforeResponse(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil || string(data) != "original" {
			http.Error(w, "invalid input", http.StatusBadRequest)
			return
		}
		if calls.Add(1) == 1 {
			started <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		fmt.Fprintf(w, `{"reference_input_tokens":36,"source":%q,"revision":%q}`, referenceSource, referenceRevision)
	}))
	defer server.Close()
	t.Setenv("KIMI_REFERENCE_COUNT_URL", server.URL+"/count")
	t.Setenv("KIMI_REFERENCE_COUNT_CHANNELS", "11")
	c, _, _, info := newResponsesChatTestContext(t, "", true)
	info.UpstreamModelName, info.OriginModelName = "kimi-k3.1-pro", "kimi-k3.1-pro"
	info.ChannelId, info.ChannelType, info.RelayMode = 11, constant.ChannelTypeOpenAI, relayconstant.RelayModeChatCompletions
	storage, err := common.CreateBodyStorage([]byte("original"))
	require.NoError(t, err)
	defer storage.Close()
	c.Set(common.KeyBodyStorage, storage)
	cancel := PrefetchKimiReference(c, info)
	require.NotNil(t, cancel)
	defer cancel()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("tokenizer was not started before the upstream response")
	}
	// Request forwarding still owns the original cursor.
	data, err := io.ReadAll(storage)
	require.NoError(t, err)
	require.Equal(t, "original", string(data))
	close(release)
	require.Equal(t, 36, kimiReferenceCount(c, info))
	require.Equal(t, 36, kimiReferenceCount(c, info))
	require.EqualValues(t, 1, calls.Load())
	cancel()
	info.ChannelId = 20
	require.Zero(t, kimiReferenceCount(c, info))
	require.Nil(t, PrefetchKimiReference(c, info))
}

func TestKimiReferencePrefetchCancellation(t *testing.T) {
	started := make(chan struct{})
	stopped := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(started)
		<-r.Context().Done()
		close(stopped)
	}))
	defer server.Close()
	t.Setenv("KIMI_REFERENCE_COUNT_URL", server.URL+"/count")
	t.Setenv("KIMI_REFERENCE_COUNT_CHANNELS", "11")
	c, _, _, info := newResponsesChatTestContext(t, "", true)
	info.UpstreamModelName, info.OriginModelName = "kimi-k3.1-pro", "kimi-k3.1-pro"
	info.ChannelId, info.ChannelType, info.RelayMode = 11, constant.ChannelTypeOpenAI, relayconstant.RelayModeChatCompletions
	c.Set(common.KeyReferenceOriginalBody, []byte("original"))
	cancel := PrefetchKimiReference(c, info)
	require.NotNil(t, cancel)
	defer cancel()
	value, _ := c.Get(referencePending)
	task := value.(*kimiReferenceTask)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("missing request")
	}
	cancel()
	for _, ch := range []<-chan struct{}{stopped, task.done} {
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Fatal("cancel did not interrupt tokenizer")
		}
	}
	require.Zero(t, task.count)
	require.Empty(t, referenceSlots)
}

func TestKimiReferenceBoundsSidecarReads(t *testing.T) {
	const u = `{"prompt_tokens":39,"cached_tokens":38,"prompt_tokens_details":{"cached_tokens":38,"cache_write_tokens":0},"total_tokens":43}`
	h := make(http.Header)
	referenceReadHeaders(h, u, 36)
	require.Equal(t, "36", h.Get(kimiCachedUsageHeader))
	frame := `{"usage":` + u + `,"choices":[{"usage":` + u + `}]}`
	for _, path := range []string{"usage", "choices.0.usage"} {
		out := ojson.Get(kimiReferenceWire(frame, 36, true), path)
		require.EqualValues(t, 36, out.Get("cached_tokens").Int())
		require.EqualValues(t, 36, out.Get("prompt_tokens_details.cached_tokens").Int())
		require.EqualValues(t, 38, out.Get("upstream_cached_tokens").Int())
		require.EqualValues(t, 38, ojson.Get(kimiReferenceWire(frame, 36, false), path+".cached_tokens").Int())
	}
}

func TestKimiReferenceClientUsageAndNativeSettlement(t *testing.T) {
	const original = `{"model":"kimi-k3.1-pro","messages":[{"role":"user","content":"text"},{"role":"system","content":"","tools":[{"type":"function","function":{"name":"lookup"}}]}]}`
	const flattened = `{"model":"kimi-k3.1-pro","messages":[{"role":"user","content":"text"}],"tools":[{"type":"function","function":{"name":"lookup"}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil || string(data) != original || r.URL.Path != "/count" || r.Method != "POST" {
			http.Error(w, "wrong payload", http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, `{"reference_input_tokens":36,"source":%q,"revision":%q}`, referenceSource, referenceRevision)
	}))
	defer server.Close()
	t.Setenv("KIMI_REFERENCE_COUNT_URL", server.URL+"/count")
	t.Setenv("KIMI_REFERENCE_COUNT_CHANNELS", "11,20")
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_SIDECAR_ORIGIN", "https://example.invalid")
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 20
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const native = `{"prompt_tokens":37,"completion_tokens":3,"total_tokens":40,"prompt_tokens_details":{"cached_tokens":0}}`
	for _, channel := range []struct {
		id     int
		typeID int
		name   string
	}{
		{11, constant.ChannelTypeSub2API, "sub2api"},
		{20, constant.ChannelTypeNewAPI, "newapi"},
		{19, constant.ChannelTypeNewAPI, "sidecar"},
	} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("channel=%s/stream=%t", channel.name, stream), func(t *testing.T) {
				body := `{"id":"id","model":"kimi-k3.1-pro","choices":[{"index":0,"message":{"role":"assistant","content":"yes"},"finish_reason":"stop"}],"usage":` + native + `}`
				if stream {
					body = "data: " + `{"id":"id","choices":[{"index":0,"delta":{"content":"yes"},"finish_reason":null}]}` + "\n\n" +
						"data: " + `{"id":"id","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
						"data: " + `{"id":"id","choices":[],"usage":` + native + `}` + "\n\ndata: [DONE]\n\n"
				}
				c, recorder, resp, info := newResponsesChatTestContext(t, body, stream)
				info.UpstreamModelName, info.OriginModelName = "kimi-k3.1-pro", "kimi-k3.1-pro"
				info.ChannelId, info.ChannelType, info.RelayMode = channel.id, channel.typeID, relayconstant.RelayModeChatCompletions
				stored := original
				if stream || channel.name == "sidecar" {
					c.Set(common.KeyReferenceOriginalBody, []byte(original))
					stored = flattened
				}
				storage, err := common.CreateBodyStorage([]byte(stored))
				require.NoError(t, err)
				defer storage.Close()
				c.Set(common.KeyBodyStorage, storage)
				if channel.name == "sidecar" {
					common.SetContextKey(c, constant.ContextKeyChannelType, channel.typeID)
					common.SetContextKey(c, constant.ContextKeyChannelId, channel.id)
					common.SetContextKey(c, constant.ContextKeyOriginalModel, info.OriginModelName)
					common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://another-origin.invalid")
					info.InitChannelMeta(c)
					require.Zero(t, kimiReferenceCount(c, info), "channel id alone must not enable local counting")
					common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
					info.InitChannelMeta(c)
					require.True(t, info.IsKimiSidecarChannel())
				}
				handler := OpenaiHandler
				if stream {
					handler = OaiStreamHandler
				}
				usage, e := handler(c, info, resp)
				require.Nil(t, e)
				require.Equal(t, 37, usage.PromptTokens)
				require.Equal(t, 40, usage.TotalTokens)
				require.Equal(t, "36", recorder.Result().Header.Get(kimiPromptUsageHeader))
				check := func(raw string) {
					require.EqualValues(t, 36, ojson.Get(raw, "prompt_tokens").Int())
					require.EqualValues(t, 39, ojson.Get(raw, "total_tokens").Int())
					require.EqualValues(t, 37, ojson.Get(raw, "upstream_prompt_tokens").Int())
					require.EqualValues(t, 40, ojson.Get(raw, "upstream_total_tokens").Int())
				}
				got := recorder.Body.String()
				if !stream {
					check(ojson.Get(got, "usage").Raw)
					return
				}
				var summary, choice bool
				for line := range strings.SplitSeq(got, "\n") {
					data := strings.TrimPrefix(line, "data: ")
					if v := ojson.Get(data, "usage"); v.Exists() {
						check(v.Raw)
						summary = true
					}
					if v := ojson.Get(data, "choices.0.usage"); v.Exists() {
						check(v.Raw)
						choice = true
					}
				}
				require.True(t, summary && choice, got)
			})
		}
	}
}
