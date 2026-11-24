package service

import "sync"

// Settings reads configuration values that an admin can change at runtime.
type Settings interface{ Get(key string) string }

// cachedClient builds an API client once per distinct configuration, so a
// changed key takes effect on the next call without rebuilding on every one.
type cachedClient[T any] struct {
	mu    sync.Mutex
	key   string
	value T
	built bool
}

// get returns the client for cfgKey, or the zero value (a nil pointer) when
// enabled is false.
func (c *cachedClient[T]) get(cfgKey string, enabled bool, build func() T) T {
	var zero T
	if !enabled {
		return zero
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.built || c.key != cfgKey {
		c.value, c.key, c.built = build(), cfgKey, true
	}
	return c.value
}
