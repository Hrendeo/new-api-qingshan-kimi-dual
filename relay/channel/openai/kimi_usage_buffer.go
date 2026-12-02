package openai

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const kimiUsageStreamBufferLimit = 16 << 20

var errKimiUsageStreamTooLarge = errors.New("Kimi usage-header stream exceeded the 16 MiB response buffer limit")

func kimiChannelRequiresUsageHeaders(channelID int) bool {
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

type kimiUsageBufferWriter struct {
	gin.ResponseWriter
	body     bytes.Buffer
	status   int
	err      error
	released bool
}

func newKimiUsageBufferWriter(writer gin.ResponseWriter) *kimiUsageBufferWriter {
	return &kimiUsageBufferWriter{ResponseWriter: writer}
}

func (w *kimiUsageBufferWriter) WriteHeader(status int) {
	if w.released {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status == 0 {
		w.status = status
	}
}

func (w *kimiUsageBufferWriter) WriteHeaderNow() {
	if w.released {
		w.ResponseWriter.WriteHeaderNow()
		return
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
}

func (w *kimiUsageBufferWriter) Write(data []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if w.released {
		return w.ResponseWriter.Write(data)
	}
	if len(data) > kimiUsageStreamBufferLimit-w.body.Len() {
		w.err = errKimiUsageStreamTooLarge
		return 0, w.err
	}
	w.WriteHeaderNow()
	return w.body.Write(data)
}

func (w *kimiUsageBufferWriter) WriteString(data string) (int, error) {
	return w.Write([]byte(data))
}

func (w *kimiUsageBufferWriter) Flush() {
	if w.released {
		w.ResponseWriter.Flush()
		return
	}
	w.WriteHeaderNow()
}

func (w *kimiUsageBufferWriter) Status() int {
	if w.status != 0 {
		return w.status
	}
	return w.ResponseWriter.Status()
}

func (w *kimiUsageBufferWriter) Size() int {
	if w.released {
		return w.ResponseWriter.Size()
	}
	return w.body.Len()
}

func (w *kimiUsageBufferWriter) Written() bool {
	return w.status != 0 || w.body.Len() > 0
}

func (w *kimiUsageBufferWriter) FlushToClient() error {
	if w.err != nil || w.released {
		return w.err
	}
	w.WriteHeaderNow()
	w.ResponseWriter.WriteHeader(w.status)
	_, w.err = w.ResponseWriter.Write(w.body.Bytes())
	w.body = bytes.Buffer{}
	w.released = true
	if w.err == nil {
		w.ResponseWriter.Flush()
	}
	return w.err
}
