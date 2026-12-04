package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// Accounted headers must precede the first frame, so both candidate responses
// are bounded and validated before anything is committed to the caller.
var kimiCandidateSlots = make(chan struct{}, 8)

type kimiCandidateHeaders struct {
	gin.ResponseWriter
	headers http.Header
}

func (w *kimiCandidateHeaders) Header() http.Header { return w.headers }

func kimiPairError(err error, status int) *types.NewAPIError {
	return types.NewErrorWithStatusCode(err, types.ErrorCodeDoRequestFailed, status, types.ErrOptionWithSkipRetry())
}

func kimiCandidatePair(c *gin.Context, info *relaycommon.RelayInfo, a channel.Adaptor, single *dto.GeneralOpenAIRequest, body io.Reader) *types.NewAPIError {
	select {
	case kimiCandidateSlots <- struct{}{}:
		defer func() { <-kimiCandidateSlots }()
	default:
		return kimiPairError(errors.New("Kimi multi-candidate capacity exhausted"), http.StatusTooManyRequests)
	}
	replay, ok := body.(common.ReplayableBody)
	if !ok {
		return kimiPairError(errors.New("multi-candidate request body is not replayable"), http.StatusInternalServerError)
	}
	// Plugins and channel overrides have already run. Never silently override a
	// channel policy, or turn a rewritten payload into an unbounded fan-out.
	source, err := replay.NewReader()
	if err != nil {
		return kimiPairError(err, http.StatusInternalServerError)
	}
	var envelope struct {
		N      *int `json:"n"`
		Stream bool `json:"stream"`
	}
	err = json.NewDecoder(source).Decode(&envelope)
	source.Close()
	if err != nil || envelope.N == nil || *envelope.N != 1 || envelope.Stream != info.IsStream {
		return kimiPairError(errors.New("effective channel request conflicts with multi-candidate generation"), http.StatusBadRequest)
	}
	if apiErr := reserveKimiCandidates(c, info, 2); apiErr != nil {
		return apiErr
	}
	budget := time.Duration(constant.StreamingTimeout) * time.Second
	if budget <= 0 {
		budget = 300 * time.Second
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), budget)
	defer cancel()
	var usages []*dto.Usage
	defer func() {
		if len(usages) > 0 {
			settleKimiCandidates(c, info, usages)
		}
	}()
	pair := kimiPairOutput{stream: info.IsStream}
	// The single-candidate adaptor records priced tools on this shared tally.
	// Both calls run sequentially and are settled on the parent exactly once.
	if info.ResponsesUsageInfo == nil {
		info.ResponsesUsageInfo = &relaycommon.ResponsesUsageInfo{}
	}
	var headers [2]http.Header
	for index := range headers {
		if err := ctx.Err(); err != nil {
			return kimiPairError(err, http.StatusGatewayTimeout)
		}
		childContext := c.Copy()
		childContext.Request = c.Request.WithContext(ctx)
		private := &kimiCandidateHeaders{c.Writer, make(http.Header)}
		capture := helper.NewKimiUsageBufferWriter(private)
		childContext.Writer = capture
		child := *info
		child.Request = single
		child.StreamStatus = nil
		child.SendResponseCount, child.ReceivedResponseCount = 0, 0
		child.ShouldIncludeUsage = true
		child.DisablePing = true
		reader, err := replay.NewReader()
		if err != nil {
			return kimiPairError(err, http.StatusInternalServerError)
		}
		// The transport owns this reader. Its GetBody and the top_p negotiation
		// may each need another independent read of the same normalized request.
		subBody := &kimiCandidateBody{ReplayableBody: replay, ReadCloser: reader}
		raw, err := a.DoRequest(childContext, &child, subBody)
		if err != nil {
			reader.Close()
			return kimiPairError(err, http.StatusBadGateway)
		}
		resp, ok := raw.(*http.Response)
		if !ok || resp == nil || resp.Body == nil {
			reader.Close()
			return kimiPairError(errors.New("empty candidate response"), http.StatusBadGateway)
		}
		if resp.StatusCode != http.StatusOK {
			apiErr := service.RelayErrorHandler(ctx, resp, false)
			service.ResetStatusCode(apiErr, c.GetString("status_code_mapping"))
			types.ErrOptionWithSkipRetry()(apiErr)
			return apiErr
		}
		// Limit plain responses before the adaptor's buffered JSON decoder.
		if !info.IsStream {
			resp.Body = &kimiLimitedCandidateBody{Reader: io.LimitReader(resp.Body, helper.KimiUsageStreamBufferLimit+1), Closer: resp.Body}
		}
		u, apiErr := a.DoResponse(childContext, resp, &child)
		if measured, ok := u.(*dto.Usage); ok && measured != nil {
			usages = append(usages, measured)
		}
		if apiErr != nil {
			types.ErrOptionWithSkipRetry()(apiErr)
			return apiErr
		}
		if capture.Err() != nil {
			return kimiPairError(capture.Err(), http.StatusBadGateway)
		}
		if len(usages) != index+1 {
			return kimiPairError(errors.New("missing candidate accounting"), http.StatusBadGateway)
		}
		if info.IsStream && child.StreamStatus != nil {
			s := child.StreamStatus.OutcomeSnapshot()
			if s.HasErrors || (s.EndReason != relaycommon.StreamEndReasonDone && s.EndReason != relaycommon.StreamEndReasonEOF) {
				return kimiPairError(errors.New("upstream candidate stream interrupted"), http.StatusBadGateway)
			}
		}
		if err := pair.add(index, capture.BufferedBytes()); err != nil {
			return kimiPairError(err, http.StatusBadGateway)
		}
		headers[index] = private.headers
	}
	if err := ctx.Err(); err != nil {
		return kimiPairError(err, http.StatusGatewayTimeout)
	}
	output, err := pair.finish(info.ShouldIncludeUsage)
	if err != nil {
		return kimiPairError(err, http.StatusBadGateway)
	}
	setKimiPairHeaders(c.Writer.Header(), headers)
	if info.IsStream {
		helper.SetEventStreamHeaders(c)
	} else {
		c.Header("Content-Type", "application/json")
	}
	_, err = c.Writer.Write(output)
	if err != nil {
		return kimiPairError(err, http.StatusBadGateway)
	}
	if info.IsStream {
		c.Writer.Flush()
	}
	return nil
}

