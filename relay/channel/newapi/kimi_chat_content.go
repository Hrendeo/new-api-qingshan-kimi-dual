package newapi

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
)

func normalizeKimiChatContent(request *dto.GeneralOpenAIRequest) error {
	for i, m := range request.Messages {
		blocks, _ := m.Content.([]any)
		for j, item := range blocks {
			block, _ := item.(map[string]any)
			if block["type"] == "text" {
				if _, ok := block["text"].(string); !ok {
					return reasoning.AsClientError(fmt.Errorf("messages[%d].content[%d].text must be a string", i, j))
				}
			}
		}
	}
	for i := range request.Tools {
		tool := &request.Tools[i]
		if tool.Type == "function" && len(tool.Function.Parameters) == 0 {
			tool.Function.Parameters = json.RawMessage(`{"type":"object","properties":{}}`)
		}
	}
	prediction := ojson.ParseBytes(request.Prediction)
	content := prediction.Get("content")
	if prediction.Get("type").String() != "content" || !content.IsArray() {
		return nil
	}
	var builder strings.Builder
	for i, part := range content.Array() {
		text := part.Get("text")
		if part.Get("type").String() != "text" || text.Type != ojson.String {
			return reasoning.AsClientError(fmt.Errorf("prediction.content[%d] must be a text part with a string text field", i))
		}
		builder.WriteString(text.String())
	}
	data, err := ojson.SetBytes(request.Prediction, "content", builder.String())
	if err != nil {
		return err
	}
	request.Prediction = data
	return nil
}
