// Package httpx holds what every route shares: routing, JSON, errors, request
// IDs, and request logs.
package httpx

import (
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Error is a response the caller may see. Any other error becomes a plain 500
// and only reaches the logs.
type Error struct {
	Status     int
	Message    any           // string, or []string for validation failures
	Body       any           // sent instead of the usual body when set
	Cause      error         // only for the logs
	RetryAfter time.Duration // sent as a header when set
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%v: %v", e.Message, e.Cause)
	}
	return fmt.Sprint(e.Message)
}

func (e *Error) Unwrap() error { return e.Cause }

func BadRequest(message string) *Error {
	return &Error{Status: http.StatusBadRequest, Message: message}
}
func Unauthorized(message string) *Error {
	return &Error{Status: http.StatusUnauthorized, Message: message}
}
func Forbidden(message string) *Error {
	return &Error{Status: http.StatusForbidden, Message: message}
}
func NotFound(message string) *Error {
	return &Error{Status: http.StatusNotFound, Message: message}
}
func Conflict(message string) *Error {
	return &Error{Status: http.StatusConflict, Message: message}
}

// Unavailable hides why from the caller, and cause goes to the logs.
func Unavailable(message string, cause error) *Error {
	return &Error{Status: http.StatusServiceUnavailable, Message: message, Cause: cause}
}

type errorBody struct {
	Message    any    `json:"message"`
	Error      string `json:"error,omitempty"`
	StatusCode int    `json:"statusCode"`
}

// HandlerFunc returns an error instead of writing one.
type HandlerFunc func(http.ResponseWriter, *http.Request) error

// Router is an http.Handler. Patterns are those of http.ServeMux.
type Router struct {
	mux          *http.ServeMux
	logger       *slog.Logger
	limits       map[string]Limit
	limiter      *Limiter
	webAppSecret string
}

// NewRouter limits each caller's use of the patterns in limits. Web apps that
// know webAppSecret are counted as the people who use them.
func NewRouter(logger *slog.Logger, limits map[string]Limit, webAppSecret string) *Router {
	router := &Router{http.NewServeMux(), logger, limits, NewLimiter(), webAppSecret}
	// Also catches known paths called with the wrong method.
	router.Handle("/", func(_ http.ResponseWriter, r *http.Request) error {
		return NotFound("Cannot " + r.Method + " " + r.URL.RequestURI())
	})
	return router
}

// Handle adds a route that accepts bodies of a normal size.
func (router *Router) Handle(pattern string, handler HandlerFunc) {
	router.HandleUpTo(maxBody, pattern, handler)
}

// HandleUpTo adds a route with its own limit on the body, in bytes.
func (router *Router) HandleUpTo(maxBody int64, pattern string, handler HandlerFunc) {
	if limit, ok := router.limits[pattern]; ok {
		unlimited := handler
		handler = func(w http.ResponseWriter, r *http.Request) error {
			caller := callerAddress(r, router.webAppSecret)
			if err := router.limiter.Allow(pattern, caller, limit); err != nil {
				return err
			}
			return unlimited(w, r)
		}
	}
	router.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		if err := handler(w, r); err != nil {
			router.fail(w.(*response), err)
		}
	})
}

// Times keep the format the web apps already read: UTC, with milliseconds.
var times = json.WithMarshalers(json.MarshalToFunc(func(encoder *jsontext.Encoder, value time.Time) error {
	return encoder.WriteToken(jsontext.String(value.UTC().Format("2006-01-02T15:04:05.000Z")))
}))

// Encode turns a value into JSON the way every response does.
func Encode(value any) ([]byte, error) { return json.Marshal(value, times) }

// JSON writes a response. Encoding first means a failure is still a clean 500.
func JSON(w http.ResponseWriter, status int, body any) error {
	encoded, err := Encode(body)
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

// WithRequestID continues, in the background, what an earlier request started.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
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
	w.Header().Set("Cache-Control", "no-store") // Nearly everything here is private.
	r = r.WithContext(WithRequestID(r.Context(), id))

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
	known, ok := errors.AsType[*Error](err)
	if !ok {
		known = &Error{
			Status: http.StatusInternalServerError,
			Body:   errorBody{Message: "Internal server error", StatusCode: http.StatusInternalServerError},
		}
	}
	body := known.Body
	if body == nil {
		body = errorBody{known.Message, http.StatusText(known.Status), known.Status}
	}
	if known.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(known.RetryAfter.Seconds()))))
	}
	if err := JSON(w, known.Status, body); err != nil {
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
	if known, ok := errors.AsType[*Error](w.err); w.err != nil && (!ok || known.Cause != nil || w.status >= 500) {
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
