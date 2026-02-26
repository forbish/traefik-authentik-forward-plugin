package httputil_test

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xabinapal/traefik-authentik-forward-plugin/internal/httputil"
)

func TestResponseMangler(t *testing.T) {
	t.Run("with mangle function", func(t *testing.T) {
		mangleCalled := false
		mangleFunc := func(rw http.ResponseWriter) {
			mangleCalled = true

			rw.Header().Set("X-Mangle-Test", "test_value")
		}

		responseWriter := httptest.NewRecorder()
		responseMangler := &httputil.ResponseMangler{
			ResponseWriter: responseWriter,
			MangleFunc:     mangleFunc,
		}

		responseMangler.WriteHeader(http.StatusOK)

		// check that the response code is the received one
		expectedCode := http.StatusOK
		if responseWriter.Code != expectedCode {
			t.Errorf("expected status code %d, got %d", expectedCode, responseWriter.Code)
		}

		// check that the mangle function was called
		if !mangleCalled {
			t.Fatalf("expected mangle function to be called")
		}

		// check that the response mangling is applied
		if responseWriter.Header().Get("X-Mangle-Test") != "test_value" {
			t.Errorf("expected X-Mangle-Test header to be set, got %s", responseWriter.Header().Get("X-Mangle-Test"))
		}
	})
}

// hijackableResponseWriter implements http.ResponseWriter and http.Hijacker.
type hijackableResponseWriter struct {
	http.ResponseWriter
	hijacked bool
}

func (h *hijackableResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h.hijacked = true
	server, client := net.Pipe()
	_ = server.Close()
	return client, bufio.NewReadWriter(bufio.NewReader(client), bufio.NewWriter(client)), nil
}

func TestResponseMangler_Hijack(t *testing.T) {
	t.Run("delegates to underlying hijacker", func(t *testing.T) {
		underlying := &hijackableResponseWriter{ResponseWriter: httptest.NewRecorder()}
		mangler := &httputil.ResponseMangler{
			ResponseWriter: underlying,
			MangleFunc:     func(rw http.ResponseWriter) {},
		}

		conn, _, err := mangler.Hijack()
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if conn == nil {
			t.Fatal("expected non-nil connection")
		}
		if !underlying.hijacked {
			t.Fatal("expected underlying Hijack to be called")
		}
	})

	t.Run("returns error when underlying does not support hijack", func(t *testing.T) {
		mangler := &httputil.ResponseMangler{
			ResponseWriter: httptest.NewRecorder(),
			MangleFunc:     func(rw http.ResponseWriter) {},
		}

		_, _, err := mangler.Hijack()
		if err == nil {
			t.Fatal("expected error for non-hijackable writer")
		}
	})
}

// flushableResponseWriter implements http.ResponseWriter and http.Flusher.
type flushableResponseWriter struct {
	http.ResponseWriter
	flushed bool
}

func (f *flushableResponseWriter) Flush() {
	f.flushed = true
}

func TestResponseMangler_Flush(t *testing.T) {
	t.Run("delegates to underlying flusher", func(t *testing.T) {
		underlying := &flushableResponseWriter{ResponseWriter: httptest.NewRecorder()}
		mangler := &httputil.ResponseMangler{
			ResponseWriter: underlying,
			MangleFunc:     func(rw http.ResponseWriter) {},
		}

		mangler.Flush()

		if !underlying.flushed {
			t.Fatal("expected underlying Flush to be called")
		}
	})

	t.Run("no-op when underlying does not support flush", func(t *testing.T) {
		mangler := &httputil.ResponseMangler{
			ResponseWriter: httptest.NewRecorder(),
			MangleFunc:     func(rw http.ResponseWriter) {},
		}

		// should not panic
		mangler.Flush()
	})
}

// readerFromResponseWriter implements http.ResponseWriter and io.ReaderFrom.
type readerFromResponseWriter struct {
	http.ResponseWriter
	buf bytes.Buffer
}

func (rf *readerFromResponseWriter) ReadFrom(src io.Reader) (int64, error) {
	return rf.buf.ReadFrom(src)
}

func TestResponseMangler_ReadFrom(t *testing.T) {
	t.Run("delegates to underlying ReaderFrom", func(t *testing.T) {
		underlying := &readerFromResponseWriter{ResponseWriter: httptest.NewRecorder()}
		mangler := &httputil.ResponseMangler{
			ResponseWriter: underlying,
			MangleFunc:     func(rw http.ResponseWriter) {},
		}

		n, err := mangler.ReadFrom(strings.NewReader("hello"))
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if n != 5 {
			t.Errorf("expected 5 bytes, got %d", n)
		}
		if underlying.buf.String() != "hello" {
			t.Errorf("expected underlying to receive data, got %q", underlying.buf.String())
		}
	})

	t.Run("falls back to io.Copy when underlying does not support ReadFrom", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		mangler := &httputil.ResponseMangler{
			ResponseWriter: recorder,
			MangleFunc:     func(rw http.ResponseWriter) {},
		}

		n, err := mangler.ReadFrom(strings.NewReader("hello"))
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if n != 5 {
			t.Errorf("expected 5 bytes, got %d", n)
		}
		if recorder.Body.String() != "hello" {
			t.Errorf("expected recorder to receive data, got %q", recorder.Body.String())
		}
	})
}
