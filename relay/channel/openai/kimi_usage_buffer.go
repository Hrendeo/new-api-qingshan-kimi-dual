package openai

import (
	"bytes"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

const kimiUsageStreamBufferLimit = 16 << 20

var errKimiUsageStreamTooLarge = errors.New("Kimi usage-header stream exceeded the 16 MiB response buffer limit")

type kimiUsageBufferWriter struct {
	gin.ResponseWriter
	body   bytes.Buffer
	status int
	err    error
}

func newKimiUsageBufferWriter(writer gin.ResponseWriter) *kimiUsageBufferWriter {
	return &kimiUsageBufferWriter{ResponseWriter: writer}
}

func (w *kimiUsageBufferWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *kimiUsageBufferWriter) WriteHeaderNow() {
	if w.status == 0 {
		w.status = http.StatusOK
	}
}

func (w *kimiUsageBufferWriter) Write(data []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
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
	w.WriteHeaderNow()
}

func (w *kimiUsageBufferWriter) Status() int {
	if w.status != 0 {
		return w.status
	}
	return w.ResponseWriter.Status()
}

func (w *kimiUsageBufferWriter) Size() int {
	return w.body.Len()
}

func (w *kimiUsageBufferWriter) Written() bool {
	return w.status != 0 || w.body.Len() > 0
}

func (w *kimiUsageBufferWriter) FlushToClient() error {
	if w.err != nil {
		return w.err
	}
	w.WriteHeaderNow()
	w.ResponseWriter.WriteHeader(w.status)
	_, err := w.ResponseWriter.Write(w.body.Bytes())
	return err
}
