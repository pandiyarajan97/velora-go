package Models

import "velora-go/framework/database"

// User creates a User Model repository.
func User(dm *database.DatabaseManager) *database.Model {
	return database.NewModel(dm, database.ModelConfig{
		Table:      "users",
		Fillable:   []string{"name", "email", "password", "role"},
		Hidden:     []string{"password"},
		Timestamps: true,
	})
}

// Post creates a Post Model repository with SoftDeletes enabled.
func Post(dm *database.DatabaseManager) *database.Model {
	return database.NewModel(dm, database.ModelConfig{
		Table:       "posts",
		Fillable:    []string{"user_id", "title", "slug", "body", "published"},
		Timestamps:  true,
		SoftDeletes: true,
	})
}
