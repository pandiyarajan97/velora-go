package bootstrap

import (
	"velora-go/app/Providers"
	"velora-go/framework/foundation"
	"velora-go/routes"
)

// CreateApplication bootstraps the Velora Go Application, providers, and routes.
func CreateApplication(basePath string, envPath ...string) (*foundation.Application, error) {
	app, err := foundation.NewApplication(basePath, envPath...)
	if err != nil {
		return nil, err
	}

	app.Register(Providers.AppServiceProvider{})
	routes.RegisterWebRoutes(app)
	routes.RegisterAPIRoutes(app)
	app.Boot()

	return app, nil
}
