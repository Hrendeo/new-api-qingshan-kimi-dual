package common

import (
	"encoding/hex"
	"math/big"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// KimiToolSequence numbers calls across a conversation, independently of the
// local block indexes used to assemble a streamed response.
type KimiToolSequence struct{ next big.Int }

func (s *KimiToolSequence) ObserveID(id string) {
	i := strings.LastIndexByte(id, '_')
	if i <= 0 || i == len(id)-1 {
		return
	}
	for i, ch := range id[:i] {
		if ch != '_' && !(ch >= 'a' && ch <= 'z') && !(ch >= 'A' && ch <= 'Z') && !(i > 0 && ch >= '0' && ch <= '9') {
			return
		}
	}
	for _, ch := range id[i+1:] {
		if ch < '0' || ch > '9' {
			return
		}
	}
	var suffix big.Int
	if _, ok := suffix.SetString(id[i+1:], 10); ok && suffix.Cmp(&s.next) >= 0 {
		s.next.Add(&suffix, big.NewInt(1))
	}
}

func (s *KimiToolSequence) Reserve() string {
	sequence := s.next.String()
	s.next.Add(&s.next, big.NewInt(1))
	return sequence
}

func (s *KimiToolSequence) NextID(name string) string { return name + "_" + s.Reserve() }

// Existing conversations can contain IDs emitted by the former Messages
// route, e.g. get_weather_12_f7fb9b5f. Only use its ordinal for sequencing.
func (s *KimiToolSequence) observeMessageID(id string) {
	if i := strings.LastIndexByte(id, '_'); i > 0 && len(id)-i-1 == 8 {
		base := id[:i]
		j := strings.LastIndexByte(base, '_')
		if _, err := hex.DecodeString(id[i+1:]); err == nil && j > 0 && base[j+1:] != "" && strings.Trim(base[j+1:], "0123456789") == "" {
			id = base
		}
	}
	s.ObserveID(id)
}

func (info *RelayInfo) NextKimiMessageToolID(block *dto.ClaudeMediaMessage) string {
	if block == nil || block.Type != "tool_use" || block.Name == "" || info == nil || info.ChannelMeta == nil || info.RelayFormat != types.RelayFormatClaude ||
		(info.ChannelId != 11 && !info.IsKimiSidecarChannel()) {
		return ""
	}
	if info.kimiMessagesSequence == nil {
		if !info.IsKimiStructuredRequestChannel() {
			return ""
		}
		ids := new(KimiToolSequence)
		req, _ := info.Request.(*dto.ClaudeRequest)
		n := 0
		if req != nil {
			observe := func(kind, id, ref string) {
				switch kind {
				case "tool_use":
					n++
					ids.observeMessageID(id)
				case "tool_result":
					ids.observeMessageID(ref)
				}
			}
			for _, m := range req.Messages {
				switch blocks := m.Content.(type) {
				case []any:
					for _, item := range blocks {
						b, _ := item.(map[string]any)
						kind, _ := b["type"].(string)
						id, _ := b["id"].(string)
						ref, _ := b["tool_use_id"].(string)
						observe(kind, id, ref)
					}
				case []dto.ClaudeMediaMessage:
					for _, b := range blocks {
						observe(b.Type, b.Id, b.ToolUseId)
					}
				}
			}
		}
		if ids.next.Cmp(big.NewInt(int64(n))) < 0 {
			ids.next.SetInt64(int64(n))
		}
		info.kimiMessagesSequence = ids
	}
	return info.kimiMessagesSequence.NextID(block.Name)
}

func (info *RelayInfo) KimiMessageToolIDs(body []byte, content []dto.ClaudeMediaMessage) ([]byte, error) {
	for i := range content {
		if id := info.NextKimiMessageToolID(&content[i]); id != "" {
			var err error
			body, err = ojson.SetBytes(body, "content."+strconv.Itoa(i)+".id", id)
			if err != nil {
				return nil, err
			}
		}
	}
	return body, nil
}
