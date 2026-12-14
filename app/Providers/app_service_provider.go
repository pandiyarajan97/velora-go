package Providers

import (
	"velora-go/app/Models"
	"velora-go/app/Policies"
	"velora-go/framework/foundation"
)

// AppServiceProvider registers application policies and route model bindings.
type AppServiceProvider struct{}

func (AppServiceProvider) Register(_ *foundation.Application) {}

func (AppServiceProvider) Boot(app *foundation.Application) {
	app.Gate().Policy("post", Policies.PostPolicy())
	app.Router().Model("post", Models.Post(app.DB()))
}
