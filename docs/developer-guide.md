# Velora Go Framework — Complete Developer Guide

## Chapter 1: Getting Started & Project Anatomy

Velora Go brings Laravel's clean, expressive architecture to **Go 1.24+** with **zero external runtime dependencies**. Applications boot via `bootstrap.CreateApplication(basePath)` and ship with the `craft` CLI (`go run ./cmd/craft`):

```bash
cd velora-go

go run ./cmd/craft list
go run ./cmd/craft key:generate
go run ./cmd/craft migrate
go run ./cmd/craft db:seed
go run ./cmd/craft route:list
go run ./cmd/craft serve --port=8080
```

---

## Chapter 2: IoC Container & Service Providers

`container.Container` supports transient `Bind`, `Singleton`, request-`Scoped` (`context.Context`), `Alias`, `Tag`/`Tagged`, `Extend`, contextual `When().Needs().Give()`, and circular dependency detection:

```go
app.Bind("token.gen", func(c *container.Container, ctx context.Context) (any, error) {
    return support.Str.Random(16), nil
})
app.Singleton("metrics", func(c *container.Container, ctx context.Context) (any, error) {
    return &MetricsClient{}, nil
})
app.Scoped("request.trace", func(c *container.Container, ctx context.Context) (any, error) {
    return support.Str.UUID(), nil
})

app.When("ReportController").Needs("Disk").Give(s3Factory)
```

---

## Chapter 3: Routing, Route Model Binding & Signed URLs

```go
app.Router().Group(routing.GroupOptions{Prefix: "api", Middleware: []string{"api"}}, func(r *routing.Router) {
    r.Get("/posts", postCtrl.Index).SetName("posts.index")
    r.Get("/posts/{post}", postCtrl.Show).SetName("posts.show")

    r.Group(routing.GroupOptions{Middleware: []string{"auth:api"}}, func(authed *routing.Router) {
        authed.Post("/posts", postCtrl.Store).SetName("posts.store")
        authed.Match([]string{"PUT", "PATCH"}, "/posts/{post}", postCtrl.Update).SetName("posts.update")
        authed.Delete("/posts/{post}", postCtrl.Destroy).SetName("posts.destroy")
    })
})
```

Generate and verify HMAC-SHA256 expiring URLs:

```go
signedURL, _ := app.URL().TemporarySignedRoute("invites.accept", 15*time.Minute, map[string]string{"id": "42"})
if !app.URL().HasValidSignature(req) {
    return nil, vhttp.Abort(403, "Invalid or expired signature.")
}
```

---

## Chapter 4: Validation & FormRequests

```go
data, err := req.Validate(map[string]string{
    "name":     "required|string|min:2|max:100",
    "email":    "required|email|unique:users,email",
    "password": "required|string|min:6|confirmed",
})
```

Invalid payloads automatically render as `422 Unprocessable Entity` JSON:
```json
{
  "message": "The given data was invalid.",
  "errors": {
    "email": ["The email must be a valid email address."]
  }
}
```

---

## Chapter 5: Database, QueryBuilder, Migrations & Eloquent-Style Models

```go
posts := Models.Post(app.DB())
post, err := posts.Create(database.Row{
    "user_id":   1,
    "title":     "Hello Velora Go",
    "slug":      "hello-velora-go",
    "body":      "Zero-dependency Go framework.",
    "published": true,
})

page1, err := posts.Query().Where("published", true).Latest("id").Paginate(10, 1)
_ = posts.Delete(post["id"])  // Soft delete (sets deleted_at)
_ = posts.Restore(post["id"]) // Restores row
```

---

## Chapter 6: Security, Queues, Cache, Events & Testing

- **Password Hashing:** `app.Hash().Make("secret")` / `app.Hash().Check(...)` (salted PBKDF2-HMAC-SHA256)
- **AES-256-GCM Encryption:** `app.Crypt().Encrypt(...)` / `app.Crypt().Decrypt(...)`
- **Sanctum PAT & HS256 JWT:** `app.Auth().IssueToken(...)`, `app.Auth().IssueJWT(...)`, `app.Auth().VerifyToken(...)`
- **Gates & Policies:** `app.Gate().Policy("post", Policies.PostPolicy())`
- **Feature Testing:**

```go
tc := vtesting.NewTestCase(t, app)
tc.ActingAs(user).PostJSON("/api/posts", map[string]any{
    "title": "Tested in Go",
    "body":  "Full-stack feature test with httptest.",
}).AssertCreated()
```
