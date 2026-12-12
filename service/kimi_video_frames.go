package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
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
	if strings.HasPrefix(strings.ToLower(source), "data:video/") {
		header, encoded, ok := strings.Cut(source, ",")
		if !ok || !strings.HasSuffix(strings.ToLower(header), ";base64") {
			return nil, errors.New("video data must use a base64 data URL")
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
	pattern := filepath.Join(dir, "frame-%03d.jpg")
	commandCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	command := exec.CommandContext(commandCtx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-threads", "1", "-i", input,
		"-vf", "fps=1/5,scale=1024:-2:force_original_aspect_ratio=decrease", "-frames:v", fmt.Sprint(kimiVideoMaxFrames), "-q:v", "6", pattern)
	if err := command.Run(); err != nil {
		if commandCtx.Err() != nil {
			return nil, commandCtx.Err()
		}
		return nil, errors.New("video could not be decoded by the configured frame sampler")
	}
	files, err := filepath.Glob(filepath.Join(dir, "frame-*.jpg"))
	if err != nil || len(files) == 0 {
		return nil, errors.New("video contains no decodable frames")
	}
	sort.Strings(files)
	frames := make([]KimiVideoFrame, 0, len(files))
	for i, path := range files {
		frame, err := os.ReadFile(path)
		if err != nil || len(frame) > 4<<20 {
			return nil, errors.New("sampled video frame exceeds the 4 MiB limit")
		}
		frames = append(frames, KimiVideoFrame{Timestamp: fmt.Sprintf("%02d:%02d", (i*5)/60, (i*5)%60), Data: base64.StdEncoding.EncodeToString(frame)})
	}
	return frames, nil
}
