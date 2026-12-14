package tests

import (
	"context"
	"strings"
	"testing"

	"velora-go/framework/container"
	"velora-go/framework/support"
)

func TestContainerBindingsScopedCircularAndContextual(t *testing.T) {
	c := container.New()

	// Transient
	c.Bind("rand", func(_ *container.Container, _ context.Context) (any, error) {
		return support.Str.UUID(), nil
	})
	a, _ := c.Make("rand")
	b, _ := c.Make("rand")
	if a == b {
		t.Fatalf("expected transient binding to return distinct values")
	}

	// Singleton + Extend
	c.Singleton("counter", func(_ *container.Container, _ context.Context) (any, error) {
		return "v1", nil
	})
	c.Extend("counter", func(v any, _ *container.Container) any {
		return v.(string) + "-ext"
	})
	s1, _ := c.Make("counter")
	s2, _ := c.Make("counter")
	if s1 != "v1-ext" || s1 != s2 {
		t.Fatalf("expected extended singleton 'v1-ext', got %v and %v", s1, s2)
	}

	// Scoped isolation
	c.Scoped("trace", func(_ *container.Container, _ context.Context) (any, error) {
		return support.Str.UUID(), nil
	})
	ctx1 := container.WithScope(context.Background())
	ctx2 := container.WithScope(context.Background())
	t1a, _ := c.MakeCtx(ctx1, "trace")
	t1b, _ := c.MakeCtx(ctx1, "trace")
	t2a, _ := c.MakeCtx(ctx2, "trace")
	if t1a != t1b {
		t.Fatalf("expected same scoped value within same context")
	}
	if t1a == t2a {
		t.Fatalf("expected distinct scoped values across contexts")
	}

	// Contextual + Tagging
	c.When("Reports").Needs("disk").Give(func(_ *container.Container, _ context.Context) (any, error) { return "s3", nil })
	c.When("Backups").Needs("disk").Give(func(_ *container.Container, _ context.Context) (any, error) { return "local", nil })
	if d, _ := c.MakeFor(context.Background(), "Reports", "disk"); d != "s3" {
		t.Fatalf("expected s3, got %v", d)
	}
	if d, _ := c.MakeFor(context.Background(), "Backups", "disk"); d != "local" {
		t.Fatalf("expected local, got %v", d)
	}

	c.Tag([]string{"counter", "rand"}, "all")
	tagged, err := c.Tagged("all", context.Background())
	if err != nil || len(tagged) != 2 {
		t.Fatalf("expected 2 tagged resolutions, got %d (%v)", len(tagged), err)
	}

	// Circular detection
	c.Bind("a", func(c *container.Container, ctx context.Context) (any, error) { return c.MakeCtx(ctx, "b") })
	c.Bind("b", func(c *container.Container, ctx context.Context) (any, error) { return c.MakeCtx(ctx, "a") })
	if _, err := c.Make("a"); err == nil || !strings.Contains(err.Error(), "circular") {
		t.Fatalf("expected circular dependency error, got %v", err)
	}
}
