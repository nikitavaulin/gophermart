package httpserver

import "net/http"

type responseWriter struct {
	http.ResponseWriter
	status int
	size   int
}

// WriteHeader records the first final response status.
func (w *responseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}

	w.ResponseWriter.WriteHeader(status)
	if status >= 200 || status == http.StatusSwitchingProtocols {
		w.status = status
	}
}

// Write records the implicit status and the number of bytes written.
func (w *responseWriter) Write(body []byte) (int, error) {
	n, err := w.ResponseWriter.Write(body)
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.size += n
	return n, err
}

// FlushError flushes the response and records the implicit status on success.
func (w *responseWriter) FlushError() error {
	if err := http.NewResponseController(w.ResponseWriter).Flush(); err != nil {
		return err
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return nil
}

// Unwrap returns the underlying response writer for http.ResponseController.
func (w *responseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
