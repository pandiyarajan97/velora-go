package routing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"velora-go/framework/database"
	vhttp "velora-go/framework/http"
)

// RouteRecord describes a registered route entry.
type RouteRecord struct {
	Methods     []string
	URI         string
	Name        string
	Middleware  []string
	Constraints map[string]string
	Handler     vhttp.HandlerFunc
	namePrefix  string
	segments    []string
	paramNames  []string
}

// Where adds a regex constraint to a route parameter.
func (r *RouteRecord) Where(param, pattern string) *RouteRecord {
	if r.Constraints == nil {
		r.Constraints = map[string]string{}
	}
	r.Constraints[param] = pattern
	return r
}

// WhereNumber constrains a parameter to digits.
func (r *RouteRecord) WhereNumber(param string) *RouteRecord {
	return r.Where(param, `^[0-9]+$`)
}

// SetName sets the route's logical name (preserving any group name prefix).
func (r *RouteRecord) SetName(name string) *RouteRecord {
	r.Name = r.namePrefix + name
	return r
}

// Middleware appends middleware aliases to the route.
func (r *RouteRecord) MiddlewareNames(names ...string) *RouteRecord {
	r.Middleware = append(r.Middleware, names...)
	return r
}

// GroupOptions configures a route group prefix, middleware, and name prefix.
type GroupOptions struct {
	Prefix     string
	Middleware []string
	As         string
}

// ResourceController defines standard RESTful actions for ApiResource.
type ResourceController interface {
	Index(*vhttp.Request) (*vhttp.Response, error)
	Store(*vhttp.Request) (*vhttp.Response, error)
	Show(*vhttp.Request) (*vhttp.Response, error)
	Update(*vhttp.Request) (*vhttp.Response, error)
	Destroy(*vhttp.Request) (*vhttp.Response, error)
}

// ModelBinder resolves a route parameter value into a bound model/record.
type ModelBinder func(value string, req *vhttp.Request) (any, error)

// Router manages route registration, middleware resolution, route model binding, and dispatch.
type Router struct {
	mu               sync.RWMutex
	routes           []*RouteRecord
	named            map[string]*RouteRecord
	groupStack       []GroupOptions
	middlewareAlias  map[string]vhttp.MiddlewareFunc
	middlewareGroups map[string][]string
	binders          map[string]ModelBinder
}

// NewRouter creates a Router.
func NewRouter() *Router {
	return &Router{
		named:            map[string]*RouteRecord{},
		middlewareAlias:  map[string]vhttp.MiddlewareFunc{},
		middlewareGroups: map[string][]string{},
		binders:          map[string]ModelBinder{},
	}
}

// AliasMiddleware registers a named middleware function.
func (rt *Router) AliasMiddleware(name string, mw vhttp.MiddlewareFunc) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.middlewareAlias[name] = mw
}

// MiddlewareGroup defines a named middleware group (e.g., "api", "web").
func (rt *Router) MiddlewareGroup(name string, aliases []string) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.middlewareGroups[name] = aliases
}

// Model registers automatic Route Model Binding for a parameter name against a Model repository.
func (rt *Router) Model(param string, model *database.Model) {
	rt.Bind(param, func(val string, _ *vhttp.Request) (any, error) {
		return model.FindOrFail(val)
	})
}

// Bind registers a custom parameter binder.
func (rt *Router) Bind(param string, fn ModelBinder) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.binders[param] = fn
}

// Group executes fn with stacked prefix, middleware, and name prefix options.
func (rt *Router) Group(opts GroupOptions, fn func(*Router)) {
	rt.mu.Lock()
	rt.groupStack = append(rt.groupStack, opts)
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		rt.groupStack = rt.groupStack[:len(rt.groupStack)-1]
		rt.mu.Unlock()
	}()
	fn(rt)
}

