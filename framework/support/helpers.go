package support

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

var nonAlnumRegex = regexp.MustCompile(`[^a-z0-9]+`)

// Str provides Laravel-inspired string utilities.
var Str = struct {
	Slug   func(string) string
	Random func(int) string
	UUID   func() string
	Snake  func(string) string
	Camel  func(string) string
	Contains func(string, string) bool
}{
	Slug: func(s string) string {
		lower := strings.ToLower(strings.TrimSpace(s))
		slug := nonAlnumRegex.ReplaceAllString(lower, "-")
		return strings.Trim(slug, "-")
	},
	Random: func(length int) string {
		if length <= 0 {
			return ""
		}
		b := make([]byte, (length+1)/2)
		_, _ = rand.Read(b)
		return hex.EncodeToString(b)[:length]
	},
	UUID: func() string {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	},
	Snake: func(s string) string {
		var out []rune
		for i, r := range s {
			if unicode.IsUpper(r) && i > 0 {
				out = append(out, '_')
			}
			out = append(out, unicode.ToLower(r))
		}
		return string(out)
	},
	Camel: func(s string) string {
		parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
		if len(parts) == 0 {
			return ""
		}
		out := strings.ToLower(parts[0])
		for _, p := range parts[1:] {
			if len(p) > 0 {
				out += strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
			}
		}
		return out
	},
	Contains: strings.Contains,
}

// Collection wraps a slice with fluent functional helpers.
type Collection[T any] struct {
	items []T
}

// Collect creates a new Collection from a slice.
func Collect[T any](items []T) *Collection[T] {
	copied := make([]T, len(items))
	copy(copied, items)
	return &Collection[T]{items: copied}
}

// All returns the underlying slice.
func (c *Collection[T]) All() []T {
	return c.items
}

// Count returns the number of elements.
func (c *Collection[T]) Count() int {
	return len(c.items)
}

// Filter keeps elements matching predicate.
func (c *Collection[T]) Filter(fn func(T) bool) *Collection[T] {
	var out []T
	for _, item := range c.items {
		if fn(item) {
			out = append(out, item)
		}
	}
	return &Collection[T]{items: out}
}

// First returns the first element or zero value and false if empty.
func (c *Collection[T]) First() (T, bool) {
	var zero T
	if len(c.items) == 0 {
		return zero, false
	}
	return c.items[0], true
}

// Map transforms a Collection[T] into a Collection[R].
func Map[T any, R any](c *Collection[T], fn func(T) R) *Collection[R] {
	out := make([]R, len(c.items))
	for i, item := range c.items {
		out[i] = fn(item)
	}
	return &Collection[R]{items: out}
}

// DataGet resolves a dot-separated key from nested map[string]any structures.
func DataGet(data map[string]any, path string, fallback any) any {
	if data == nil || path == "" {
		return fallback
	}
	parts := strings.Split(path, ".")
	var curr any = data
	for _, part := range parts {
		m, ok := curr.(map[string]any)
		if !ok {
			return fallback
		}
		val, exists := m[part]
		if !exists {
			return fallback
		}
		curr = val
	}
	return curr
}
