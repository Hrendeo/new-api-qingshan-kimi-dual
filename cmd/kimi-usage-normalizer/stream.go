package main

import (
	"bufio"
	"io"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/ojson"
)

// The sidecar reconciles every occurrence of usage. Defer only that field,
// keeping deltas and finish reasons on their original stream frames.
type chatStream struct {
	input   *bufio.Scanner
	pending string
	summary string
	hasTop  bool
	done    bool
}

func newChatStream(r io.Reader) *chatStream {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 16<<10), 16<<20)
	return &chatStream{input: scanner}
}

func (s *chatStream) Read(p []byte) (int, error) {
	for s.pending == "" {
		if s.done {
			return 0, io.EOF
		}
		if !s.input.Scan() {
			if err := s.input.Err(); err != nil {
				return 0, err
			}
			s.finish()
			continue
		}
		line := s.input.Text()
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			s.pending = line + "\n"
			continue
		}
		payload := strings.TrimSpace(data)
		if payload == "[DONE]" {
			s.finish()
			s.pending += line + "\n\n"
			continue
		}
		s.pending = s.frame(line, payload)
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}

func (s *chatStream) finish() {
	s.done = true
	if s.summary != "" {
		s.pending = "\ndata: " + s.summary + "\n\n"
	}
}

func (s *chatStream) frame(line, payload string) string {
	if !strings.Contains(payload, "\"usage\"") || !ojson.Valid(payload) {
		return line + "\n"
	}
	root := ojson.Parse(payload)
	choices := root.Get("choices")
	object := root.Get("object").String()
	if root.Get("error").Exists() || root.Get("type").Exists() || (object != "" && object != "chat.completion.chunk" && object != "chat.completion") ||
		(choices.Exists() && !choices.IsArray()) {
		return line + "\n"
	}
	top := root.Get("usage")
	if !choices.Exists() && object == "" && !top.Get("prompt_tokens").Exists() {
		return line + "\n"
	}
	chunk := ojson.NewDocString(payload)
	var candidate ojson.Result
	items := choices.Array()
	for i, choice := range items {
		u := choice.Get("usage")
		if !u.IsObject() {
			continue
		}
		if err := chunk.Delete("choices." + strconv.Itoa(i) + ".usage"); err != nil {
			return line + "\n"
		}
		candidate = u
	}
	if top.IsObject() {
		if err := chunk.Delete("usage"); err != nil {
			return line + "\n"
		}
		candidate = top
	}
	if !candidate.IsObject() {
		return line + "\n"
	}
	if top.IsObject() || !s.hasTop {
		summary := ojson.NewDocString(payload)
		if summary.SetRaw("choices", "[]") != nil || summary.SetRaw("usage", candidate.Raw) != nil {
			return line + "\n"
		}
		s.summary = summary.String()
		s.hasTop = top.IsObject()
	}
	if len(items) == 0 {
		// Do not send an empty choices frame: the sidecar treats it as a summary.
		return ""
	}
	return "data: " + chunk.String() + "\n"
}
