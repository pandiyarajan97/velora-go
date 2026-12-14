package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"velora-go/framework/database"
	"velora-go/framework/security"
	"velora-go/framework/validation"
	"velora-go/framework/view"
)

// HttpException represents a structured HTTP error response.
type HttpException struct {
	Status  int
	Message string
	Headers map[string]string
}

func (e *HttpException) Error() string { return e.Message }

// Abort creates an HttpException with status and message.
func Abort(status int, message string) *HttpException {
	return &HttpException{Status: status, Message: message}
}

// Response represents an HTTP response produced by a handler or middleware.
type Response struct {
	StatusCode int
	Headers    map[string]string
	Body       []byte
}

// JSON creates a JSON Response.
func JSON(data any, status ...int) *Response {
	code := http.StatusOK
	if len(status) > 0 {
		code = status[0]
	}
	b, err := json.Marshal(data)
	if err != nil {
		b = []byte(`{"message":"json marshal error"}`)
		code = http.StatusInternalServerError
	}
	return &Response{
		StatusCode: code,
		Headers:    map[string]string{"Content-Type": "application/json; charset=utf-8"},
		Body:       b,
	}
}

// HTML creates an HTML Response.
func HTML(html string, status ...int) *Response {
	code := http.StatusOK
	if len(status) > 0 {
		code = status[0]
	}
	return &Response{
		StatusCode: code,
		Headers:    map[string]string{"Content-Type": "text/html; charset=utf-8"},
		Body:       []byte(html),
	}
}

// Text creates a plain-text Response.
func Text(text string, status ...int) *Response {
	code := http.StatusOK
	if len(status) > 0 {
		code = status[0]
	}
	return &Response{
		StatusCode: code,
		Headers:    map[string]string{"Content-Type": "text/plain; charset=utf-8"},
		Body:       []byte(text),
	}
}

// Header sets a response header fluently.
func (r *Response) Header(k, v string) *Response {
	if r.Headers == nil {
		r.Headers = map[string]string{}
	}
	r.Headers[k] = v
	return r
}

// WriteTo writes the Response to an http.ResponseWriter.
func (r *Response) WriteTo(w http.ResponseWriter) {
	for k, v := range r.Headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(r.StatusCode)
	if len(r.Body) > 0 {
		_, _ = w.Write(r.Body)
	}
}

// Request wraps *http.Request with Laravel-style helpers, route params, user, and validation.
type Request struct {
	Raw         *http.Request
	Params      map[string]string
	BoundModels map[string]any
	authUser    database.Row
	token       string
	bodyCache   map[string]any
	validator   *validation.Validator
}

// NewRequest wraps an incoming *http.Request.
func NewRequest(r *http.Request, validator *validation.Validator) *Request {
	return &Request{
		Raw:         r,
		Params:      map[string]string{},
		BoundModels: map[string]any{},
		validator:   validator,
	}
}

// Context returns the request's context.
func (r *Request) Context() context.Context { return r.Raw.Context() }

// SetContext updates the underlying request context.
func (r *Request) SetContext(ctx context.Context) { r.Raw = r.Raw.WithContext(ctx) }

// Method returns the HTTP verb.
func (r *Request) Method() string { return r.Raw.Method }

// Path returns the URL path.
func (r *Request) Path() string { return r.Raw.URL.Path }

// Query returns a query parameter or fallback.
func (r *Request) Query(key, fallback string) string {
	v := r.Raw.URL.Query().Get(key)
	if v == "" {
		return fallback
	}
	return v
}

