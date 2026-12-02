package relay

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/tidwall/gjson"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// packKimiImages is used only for an oversized batch of URL images
// after those URLs have been resolved. Keep as many distinct image parts as
// the provider accepts. Join only adjacent parts of the same user message.
func packKimiImages(ctx context.Context, body []byte, imageLimit int, maxBytes int64) ([]byte, error) {
	type slot struct {
		part              gjson.Result
		message, position int
		detail            string
		href              string
		kind              string
	}
	var slots []slot
	messages := gjson.GetBytes(body, "messages")
	responses := !messages.IsArray()
	if responses {
		messages = gjson.GetBytes(body, "input")
	}
	messages.ForEach(func(messageIndex, msg gjson.Result) bool {
		content := msg.Get("content")
		if !content.IsArray() {
			return true
		}
		content.ForEach(func(index, p gjson.Result) bool {
			kind := p.Get("type").Str
			if kind != "image_url" && kind != "input_image" && kind != "image" {
				return true
			}
			entry := slot{part: p, message: int(messageIndex.Int()), position: int(index.Int()), detail: "ineligible", kind: kind}
			// Do not combine images with distinct detail, cache-control or
			// any extension field whose position might be significant.
			if msg.Get("role").Str == "user" {
				img := p.Get("image_url")
				detail := img.Get("detail")
				allowedKeys := 1
				if detail.Exists() {
					allowedKeys++
				}
				if kind == "image" && !responses {
					src := p.Get("source")
					if src.Get("type").Str == "base64" && src.Get("data").Type == gjson.String && len(src.Map()) == 3 && len(p.Map()) == 2 {
						entry.href = "data:" + src.Get("media_type").Str + ";base64," + src.Get("data").Str
					}
				} else if kind == "image_url" && !responses && img.IsObject() && img.Get("url").Type == gjson.String && len(img.Map()) == allowedKeys && len(p.Map()) == 2 {
					entry.href = img.Get("url").Str
				} else if kind == "input_image" && responses && img.Type == gjson.String {
					detail = p.Get("detail")
					expected := 2
					if detail.Exists() {
						expected++
					}
					if len(p.Map()) == expected {
						entry.href = img.Str
					}
				}
				switch detail.Str {
				case "", "auto", "high", "low", "original":
					if entry.href != "" && (!detail.Exists() || detail.Type == gjson.String) {
						entry.detail = detail.Str
					}
				}
			}
			slots = append(slots, entry)
			return true
		})
		return true
	})
	needed := len(slots) - imageLimit
	if needed <= 0 {
		return body, nil
	}
	type edit struct {
		start, end  int
		replacement string
	}
	var edits []edit
	size := int64(len(body))
	for i := len(slots) - 1; i > 0 && len(edits) < needed; i-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a, b := slots[i-1], slots[i]
		if a.message != b.message || a.position+1 != b.position || a.kind != b.kind || a.detail == "ineligible" || a.detail != b.detail {
			continue
		}
		picture, err := kimiImagePair(a.href, b.href, i)
		if err != nil {
			continue
		}
		detail := ""
		if a.detail != "" {
			detail = fmt.Sprintf(`,"detail":"%s"`, a.detail)
		}
		// Use one short positional label and one image. No original pixels
		// are covered. Both numbering and panel order survive the conversion.
		replacement := fmt.Sprintf(`{"type":"image_url","image_url":{"url":"data:image/png;base64,%s"%s}}`, picture, detail)
		if responses {
			replacement = fmt.Sprintf(`{"type":"input_image","image_url":"data:image/png;base64,%s"%s}`, picture, detail)
		} else if a.kind == "image" {
			replacement = fmt.Sprintf(`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"%s"}}`, picture)
		}
		e := edit{a.part.Index, b.part.Index + len(b.part.Raw), replacement}
		size += int64(len(replacement) - (e.end - e.start))
		if size > maxBytes {
			return nil, common.ErrRequestBodyTooLarge
		}
		edits = append(edits, e)
		i--
	}
	if len(edits) != needed {
		return nil, fmt.Errorf("this Kimi batch needs %d adjacent compatible image pairs to fit %d upstream image slots; found %d. Use adjacent static PNG/JPEG images (up to 2048 per axis and 2 megapixels) of the same detail within a user message", needed, imageLimit, len(edits))
	}
	var out bytes.Buffer
	out.Grow(int(size))
	pos := 0
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		out.Write(body[pos:e.start])
		out.WriteString(e.replacement)
		pos = e.end
	}
	out.Write(body[pos:])
	return out.Bytes(), nil
}

