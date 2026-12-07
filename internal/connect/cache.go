package connect

import (
	"sync"
	"time"
)

const specCacheTTL = 24 * time.Hour

type (
	// parsedSpec is what a call needs from a function's OpenAPI document.
	parsedSpec struct {
		version     string
		serverURL   string
		commands    []Command
		docGuidance string
	}

	specCacheEntry struct {
		spec      parsedSpec
		fetchedAt time.Time
	}

	SpecCache struct {
		mu    sync.Mutex
		byKey map[string]specCacheEntry
	}
)

func NewSpecCache() *SpecCache {
	return &SpecCache{byKey: make(map[string]specCacheEntry)}
}

func specCacheKey(partnerSlug, functionSlug string) string {
	return partnerSlug + "/" + functionSlug
}

func (c *SpecCache) get(partnerSlug, functionSlug string) (parsedSpec, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.byKey[specCacheKey(partnerSlug, functionSlug)]
	if !ok || time.Since(e.fetchedAt) > specCacheTTL {
		return parsedSpec{}, false
	}
	return e.spec, true
}

func (c *SpecCache) set(partnerSlug, functionSlug string, spec parsedSpec) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.byKey[specCacheKey(partnerSlug, functionSlug)] = specCacheEntry{spec: spec, fetchedAt: time.Now()}
}

func (c *SpecCache) Invalidate(partnerSlug, functionSlug string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.byKey, specCacheKey(partnerSlug, functionSlug))
}