type kimiLimitedCandidateBody struct {
	io.Reader
	io.Closer
}
type kimiCandidateBody struct {
	common.ReplayableBody
	io.ReadCloser
}

func (b *kimiCandidateBody) Read(p []byte) (int, error) { return b.ReadCloser.Read(p) }

func setKimiPairHeaders(h http.Header, parts [2]http.Header) {
	for _, part := range parts {
		for k, values := range part {
			if name, trailer := strings.CutPrefix(k, http.TrailerPrefix); trailer && len(values) == 1 && part.Get(name) == "" {
				part.Set(name, values[0])
			}
		}
	}
	for k := range parts[0] {
		name := strings.ToLower(k)
		if !strings.HasPrefix(name, "x-msh-usage-") && !strings.HasPrefix(name, "msh-usage-") && name != "x-prompt-cache-requested-ttl" {
			continue
		}
		a, b := parts[0].Get(k), parts[1].Get(k)
		if a == "" || b == "" {
			continue
		}
		x, ex := strconv.ParseUint(a, 10, 62)
		y, ey := strconv.ParseUint(b, 10, 62)
		if ex == nil && ey == nil {
			h.Set(k, strconv.FormatUint(x+y, 10))
		} else if a == b {
			h.Set(k, a)
		}
	}
}

type kimiPairOutput struct {
	stream  bool
	base    map[string]json.RawMessage
	choices []json.RawMessage
	frames  bytes.Buffer
	usage   map[string]any
}