// Add registers a route for one or more HTTP methods.
func (rt *Router) Add(methods []string, uri string, handler vhttp.HandlerFunc) *RouteRecord {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	var prefixes []string
	var mws []string
	var namePrefix string
	for _, g := range rt.groupStack {
		if p := strings.Trim(g.Prefix, "/"); p != "" {
			prefixes = append(prefixes, p)
		}
		mws = append(mws, g.Middleware...)
		namePrefix += g.As
	}
	cleanURI := strings.Trim(uri, "/")
	if cleanURI != "" {
		prefixes = append(prefixes, cleanURI)
	}
	fullURI := "/" + strings.Join(prefixes, "/")
	if fullURI == "" {
		fullURI = "/"
	}

	segs := splitSegments(fullURI)
	params := make([]string, len(segs))
	for i, seg := range segs {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			params[i] = seg[1 : len(seg)-1]
		}
	}

	rec := &RouteRecord{
		Methods:    methods,
		URI:        fullURI,
		Middleware: mws,
		Handler:    handler,
		namePrefix: namePrefix,
		segments:   segs,
		paramNames: params,
	}
	rt.routes = append(rt.routes, rec)
	if namePrefix != "" {
		rec.Name = namePrefix
	}
	return rec
}

func (rt *Router) Get(uri string, h vhttp.HandlerFunc) *RouteRecord    { return rt.Add([]string{http.MethodGet, http.MethodHead}, uri, h) }
func (rt *Router) Post(uri string, h vhttp.HandlerFunc) *RouteRecord   { return rt.Add([]string{http.MethodPost}, uri, h) }
func (rt *Router) Put(uri string, h vhttp.HandlerFunc) *RouteRecord    { return rt.Add([]string{http.MethodPut}, uri, h) }
func (rt *Router) Patch(uri string, h vhttp.HandlerFunc) *RouteRecord  { return rt.Add([]string{http.MethodPatch}, uri, h) }
func (rt *Router) Delete(uri string, h vhttp.HandlerFunc) *RouteRecord { return rt.Add([]string{http.MethodDelete}, uri, h) }
func (rt *Router) Match(methods []string, uri string, h vhttp.HandlerFunc) *RouteRecord {
	return rt.Add(methods, uri, h)
}

// ApiResource registers RESTful index, store, show, update, and destroy routes.
func (rt *Router) ApiResource(name string, ctrl ResourceController) {
	base := "/" + strings.Trim(name, "/")
	singular := strings.TrimSuffix(strings.Trim(name, "/"), "s")
	if singular == "" {
		singular = "id"
	}
	item := fmt.Sprintf("%s/{%s}", base, singular)
	rt.Get(base, ctrl.Index).SetName(name + ".index")
	rt.Post(base, ctrl.Store).SetName(name + ".store")
	rt.Get(item, ctrl.Show).SetName(name + ".show")
	rt.Match([]string{http.MethodPut, http.MethodPatch}, item, ctrl.Update).SetName(name + ".update")
	rt.Delete(item, ctrl.Destroy).SetName(name + ".destroy")
}

// Routes returns all registered RouteRecords.
func (rt *Router) Routes() []*RouteRecord {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return append([]*RouteRecord(nil), rt.routes...)
}

// FindByName looks up a named route (refreshing the index lazily).
func (rt *Router) FindByName(name string) *RouteRecord {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	for _, r := range rt.routes {
		if r.Name == name {
			return r
		}
	}
	return nil
}

// Dispatch matches a request path/method, runs Route Model Binding and middleware, and invokes the handler.
func (rt *Router) Dispatch(req *vhttp.Request) (*vhttp.Response, error) {
	reqSegs := splitSegments(req.Path())
	rt.mu.RLock()
	routes := append([]*RouteRecord(nil), rt.routes...)
	rt.mu.RUnlock()

	var pathMatched bool
	var allowedMethods []string

	for _, rec := range routes {
		params, ok := matchSegments(rec, reqSegs)
		if !ok {
			continue
		}
		pathMatched = true
		allowedMethods = append(allowedMethods, rec.Methods...)
		if !containsMethod(rec.Methods, req.Method()) {
			continue
		}
		for k, v := range params {
			req.Params[k] = v
		}
		// Route Model Binding
		rt.mu.RLock()
		for k, v := range params {
			if binder, exists := rt.binders[k]; exists {
				rt.mu.RUnlock()
				bound, err := binder(v, req)
				if err != nil {
					return nil, err
				}
				req.BoundModels[k] = bound
				rt.mu.RLock()
			}
		}
		mws := rt.resolveMiddlewareLocked(rec.Middleware)
		rt.mu.RUnlock()

		chain := vhttp.Chain(mws, rec.Handler)
		return chain(req)
	}

	if pathMatched {
		return nil, &vhttp.HttpException{
			Status:  http.StatusMethodNotAllowed,
			Message: "Method Not Allowed.",
			Headers: map[string]string{"Allow": strings.Join(allowedMethods, ", ")},
		}
	}
	return nil, vhttp.Abort(http.StatusNotFound, "Not Found.")
}

