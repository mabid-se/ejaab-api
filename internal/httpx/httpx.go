// Package httpx holds what every endpoint shares: the JSON error format, the
// request log and crash handling.
package httpx

import (
	"bufio"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// WriteJSON sends body as JSON.
//
// Go idea: "any" means a value of any type.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

// WriteError sends an error in the one format that every endpoint uses.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]any{
		"statusCode": status,
		"message":    message,
		"errors":     []any{}, // an empty list, so the apps never receive null
	})
}

// WriteServerError logs what went wrong and sends a general 500 error, which
// doesn't show the cause.
func WriteServerError(w http.ResponseWriter, what string, err error) {
	slog.Error(what, "error", err)
	WriteError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
}

// ReadJSON reads the request body into target. If it can't, it sends a 400 error
// and returns false, and the handler should stop.
func ReadJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	// Nobody needs to send more than 64 KB of JSON. The limit stops huge bodies
	// from filling the server's memory.
	body := http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(body).Decode(target); err != nil {
		WriteError(w, http.StatusBadRequest, "The request could not be read.")
		return false
	}
	return true
}

// ReadPage reads "page" from the address. Without one it is page 1. If it is wrong, it
// sends a 400 error and returns false.
func ReadPage(w http.ResponseWriter, r *http.Request) (page int64, ok bool) {
	text := r.URL.Query().Get("page")
	if text == "" {
		return 1, true
	}
	// 32 bits, so that multiplying it by the size of a page can't become too big.
	page, err := strconv.ParseInt(text, 10, 32)
	if err != nil || page < 1 {
		WriteFieldError(w, "page", "Please enter a page number from 1.")
		return 0, false
	}
	return page, true
}

// WriteFieldError says which input field is wrong, so the app can show the
// message next to it.
func WriteFieldError(w http.ResponseWriter, field, message string) {
	WriteFieldErrors(w, []string{field}, message)
}

// WriteFieldErrors is WriteFieldError for several fields with the same message.
func WriteFieldErrors(w http.ResponseWriter, fields []string, message string) {
	list := []map[string]string{}
	for _, field := range fields {
		list = append(list, map[string]string{"field": field, "message": message})
	}
	WriteJSON(w, http.StatusBadRequest, map[string]any{
		"statusCode": http.StatusBadRequest,
		"message":    "Please check the details you entered.",
		"errors":     list,
	})
}

// statusWriter remembers the status that was sent, so it can be logged.
//
// Go idea: naming a type inside a struct without a field name is "embedding".
// statusWriter gets every method of ResponseWriter, and we replace two.
type statusWriter struct {
	http.ResponseWriter
	status int // 0 until the response starts
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 { // only the first status is really sent
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if w.status == 0 { // Go sends 200 when a handler doesn't choose a status
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}

// Hijack lets a handler take over the network connection, which a WebSocket needs. The log then
// shows 101, when the connection closes.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.status = http.StatusSwitchingProtocols
	}
	return conn, buffer, err
}

// Wrap adds the request log and crash handling to every endpoint in the mux.
func Wrap(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}

		serve(mux, sw, r)

		status := sw.status
		if status == 0 { // the handler wrote nothing, so Go sends 200
			status = http.StatusOK
		}
		// r.Pattern is what the mux matched, e.g. "GET /profiles/{id}". The real
		// address is never logged, because it can hold personal data.
		_, route, _ := strings.Cut(r.Pattern, " ")
		if route == "" {
			route = "unknown"
		}
		slog.Info("request", "method", r.Method, "route", route, "status", status, "duration", time.Since(start))
	})
}

// serve runs the handler. If it crashes, the user gets a general error and the
// server keeps running.
func serve(mux *http.ServeMux, w *statusWriter, r *http.Request) {
	// Go idea: defer runs a function when the current one ends, even after a
	// crash. A crash is called a "panic", and recover catches it.
	defer func() {
		if cause := recover(); cause != nil {
			slog.Error("handler crashed", "cause", cause, "stack", string(debug.Stack()))
			if w.status == 0 { // too late if a response has already started
				WriteError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
			}
		}
	}()

	// An empty pattern means that no endpoint matches. The mux would answer in
	// plain text, so errorWriter turns its answer into our error format.
	if handler, pattern := mux.Handler(r); pattern == "" {
		handler.ServeHTTP(errorWriter{w}, r)
		return
	}
	mux.ServeHTTP(w, r)
}

// errorWriter keeps the status the mux chose (404 or 405) and replaces its
// plain text with JSON.
type errorWriter struct {
	http.ResponseWriter
}

func (w errorWriter) WriteHeader(status int) {
	if status == http.StatusMethodNotAllowed {
		WriteError(w.ResponseWriter, status, "Method not allowed.")
		return
	}
	WriteError(w.ResponseWriter, http.StatusNotFound, "Not found.")
}

func (w errorWriter) Write(body []byte) (int, error) {
	return len(body), nil // drop the plain text
}
