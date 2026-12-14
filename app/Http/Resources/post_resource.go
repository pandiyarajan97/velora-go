package Resources

import "velora-go/framework/database"

// PostResource transforms a Post row into a clean API response payload.
func PostResource(post database.Row) map[string]any {
	if post == nil {
		return nil
	}
	return map[string]any{
		"id":         post["id"],
		"user_id":    post["user_id"],
		"title":      post["title"],
		"slug":       post["slug"],
		"body":       post["body"],
		"published":  post["published"],
		"created_at": post["created_at"],
		"updated_at": post["updated_at"],
	}
}
