package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"velora-go/bootstrap"
	"velora-go/database/migrations"
	"velora-go/database/seeders"
	"velora-go/framework/database"
)

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "list" {
		printCommands()
		return
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "key:generate":
		runKeyGenerate(cwd)
	case "make:controller":
		runMakeController(cwd, rest)
	case "make:model":
		runMakeModel(cwd, rest)
	case "test":
		c := exec.Command("go", append([]string{"test", "./..."}, rest...)...)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			os.Exit(1)
		}
	default:
		app, err := bootstrap.CreateApplication(cwd)
		if err != nil {
			fatal(err)
		}
		migrator := database.NewMigrator(app.DB(), migrations.All())
		switch cmd {
		case "migrate":
			ran, err := migrator.Run()
			if err != nil {
				fatal(err)
			}
			if len(ran) == 0 {
				fmt.Println("Nothing to migrate.")
			} else {
				for _, m := range ran {
					fmt.Printf("Migrated: %s\n", m)
				}
			}
		case "migrate:rollback":
			rolled, err := migrator.Rollback()
			if err != nil {
				fatal(err)
			}
			for _, m := range rolled {
				fmt.Printf("Rolled back: %s\n", m)
			}
		case "migrate:refresh":
			ran, err := migrator.Refresh()
			if err != nil {
				fatal(err)
			}
			fmt.Printf("Refreshed %d migration(s).\n", len(ran))
		case "db:seed":
			if err := seeders.Seed(app); err != nil {
				fatal(err)
			}
			fmt.Println("Database seeding completed successfully.")
		case "route:list":
			fmt.Printf("%-18s %-28s %-26s %s\n", "METHODS", "URI", "NAME", "MIDDLEWARE")
			fmt.Println(strings.Repeat("-", 90))
			for _, r := range app.Router().Routes() {
				fmt.Printf("%-18s %-28s %-26s %s\n",
					strings.Join(r.Methods, "|"), r.URI, r.Name, strings.Join(r.Middleware, ", "))
			}
		case "serve":
			port := "8080"
			for _, a := range rest {
				if strings.HasPrefix(a, "--port=") {
					port = strings.TrimPrefix(a, "--port=")
				}
			}
			fmt.Printf("Velora Go server running on http://127.0.0.1:%s\n", port)
			if err := http.ListenAndServe(":"+port, app); err != nil {
				fatal(err)
			}
		default:
			fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", cmd)
			printCommands()
			os.Exit(1)
		}
	}
}

func runKeyGenerate(cwd string) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	encoded := "base64:" + base64.StdEncoding.EncodeToString(key)

	envPath := filepath.Join(cwd, ".env")
	raw, err := os.ReadFile(envPath)
	if err != nil {
		_ = os.WriteFile(envPath, []byte("APP_KEY="+encoded+"\n"), 0o644)
		fmt.Println("Application key set successfully.")
		return
	}
	lines := strings.Split(string(raw), "\n")
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, "APP_KEY=") {
			lines[i] = "APP_KEY=" + encoded
			replaced = true
			break
		}
	}
	if !replaced {
		lines = append(lines, "APP_KEY="+encoded)
	}
	_ = os.WriteFile(envPath, []byte(strings.Join(lines, "\n")), 0o644)
	fmt.Println("Application key set successfully.")
}

func runMakeController(cwd string, args []string) {
	if len(args) == 0 {
		fatal(fmt.Errorf("usage: craft make:controller <Name>"))
	}
	name := args[0]
	fileName := strings.ToLower(name) + ".go"
	target := filepath.Join(cwd, "app/Http/Controllers", fileName)
	content := fmt.Sprintf(`package Controllers

import (
	"velora-go/framework/foundation"
	vhttp "velora-go/framework/http"
)

type %s struct {
	app *foundation.Application
}

func New%s(app *foundation.Application) *%s {
	return &%s{app: app}
}

func (c *%s) Index(req *vhttp.Request) (*vhttp.Response, error) {
	return vhttp.JSON(map[string]any{"data": []any{}}), nil
}
`, name, name, name, name, name)
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("Controller created: %s\n", target)
}

func runMakeModel(cwd string, args []string) {
	if len(args) == 0 {
		fatal(fmt.Errorf("usage: craft make:model <Name>"))
	}
	name := args[0]
	table := strings.ToLower(name) + "s"
	target := filepath.Join(cwd, "app/Models", strings.ToLower(name)+".go")
	content := fmt.Sprintf(`package Models

import "velora-go/framework/database"

func %s(dm *database.DatabaseManager) *database.Model {
	return database.NewModel(dm, database.ModelConfig{
		Table:      "%s",
		Timestamps: true,
	})
}
`, name, table)
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("Model created: %s\n", target)
}

func printCommands() {
	fmt.Println(`Velora Go Craft CLI

Available commands:
  list               Display all available commands
  serve              Start the Velora Go HTTP server (--port=8080)
  route:list         List all registered web and API routes
  migrate            Run all pending database migrations
  migrate:rollback   Rollback the last migration batch
  migrate:refresh    Rollback and re-run all migrations
  db:seed            Seed the database with starter records
  key:generate       Generate and write a 32-byte AES-256-GCM APP_KEY into .env
  make:controller    Scaffold a new controller in app/Http/Controllers
  make:model         Scaffold a new model repository in app/Models
  test               Run the Go automated test suite`)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(1)
}
