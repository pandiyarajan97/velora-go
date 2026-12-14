package tests

import (
	"errors"
	"testing"

	"velora-go/app/Models"
	"velora-go/database/migrations"
	"velora-go/framework/database"
)

func TestMigratorQueryBuilderAndEloquentModel(t *testing.T) {
	dm, err := database.NewManager(":memory:")
	if err != nil {
		t.Fatal(err)
	}

	migrator := database.NewMigrator(dm, migrations.All())
	ran, err := migrator.Run()
	if err != nil || len(ran) != 3 {
		t.Fatalf("expected 3 migrations, got %d (%v)", len(ran), err)
	}

	// Rollback & refresh
	rolled, err := migrator.Rollback()
	if err != nil || len(rolled) != 3 {
		t.Fatalf("expected 3 rolled back, got %d (%v)", len(rolled), err)
	}
	if dm.Schema().HasTable("posts") {
		t.Fatalf("expected posts table dropped after rollback")
	}
	if _, err := migrator.Refresh(); err != nil {
		t.Fatalf("refresh failed: %v", err)
	}

	// Model + Observers + SoftDeletes + Restore
	createdEvents := 0
	posts := database.NewModel(dm, database.ModelConfig{
		Table:       "posts",
		Fillable:    []string{"user_id", "title", "slug", "body", "published"},
		Timestamps:  true,
		SoftDeletes: true,
		Observers: []database.ModelObserver{
			{Created: func(_ database.Row) { createdEvents++ }},
		},
	})
	p1, err := posts.Create(database.Row{
		"user_id": 1, "title": "First", "slug": "first", "body": "Body text here", "published": true,
	})
	if err != nil || createdEvents != 1 {
		t.Fatalf("create failed: %v, events=%d", err, createdEvents)
	}

	if err := posts.Delete(p1["id"]); err != nil {
		t.Fatalf("soft delete failed: %v", err)
	}
	if found, _ := posts.Find(p1["id"]); found != nil {
		t.Fatalf("expected soft-deleted row to be hidden from Find")
	}
	if err := posts.Restore(p1["id"]); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	if found, _ := posts.Find(p1["id"]); found == nil {
		t.Fatalf("expected restored row to be visible")
	}

	// Transaction rollback
	users := Models.User(dm)
	_ = dm.Transaction(func(_ *database.DatabaseManager) error {
		_, _ = users.Create(database.Row{"name": "Temp", "email": "temp@velora.dev", "password": "x", "role": "member"})
		return errors.New("force rollback")
	})
	if cnt, _ := users.Query().Count(); cnt != 0 {
		t.Fatalf("expected 0 users after transaction rollback, got %d", cnt)
	}

	// Pagination
	for i := 0; i < 4; i++ {
		_, _ = posts.Create(database.Row{"user_id": 1, "title": "More", "slug": "more", "body": "Body text", "published": true})
	}
	page, err := posts.Query().Latest("id").Paginate(2, 2)
	if err != nil || page.Total != 5 || len(page.Data) != 2 || page.LastPage != 3 {
		t.Fatalf("unexpected pagination result: %+v (%v)", page, err)
	}
}
