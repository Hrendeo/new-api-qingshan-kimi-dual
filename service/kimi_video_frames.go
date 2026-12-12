package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const kimiVideoMaxBytes = 32 << 20
const kimiVideoMaxFrames = 24

var kimiVideoSlots = make(chan struct{}, 2)

type KimiVideoFrame struct {
	Timestamp string
	Data      string
}

// FetchKimiVideoFrames samples a bounded video into ordered JPEG frames. URL
// access uses the same SSRF-protected dialer and redirect checks as image URLs.
func FetchKimiVideoFrames(ctx context.Context, source string) ([]KimiVideoFrame, error) {
	select {
	case kimiVideoSlots <- struct{}{}:
		defer func() { <-kimiVideoSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	var video []byte
	if len(source) >= len("data:video/") && strings.EqualFold(source[:len("data:video/")], "data:video/") {
		header, encoded, ok := strings.Cut(source, ",")
		if !ok || !strings.HasSuffix(strings.ToLower(header), ";base64") {
			return nil, errors.New("video data must use a base64 data URL")
		}
		if len(encoded) > base64.StdEncoding.EncodedLen(kimiVideoMaxBytes) {
			return nil, errors.New("video exceeds the 32 MiB limit")
		}
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(decoded) == 0 || len(decoded) > kimiVideoMaxBytes {
			return nil, errors.New("video data exceeds the 32 MiB limit or is invalid")
		}
		video = decoded
	} else {
		parsed, err := url.Parse(source)
		if err != nil || !validImageURL(parsed) {
			return nil, errors.New("video URL must use HTTP or HTTPS without embedded credentials")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if err != nil {
			return nil, errors.New("invalid video URL")
		}
		client := http.Client{Transport: kimiImageClient.Transport, CheckRedirect: kimiImageClient.CheckRedirect, Timeout: 90 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("video URL unavailable or denied by download policy")
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("video origin returned HTTP %d", resp.StatusCode)
		}
		if resp.ContentLength > kimiVideoMaxBytes {
			return nil, errors.New("video exceeds the 32 MiB limit")
		}
		video, err = io.ReadAll(io.LimitReader(resp.Body, kimiVideoMaxBytes+1))
		if err != nil || len(video) == 0 || len(video) > kimiVideoMaxBytes {
			return nil, errors.New("video could not be read within the 32 MiB limit")
		}
	}

	dir, err := os.MkdirTemp("", "kimi-video-frames-")
	if err != nil {
		return nil, errors.New("could not create video processing workspace")
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "input-video")
	if err := os.WriteFile(input, video, 0o600); err != nil {
		return nil, errors.New("could not prepare video for sampling")
	}
	commandCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	return sampleKimiVideoFile(commandCtx, input, dir)
}

// Only container demuxers are accepted. Playlists and external protocol
// handlers must never be reached through an uploaded file.
const kimiVideoFormats = "mov,matroska,webm,mpeg,mpegvideo,mpegts,avi,flv,asf"

func sampleKimiVideoFile(ctx context.Context, input, dir string) ([]KimiVideoFrame, error) {
	args := []string{"-v", "error", "-protocol_whitelist", "file", "-format_whitelist", kimiVideoFormats, "-max_alloc", "67108864", "-max_pixels", "8847360"}
	probe := exec.CommandContext(ctx, "ffprobe", append(args, "-select_streams", "v:0", "-show_entries", "stream=width,height,duration:format=duration", "-of", "json", "-i", input)...)
	raw, err := probe.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("video could not be opened as a supported video container")
	}
	var meta struct {
		Streams []struct {
			Width    int64
			Height   int64
			Duration string
		}
		Format struct{ Duration string }
	}
	if err := common.Unmarshal(raw, &meta); err != nil || len(meta.Streams) != 1 {
		return nil, errors.New("video contains no decodable video track")
	}
	width, height := meta.Streams[0].Width, meta.Streams[0].Height
	if width <= 0 || height <= 0 || width > 8192 || height > 8192 || width*height > 8847360 {
		return nil, errors.New("unsupported video dimensions")
	}
	duration, err := strconv.ParseFloat(meta.Streams[0].Duration, 64)
	if err != nil || duration <= 0 {
		duration, err = strconv.ParseFloat(meta.Format.Duration, 64)
	}
	if err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 || duration > 86400 {
		return nil, errors.New("invalid or unsupported video duration")
	}
	// Sample the full timeline, including short clips. A long video still
	// has representative frames near its end instead of only the first minutes.
	count := min(kimiVideoMaxFrames, max(1, int(math.Ceil(duration))))
	framePath := filepath.Join(dir, "frame-%03d.jpg")
	frames := make([]KimiVideoFrame, 0, count)
	rate := strconv.FormatFloat(float64(count)/duration, 'f', 8, 64)
	filter := "fps=" + rate + ",scale=w='min(iw,1024)':h='min(ih,1024)':force_original_aspect_ratio=decrease"
	ffargs := append(args, "-nostdin", "-y", "-threads", "1", "-i", input, "-map", "0:v:0", "-an", "-sn", "-dn",
		"-filter_threads", "1", "-vf", filter, "-frames:v", strconv.Itoa(count), "-threads", "1", "-q:v", "6", framePath)
	if err := exec.CommandContext(ctx, "ffmpeg", ffargs...).Run(); err != nil {
		if ctx.Err() != nil { return nil, ctx.Err() }
		return nil, errors.New("video could not be decoded by the configured frame sampler")
	}
	files, err := filepath.Glob(filepath.Join(dir, "frame-*.jpg"))
	if err != nil || len(files) == 0 { return nil, errors.New("video contains no decodable frames") }
	for i, path := range files {
		frame, err := os.ReadFile(path)
		if err != nil || len(frame) < 2 || len(frame) > 4<<20 || frame[0] != 0xff || frame[1] != 0xd8 {
			return nil, errors.New("video contains an invalid sampled frame")
		}
		frames = append(frames, KimiVideoFrame{Timestamp: fmt.Sprintf("%.3fs", float64(i)*duration/float64(count)), Data: base64.StdEncoding.EncodeToString(frame)})
	}

	return frames, nil
}
