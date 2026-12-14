package seeders

import (
	"velora-go/app/Models"
	"velora-go/framework/database"
	"velora-go/framework/foundation"
)

// Seed populates initial demo records if the users table is empty.
func Seed(app *foundation.Application) error {
	users := Models.User(app.DB())
	if count, err := users.Query().Count(); err == nil && count > 0 {
		return nil
	}

	admin, err := users.Create(database.Row{
		"name":     "Taylor Otwell",
		"email":    "taylor@velora.dev",
		"password": app.Hash().Make("secret123"),
		"role":     "admin",
	})
	if err != nil {
		return err
	}

	posts := Models.Post(app.DB())
	_, err = posts.Create(database.Row{
		"user_id":   admin["id"],
		"title":     "Welcome to Velora Go",
		"slug":      "welcome-to-velora-go",
		"body":      "An expressive, Laravel-inspired Go framework with zero external runtime dependencies.",
		"published": true,
	})
	return err
}
