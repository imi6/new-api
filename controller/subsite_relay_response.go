package controller

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

const (
	subsiteRelayMemoryLimit = 256 << 10
	subsiteRelayBodyLimit   = 128 << 20
)

// 分站上游最终用量确认前暂存响应，避免响应先于扣费交付。
type subsiteRelayResponse struct {
	gin.ResponseWriter
	header http.Header
	status int
	size   int
	body   bytes.Buffer
	file   *os.File
	err    error
}

func (w *subsiteRelayResponse) Header() http.Header { return w.header }
func (w *subsiteRelayResponse) Status() int         { return w.status }
func (w *subsiteRelayResponse) Size() int           { return w.size }
func (w *subsiteRelayResponse) Written() bool       { return w.size >= 0 }

func (w *subsiteRelayResponse) WriteHeader(status int) {
	if !w.Written() && status > 0 {
		w.status = status
	}
}

func (w *subsiteRelayResponse) WriteHeaderNow() {
	if !w.Written() {
		w.size = 0
	}
}

func (w *subsiteRelayResponse) Flush() { w.WriteHeaderNow() }

func (w *subsiteRelayResponse) FlushError() error { return w.err }

func (w *subsiteRelayResponse) WriteString(value string) (int, error) {
	return w.Write([]byte(value))
}

func (w *subsiteRelayResponse) Write(data []byte) (int, error) {
	w.WriteHeaderNow()
	if w.err != nil {
		return 0, w.err
	}
	if len(data) > subsiteRelayBodyLimit-w.size {
		w.err = errors.New("subsite response exceeds the settlement buffer limit")
		return 0, w.err
	}
	var dst io.Writer = &w.body
	if w.size+len(data) > subsiteRelayMemoryLimit {
		if w.file == nil {
			w.file, w.err = os.CreateTemp("", "new-api-subsite-response-*")
			if w.err == nil {
				_, w.err = w.body.WriteTo(w.file)
			}
			if w.err != nil {
				return 0, w.err
			}
		}
		dst = w.file
	}
	n, err := dst.Write(data)
	w.size += n
	w.err = err
	return n, err
}

func (w *subsiteRelayResponse) deliver() error {
	var src io.Reader = &w.body
	if w.file != nil {
		if _, err := w.file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		src = w.file
	}
	destination := w.ResponseWriter.Header()
	clear(destination)
	for key, values := range w.header {
		destination[key] = values
	}
	w.ResponseWriter.WriteHeader(w.status)
	_, err := io.Copy(w.ResponseWriter, src)
	return err
}

func (w *subsiteRelayResponse) close() {
	if w.file != nil {
		_ = w.file.Close()
		_ = os.Remove(w.file.Name())
	}
}
