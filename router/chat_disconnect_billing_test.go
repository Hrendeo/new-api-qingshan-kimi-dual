package router

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChatDisconnectSettlesUpstreamUsageOnce(t *testing.T) {
	for _, path := range []string{"/pg/chat/completions", "/v1/chat/completions"} {
		t.Run(path, func(t *testing.T) {
			h := newRelayHarness(t)
			h.install(t, h.newChannel(constant.ChannelTypeSub2API, "test"))
			credential := relayTestToken
			playground := strings.HasPrefix(path, "/pg/")
			if playground {
				require.NoError(t, model.DB.AutoMigrate(&model.UserSession{}))
				session, err := service.CreateLoginSession(h.userID, "password", "127.0.0.1", "test")
				require.NoError(t, err)
				credential = session.AccessToken
			}
			var initialUser model.User
			var initialToken model.Token
			require.NoError(t, model.DB.First(&initialUser, h.userID).Error)
			require.NoError(t, model.DB.First(&initialToken, h.tokenID).Error)

			// Hold the finish and usage frames until the gateway has actually
			// observed the downstream TCP disconnect.
			disconnected := make(chan struct{})
			settled := make(chan struct{})
			gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(settled)
				context.AfterFunc(r.Context(), func() { close(disconnected) })
				h.gateway.Config.Handler.ServeHTTP(w, r)
			}))
			defer gateway.Close()
			h.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) {
				head, tail, _ := strings.Cut(chatStream, "\n\n")
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, head+"\n\n"+head+"\n\n")
				w.(http.Flusher).Flush()
				select {
				case <-disconnected:
					_, _ = io.WriteString(w, tail)
				case <-time.After(5 * time.Second):
					t.Error("upstream timed out waiting for the client disconnect")
				}
			}
			body := strings.Replace(relayTestBody, `"max_tokens"`, `"stream":true,"max_tokens"`, 1)
			request, err := http.NewRequest(http.MethodPost, gateway.URL+path, strings.NewReader(body))
			require.NoError(t, err)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", "Bearer "+credential)
			client := &http.Client{Timeout: 10 * time.Second}
			response, err := client.Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			require.Equal(t, http.StatusOK, response.StatusCode)
			first, err := bufio.NewReader(response.Body).ReadString('\n')
			require.NoError(t, err)
			require.Contains(t, first, `"content":"hi"`)
			require.NoError(t, response.Body.Close())
			select {
			case <-settled:
			case <-time.After(5 * time.Second):
				t.Fatal("relay did not finish settlement after the disconnect")
			}
			h.waitIdle(t)
			require.Len(t, h.upstream.captured(), 1)
			var logs []model.Log
			require.NoError(t, model.LOG_DB.Where("type IN ?", []int{model.LogTypeConsume, model.LogTypeError}).Find(&logs).Error)
			require.Len(t, logs, 1)
			log := logs[0]
			require.Equal(t, model.LogTypeConsume, log.Type)
			require.Equal(t, 1000, log.PromptTokens)
			require.Equal(t, 2000, log.CompletionTokens)
			require.Equal(t, "done", gjson.Get(log.Other, "stream_status.end_reason").String())
			require.Equal(t, "ok", gjson.Get(log.Other, "stream_status.status").String())
			require.Equal(t, "request_completed", gjson.Get(log.Other, "admin_info.request_policy.1.decision.reason").String())
			require.Positive(t, log.Quota)
			var finalUser model.User
			var finalToken model.Token
			require.NoError(t, model.DB.First(&finalUser, h.userID).Error)
			require.NoError(t, model.DB.First(&finalToken, h.tokenID).Error)
			require.Equal(t, log.Quota, initialUser.Quota-finalUser.Quota)
			if playground {
				require.Equal(t, initialToken.RemainQuota, finalToken.RemainQuota)
			} else {
				require.Equal(t, log.Quota, initialToken.RemainQuota-finalToken.RemainQuota)
			}
		})
	}
}
