package tests

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"velora-go/bootstrap"
	"velora-go/database/migrations"
	"velora-go/database/seeders"
	"velora-go/framework/database"
	vhttp "velora-go/framework/http"
	vtesting "velora-go/framework/testing"
)

func TestFullStackFeatureAPIAndWeb(t *testing.T) {
	t.Setenv("DB_DATABASE", ":memory:")
	t.Setenv("APP_ENV", "testing")

	basePath, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	app, err := bootstrap.CreateApplication(basePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.NewMigrator(app.DB(), migrations.All()).Run(); err != nil {
		t.Fatal(err)
	}
	if err := seeders.Seed(app); err != nil {
		t.Fatal(err)
	}

	tc := vtesting.NewTestCase(t, app)

	// 1. Web Welcome View & Health
	tc.Get("/").AssertOK().AssertContains("Velora Go Enterprise Framework")
	tc.Get("/health").AssertOK().AssertContains(`"ok"`)

	// 2. Register & Validation (422)
	tc.PostJSON("/api/auth/register", map[string]any{
		"name": "A", "email": "not-an-email", "password": "123",
	}).AssertStatus(http.StatusUnprocessableEntity).AssertContains("errors")

	reg := tc.PostJSON("/api/auth/register", map[string]any{
		"name":                  "Ada Lovelace",
		"email":                 "ada@velora.dev",
		"password":              "secret123",
		"password_confirmation": "secret123",
	}).AssertCreated().JSON()
	adaToken := reg["token"].(string)

	// 3. Authenticated Post Create, Show (Route Model Binding), Policy Authorization
	created := tc.WithToken(adaToken).PostJSON("/api/posts", map[string]any{
		"title": "Go Enterprise Architecture",
		"body":  "Full-stack feature test with zero external dependencies.",
	}).AssertCreated().JSON()
	postID := int(created["data"].(map[string]any)["id"].(float64))

	tc.WithoutToken().Get("/api/posts").AssertOK().AssertContains("Go Enterprise Architecture")
	tc.Get("/api/posts/99999").AssertStatus(http.StatusNotFound)
	tc.PostJSON("/api/posts", map[string]any{"title": "Nope"}).AssertStatus(http.StatusUnauthorized)

	// 4. Another user cannot update Ada's post (403 Policy check)
	other := tc.PostJSON("/api/auth/register", map[string]any{
		"name":                  "Bob",
		"email":                 "bob@velora.dev",
		"password":              "secret123",
		"password_confirmation": "secret123",
	}).AssertCreated().JSON()
	bobToken := other["token"].(string)

	tc.WithToken(bobToken).PutJSON("/api/posts/2", map[string]any{
		"title": "Hijacked Title",
	}).AssertStatus(http.StatusForbidden)

	// 5. Ada updates and soft-deletes her post (postID == 2)
	if postID != 2 {
		t.Fatalf("expected postID 2, got %d", postID)
	}
	tc.WithToken(adaToken).PutJSON("/api/posts/2", map[string]any{
		"title": "Updated Go Architecture",
	}).AssertOK().AssertContains("Updated Go Architecture")

	tc.WithToken(adaToken).Delete("/api/posts/2").AssertNoContent()
	tc.Get("/api/posts/2").AssertStatus(http.StatusNotFound)

	// 6. Method Not Allowed (405)
	tc.Delete("/health").AssertStatus(http.StatusMethodNotAllowed)

	// 7. Signed URL generation & verification
	app.Router().Get("/invites/{id}", func(req *vhttp.Request) (*vhttp.Response, error) {
		if !app.URL().HasValidSignature(req) {
			return nil, vhttp.Abort(http.StatusForbidden, "Invalid signature")
		}
		return vhttp.JSON(map[string]any{"ok": true}), nil
	}).SetName("invites.accept")

	signed, err := app.URL().TemporarySignedRoute("invites.accept", time.Minute, map[string]string{"id": "42"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, signed, nil)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid signed URL, got %d (%s)", rec.Code, rec.Body.String())
	}
}