func (rt *Router) resolveMiddlewareLocked(names []string) []vhttp.MiddlewareFunc {
	var out []vhttp.MiddlewareFunc
	for _, n := range names {
		if grp, ok := rt.middlewareGroups[n]; ok {
			out = append(out, rt.resolveMiddlewareLocked(grp)...)
			continue
		}
		if mw, ok := rt.middlewareAlias[n]; ok {
			out = append(out, mw)
		}
	}
	return out
}

func splitSegments(uri string) []string {
	trimmed := strings.Trim(uri, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func matchSegments(rec *RouteRecord, reqSegs []string) (map[string]string, bool) {
	if len(rec.segments) != len(reqSegs) {
		return nil, false
	}
	params := map[string]string{}
	for i, seg := range rec.segments {
		if pName := rec.paramNames[i]; pName != "" {
			val := reqSegs[i]
			if pattern, has := rec.Constraints[pName]; has {
				if matched, _ := regexp.MatchString(pattern, val); !matched {
					return nil, false
				}
			}
			params[pName] = val
		} else if seg != reqSegs[i] {
			return nil, false
		}
	}
	return params, true
}

func containsMethod(methods []string, target string) bool {
	for _, m := range methods {
		if strings.EqualFold(m, target) {
			return true
		}
	}
	return false
}

// UrlGenerator builds named routes and HMAC-SHA256 signed URLs.
type UrlGenerator struct {
	router  *Router
	baseURL string
	secret  []byte
}

// NewUrlGenerator constructs a UrlGenerator.
func NewUrlGenerator(router *Router, baseURL, appKey string) *UrlGenerator {
	sum := sha256.Sum256([]byte(appKey))
	return &UrlGenerator{
		router:  router,
		baseURL: strings.TrimRight(baseURL, "/"),
		secret:  sum[:],
	}
}

// Route builds a URL for a named route with parameter substitution.
func (u *UrlGenerator) Route(name string, params map[string]string) (string, error) {
	rec := u.router.FindByName(name)
	if rec == nil {
		return "", fmt.Errorf("route %q not found", name)
	}
	uri := rec.URI
	for k, v := range params {
		uri = strings.ReplaceAll(uri, "{"+k+"}", url.PathEscape(v))
	}
	return u.baseURL + uri, nil
}

// TemporarySignedRoute creates an HMAC-SHA256 expiring signed URL.
func (u *UrlGenerator) TemporarySignedRoute(name string, ttl time.Duration, params map[string]string) (string, error) {
	rawURL, err := u.Route(name, params)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	q := parsed.Query()
	q.Set("expires", strconv.FormatInt(time.Now().Add(ttl).Unix(), 10))
	parsed.RawQuery = sortedQuery(q)

	mac := hmac.New(sha256.New, u.secret)
	mac.Write([]byte(parsed.String()))
	q.Set("signature", hex.EncodeToString(mac.Sum(nil)))
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

// HasValidSignature verifies a signed request URL and expiration timestamp.
func (u *UrlGenerator) HasValidSignature(req *vhttp.Request) bool {
	q := req.Raw.URL.Query()
	sig := q.Get("signature")
	if sig == "" {
		return false
	}
	if expStr := q.Get("expires"); expStr != "" {
		exp, err := strconv.ParseInt(expStr, 10, 64)
		if err != nil || time.Now().Unix() > exp {
			return false
		}
	}
	q.Del("signature")
	full := u.baseURL + req.Path()
	if len(q) > 0 {
		full += "?" + sortedQuery(q)
	}
	mac := hmac.New(sha256.New, u.secret)
	mac.Write([]byte(full))
	expected := mac.Sum(nil)
	got, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	return hmac.Equal(got, expected)
}

func sortedQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(q.Get(k)))
	}
	return strings.Join(parts, "&")
}