// QueryInt returns an integer query parameter or fallback.
func (r *Request) QueryInt(key string, fallback int) int {
	v := r.Raw.URL.Query().Get(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// Param returns a named route parameter.
func (r *Request) Param(key string) string { return r.Params[key] }

// Header returns an incoming request header.
func (r *Request) Header(key string) string { return r.Raw.Header.Get(key) }

// BearerToken extracts the Bearer token from the Authorization header.
func (r *Request) BearerToken() string {
	auth := r.Header("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	return ""
}

// JSONBody decodes and caches the JSON request body as map[string]any.
func (r *Request) JSONBody() map[string]any {
	if r.bodyCache != nil {
		return r.bodyCache
	}
	r.bodyCache = map[string]any{}
	if r.Raw.Body == nil {
		return r.bodyCache
	}
	raw, err := io.ReadAll(r.Raw.Body)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return r.bodyCache
	}
	_ = json.Unmarshal(raw, &r.bodyCache)
	return r.bodyCache
}

// Validate validates the request JSON body against Laravel rules.
func (r *Request) Validate(rules map[string]string) (map[string]any, error) {
	if r.validator == nil {
		r.validator = validation.NewValidator(nil)
	}
	return r.validator.Validate(r.JSONBody(), rules)
}

// SetUser attaches the authenticated user and token to the request.
func (r *Request) SetUser(user database.Row, token string) {
	r.authUser = user
	r.token = token
}

// User returns the authenticated user or nil.
func (r *Request) User() database.Row { return r.authUser }

// Token returns the raw bearer token used to authenticate the request.
func (r *Request) Token() string { return r.token }

// HandlerFunc handles an HTTP request and returns a *Response or error.
type HandlerFunc func(*Request) (*Response, error)

// MiddlewareFunc wraps the next HandlerFunc in the onion pipeline.
type MiddlewareFunc func(*Request, HandlerFunc) (*Response, error)

// Chain composes middlewares around a destination handler.
func Chain(mws []MiddlewareFunc, dest HandlerFunc) HandlerFunc {
	h := dest
	for i := len(mws) - 1; i >= 0; i-- {
		mw := mws[i]
		next := h
		h = func(req *Request) (*Response, error) {
			return mw(req, next)
		}
	}
	return h
}

// FormRequest defines an authorized, validated request contract.
type FormRequest struct {
	Authorize func(*Request) bool
	Rules     func(*Request) map[string]string
}

// WithFormRequest wraps a controller handler that receives validated data.
func WithFormRequest(fr FormRequest, fn func(*Request, map[string]any) (*Response, error)) HandlerFunc {
	return func(req *Request) (*Response, error) {
		if fr.Authorize != nil && !fr.Authorize(req) {
			return nil, Abort(http.StatusForbidden, "This action is unauthorized.")
		}
		var data map[string]any
		if fr.Rules != nil {
			var err error
			data, err = req.Validate(fr.Rules(req))
			if err != nil {
				return nil, err
			}
		}
		return fn(req, data)
	}
}

// RenderError converts validation, HTTP, DB, or generic errors into JSON responses.
func RenderError(err error, debug bool) *Response {
	var valErr *validation.ValidationError
	if errors.As(err, &valErr) {
		return JSON(valErr, http.StatusUnprocessableEntity)
	}
	var httpErr *HttpException
	if errors.As(err, &httpErr) {
		resp := JSON(map[string]any{"message": httpErr.Message}, httpErr.Status)
		for k, v := range httpErr.Headers {
			resp.Header(k, v)
		}
		return resp
	}
	if errors.Is(err, database.ErrRecordNotFound) {
		return JSON(map[string]any{"message": "Resource not found."}, http.StatusNotFound)
	}
	msg := "Server Error"
	if debug && err != nil {
		msg = err.Error()
	}
	return JSON(map[string]any{"message": msg}, http.StatusInternalServerError)
}

// CORSMiddleware adds standard CORS headers and handles OPTIONS preflight requests.
func CORSMiddleware(allowOrigin string) MiddlewareFunc {
	return func(req *Request, next HandlerFunc) (*Response, error) {
		if req.Method() == http.MethodOptions {
			return Text("", http.StatusNoContent).
				Header("Access-Control-Allow-Origin", allowOrigin).
				Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS").
				Header("Access-Control-Allow-Headers", "Content-Type, Authorization"), nil
		}
		resp, err := next(req)
		if resp != nil {
			resp.Header("Access-Control-Allow-Origin", allowOrigin)
		}
		return resp, err
	}
}

// SecurityHeadersMiddleware attaches standard hardening headers.
func SecurityHeadersMiddleware() MiddlewareFunc {
	return func(req *Request, next HandlerFunc) (*Response, error) {
		resp, err := next(req)
		if resp != nil {
			resp.Header("X-Content-Type-Options", "nosniff").
				Header("X-Frame-Options", "SAMEORIGIN").
				Header("X-XSS-Protection", "1; mode=block")
		}
		return resp, err
	}
}

// AuthenticateMiddleware verifies Bearer tokens via AuthManager.
func AuthenticateMiddleware(auth *security.AuthManager) MiddlewareFunc {
	return func(req *Request, next HandlerFunc) (*Response, error) {
		token := req.BearerToken()
		if token == "" {
			return nil, Abort(http.StatusUnauthorized, "Unauthenticated.")
		}
		user, err := auth.VerifyToken(token)
		if err != nil {
			return nil, Abort(http.StatusUnauthorized, "Unauthenticated.")
		}
		req.SetUser(user, token)
		return next(req)
	}
}

// RateLimiter tracks sliding-window request counts per key.
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
}

// NewRateLimiter constructs a RateLimiter.
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{buckets: map[string][]time.Time{}}
}

// Allow checks and records an attempt under key within window.
func (rl *RateLimiter) Allow(key string, limit int, window time.Duration) (allowed bool, remaining int) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-window)
	var kept []time.Time
	for _, ts := range rl.buckets[key] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= limit {
		rl.buckets[key] = kept
		return false, 0
	}
	kept = append(kept, now)
	rl.buckets[key] = kept
	return true, limit - len(kept)
}

// ThrottleMiddleware enforces per-key request limits.
func ThrottleMiddleware(rl *RateLimiter, limit int, window time.Duration) MiddlewareFunc {
	return func(req *Request, next HandlerFunc) (*Response, error) {
		key := fmt.Sprintf("%s:%s", req.Raw.RemoteAddr, req.Path())
		ok, rem := rl.Allow(key, limit, window)
		if !ok {
			return nil, Abort(http.StatusTooManyRequests, "Too Many Attempts.")
		}
		resp, err := next(req)
		if resp != nil {
			resp.Header("X-RateLimit-Limit", strconv.Itoa(limit)).
				Header("X-RateLimit-Remaining", strconv.Itoa(rem))
		}
		return resp, err
	}
}

// ViewResponseHelper renders a template via ViewFactory into an HTML Response.
func ViewResponseHelper(vf *view.ViewFactory, name string, data any) (*Response, error) {
	vr, err := vf.Make(name, data)
	if err != nil {
		return nil, err
	}
	return HTML(vr.HTML), nil
}

// JsonResourceCollection formats paginated results in Laravel resource envelope style.
func JsonResourceCollection(p *database.PaginatedResult, transform func(database.Row) map[string]any) map[string]any {
	items := make([]map[string]any, 0, len(p.Data))
	for _, row := range p.Data {
		items = append(items, transform(row))
	}
	return map[string]any{
		"data": items,
		"meta": map[string]any{
			"total":        p.Total,
			"per_page":     p.PerPage,
			"current_page": p.CurrentPage,
			"last_page":    p.LastPage,
		},
	}
}
