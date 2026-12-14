package tests

import (
	"testing"
	"time"

	"velora-go/database/migrations"
	"velora-go/framework/database"
	"velora-go/framework/security"
	"velora-go/framework/services"
	"velora-go/framework/support"
)

func TestSecurityAndServices(t *testing.T) {
	// Hash & AES-256-GCM Encrypter
	var hash security.HashManager
	h := hash.Make("secret123")
	if !hash.Check("secret123", h) || hash.Check("wrong", h) {
		t.Fatalf("hash verification failed")
	}

	enc := security.NewEncrypter("base64:dmVsb3JhLWdvLWRlZmF1bHQtMzItYnl0ZS1zZWNyZXQ=")
	sealed, err := enc.Encrypt("hello-velora")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := enc.Decrypt(sealed)
	if err != nil || plain != "hello-velora" {
		t.Fatalf("decrypt mismatch: %q (%v)", plain, err)
	}

	// JWT
	dm, _ := database.NewManager(":memory:")
	_, _ = database.NewMigrator(dm, migrations.All()).Run()
	auth := security.NewAuthManager(dm, "test-secret")
	jwt, err := auth.IssueJWT(database.Row{"id": 42}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := auth.VerifyJWT(jwt)
	if err != nil || database.ToInt64(claims["sub"]) != 42 {
		t.Fatalf("jwt verification failed: %+v (%v)", claims, err)
	}

	// Cache & Locks
	cache := services.NewCacheManager()
	val, err := cache.Remember("k1", time.Minute, func() (any, error) { return "computed", nil })
	if err != nil || val != "computed" {
		t.Fatalf("cache remember failed")
	}
	if !cache.AcquireLock("job-lock", time.Second) || cache.AcquireLock("job-lock", time.Second) {
		t.Fatalf("lock exclusivity failed")
	}
	cache.ReleaseLock("job-lock")

	// Wildcard Events & Queue Retries
	ev := services.NewEventDispatcher()
	called := 0
	ev.Listen("order.*", func(_ string, _ any) { called++ })
	ev.Dispatch("order.paid", nil)
	if called != 1 {
		t.Fatalf("expected wildcard listener to fire once")
	}

	q := services.NewQueueManager()
	attempts := 0
	q.Push(services.Job{
		Name:     "flaky",
		MaxTries: 2,
		Handle: func() error {
			attempts++
			if attempts == 1 {
				return contextErr()
			}
			return nil
		},
	})
	ok, fail := q.Work()
	if ok != 1 || fail != 0 || attempts != 2 {
		t.Fatalf("expected retry success, ok=%d fail=%d attempts=%d", ok, fail, attempts)
	}

	// Mail Fake & Memory Storage & Collection
	mail := services.NewMailer()
	mail.Fake()
	mail.Send(services.MailMessage{To: "ada@velora.dev", Subject: "Hi", Body: "Welcome"})
	if len(mail.Sent()) != 1 {
		t.Fatalf("expected 1 recorded email")
	}

	fs := services.NewFilesystemManager(t.TempDir())
	if err := fs.Put("memory", "a.txt", []byte("velora")); err != nil {
		t.Fatal(err)
	}
	if got, err := fs.Get("memory", "a.txt"); err != nil || string(got) != "velora" {
		t.Fatalf("memory disk mismatch: %q (%v)", string(got), err)
	}

	if support.Str.Slug("Hello Velora Go!") != "hello-velora-go" {
		t.Fatalf("slug helper failed")
	}
	col := support.Collect([]int{1, 2, 3, 4}).Filter(func(n int) bool { return n%2 == 0 })
	if col.Count() != 2 {
		t.Fatalf("collection filter failed")
	}
}

type strErr string

func (e strErr) Error() string { return string(e) }
func contextErr() error        { return strErr("transient error") }
