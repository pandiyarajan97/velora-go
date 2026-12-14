package Controllers

import (
	"fmt"
	"net/http"

	"velora-go/app/Models"
	"velora-go/framework/database"
	"velora-go/framework/foundation"
	vhttp "velora-go/framework/http"
)

// AuthController handles registration, login, token inspection, and logout.
type AuthController struct {
	app *foundation.Application
}

// NewAuthController constructs an AuthController.
func NewAuthController(app *foundation.Application) *AuthController {
	return &AuthController{app: app}
}

func (c *AuthController) Register(req *vhttp.Request) (*vhttp.Response, error) {
	data, err := req.Validate(map[string]string{
		"name":     "required|string|min:2|max:100",
		"email":    "required|email|unique:users,email",
		"password": "required|string|min:6|confirmed",
	})
	if err != nil {
		return nil, err
	}

	users := Models.User(c.app.DB())
	user, err := users.Create(database.Row{
		"name":     data["name"],
		"email":    data["email"],
		"password": c.app.Hash().Make(fmt.Sprint(data["password"])),
		"role":     "member",
	})
	if err != nil {
		return nil, err
	}
	token, err := c.app.Auth().IssueToken(user, "api-token")
	if err != nil {
		return nil, err
	}
	return vhttp.JSON(map[string]any{
		"user":  users.Sanitize(user),
		"token": token,
	}, http.StatusCreated), nil
}

func (c *AuthController) Login(req *vhttp.Request) (*vhttp.Response, error) {
	data, err := req.Validate(map[string]string{
		"email":    "required|email",
		"password": "required|string",
	})
	if err != nil {
		return nil, err
	}
	user, ok := c.app.Auth().Attempt(fmt.Sprint(data["email"]), fmt.Sprint(data["password"]))
	if !ok {
		return vhttp.JSON(map[string]any{"message": "Invalid credentials."}, http.StatusUnauthorized), nil
	}
	token, err := c.app.Auth().IssueToken(user, "api-token")
	if err != nil {
		return nil, err
	}
	return vhttp.JSON(map[string]any{
		"user":  Models.User(c.app.DB()).Sanitize(user),
		"token": token,
	}), nil
}

func (c *AuthController) Me(req *vhttp.Request) (*vhttp.Response, error) {
	return vhttp.JSON(map[string]any{
		"user": Models.User(c.app.DB()).Sanitize(req.User()),
	}), nil
}

func (c *AuthController) Logout(req *vhttp.Request) (*vhttp.Response, error) {
	_ = c.app.Auth().RevokeToken(req.Token())
	return vhttp.JSON(map[string]any{"message": "Logged out."}), nil
}
