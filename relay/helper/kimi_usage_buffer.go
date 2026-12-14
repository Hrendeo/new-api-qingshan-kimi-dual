package helper

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const KimiUsageStreamBufferLimit = 16 << 20

var ErrKimiUsageStreamTooLarge = errors.New("Kimi usage-header stream exceeded the 16 MiB response buffer limit")

func KimiChannelRequiresUsageHeaders(channelID int) bool {
	if channelID <= 0 {
		return false
	}
	want := strconv.Itoa(channelID)
	for id := range strings.SplitSeq(os.Getenv("KIMI_STREAM_USAGE_HEADER_CHANNELS"), ",") {
		if strings.TrimSpace(id) == want {
			return true
		}
	}
	return false
}

type KimiUsageBufferWriter struct {
	gin.ResponseWriter
	body       bytes.Buffer
	status     int
	err        error
	released   bool
	releasedAt time.Time
}

func NewKimiUsageBufferWriter(writer gin.ResponseWriter) *KimiUsageBufferWriter {
	return &KimiUsageBufferWriter{ResponseWriter: writer}
}

func (w *KimiUsageBufferWriter) WriteHeader(status int) {
	if w.released {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status == 0 {
		w.status = status
	}
}

func (w *KimiUsageBufferWriter) WriteHeaderNow() {
	if w.released {
		w.ResponseWriter.WriteHeaderNow()
		return
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
}

func (w *KimiUsageBufferWriter) Write(data []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if w.released {
		return w.ResponseWriter.Write(data)
	}
	if len(data) > KimiUsageStreamBufferLimit-w.body.Len() {
		w.err = ErrKimiUsageStreamTooLarge
		return 0, w.err
	}
	w.WriteHeaderNow()
	return w.body.Write(data)
}

func (w *KimiUsageBufferWriter) WriteString(data string) (int, error) {
	return w.Write([]byte(data))
}

func (w *KimiUsageBufferWriter) Flush() {
	if w.released {
		w.ResponseWriter.Flush()
		return
	}
	w.WriteHeaderNow()
}

func (w *KimiUsageBufferWriter) Status() int {
	if w.status != 0 {
		return w.status
	}
	return w.ResponseWriter.Status()
}

func (w *KimiUsageBufferWriter) Size() int {
	if w.released {
		return w.ResponseWriter.Size()
	}
	return w.body.Len()
}

func (w *KimiUsageBufferWriter) Written() bool {
	return w.status != 0 || w.body.Len() > 0
}

func (w *KimiUsageBufferWriter) FlushToClient() error {
	if w.err != nil || w.released {
		return w.err
	}
	w.WriteHeaderNow()
	w.ResponseWriter.WriteHeader(w.status)
	w.releasedAt = time.Now()
	_, w.err = w.ResponseWriter.Write(w.body.Bytes())
	w.body = bytes.Buffer{}
	w.released = true
	if w.err == nil {
		w.ResponseWriter.Flush()
	}
	return w.err
}

func (w *KimiUsageBufferWriter) Err() error { return w.err }

func (w *KimiUsageBufferWriter) Released() bool { return w.released }

func (w *KimiUsageBufferWriter) ReleasedAt() time.Time { return w.releasedAt }

// BufferedBytes exposes captured output while the writer is still private.
func (w *KimiUsageBufferWriter) BufferedBytes() []byte { return w.body.Bytes() }