type kimiPNGBufferPool struct{ sync.Pool }

func (p *kimiPNGBufferPool) Get() *png.EncoderBuffer {
	buf, _ := p.Pool.Get().(*png.EncoderBuffer)
	return buf
}

func (p *kimiPNGBufferPool) Put(buf *png.EncoderBuffer) { p.Pool.Put(buf) }

var kimiPNGEncoder = png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: &kimiPNGBufferPool{}}

func kimiImagePair(left, right string, firstNumber int) (string, error) {
	var pictures [2]image.Image
	highDepth, hasAlpha := false, false
	for i, href := range []string{left, right} {
		header, data, ok := strings.Cut(href, ",")
		if !ok || (header != "data:image/png;base64" && header != "data:image/jpeg;base64") || len(data) > 4<<20 {
			return "", errors.New("not a small PNG or JPEG")
		}
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return "", err
		}
		if bytes.Contains(raw, []byte("acTL")) || bytes.Contains(raw, []byte("Exif")) || bytes.Contains(raw, []byte("eXIf")) || bytes.Contains(raw, []byte("iCCP")) || bytes.Contains(raw, []byte("ICC_PROFILE")) {
			return "", errors.New("animated or profiled images retain individual slots")
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || (format != "png" && format != "jpeg") || config.Width < 1 || config.Height < 1 || config.Width > 2048 || config.Height > 2048 || config.Width*config.Height > 2<<20 {
			return "", errors.New("image dimensions or format not eligible")
		}
		picture, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return "", err
		}
		pictures[i] = picture
		switch picture.(type) {
		case *image.NRGBA64, *image.RGBA64, *image.Gray16:
			highDepth = true
		}
		if opaque, ok := picture.(interface{ Opaque() bool }); ok && !opaque.Opaque() {
			hasAlpha = true
		}
	}
	a, b := pictures[0], pictures[1]
	const labelHeight = 16
	x := max(40, a.Bounds().Dx()) + 2
	bounds := image.Rect(0, 0, x+max(40, b.Bounds().Dx()), labelHeight+max(a.Bounds().Dy(), b.Bounds().Dy()))
	var canvas draw.Image
	switch {
	case highDepth:
		canvas = image.NewNRGBA64(bounds)
	case hasAlpha:
		canvas = image.NewNRGBA(bounds)
	default:
		// Go's JPEG decoder can draw directly from YCbCr to RGBA.
		canvas = image.NewRGBA(bounds)
		draw.Draw(canvas, bounds, image.White, image.Point{}, draw.Src)
	}
	draw.Draw(canvas, image.Rect(0, 0, bounds.Dx(), labelHeight), image.White, image.Point{}, draw.Src)
	for j, pic := range pictures {
		offset := j * x
		d := font.Drawer{Dst: canvas, Src: image.Black, Face: basicfont.Face7x13, Dot: fixed.P(offset+1, 13)}
		d.DrawString(fmt.Sprintf("#%d", firstNumber+j))
		draw.Draw(canvas, pic.Bounds().Add(image.Pt(offset, labelHeight)), pic, pic.Bounds().Min, draw.Src)
	}
	var buf bytes.Buffer
	if err := kimiPNGEncoder.Encode(&buf, canvas); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
