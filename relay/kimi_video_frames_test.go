package relay

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKimiVideoSource(t *testing.T) {
	for _, test := range []struct {
		name    string
		part    map[string]any
		want    string
		isVideo bool
	}{
		{name: "object URL", part: map[string]any{"type": "video_url", "video_url": map[string]any{"url": "https://media.example/video.mp4"}}, want: "https://media.example/video.mp4", isVideo: true},
		{name: "data URL", part: map[string]any{"type": "input_video", "source": map[string]any{"type": "base64", "media_type": "video/mp4", "data": "AAAA"}}, want: "data:video/mp4;base64,AAAA", isVideo: true},
		{name: "image remains unchanged", part: map[string]any{"type": "image_url", "image_url": "https://media.example/image.jpg"}, isVideo: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, isVideo := kimiVideoSource(test.part)
			require.Equal(t, test.isVideo, isVideo)
			require.Equal(t, test.want, got)
		})
	}
}
