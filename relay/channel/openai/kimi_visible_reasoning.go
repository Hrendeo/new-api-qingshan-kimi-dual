package openai

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/ojson"
)

const maxKimiReasoningMeterBytes = 1024 * 1024

// A wire-only fallback for a missing provider breakdown. The visible text is
// re-encoded once, across delta boundaries. It is never added to the bill.
type kimiVisibleReasoning struct {
	text        strings.Builder
	unavailable bool
	count       int
}

func (v *kimiVisibleReasoning) add(text string) {
	if v.unavailable || text == "" {
		return
	}
	if len(text) > maxKimiReasoningMeterBytes-v.text.Len() {
		v.text.Reset()
		v.unavailable = true
		return
	}
	v.text.WriteString(text)
}

func (v *kimiVisibleReasoning) annotate(raw json.RawMessage) json.RawMessage {
	if v.unavailable || v.text.Len() == 0 || len(raw) == 0 {
		return raw
	}
	usage := ojson.ParseBytes(raw)
	details := usage.Get("completion_tokens_details")
	if usage.Get("reasoning_tokens").Exists() || details.Get("reasoning_tokens").Exists() ||
		(details.Exists() && !details.IsObject()) || usage.Get("output_tokens_details.reasoning_tokens").Exists() {
		return raw
	}
	total, err := strconv.ParseUint(usage.Get("completion_tokens").Raw, 10, 31)
	if err != nil || total == 0 {
		return raw
	}
	if v.count == 0 {
		ids, err := encodeKimiK3Text(v.text.String())
		if err != nil || len(ids) == 0 {
			return raw
		}
		v.count = len(ids)
	}
	if uint64(v.count) > total {
		return raw
	}
	withCount, err := ojson.SetBytes(raw, "completion_tokens_details.reasoning_tokens", v.count)
	if err != nil {
		return raw
	}
	out, err := ojson.SetBytes(withCount, "completion_tokens_details.reasoning_tokens_source", "gateway_reencoded_visible_text")
	if err != nil {
		return raw
	}
	return out
}

func kimiPlainVisibleReasoning(body []byte) []byte {
	root := ojson.ParseBytes(body)
	choices := root.Get("choices").Array()
	if len(choices) != 1 {
		return body
	}
	text := choices[0].Get("message.reasoning_content")
	if text.Type != ojson.String || text.String() == "" {
		return body
	}
	var meter kimiVisibleReasoning
	meter.add(text.String())
	raw := root.Get("usage").Raw
	updated := meter.annotate(json.RawMessage(raw))
	if string(updated) != raw {
		if out, err := ojson.SetRawBytes(body, "usage", updated); err == nil {
			return out
		}
	}
	return body
}
