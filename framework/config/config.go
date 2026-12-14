package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"sync"
)

// EnvLoader parses .env files with variable expansion into process environment.
type EnvLoader struct{}

// Load reads a .env file if it exists without overwriting existing OS env variables unless overwrite is true.
func (EnvLoader) Load(path string, overwrite bool) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = strings.Trim(val, `"'`)
		val = os.ExpandEnv(val)
		if !overwrite {
			if _, exists := os.LookupEnv(key); exists {
				continue
			}
		}
		_ = os.Setenv(key, val)
	}
	return scanner.Err()
}

// Env returns an environment variable with fallback and typed conversion.
func Env(key string, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

// EnvBool returns a boolean environment variable with fallback.
func EnvBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

// Repository stores nested configuration values accessed via dot-notation.
type Repository struct {
	mu    sync.RWMutex
	items map[string]any
}

// NewRepository creates an initialized configuration repository.
func NewRepository(initial map[string]any) *Repository {
	if initial == nil {
		initial = map[string]any{}
	}
	return &Repository{items: initial}
}

// Set assigns a nested dot-notation configuration key.
func (r *Repository) Set(key string, value any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	parts := strings.Split(key, ".")
	curr := r.items
	for i := 0; i < len(parts)-1; i++ {
		next, ok := curr[parts[i]].(map[string]any)
		if !ok {
			next = map[string]any{}
			curr[parts[i]] = next
		}
		curr = next
	}
	curr[parts[len(parts)-1]] = value
}

// Get retrieves a configuration value by dot-notation key with an optional fallback.
func (r *Repository) Get(key string, fallback ...any) any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var fb any
	if len(fallback) > 0 {
		fb = fallback[0]
	}
	if key == "" {
		return r.items
	}
	parts := strings.Split(key, ".")
	var curr any = r.items
	for _, part := range parts {
		m, ok := curr.(map[string]any)
		if !ok {
			return fb
		}
		v, exists := m[part]
		if !exists {
			return fb
		}
		curr = v
	}
	return curr
}

// GetString retrieves a string configuration value.
func (r *Repository) GetString(key string, fallback string) string {
	v := r.Get(key, fallback)
	if s, ok := v.(string); ok {
		return s
	}
	return fallback
}

// GetBool retrieves a boolean configuration value.
func (r *Repository) GetBool(key string, fallback bool) bool {
	v := r.Get(key, fallback)
	if b, ok := v.(bool); ok {
		return b
	}
	return fallback
}
