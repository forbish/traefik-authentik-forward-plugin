package httputil

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
)

type ResponseMangler struct {
	http.ResponseWriter
	MangleFunc func(rw http.ResponseWriter)
}

func (rcm *ResponseMangler) WriteHeader(code int) {
	rcm.MangleFunc(rcm.ResponseWriter)
	rcm.ResponseWriter.WriteHeader(code)
}

// Hijack implements http.Hijacker, required for WebSocket upgrades.
func (rcm *ResponseMangler) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hijacker, ok := rcm.ResponseWriter.(http.Hijacker); ok {
		return hijacker.Hijack()
	}
	return nil, nil, fmt.Errorf("underlying response writer does not support hijacking")
}

// Flush implements http.Flusher, required for SSE and chunked streaming.
func (rcm *ResponseMangler) Flush() {
	if flusher, ok := rcm.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// ReadFrom implements io.ReaderFrom for efficient large transfer proxying.
func (rcm *ResponseMangler) ReadFrom(src io.Reader) (int64, error) {
	if rf, ok := rcm.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(src)
	}
	return io.Copy(rcm.ResponseWriter, src)
}
