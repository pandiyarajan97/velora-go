# Velora Go Framework

**An enterprise-grade, Laravel-inspired full-stack Go framework with zero external runtime dependencies.**

Velora Go brings Taylor Otwell's developer-happiness philosophy, expressive syntax, and batteries-included architecture to **Go 1.24+** using only the Go standard library.

---

## Feature Parity Matrix

| Domain | Velora Go Package | Key Capabilities |
| :--- | :--- | :--- |
| **Core & IoC** | `framework/foundation`, `framework/container` | `Bind`, `Singleton`, `Scoped` (per-request `context.Context`), `Alias`, `Tag`/`Tagged`, `Extend`, `When().Needs().Give()`, circular detection, `ServiceProvider` lifecycle |
| **Config & Env** | `framework/config` | `.env` `EnvLoader` with `${VAR}` expansion, `Env()`, `EnvBool()`, dot-notation `Repository` |
| **HTTP & Routing** | `framework/http`, `framework/routing` | `net/http` `Application`, `Router`, route groups, `ApiResource`, regex constraints, Route Model Binding, HMAC-SHA256 `UrlGenerator` signed URLs, Middleware pipeline (CORS, Security Headers, Auth, Rate Limiter), `FormRequest`, `JsonResourceCollection` |
| **Validation** | `framework/validation` | Pipe-delimited rules (`required`, `string`, `min`, `max`, `email`, `boolean`, `numeric`, `in`, `confirmed`, `sometimes`, DB `unique`/`exists`) with Laravel `422` error JSON |
| **Database & ORM** | `framework/database` | Thread-safe `DatabaseManager` (`:memory:` or JSON persistence), `QueryBuilder` (`Where`, `OrWhere`, `WhereIn`, `OrderBy`, `Latest`, `Paginate`, `Transaction`), `SchemaBuilder` & `Migrator` (batching, rollback, refresh), Eloquent-style `Model` (`SoftDeletes`, `Fillable`, `Hidden`, `Timestamps`, `Observers`) |
| **Auth & Security** | `framework/security` | `AuthManager` (Sanctum PAT + HS256 JWT), `Gate` & model `Policy`, `HashManager` (salted PBKDF2-HMAC-SHA256), `Encrypter` (AES-256-GCM) |
| **Async & Services** | `framework/services`, `framework/view`, `framework/support` | TTL `CacheManager` & atomic locks, wildcard `EventDispatcher`, `QueueManager` with retries, `Mailer`, `FilesystemManager` (`local`/`memory`), `LogManager`, `ViewFactory` (`html/template`), `Str`, `Collection[T]` |
| **CLI & Testing** | `cmd/craft`, `framework/testing` | `go run ./cmd/craft` (`serve`, `route:list`, `migrate`, `db:seed`, `key:generate`, `make:*`, `test`), `TestCase` over `httptest` (`ActingAs`, `WithToken`, `AssertStatus`, `AssertJSON`) |

---

## Quick Start

```bash
cd velora-go

# 1. Create environment file & generate AES-256-GCM APP_KEY
cp .env.example .env
go run ./cmd/craft key:generate

# 2. Run database migrations & seed starter data
go run ./cmd/craft migrate
go run ./cmd/craft db:seed

# 3. Inspect routes & CLI commands
go run ./cmd/craft list
go run ./cmd/craft route:list

# 4. Run the automated test suite
go test -race ./...

# 5. Start the HTTP server
go run ./cmd/craft serve --port=8080
```

---

## Directory Structure

```text
velora-go/
├── app/
│   ├── Http/
│   │   ├── Controllers/       # AuthController, PostController
│   │   ├── Requests/          # FormRequest validation contracts
│   │   └── Resources/         # JsonResource API transformers
│   ├── Models/                # Eloquent-style Model repositories
│   ├── Policies/              # Authorization policies
│   └── Providers/             # Application service providers
├── bootstrap/
│   └── app.go                 # Application bootstrap
├── cmd/craft/
│   └── main.go                # Craft CLI entrypoint
├── database/
│   ├── migrations/            # Versioned schema migrations
│   └── seeders/               # Database seeders
├── docs/
│   └── developer-guide.md     # Complete Developer Guide
├── framework/                 # Core Velora Go packages (zero external deps)
├── resources/views/           # HTML templates (*.vel.html)
├── routes/                    # web.go & api.go
├── storage/                   # Logs, cache, sessions, database snapshot
└── tests/                     # Unit & full-stack HTTP feature tests
```

---

## Documentation

- [End-to-End Developer Guide (Markdown)](docs/developer-guide.md)
