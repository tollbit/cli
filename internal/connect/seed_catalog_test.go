package connect

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tollbit/cli/internal/client/foundry"
)

func TestSeedCatalogFromSearchEmptyCache(t *testing.T) {
	dir := t.TempDir()
	err := SeedCatalogFromSearch(context.Background(), dir, []foundry.AgentFunctionItem{{
		Name:         "Convert",
		PartnerSlug:  "acme",
		FunctionSlug: "convert",
		Property:     "Example.COM",
		BaseURL:      "https://api.example.com",
	}})
	require.NoError(t, err)

	cache, err := NewPropertyCatalogCache(dir)
	require.NoError(t, err)
	loaded, ok := cache.Load("example.com")
	require.True(t, ok)
	require.False(t, loaded.IndexFresh)
	require.True(t, loaded.IndexedAt.IsZero())
	item, found := FindFunction(loaded.Catalog, "convert")
	require.True(t, found)
	require.Equal(t, "acme", item.PartnerSlug)
}

func TestSeedCatalogFromSearchMergesWithoutTouchingIndexedAt(t *testing.T) {
	dir := t.TempDir()
	cache, err := NewPropertyCatalogCache(dir)
	require.NoError(t, err)
	indexedAt := time.Now().Add(-5 * time.Minute).UTC().Truncate(time.Second)
	existing := foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		PartnerSlug:  "acme",
		FunctionSlug: "existing",
		Property:     "example.com",
	}, {
		PartnerSlug:  "acme",
		FunctionSlug: "convert",
		Name:         "Old Convert",
		Property:     "example.com",
	}}}
	require.NoError(t, cache.Save(context.Background(), "example.com", existing, indexedAt))

	err = SeedCatalogFromSearch(context.Background(), dir, []foundry.AgentFunctionItem{{
		Name:         "New Convert",
		PartnerSlug:  "acme",
		FunctionSlug: "convert",
		Property:     "example.com",
		BaseURL:      "https://api.example.com",
	}, {
		Name:         "Summarize",
		PartnerSlug:  "acme",
		FunctionSlug: "summarize",
		Property:     "example.com",
		BaseURL:      "https://api.example.com",
	}})
	require.NoError(t, err)

	loaded, ok := cache.Load("example.com")
	require.True(t, ok)
	require.WithinDuration(t, indexedAt, loaded.IndexedAt, time.Second)
	require.Len(t, loaded.Catalog.Functions, 3)
	require.Equal(t, "existing", loaded.Catalog.Functions[0].FunctionSlug)
	require.Equal(t, "Old Convert", loaded.Catalog.Functions[1].Name)
	require.Equal(t, "convert", loaded.Catalog.Functions[1].FunctionSlug)
	require.Equal(t, "summarize", loaded.Catalog.Functions[2].FunctionSlug)
}

func TestSeedCatalogFromSearchGroupsByProperty(t *testing.T) {
	dir := t.TempDir()
	err := SeedCatalogFromSearch(context.Background(), dir, []foundry.AgentFunctionItem{{
		FunctionSlug: "a",
		PartnerSlug:  "p",
		Property:     "one.example",
		BaseURL:      "https://one.example",
	}, {
		FunctionSlug: "b",
		PartnerSlug:  "p",
		Property:     "two.example",
		BaseURL:      "https://two.example",
	}, {
		FunctionSlug: "skip",
		PartnerSlug:  "p",
		Property:     "",
		BaseURL:      "https://example.com",
	}, {
		FunctionSlug: "also-skip",
		PartnerSlug:  "p",
		Property:     "notahost",
		BaseURL:      "https://example.com",
	}})
	require.NoError(t, err)

	cache, err := NewPropertyCatalogCache(dir)
	require.NoError(t, err)
	one, ok := cache.Load("one.example")
	require.True(t, ok)
	require.Len(t, one.Catalog.Functions, 1)
	require.Equal(t, "a", one.Catalog.Functions[0].FunctionSlug)
	two, ok := cache.Load("two.example")
	require.True(t, ok)
	require.Len(t, two.Catalog.Functions, 1)
	require.Equal(t, "b", two.Catalog.Functions[0].FunctionSlug)
}

