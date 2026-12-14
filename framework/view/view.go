package view

import (
	"bytes"
	"html/template"
	"path/filepath"
)

// ViewResponse wraps a rendered HTML template response.
type ViewResponse struct {
	HTML string
}

// ViewFactory renders HTML templates from resources/views.
type ViewFactory struct {
	viewsDir string
}

// NewFactory creates a ViewFactory pointing to a templates directory.
func NewFactory(viewsDir string) *ViewFactory {
	return &ViewFactory{viewsDir: viewsDir}
}

// Make parses and renders a named template (e.g. "welcome" -> "welcome.vel.html").
func (vf *ViewFactory) Make(name string, data any) (*ViewResponse, error) {
	file := filepath.Join(vf.viewsDir, name+".vel.html")
	tpl, err := template.ParseFiles(file)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return &ViewResponse{HTML: buf.String()}, nil
}
