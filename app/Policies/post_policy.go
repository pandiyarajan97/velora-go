package Policies

import (
	"fmt"

	"velora-go/framework/database"
	"velora-go/framework/security"
)

// PostPolicy returns authorization handlers for Post resources.
func PostPolicy() map[string]security.PolicyFunc {
	ownerOrAdmin := func(user database.Row, target any) bool {
		if user == nil {
			return false
		}
		if fmt.Sprint(user["role"]) == "admin" {
			return true
		}
		post, ok := target.(database.Row)
		if !ok || post == nil {
			return false
		}
		return database.ToInt64(post["user_id"]) == database.ToInt64(user["id"])
	}
	return map[string]security.PolicyFunc{
		"update": ownerOrAdmin,
		"delete": ownerOrAdmin,
	}
}
