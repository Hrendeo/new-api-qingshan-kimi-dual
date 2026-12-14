package relay

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/pkg/requestpatch"
	"github.com/tidwall/gjson"
)

const (
	kimiPNGPrefix       = "data:image/png;base64,"
	kimiVisionMaxBody   = 12 << 20
	kimiVisionMaxPixels = 4 << 20
	kimiVisionMaxImages = 16
)

var kimiVisionSlots = make(chan struct{}, 2)

func kimiVisionChessboardEnabled(channelID int) bool {
	for id := range strings.SplitSeq(os.Getenv("KIMI_VISION_CHESSBOARD_CHANNELS"), ",") {
		if strings.TrimSpace(id) == strconv.Itoa(channelID) {
			return true
		}
	}
	return false
}

// Patch only actual inline image tokens in the final wire copy. The caller's
// original payload, tool arguments and cache metadata remain untouched.
func kimiCompositeEmbeddedPNGs(ctx context.Context, body []byte) []byte {
	limit := min(requestpatch.MaxBodyBytes(), int64(kimiVisionMaxBody))
	if int64(len(body)) > limit || !bytes.Contains(body, []byte("image/png")) {
		return body
	}
	select {
	case kimiVisionSlots <- struct{}{}:
		defer func() { <-kimiVisionSlots }()
	case <-ctx.Done():
		return body
	}
	root := gjson.ParseBytes(body)
	messages := root.Get("messages")
	responses := !messages.IsArray()
	if responses {
		messages = root.Get("input")
	}
	if !messages.IsArray() {
		return body
	}
	var out bytes.Buffer
	cursor, images, pixels := 0, 0, kimiVisionMaxPixels
	size := int64(len(body))
	overflow := false
	messages.ForEach(func(_, msg gjson.Result) bool {
		if msg.Get("role").Str != "user" || (responses && msg.Get("type").Exists() && msg.Get("type").Str != "message") {
			return true
		}
		parts := msg.Get("content")
		if !parts.IsArray() {
			return true
		}
		parts.ForEach(func(_, part gjson.Result) bool {
			var token gjson.Result
			prefix := kimiPNGPrefix
			switch kind := part.Get("type").Str; {
			case (kind == "image_url" && !responses) || (kind == "input_image" && responses):
				token = part.Get("image_url")
				if token.IsObject() {
					token = token.Get("url")
				}
			case kind == "image" && !responses:
				source := part.Get("source")
				if source.Get("type").Str != "base64" || source.Get("media_type").Str != "image/png" {
					return true
				}
				token = source.Get("data")
				prefix = ""
			default:
				return true
			}
			encoded, ok := strings.CutPrefix(token.Str, prefix)
			if !ok || token.Type != gjson.String {
				return true
			}
			images++
			if images > kimiVisionMaxImages || ctx.Err() != nil {
				overflow = true
				return false
			}
			data := kimiCompositePNG(encoded, &pixels)
			if data == nil {
				return true
			}
			n := base64.StdEncoding.EncodedLen(len(data))
			size += int64(n + len(prefix) + 2 - len(token.Raw))
			if size > limit || token.Index < cursor || token.Index+len(token.Raw) > len(body) {
				overflow = true
				return false
			}
			out.Write(body[cursor:token.Index])
			out.WriteByte('"')
			out.WriteString(prefix)
			out.Grow(n)
			out.Write(base64.StdEncoding.AppendEncode(out.AvailableBuffer(), data))
			out.WriteByte('"')
			cursor = token.Index + len(token.Raw)
			return true
		})
		return !overflow
	})
	if overflow || cursor == 0 {
		return body
	}
	out.Write(body[cursor:])
	return out.Bytes()
}

func kimiCompositePNG(encoded string, remaining *int) []byte {
	if len(encoded) > base64.StdEncoding.EncodedLen(3<<20) {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) < 33 || string(data[:8]) != "\x89PNG\r\n\x1a\n" ||
		string(data[12:16]) != "IHDR" || data[24] != 8 || data[25] != 6 {
		return nil
	}
	w, h := int(binary.BigEndian.Uint32(data[16:20])), int(binary.BigEndian.Uint32(data[20:24]))
	// The official processor fills after resizing. Stay within the native
	// patch limits and require complete 28px tiles so no scaling is needed.
	if w < 28 || h < 28 || w > 2048 || h > 2048 || w%28 != 0 || h%28 != 0 || w*h > *remaining {
		return nil
	}
	for chunks := data[8:]; len(chunks) > 0; {
		if len(chunks) < 12 {
			return nil
		}
		n := binary.BigEndian.Uint32(chunks[:4])
		if n > uint32(len(chunks)-12) {
			return nil
		}
		switch string(chunks[4:8]) {
		case "acTL", "fcTL", "fdAT", "eXIf":
			return nil
		}
		chunks = chunks[12+int(n):]
	}
	*remaining -= w * h
	img, err := png.Decode(bytes.NewReader(data))
	rgba, ok := img.(*image.NRGBA)
	if err != nil || !ok || rgba.Opaque() {
		return nil
	}
	for y := 0; y < h; y++ {
		row := rgba.Pix[y*rgba.Stride:][:w*4]
		for x := 0; x < w; x++ {
			pixel := row[x*4:][:4]
			if pixel[3] == 255 {
				continue
			}
			bg := float32(255)
			if (x/8+y/8)%2 != 0 {
				bg = 180
			}
			a := float32(pixel[3]) / 255
			for i := 0; i < 3; i++ {
				pixel[i] = uint8(float32(a*float32(pixel[i])) + float32((1-a)*bg))
			}
			pixel[3] = 255
		}
	}
	var result bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&result, rgba) != nil {
		return nil
	}
	return result.Bytes()
}
