package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestHasVisibleTextDeltaIgnoresRoleReasoningAndEmptyContent(t *testing.T) {
	for _, frame := range []string{
		`{"choices":[{"delta":{"role":"assistant"}}]}`,
		`{"choices":[{"delta":{"reasoning_content":"thinking"}}]}`,
		`{"choices":[{"delta":{"content":""}}]}`,
	} {
		var chunk dto.ChatCompletionsStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(frame, &chunk))
		require.False(t, hasVisibleTextDelta(&chunk), "frame %s is not visible answer text", frame)
	}

	var visible dto.ChatCompletionsStreamResponse
	require.NoError(t, common.UnmarshalJsonStr(`{"choices":[{"delta":{"content":"first"}}]}`, &visible))
	require.True(t, hasVisibleTextDelta(&visible))
	require.False(t, hasVisibleTextDelta(nil))
}

func TestSlowKimiFirstTextUsesWaitForText(t *testing.T) {
	start := time.Unix(200, 0)
	end := start.Add(20 * time.Second)
	require.False(t, slowKimiFirstText(start, start.Add(time.Second), end))
	require.True(t, slowKimiFirstText(start, start.Add(10*time.Second), end))
	require.True(t, slowKimiFirstText(start, time.Time{}, end))
	require.False(t, slowKimiFirstText(start, time.Time{}, start.Add(9*time.Second)))
	require.False(t, slowKimiFirstText(time.Time{}, time.Time{}, end))
}

func TestKimiFirstTextStillFlushesBeforeNextUpstreamEvent(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	original, recorder, response, info := newResponsesChatTestContext(t, "", true)
	firstRecorder := &firstTextRecorder{ResponseRecorder: recorder, visible: make(chan struct{})}
	c, _ := gin.CreateTestContext(firstRecorder)
	c.Request = original.Request
	c.Set(common.RequestIdKey, "kimi-first-text-test")
	info.ChannelType = constant.ChannelTypeOpenAI
	info.ChannelId = 11
	info.ChannelMeta.UpstreamModelName = "kimi-k3.1-pro"
	info.UpstreamModelName = "kimi-k3.1-pro"
	info.RelayFormat = types.RelayFormatOpenAI
	info.RelayMode = relayconstant.RelayModeChatCompletions
	info.StartTime = time.Now().Add(-11 * time.Second)

	reader, writer := io.Pipe()
	response.Body = reader
	resultCh := make(chan error, 1)
	go func() {
		_, relayErr := OaiStreamHandler(c, info, response)
		resultCh <- relayErr
	}()
	defer writer.Close()

	_, err := fmt.Fprint(writer,
		"data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"thinking\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"content\":\"\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n")
	require.NoError(t, err)

	select {
	case <-firstRecorder.visible:
	case <-time.After(750 * time.Millisecond):
		t.Fatal("first visible text was withheld until another upstream event")
	}

	_, err = io.WriteString(writer, "data: [DONE]\n\n")
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	select {
	case relayErr := <-resultCh:
		require.Nil(t, relayErr)
	case <-time.After(5 * time.Second):
		t.Fatal("stream handler did not finish")
	}
	body := recorder.Body.String()
	requireOrderedSubstrings(t, body, `"role":"assistant"`, `"reasoning_content":"thinking"`, `"content":"first"`, "[DONE]")
	require.Equal(t, 1, strings.Count(body, `"content":"first"`))
	require.Equal(t, http.StatusOK, recorder.Code)
}
