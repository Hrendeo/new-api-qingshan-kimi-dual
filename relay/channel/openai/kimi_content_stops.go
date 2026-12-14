package openai

import (
	"strconv"
	"strings"

	"github.com/MoeForge/moego/ojson"
)

func kimiBeforeContentStop(text string, stops []string) (string, bool) {
	cut := len(text)
	for _, stop := range stops {
		if stop == "" {
			continue
		}
		if i := strings.Index(text, stop); i >= 0 && i < cut {
			cut = i
		}
	}
	return text[:cut], cut != len(text)
}

// Apply only to the wire copy after settlement. The provider generated the
// complete answer and its original usage remains authoritative.
func applyKimiPlainStops(body []byte, stops []string) ([]byte, error) {
	for i, choice := range ojson.GetBytes(body, "choices").Array() {
		text := choice.Get("message.content")
		if text.Type != ojson.String {
			continue
		}
		visible, matched := kimiBeforeContentStop(text.String(), stops)
		if !matched {
			continue
		}
		path := "choices." + strconv.Itoa(i)
		var err error
		body, err = ojson.SetBytes(body, path+".message.content", visible)
		if err != nil {
			return nil, err
		}
		if choice.Get("finish_reason").String() == "length" {
			body, err = ojson.SetBytes(body, path+".finish_reason", "stop")
			if err != nil {
				return nil, err
			}
		}
		for _, field := range []string{"logprobs.content", "internal_content"} {
			if choice.Get(field).Exists() {
				body, err = ojson.DeleteBytes(body, path+"."+field)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return body, nil
}