func TestSeedCatalogFromSearchSkipsIncompleteItems(t *testing.T) {
	dir := t.TempDir()
	err := SeedCatalogFromSearch(context.Background(), dir, []foundry.AgentFunctionItem{{
		FunctionSlug: "no-partner",
		Property:     "example.com",
		BaseURL:      "https://api.example.com",
	}, {
		PartnerSlug: "acme",
		Property:    "example.com",
		BaseURL:     "https://api.example.com",
	}, {
		PartnerSlug:  "acme",
		FunctionSlug: "no-base",
		Property:     "example.com",
	}, {
		PartnerSlug:  "acme",
		FunctionSlug: "complete",
		Property:     "example.com",
		BaseURL:      "https://api.example.com",
	}})
	require.NoError(t, err)

	cache, err := NewPropertyCatalogCache(dir)
	require.NoError(t, err)
	loaded, ok := cache.Load("example.com")
	require.True(t, ok)
	require.Len(t, loaded.Catalog.Functions, 1)
	require.Equal(t, "complete", loaded.Catalog.Functions[0].FunctionSlug)
}

func TestSeedCatalogFromSearchNoopDoesNotRefreshUpdatedAt(t *testing.T) {
	dir := t.TempDir()
	cache, err := NewPropertyCatalogCache(dir)
	require.NoError(t, err)

	items := []foundry.AgentFunctionItem{{
		FunctionSlug: "a",
		PartnerSlug:  "p",
		Property:     "example.com",
		BaseURL:      "https://a.example",
	}, {
		FunctionSlug: "b",
		PartnerSlug:  "p",
		Property:     "example.com",
		BaseURL:      "https://b.example",
	}}
	require.NoError(t, cache.Save(context.Background(), "example.com", foundry.AgentFunctionList{Functions: items}, time.Now().Add(-2*catalogCacheTTL)))
	before := readCatalogCacheFile(t, cache, "example.com")

	require.NoError(t, SeedCatalogFromSearch(context.Background(), dir, items))
	after := readCatalogCacheFile(t, cache, "example.com")
	require.Equal(t, before.UpdatedAt, after.UpdatedAt)
	require.Equal(t, before.IndexedAt, after.IndexedAt)
	require.Len(t, after.Catalog.Functions, 2)
}

func TestSeedCatalogFromSearchPersistsNewItemIntoStaleIndexedFile(t *testing.T) {
	dir := t.TempDir()
	cache, err := NewPropertyCatalogCache(dir)
	require.NoError(t, err)
	writeCatalogCacheFile(t, cache, catalogCacheFile{
		Property:  "example.com",
		UpdatedAt: time.Now().Add(-2 * catalogCacheTTL),
		IndexedAt: time.Now().Add(-2 * catalogCacheTTL),
		Catalog: foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
			FunctionSlug: "a",
			PartnerSlug:  "p",
			Property:     "example.com",
			BaseURL:      "https://a.example",
		}}},
	})

	require.NoError(t, SeedCatalogFromSearch(context.Background(), dir, []foundry.AgentFunctionItem{{
		FunctionSlug: "new-fn",
		PartnerSlug:  "p",
		Property:     "example.com",
		BaseURL:      "https://new.example",
	}}))

	loaded, ok := cache.Load("example.com")
	require.True(t, ok)
	_, found := FindFunction(loaded.Catalog, "new-fn")
	require.True(t, found)
}

func readCatalogCacheFile(t *testing.T, cache *PropertyCatalogCache, property string) catalogCacheFile {
	t.Helper()
	raw, err := os.ReadFile(cache.path(property))
	require.NoError(t, err)
	var file catalogCacheFile
	require.NoError(t, json.Unmarshal(raw, &file))
	return file
}

func writeCatalogCacheFile(t *testing.T, cache *PropertyCatalogCache, file catalogCacheFile) {
	t.Helper()
	path := cache.path(file.Property)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	raw, err := json.Marshal(file)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o600))
}
