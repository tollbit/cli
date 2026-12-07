package connect

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/statefile"
)

const catalogCacheTTL = 30 * time.Minute

type (
	catalogCacheFile struct {
		Property  string                    `json:"property"`
		UpdatedAt time.Time                 `json:"updatedAt"`
		IndexedAt time.Time                 `json:"indexedAt"`
		Catalog   foundry.AgentFunctionList `json:"catalog"`
	}

	CatalogCacheLoad struct {
		Catalog    foundry.AgentFunctionList
		IndexedAt  time.Time
		IndexFresh bool
	}

	// PropertyCatalogCache persists merged function catalogs per property on disk.
	PropertyCatalogCache struct {
		dir string
	}
)

func NewPropertyCatalogCache(base string) (*PropertyCatalogCache, error) {
	return &PropertyCatalogCache{dir: filepath.Join(base, "connect-catalog")}, nil
}

func (c *PropertyCatalogCache) Load(property string) (CatalogCacheLoad, bool) {
	if c == nil {
		return CatalogCacheLoad{}, false
	}
	path := c.path(property)
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return CatalogCacheLoad{}, false
	}
	if err != nil {
		return CatalogCacheLoad{}, false
	}
	var file catalogCacheFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return CatalogCacheLoad{}, false
	}
	if !strings.EqualFold(strings.TrimSpace(file.Property), strings.TrimSpace(property)) {
		return CatalogCacheLoad{}, false
	}
	if file.IndexedAt.IsZero() {
		if time.Since(file.UpdatedAt) > catalogCacheTTL {
			_ = os.Remove(path)
			return CatalogCacheLoad{}, false
		}
		return CatalogCacheLoad{Catalog: file.Catalog, IndexedAt: file.IndexedAt, IndexFresh: false}, true
	}
	indexFresh := time.Since(file.IndexedAt) <= catalogCacheTTL
	catalog := file.Catalog
	// Index and file both past TTL: drop entries so a refresh cannot revive delisted functions.
	if !indexFresh && time.Since(file.UpdatedAt) > catalogCacheTTL {
		catalog = foundry.AgentFunctionList{}
	}
	return CatalogCacheLoad{
		Catalog:    catalog,
		IndexedAt:  file.IndexedAt,
		IndexFresh: indexFresh,
	}, true
}

func (c *PropertyCatalogCache) Save(ctx context.Context, property string, catalog foundry.AgentFunctionList, indexedAt time.Time) error {
	if c == nil {
		return nil
	}
	file := catalogCacheFile{
		Property:  property,
		UpdatedAt: time.Now(),
		IndexedAt: indexedAt,
		Catalog:   catalog,
	}
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return statefile.WriteAtomic(ctx, c.path(property), raw)
}

func (c *PropertyCatalogCache) path(property string) string {
	return filepath.Join(c.dir, catalogCacheFilename(property))
}

func catalogCacheFilename(property string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(property) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	name := b.String()
	if name == "" {
		name = "property"
	}
	return name + ".json"
}
