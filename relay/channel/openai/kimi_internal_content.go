package openai

import (
	"bufio"
	"bytes"
	"embed"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/pkoukk/tiktoken-go"
)

//go:embed kimi_k3.tiktoken
var kimiK3Vocab embed.FS

const kimiK3Pattern = `[\p{Han}]+|[^\r\n\p{L}\p{N}]?[\p{Lu}\p{Lt}\p{Lm}\p{Lo}\p{M}]*[\p{Ll}\p{Lm}\p{Lo}\p{M}]+(?i:'s|'t|'re|'ve|'m|'ll|'d)?|[^\r\n\p{L}\p{N}]?[\p{Lu}\p{Lt}\p{Lm}\p{Lo}\p{M}]+[\p{Ll}\p{Lm}\p{Lo}\p{M}]*(?i:'s|'t|'re|'ve|'m|'ll|'d)?|\p{N}{1,3}| ?[^\s\p{L}\p{N}]+[\r\n]*|\s*[\r\n]+|\s+(?!\S)|\s+`

var (
	kimiK3TokenizerOnce sync.Once
	kimiK3Tokenizer     *tiktoken.Tiktoken
	kimiK3TokenizerErr  error
)

func encodeKimiK3Text(text string) ([]int, error) {
	kimiK3TokenizerOnce.Do(initKimiK3Tokenizer)
	if kimiK3TokenizerErr != nil {
		return nil, kimiK3TokenizerErr
	}
	var ids []int
	start := 0
	var previousHan bool
	first := true
	for offset, char := range text {
		isHan := unicode.Is(unicode.Han, char)
		if first {
			previousHan, first = isHan, false
			continue
		}
		if isHan == previousHan {
			continue
		}
		ids = append(ids, kimiK3Tokenizer.EncodeOrdinary(text[start:offset])...)
		start, previousHan = offset, isHan
	}
	if !first {
		ids = append(ids, kimiK3Tokenizer.EncodeOrdinary(text[start:])...)
	}
	return ids, nil
}

func initKimiK3Tokenizer() {
	data, err := kimiK3Vocab.ReadFile("kimi_k3.tiktoken")
	if err != nil {
		kimiK3TokenizerErr = err
		return
	}

	ranks := make(map[string]int, 200000)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			kimiK3TokenizerErr = fmt.Errorf("invalid Kimi tokenizer vocabulary record")
			return
		}
		token, err := base64.StdEncoding.DecodeString(fields[0])
		if err != nil {
			kimiK3TokenizerErr = err
			return
		}
		rank, err := strconv.Atoi(fields[1])
		if err != nil {
			kimiK3TokenizerErr = err
			return
		}
		ranks[string(token)] = rank
	}
	if err := scanner.Err(); err != nil {
		kimiK3TokenizerErr = err
		return
	}

	specialTokens := map[string]int{
		"[BOS]": 163584, "[EOS]": 163585, "<|end_of_msg|>": 163586,
		"<|open|>": 163587, "<|close|>": 163588, "<|sep|>": 163589,
		"[start_header_id]": 163590, "[end_header_id]": 163591, "[EOT]": 163593,
		"<|media_begin|>": 163602, "<|media_content|>": 163603, "<|media_end|>": 163604,
		"<|media_pad|>": 163605, "<osagent_mode>": 163649, "[UNK]": 163838, "[PAD]": 163839,
	}
	core, err := tiktoken.NewCoreBPE(ranks, specialTokens, kimiK3Pattern)
	if err != nil {
		kimiK3TokenizerErr = err
		return
	}
	specialSet := make(map[string]any, len(specialTokens))
	for token := range specialTokens {
		specialSet[token] = nil
	}
	kimiK3Tokenizer = tiktoken.NewTiktoken(core, &tiktoken.Encoding{
		Name: "kimi_k3", PatStr: kimiK3Pattern, MergeableRanks: ranks, SpecialTokens: specialTokens,
	}, specialSet)
}

func kimiInternalPrefix(thinkingType string) ([]int, error) {
	text := "think"
	if thinkingType == "disabled" {
		text = "response"
	}
	ids, err := encodeKimiK3Text(text)
	if err != nil {
		return nil, err
	}
	return append([]int{163587}, append(ids, 163589)...), nil
}
