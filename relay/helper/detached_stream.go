package helper

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

const clientStreamContextKey = "detached_stream_client_context"

// Bound ongoing work after a disconnected client without shortening streams
// whose client is still reading. The transport/idle/server deadlines also apply.
const maxDetachedStreamDuration = 2 * time.Hour

// ContinueTextStreamAfterDisconnect keeps the upstream side of a text stream
// alive after the HTTP client goes away. Stream handlers continue to parse
// events and usage, while writes to the disconnected client are discarded.
// The returned function restores the request context and writer.
func ContinueTextStreamAfterDisconnect(c *gin.Context) func() {
	if c == nil || c.Request == nil || c.Writer == nil {
		return func() {}
	}

	clientContext := c.Request.Context()
	base := context.WithoutCancel(clientContext)
	var stopDeadline context.CancelFunc = func() {}
	if deadline, ok := clientContext.Deadline(); ok {
		base, stopDeadline = context.WithDeadline(base, deadline)
	}
	streamContext, cancel := context.WithCancelCause(base)
	// Schedule the deadline only if the client actually goes away. The second
	// AfterFunc stops the timer as soon as settlement releases the request.
	onDisconnect := sync.OnceFunc(func() {
		timer := time.AfterFunc(maxDetachedStreamDuration, func() { cancel(context.DeadlineExceeded) })
		context.AfterFunc(streamContext, func() { timer.Stop() })
	})
	stopWatching := context.AfterFunc(clientContext, onDisconnect)
	originalWriter := c.Writer
	detachedWriter := &detachedStreamWriter{
		ResponseWriter: originalWriter,
		clientContext:  clientContext,
		onDisconnect:   onDisconnect,
	}

	c.Set(clientStreamContextKey, clientContext)
	c.Request = c.Request.WithContext(streamContext)
	c.Writer = detachedWriter

	return func() {
		stopWatching()
		cancel(nil)
		stopDeadline()
		c.Request = c.Request.WithContext(clientContext)
		c.Writer = originalWriter
		c.Set(clientStreamContextKey, nil)
	}
}

func streamClientContext(c *gin.Context) context.Context {
	value, _ := c.Get(clientStreamContextKey)
	if ctx, ok := value.(context.Context); ok {
		return ctx
	}
	return c.Request.Context()
}

type detachedStreamWriter struct {
	gin.ResponseWriter
	clientContext context.Context
	disconnected  atomic.Bool
	onDisconnect  func()
}

func (w *detachedStreamWriter) Write(data []byte) (int, error) {
	if w.isDisconnected() {
		return len(data), nil
	}
	n, err := w.ResponseWriter.Write(data)
	if err != nil || n != len(data) {
		w.stopWriting()
	}
	return len(data), nil
}

func (w *detachedStreamWriter) WriteString(data string) (int, error) {
	if w.isDisconnected() {
		return len(data), nil
	}
	n, err := w.ResponseWriter.WriteString(data)
	if err != nil || n != len(data) {
		w.stopWriting()
	}
	return len(data), nil
}

func (w *detachedStreamWriter) WriteHeader(code int) {
	if !w.isDisconnected() {
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *detachedStreamWriter) WriteHeaderNow() {
	if !w.isDisconnected() {
		w.ResponseWriter.WriteHeaderNow()
	}
}

func (w *detachedStreamWriter) Flush() {
	if !w.isDisconnected() {
		w.ResponseWriter.Flush()
	}
}

func (w *detachedStreamWriter) FlushError() error {
	if w.isDisconnected() {
		return nil
	}
	var writer http.ResponseWriter = w.ResponseWriter
	for writer != nil {
		if flusher, ok := writer.(interface{ FlushError() error }); ok {
			if flusher.FlushError() != nil {
				w.stopWriting()
			}
			return nil
		}
		unwrapper, ok := writer.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		writer = unwrapper.Unwrap()
	}
	return nil
}

func (w *detachedStreamWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *detachedStreamWriter) isDisconnected() bool {
	return w.disconnected.Load() || w.clientContext.Err() != nil
}

func (w *detachedStreamWriter) stopWriting() {
	w.disconnected.Store(true)
	w.onDisconnect()
}