func (p *kimiPairOutput) add(index int, data []byte) error {
	ended, done := false, false
	var usage json.RawMessage
	readFrame := func(raw []byte) error {
		var frame map[string]json.RawMessage
		if err := json.Unmarshal(raw, &frame); err != nil {
			return err
		}
		var choices []map[string]json.RawMessage
		if err := json.Unmarshal(frame["choices"], &choices); err != nil {
			return err
		}
		if p.base == nil {
			p.base = map[string]json.RawMessage{}
			for k, v := range frame {
				if k != "choices" && k != "usage" {
					p.base[k] = v
				}
			}
		}
		for _, k := range []string{"id", "created", "model", "object", "system_fingerprint"} {
			if v, ok := p.base[k]; ok {
				frame[k] = v
			} else {
				delete(frame, k)
			}
		}
		if len(frame["usage"]) > 0 && string(frame["usage"]) != "null" {
			usage = frame["usage"]
		}
		if len(choices) == 0 && p.stream {
			return nil
		}
		if ended || len(choices) != 1 {
			return errors.New("unexpected candidate choices")
		}
		choice := choices[0]
		choice["index"] = json.RawMessage(strconv.Itoa(index))
		ended = len(choice["finish_reason"]) > 0 && string(choice["finish_reason"]) != "null"
		if p.stream && ended && len(choice["usage"]) > 0 {
			usage = choice["usage"]
		}
		encoded, err := json.Marshal(choice)
		if err != nil {
			return err
		}
		if !p.stream {
			p.choices = append(p.choices, encoded)
			return nil
		}
		delete(frame, "usage")
		frame["choices"] = append(append([]byte{'['}, encoded...), ']')
		return p.writeFrame(frame)
	}
	if p.stream {
		for line := range bytes.SplitSeq(data, []byte("\n")) {
			line = bytes.TrimSpace(line)
			if !bytes.HasPrefix(line, []byte("data:")) {
				continue
			}
			payload := bytes.TrimSpace(line[len("data:"):])
			if done {
				return errors.New("candidate data after DONE")
			}
			if bytes.Equal(payload, []byte("[DONE]")) {
				done = true
				continue
			}
			if err := readFrame(payload); err != nil {
				return err
			}
		}
	} else if err := readFrame(data); err != nil {
		return err
	}
	if !ended || (p.stream && !done) {
		return errors.New("missing candidate terminal event")
	}
	d := json.NewDecoder(bytes.NewReader(usage))
	d.UseNumber()
	var current map[string]any
	if err := d.Decode(&current); err != nil || current == nil {
		return errors.New("missing candidate wire usage")
	}
	if index == 0 {
		p.usage = current
	} else {
		sumKimiWireUsage(p.usage, current)
	}
	return nil
}

// Keep counters known for both requests, including explicit zero. Nested
// protocol details and the public-template provenance survive aggregation.
func sumKimiWireUsage(dst, src map[string]any) {
	for k, v := range dst {
		switch x := v.(type) {
		case json.Number:
			y, ok := src[k].(json.Number)
			a, ea := x.Int64()
			b, eb := y.Int64()
			if ok && ea == nil && eb == nil && a >= 0 && b >= 0 && a <= math.MaxInt64-b {
				dst[k] = a + b
				continue
			}
		case map[string]any:
			if y, ok := src[k].(map[string]any); ok {
				sumKimiWireUsage(x, y)
				continue
			}
		case string:
			if y, ok := src[k].(string); ok && x == y {
				continue
			}
		}
		delete(dst, k)
	}
}

func (p *kimiPairOutput) writeFrame(frame map[string]json.RawMessage) error {
	b, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	if p.frames.Len()+len(b)+8 > helper.KimiUsageStreamBufferLimit {
		return helper.ErrKimiUsageStreamTooLarge
	}
	fmt.Fprintf(&p.frames, "data: %s\n\n", b)
	return nil
}

func (p *kimiPairOutput) finish(includeUsage bool) ([]byte, error) {
	usage, err := json.Marshal(p.usage)
	if err != nil {
		return nil, err
	}
	p.base["usage"] = usage
	if !p.stream {
		choices, err := json.Marshal(p.choices)
		if err != nil {
			return nil, err
		}
		p.base["choices"] = choices
		return json.Marshal(p.base)
	}
	if includeUsage {
		p.base["choices"] = json.RawMessage("[]")
		if err := p.writeFrame(p.base); err != nil {
			return nil, err
		}
	}
	p.frames.WriteString("data: [DONE]\n\n")
	return p.frames.Bytes(), nil
}
