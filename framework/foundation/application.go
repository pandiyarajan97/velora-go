package foundation

import (
	"context"
	"net/http"
	"path/filepath"

	"velora-go/framework/config"
	"velora-go/framework/container"
	"velora-go/framework/database"
	vhttp "velora-go/framework/http"
	"velora-go/framework/routing"
	"velora-go/framework/security"
	"velora-go/framework/services"
	"velora-go/framework/validation"
	"velora-go/framework/view"
)

// ServiceProvider registers and boots modular application services.
type ServiceProvider interface {
	Register(app *Application)
	Boot(app *Application)
}

// Application is the root Velora IoC container and service orchestrator.
type Application struct {
	*container.Container
	BasePath string

	cfg       *config.Repository
	db        *database.DatabaseManager
	router    *routing.Router
	urlGen    *routing.UrlGenerator
	auth      *security.AuthManager
	gate      *security.Gate
	hash      security.HashManager
	encrypter *security.Encrypter
	validator *validation.Validator
	cache     *services.CacheManager
	events    *services.EventDispatcher
	queue     *services.QueueManager
	mail      *services.Mailer
	storage   *services.FilesystemManager
	log       *services.LogManager
	views     *view.ViewFactory
	limiter   *vhttp.RateLimiter

	globalMiddleware []vhttp.MiddlewareFunc
	providers        []ServiceProvider
	booted           bool
}

// NewApplication constructs an Application rooted at basePath.
func NewApplication(basePath string, envPath ...string) (*Application, error) {
	if len(envPath) > 0 && envPath[0] != "" {
		_ = (config.EnvLoader{}).Load(envPath[0], false)
	} else {
		_ = (config.EnvLoader{}).Load(filepath.Join(basePath, ".env"), false)
	}

	appKey := config.Env("APP_KEY", "base64:dmVsb3JhLWdvLWRlZmF1bHQtMzItYnl0ZS1zZWNyZXQ=")
	appURL := config.Env("APP_URL", "http://localhost:8080")
	dbPath := config.Env("DB_DATABASE", filepath.Join(basePath, "storage/database/velora.db.json"))
	if dbPath != ":memory:" && !filepath.IsAbs(dbPath) {
		dbPath = filepath.Join(basePath, dbPath)
	}

	cfg := config.NewRepository(map[string]any{
		"app": map[string]any{
			"name":  config.Env("APP_NAME", "VeloraGo"),
			"env":   config.Env("APP_ENV", "local"),
			"debug": config.EnvBool("APP_DEBUG", true),
			"url":   appURL,
			"key":   appKey,
		},
		"database": map[string]any{
			"connection": config.Env("DB_CONNECTION", "json"),
			"database":   dbPath,
		},
	})

	dm, err := database.NewManager(dbPath)
	if err != nil {
		return nil, err
	}

	router := routing.NewRouter()
	auth := security.NewAuthManager(dm, appKey)
	gate := security.NewGate()
	limiter := vhttp.NewRateLimiter()

	app := &Application{
		Container: container.New(),
		BasePath:  basePath,
		cfg:       cfg,
		db:        dm,
		router:    router,
		urlGen:    routing.NewUrlGenerator(router, appURL, appKey),
		auth:      auth,
		gate:      gate,
		encrypter: security.NewEncrypter(appKey),
		validator: validation.NewValidator(dm),
		cache:     services.NewCacheManager(),
		events:    services.NewEventDispatcher(),
		queue:     services.NewQueueManager(),
		mail:      services.NewMailer(),
		storage:   services.NewFilesystemManager(filepath.Join(basePath, "storage/app")),
		log:       services.NewLogManager(),
		views:     view.NewFactory(filepath.Join(basePath, "resources/views")),
		limiter:   limiter,
		globalMiddleware: []vhttp.MiddlewareFunc{
			vhttp.CORSMiddleware("*"),
			vhttp.SecurityHeadersMiddleware(),
		},
	}

	// Default middleware aliases & groups
	router.AliasMiddleware("auth:api", vhttp.AuthenticateMiddleware(auth))
	router.MiddlewareGroup("web", nil)
	router.MiddlewareGroup("api", nil)

	// Register core singletons in IoC container
	app.Instance("app", app)
	app.Instance("config", cfg)
	app.Instance("db", dm)
	app.Instance("router", router)
	app.Instance("auth", auth)
	app.Instance("gate", gate)
	app.Instance("hash", app.hash)
	app.Instance("crypt", app.encrypter)
	app.Instance("cache", app.cache)
	app.Instance("events", app.events)
	app.Instance("queue", app.queue)
	app.Instance("mail", app.mail)
	app.Instance("storage", app.storage)
	app.Instance("log", app.log)

	return app, nil
}

// Register adds and registers a ServiceProvider.
func (a *Application) Register(p ServiceProvider) {
	a.providers = append(a.providers, p)
	p.Register(a)
	if a.booted {
		p.Boot(a)
	}
}

// Boot invokes Boot on all registered ServiceProviders.
func (a *Application) Boot() {
	if a.booted {
		return
	}
	for _, p := range a.providers {
		p.Boot(a)
	}
	a.booted = true
}

func (a *Application) Config() *config.Repository      { return a.cfg }
func (a *Application) DB() *database.DatabaseManager   { return a.db }
func (a *Application) Router() *routing.Router         { return a.router }
func (a *Application) URL() *routing.UrlGenerator      { return a.urlGen }
func (a *Application) Auth() *security.AuthManager     { return a.auth }
func (a *Application) Gate() *security.Gate            { return a.gate }
func (a *Application) Hash() security.HashManager      { return a.hash }
func (a *Application) Crypt() *security.Encrypter      { return a.encrypter }
func (a *Application) Validator() *validation.Validator { return a.validator }
func (a *Application) Cache() *services.CacheManager   { return a.cache }
func (a *Application) Events() *services.EventDispatcher { return a.events }
func (a *Application) Queue() *services.QueueManager   { return a.queue }
func (a *Application) Mail() *services.Mailer          { return a.mail }
func (a *Application) Storage() *services.FilesystemManager { return a.storage }
func (a *Application) Log() *services.LogManager       { return a.log }
func (a *Application) View() *view.ViewFactory         { return a.views }
func (a *Application) RateLimiter() *vhttp.RateLimiter { return a.limiter }

// ServeHTTP adapts the Application to Go's standard net/http.Handler.
func (a *Application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.Boot()
	ctx := container.WithScope(r.Context())
	req := vhttp.NewRequest(r.WithContext(ctx), a.validator)

	pipeline := vhttp.Chain(a.globalMiddleware, func(rq *vhttp.Request) (*vhttp.Response, error) {
		return a.router.Dispatch(rq)
	})

	resp, err := pipeline(req)
	if err != nil {
		debug := a.cfg.GetBool("app.debug", false)
		resp = vhttp.RenderError(err, debug)
	}
	if resp == nil {
		resp = vhttp.Text("", http.StatusNoContent)
	}
	resp.WriteTo(w)
}

// RunInScope executes fn with a request-scoped IoC context.
func (a *Application) RunInScope(fn func(ctx context.Context) error) error {
	return fn(container.WithScope(context.Background()))
}
