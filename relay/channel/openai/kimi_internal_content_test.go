package openai

import (
	"encoding/json"
	"github.com/QuantumNous/new-api/relay/helper"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiK3TokenizerPendingTokenIDs(t *testing.T) {
	think, err := encodeKimiK3Text("think")
	require.NoError(t, err)
	require.Equal(t, []int{39964}, think)

	response, err := encodeKimiK3Text("response")
	require.NoError(t, err)
	require.Equal(t, []int{12092}, response)
	thinkPrefix, err := kimiInternalPrefix("enabled")
	require.NoError(t, err)
	require.Equal(t, []int{163587, 39964, 163589}, thinkPrefix)
	responsePrefix, err := kimiInternalPrefix("disabled")
	require.NoError(t, err)
	require.Equal(t, []int{163587, 12092, 163589}, responsePrefix)
}

func TestKimiInternalContentReconstructsIDsAndMarksMissingLogprobs(t *testing.T) {
	stream := &kimiChatStream{includeInternalContent: true, internalThinkingType: "enabled"}
	choice := make(map[string]json.RawMessage)
	delta := map[string]json.RawMessage{"content": json.RawMessage(`"hello"`)}
	require.NoError(t, stream.addInternalContent(choice, delta, 0))

	var entries []struct {
		TokenIDs       []int     `json:"token_ids"`
		Logprobs       []float64 `json:"logprobs"`
		TokenIDsSource string    `json:"token_ids_source"`
	}
	require.NoError(t, common.Unmarshal(choice["internal_content"], &entries))
	require.Len(t, entries, 1)
	require.Equal(t, "reencoded_text", entries[0].TokenIDsSource)
	require.Equal(t, []int{163587, 39964, 163589}, entries[0].TokenIDs[:3])
	require.Len(t, entries[0].Logprobs, len(entries[0].TokenIDs))
	for _, logprob := range entries[0].Logprobs {
		require.Equal(t, float64(-9999), logprob)
	}
}

func TestKimiUsageBufferWriterFlushesHeadersAndSSEBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	buffer := helper.NewKimiUsageBufferWriter(context.Writer)
	context.Writer = buffer
	buffer.Header().Set("X-Msh-Usage-Prompt-Tokens", "22")
	buffer.WriteHeader(http.StatusOK)
	_, err := buffer.Write([]byte("data: {}\n\n"))
	require.NoError(t, err)
	buffer.Flush()
	require.Empty(t, recorder.Body.String())
	require.NoError(t, buffer.FlushToClient())
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "22", recorder.Header().Get("X-Msh-Usage-Prompt-Tokens"))
	require.Equal(t, "data: {}\n\n", recorder.Body.String())
}

func TestKimiUsageBufferWriterRejectsOversizeResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	buffer := helper.NewKimiUsageBufferWriter(context.Writer)
	_, err := buffer.Write(make([]byte, helper.KimiUsageStreamBufferLimit+1))
	require.ErrorIs(t, err, helper.ErrKimiUsageStreamTooLarge)
	require.ErrorIs(t, buffer.FlushToClient(), helper.ErrKimiUsageStreamTooLarge)
	require.Empty(t, recorder.Body.String())
}
