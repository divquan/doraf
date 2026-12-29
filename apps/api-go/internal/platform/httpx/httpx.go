// Package httpx holds what every route shares: routing, JSON, errors, request
// IDs, and request logs.
package httpx

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"
)

// Error is a response the caller may see. Any other error becomes a plain 500
// and only reaches the logs.
type Error struct {
	Status  int
	Message any // string, or []string for validation failures
}

func (e *Error) Error() string { return fmt.Sprint(e.Message) }

func NotFound(message string) *Error { return &Error{http.StatusNotFound, message} }

type errorBody struct {
	Message    any    `json:"message"`
	Error      string `json:"error,omitempty"`
	StatusCode int    `json:"statusCode"`
}

// HandlerFunc returns an error instead of writing one.
type HandlerFunc func(http.ResponseWriter, *http.Request) error

// Router is an http.Handler. Patterns are those of http.ServeMux.
type Router struct {
	mux    *http.ServeMux
	logger *slog.Logger
}

func NewRouter(logger *slog.Logger) *Router {
	router := &Router{http.NewServeMux(), logger}
	// Also catches known paths called with the wrong method.
	router.Handle("/", func(_ http.ResponseWriter, r *http.Request) error {
		return NotFound("Cannot " + r.Method + " " + r.URL.RequestURI())
	})
	return router
}

func (router *Router) Handle(pattern string, handler HandlerFunc) {
	router.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if err := handler(w, r); err != nil {
			router.fail(w.(*response), err)
		}
	})
}

// JSON writes a response. Encoding first means a failure is still a clean 500.
func JSON(w http.ResponseWriter, status int, body any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode response: %w", err)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(encoded) // The caller has gone away; there is no one to tell.
	return nil
}

type requestIDKey struct{}

// RequestID returns the ID that ties log lines to one request.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

var safeRequestID = regexp.MustCompile(`^[\w.-]{1,100}$`)

func (router *Router) ServeHTTP(writer http.ResponseWriter, r *http.Request) {
	started := time.Now()
	id := r.Header.Get("X-Request-Id")
	if !safeRequestID.MatchString(id) {
		id = rand.Text()
	}
	w := &response{ResponseWriter: writer}
	w.Header().Set("X-Request-Id", id)
	r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))

	defer func() {
		if cause := recover(); cause != nil {
			if cause == http.ErrAbortHandler {
				panic(cause)
			}
			router.fail(w, fmt.Errorf("panic: %v\n%s", cause, debug.Stack()))
		}
		router.log(w, r, id, time.Since(started))
	}()
	router.mux.ServeHTTP(w, r)
}

func (router *Router) fail(w *response, err error) {
	w.err = err
	if w.status != 0 {
		return // Too late to change the answer.
	}
	body := errorBody{Message: "Internal server error", StatusCode: 500}
	if known, ok := errors.AsType[*Error](err); ok {
		body = errorBody{known.Message, http.StatusText(known.Status), known.Status}
	}
	if err := JSON(w, body.StatusCode, body); err != nil {
		w.err = errors.Join(w.err, err)
	}
}

// log names the route pattern, never the path, query, or body, so references,
// tokens, and phone numbers stay out of the logs.
func (router *Router) log(w *response, r *http.Request, id string, took time.Duration) {
	level := slog.LevelInfo
	switch {
	case w.status >= 500 && r.Context().Err() == nil:
		level = slog.LevelError
	case w.status >= 400:
		level = slog.LevelWarn
	case strings.HasPrefix(r.Pattern, "GET /health/"):
		return // Called several times a minute, and only news when it fails.
	}
	fields := []slog.Attr{
		slog.String("requestId", id),
		slog.String("method", r.Method),
		slog.String("route", r.Pattern),
		slog.Int("status", w.status),
		slog.Int64("durationMs", took.Milliseconds()),
	}
	if w.err != nil && w.status >= 500 {
		fields = append(fields, slog.String("error", w.err.Error()))
	}
	router.logger.LogAttrs(context.WithoutCancel(r.Context()), level, "request", fields...)
}

// response remembers what was sent.
type response struct {
	http.ResponseWriter
	status int
	err    error
}

func (w *response) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *response) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}

func (w *response) Unwrap() http.ResponseWriter { return w.ResponseWriter }
