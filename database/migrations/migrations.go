package migrations

import "velora-go/framework/database"

// All returns all versioned schema migrations for Velora Go.
func All() []database.Migration {
	return []database.Migration{
		{
			Name: "2026_01_01_000001_create_users_table",
			Up: func(s *database.SchemaBuilder) error {
				return s.Create("users", func(t *database.Blueprint) {
					t.ID()
					t.String("name")
					t.String("email")
					t.String("password")
					t.String("role")
					t.Timestamps()
				})
			},
			Down: func(s *database.SchemaBuilder) error { return s.DropIfExists("users") },
		},
		{
			Name: "2026_01_01_000002_create_posts_table",
			Up: func(s *database.SchemaBuilder) error {
				return s.Create("posts", func(t *database.Blueprint) {
					t.ID()
					t.ForeignID("user_id")
					t.String("title")
					t.String("slug")
					t.Text("body")
					t.Boolean("published")
					t.Timestamps()
					t.SoftDeletes()
				})
			},
			Down: func(s *database.SchemaBuilder) error { return s.DropIfExists("posts") },
		},
		{
			Name: "2026_01_01_000003_create_personal_access_tokens_table",
			Up: func(s *database.SchemaBuilder) error {
				return s.Create("personal_access_tokens", func(t *database.Blueprint) {
					t.ID()
					t.ForeignID("user_id")
					t.String("name")
					t.String("token")
					t.Text("abilities")
					t.Timestamp("created_at")
				})
			},
			Down: func(s *database.SchemaBuilder) error { return s.DropIfExists("personal_access_tokens") },
		},
	}
}
