package routes

import (
	"net/http"

	"velora-go/app/Http/Controllers"
	"velora-go/framework/foundation"
	"velora-go/framework/routing"
)

// RegisterAPIRoutes mounts REST API authentication and post resource routes.
func RegisterAPIRoutes(app *foundation.Application) {
	authCtrl := Controllers.NewAuthController(app)
	postCtrl := Controllers.NewPostController(app)

	app.Router().Group(routing.GroupOptions{Prefix: "api", Middleware: []string{"api"}}, func(r *routing.Router) {
		r.Post("/auth/register", authCtrl.Register).SetName("api.auth.register")
		r.Post("/auth/login", authCtrl.Login).SetName("api.auth.login")

		r.Get("/posts", postCtrl.Index).SetName("posts.index")
		r.Get("/posts/{post}", postCtrl.Show).SetName("posts.show")

		r.Group(routing.GroupOptions{Middleware: []string{"auth:api"}}, func(authed *routing.Router) {
			authed.Get("/auth/me", authCtrl.Me).SetName("api.auth.me")
			authed.Post("/auth/logout", authCtrl.Logout).SetName("api.auth.logout")

			authed.Post("/posts", postCtrl.Store).SetName("posts.store")
			authed.Match([]string{http.MethodPut, http.MethodPatch}, "/posts/{post}", postCtrl.Update).SetName("posts.update")
			authed.Delete("/posts/{post}", postCtrl.Destroy).SetName("posts.destroy")
		})
	})
}
