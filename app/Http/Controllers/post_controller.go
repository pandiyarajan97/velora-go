package Controllers

import (
	"fmt"
	"net/http"
	"strings"

	"velora-go/app/Http/Requests"
	"velora-go/app/Http/Resources"
	"velora-go/app/Models"
	"velora-go/framework/database"
	"velora-go/framework/foundation"
	vhttp "velora-go/framework/http"
	"velora-go/framework/support"
)

// PostController handles RESTful CRUD operations for posts.
type PostController struct {
	app *foundation.Application
}

// NewPostController constructs a PostController.
func NewPostController(app *foundation.Application) *PostController {
	return &PostController{app: app}
}

func (c *PostController) Index(req *vhttp.Request) (*vhttp.Response, error) {
	page := req.QueryInt("page", 1)
	posts := Models.Post(c.app.DB())
	paginated, err := posts.Query().Where("published", true).Latest("id").Paginate(10, page)
	if err != nil {
		return nil, err
	}
	return vhttp.JSON(vhttp.JsonResourceCollection(paginated, Resources.PostResource)), nil
}

func (c *PostController) StoreHandler() vhttp.HandlerFunc {
	return vhttp.WithFormRequest(Requests.StorePostRequest(), func(req *vhttp.Request, data map[string]any) (*vhttp.Response, error) {
		published := true
		if v, ok := data["published"].(bool); ok {
			published = v
		}
		title := fmt.Sprint(data["title"])
		post, err := Models.Post(c.app.DB()).Create(database.Row{
			"user_id":   req.User()["id"],
			"title":     title,
			"slug":      support.Str.Slug(title) + "-" + strings.ToLower(support.Str.Random(5)),
			"body":      data["body"],
			"published": published,
		})
		if err != nil {
			return nil, err
		}
		return vhttp.JSON(map[string]any{"data": Resources.PostResource(post)}, http.StatusCreated), nil
	})
}

func (c *PostController) Store(req *vhttp.Request) (*vhttp.Response, error) {
	return c.StoreHandler()(req)
}

func (c *PostController) Show(req *vhttp.Request) (*vhttp.Response, error) {
	post, ok := req.BoundModels["post"].(database.Row)
	if !ok {
		var err error
		post, err = Models.Post(c.app.DB()).FindOrFail(req.Param("post"))
		if err != nil {
			return nil, err
		}
	}
	return vhttp.JSON(map[string]any{"data": Resources.PostResource(post)}), nil
}

func (c *PostController) Update(req *vhttp.Request) (*vhttp.Response, error) {
	post, ok := req.BoundModels["post"].(database.Row)
	if !ok {
		var err error
		post, err = Models.Post(c.app.DB()).FindOrFail(req.Param("post"))
		if err != nil {
			return nil, err
		}
	}
	if !c.app.Gate().Allows(req.User(), "update", "post", post) {
		return nil, vhttp.Abort(http.StatusForbidden, "This action is unauthorized.")
	}
	data, err := req.Validate(map[string]string{
		"title":     "sometimes|string|min:3|max:150",
		"body":      "sometimes|string|min:10",
		"published": "sometimes|boolean",
	})
	if err != nil {
		return nil, err
	}
	updated, err := Models.Post(c.app.DB()).UpdateByID(post["id"], data)
	if err != nil {
		return nil, err
	}
	return vhttp.JSON(map[string]any{"data": Resources.PostResource(updated)}), nil
}

func (c *PostController) Destroy(req *vhttp.Request) (*vhttp.Response, error) {
	post, ok := req.BoundModels["post"].(database.Row)
	if !ok {
		var err error
		post, err = Models.Post(c.app.DB()).FindOrFail(req.Param("post"))
		if err != nil {
			return nil, err
		}
	}
	if !c.app.Gate().Allows(req.User(), "delete", "post", post) {
		return nil, vhttp.Abort(http.StatusForbidden, "This action is unauthorized.")
	}
	if err := Models.Post(c.app.DB()).Delete(post["id"]); err != nil {
		return nil, err
	}
	return vhttp.Text("", http.StatusNoContent), nil
}
