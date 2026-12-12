package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestKimiLocalVideoFrames(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-y", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=32x32:r=2:d=1", "-f", "lavfi", "-i", "color=c=blue:s=32x32:r=2:d=1", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]", "-map", "[v]", "-c:v", "mpeg4", input)
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate clip: %v: %s", err, raw)
	}
	video, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := FetchKimiVideoFrames(ctx, "data:video/mp4;base64,"+base64.StdEncoding.EncodeToString(video))
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 {
		t.Fatalf("got %d frames", len(frames))
	}
	for i, frame := range frames {
		if frame.Timestamp != []string{"0.000s", "1.000s"}[i] {
			t.Fatal(frame.Timestamp)
		}
		data, err := base64.StdEncoding.DecodeString(frame.Data)
		if err != nil {
			t.Fatal(err)
		}
		image, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		red, _, blue, _ := image.At(15, 15).RGBA()
		if i == 0 && red <= blue || i == 1 && blue <= red {
			t.Fatalf("incorrect order at frame %d", i)
		}
	}
}
