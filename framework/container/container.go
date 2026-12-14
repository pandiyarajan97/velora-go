package container

import (
	"context"
	"fmt"
	"sync"
)

// Factory creates a dependency instance using the container and optional request context.
type Factory func(c *Container, ctx context.Context) (any, error)

type binding struct {
	factory   Factory
	singleton bool
	scoped    bool
}

type scopeContextKey struct{}
type resolvingContextKey struct{}

// ScopeStore holds per-request scoped instances.
type ScopeStore struct {
	mu        sync.RWMutex
	instances map[string]any
}

// WithScope attaches a fresh request scope to a context.
func WithScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, scopeContextKey{}, &ScopeStore{
		instances: map[string]any{},
	})
}

// Container is Velora's IoC dependency injection container.
type Container struct {
	mu         sync.RWMutex
	bindings   map[string]binding
	instances  map[string]any
	aliases    map[string]string
	tags       map[string][]string
	contextual map[string]map[string]Factory
	extenders  map[string][]func(any, *Container) any
}

// New creates a new IoC Container.
func New() *Container {
	return &Container{
		bindings:   map[string]binding{},
		instances:  map[string]any{},
		aliases:    map[string]string{},
		tags:       map[string][]string{},
		contextual: map[string]map[string]Factory{},
		extenders:  map[string][]func(any, *Container) any{},
	}
}

// Bind registers a transient binding.
func (c *Container) Bind(abstract string, factory Factory) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bindings[abstract] = binding{factory: factory}
}

// Singleton registers a shared singleton binding.
func (c *Container) Singleton(abstract string, factory Factory) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bindings[abstract] = binding{factory: factory, singleton: true}
}

// Scoped registers a per-request scoped binding.
func (c *Container) Scoped(abstract string, factory Factory) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bindings[abstract] = binding{factory: factory, scoped: true}
}

// Instance registers an already constructed singleton instance.
func (c *Container) Instance(abstract string, inst any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.instances[abstract] = inst
}

// Alias maps an alias name to a canonical abstract key.
func (c *Container) Alias(abstract, alias string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.aliases[alias] = abstract
}

// Tag groups multiple bindings under a shared tag name.
func (c *Container) Tag(abstracts []string, tag string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tags[tag] = append(c.tags[tag], abstracts...)
}

// Tagged resolves all bindings registered under a tag.
func (c *Container) Tagged(tag string, ctx context.Context) ([]any, error) {
	c.mu.RLock()
	list := append([]string(nil), c.tags[tag]...)
	c.mu.RUnlock()
	out := make([]any, 0, len(list))
	for _, abstract := range list {
		v, err := c.MakeCtx(ctx, abstract)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Extend decorates an existing binding whenever it is resolved.
func (c *Container) Extend(abstract string, fn func(any, *Container) any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.extenders[abstract] = append(c.extenders[abstract], fn)
	if inst, ok := c.instances[abstract]; ok {
		c.instances[abstract] = fn(inst, c)
	}
}

// ContextualBuilder provides a fluent API for contextual binding.
type ContextualBuilder struct {
	c        *Container
	consumer string
	needs    string
}

// When begins a contextual binding for a consumer key.
func (c *Container) When(consumer string) *ContextualBuilder {
	return &ContextualBuilder{c: c, consumer: consumer}
}

// Needs sets the dependency abstract needed by the consumer.
func (b *ContextualBuilder) Needs(abstract string) *ContextualBuilder {
	b.needs = abstract
	return b
}

// Give assigns the contextual factory for the consumer and dependency.
func (b *ContextualBuilder) Give(factory Factory) {
	b.c.mu.Lock()
	defer b.c.mu.Unlock()
	if b.c.contextual[b.consumer] == nil {
		b.c.contextual[b.consumer] = map[string]Factory{}
	}
	b.c.contextual[b.consumer][b.needs] = factory
}

// MakeFor resolves a dependency considering contextual bindings for a consumer.
func (c *Container) MakeFor(ctx context.Context, consumer, abstract string) (any, error) {
	c.mu.RLock()
	if cm, ok := c.contextual[consumer]; ok {
		if f, exists := cm[abstract]; exists {
			c.mu.RUnlock()
			return f(c, ctx)
		}
	}
	c.mu.RUnlock()
	return c.MakeCtx(ctx, abstract)
}

// Make resolves a binding using background context.
func (c *Container) Make(abstract string) (any, error) {
	return c.MakeCtx(context.Background(), abstract)
}

// MustMake resolves a binding or panics on error.
func (c *Container) MustMake(abstract string) any {
	v, err := c.Make(abstract)
	if err != nil {
		panic(err)
	}
	return v
}

// MakeCtx resolves a binding within a given context (supporting scoped instances).
func (c *Container) MakeCtx(ctx context.Context, abstract string) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.RLock()
	if target, ok := c.aliases[abstract]; ok {
		abstract = target
	}
	if inst, ok := c.instances[abstract]; ok {
		c.mu.RUnlock()
		return inst, nil
	}
	b, exists := c.bindings[abstract]
	if !exists {
		c.mu.RUnlock()
		return nil, fmt.Errorf("container: binding %q not found", abstract)
	}
	if b.scoped {
		if scope, ok := ctx.Value(scopeContextKey{}).(*ScopeStore); ok {
			scope.mu.RLock()
			if inst, ok := scope.instances[abstract]; ok {
				scope.mu.RUnlock()
				c.mu.RUnlock()
				return inst, nil
			}
			scope.mu.RUnlock()
		}
	}
	resolving, _ := ctx.Value(resolvingContextKey{}).(map[string]bool)
	if resolving[abstract] {
		c.mu.RUnlock()
		return nil, fmt.Errorf("container: circular dependency detected while resolving %q", abstract)
	}
	c.mu.RUnlock()

	nextResolving := map[string]bool{abstract: true}
	for k, v := range resolving {
		nextResolving[k] = v
	}
	nextCtx := context.WithValue(ctx, resolvingContextKey{}, nextResolving)

	inst, err := b.factory(c, nextCtx)

	c.mu.RLock()
	extenders := append([]func(any, *Container) any(nil), c.extenders[abstract]...)
	c.mu.RUnlock()

	if err != nil {
		return nil, err
	}
	for _, ext := range extenders {
		inst = ext(inst, c)
	}

	if b.singleton {
		c.mu.Lock()
		c.instances[abstract] = inst
		c.mu.Unlock()
	} else if b.scoped {
		if scope, ok := ctx.Value(scopeContextKey{}).(*ScopeStore); ok {
			scope.mu.Lock()
			scope.instances[abstract] = inst
			scope.mu.Unlock()
		}
	}
	return inst, nil
}
