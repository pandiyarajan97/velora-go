package routes

import (
	"time"

	"velora-go/framework/foundation"
	vhttp "velora-go/framework/http"
	"velora-go/framework/routing"
)

// RegisterWebRoutes mounts web and health-check routes.
func RegisterWebRoutes(app *foundation.Application) {
	app.Router().Group(routing.GroupOptions{Middleware: []string{"web"}}, func(r *routing.Router) {
		r.Get("/", func(_ *vhttp.Request) (*vhttp.Response, error) {
			return vhttp.ViewResponseHelper(app.View(), "welcome", map[string]any{
				"Version":  "1.0.0",
				"Title":    "Velora Go Enterprise Framework",
				"Subtitle": "Elegant, expressive, zero-dependency Go 1.24 architecture inspired by Laravel.",
				"Features": []string{
					"IoC Service Container, Providers & Scoped Request Context",
					"Eloquent-Style Active Record, Migrations, SoftDeletes & Transactions",
					"Expressive Routing, Middleware Pipeline, Route Model Binding & Signed URLs",
					"Sanctum Tokens, HS256 JWT, AES-256-GCM Encryption, Gates & Policies",
					"Queues, TTL Cache & Locks, Wildcard Events, Mail, Storage & Craft CLI",
				},
			})
		}).SetName("home")

		r.Get("/health", func(_ *vhttp.Request) (*vhttp.Response, error) {
			return vhttp.JSON(map[string]any{
				"status":    "ok",
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			}), nil
		}).SetName("health")
	})
}
