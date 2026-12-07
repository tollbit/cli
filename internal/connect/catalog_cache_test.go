package connect

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tollbit/cli/internal/client/foundry"
)

func TestPropertyCatalogCacheSaveLoad(t *testing.T) {
	dir := t.TempDir()

	cache, err := NewPropertyCatalogCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	catalog := foundry.AgentFunctionList{
		Functions: []foundry.AgentFunctionItem{{
			FunctionSlug: "tool",
			Description:  "Does things",
		}},
	}
	indexedAt := time.Now().Add(-time.Minute)
	if err := cache.Save(context.Background(), "example.com", catalog, indexedAt); err != nil {
		t.Fatal(err)
	}
	got, ok := cache.Load("example.com")
	if !ok {
		t.Fatal("expected cache hit")
	}
	if len(got.Catalog.Functions) != 1 || got.Catalog.Functions[0].FunctionSlug != "tool" {
		t.Fatalf("got %#v", got.Catalog.Functions)
	}
	if !got.IndexFresh {
		t.Fatal("expected index fresh")
	}
	if got.IndexedAt.IsZero() {
		t.Fatal("expected IndexedAt preserved")
	}
	entries, err := os.ReadDir(cache.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "example.com.json" {
		t.Fatalf("expected only example.com.json after Save, got %#v", names(entries))
	}
}

func names(entries []os.DirEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name()
	}
	return out
}

func TestPropertyCatalogCacheExpiresWithoutIndexedAt(t *testing.T) {
	dir := t.TempDir()

	cache, err := NewPropertyCatalogCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := cache.path("example.com")
	stale := catalogCacheFile{
		Property:  "example.com",
		UpdatedAt: time.Now().Add(-2 * catalogCacheTTL),
		Catalog: foundry.AgentFunctionList{
			Functions: []foundry.AgentFunctionItem{{FunctionSlug: "old"}},
		},
	}
	raw, err := json.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Load("example.com"); ok {
		t.Fatal("expected expired cache miss")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expected stale cache file removed")
	}
}

func TestPropertyCatalogCacheStaleIndexKeepsEntries(t *testing.T) {
	dir := t.TempDir()

	cache, err := NewPropertyCatalogCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	catalog := foundry.AgentFunctionList{
		Functions: []foundry.AgentFunctionItem{{FunctionSlug: "seeded"}},
	}
	// Save refreshes UpdatedAt; stale IndexedAt alone must not drop recent seeds.
	if err := cache.Save(context.Background(), "example.com", catalog, time.Now().Add(-2*catalogCacheTTL)); err != nil {
		t.Fatal(err)
	}
	got, ok := cache.Load("example.com")
	if !ok {
		t.Fatal("expected cache hit with stale index")
	}
	if got.IndexFresh {
		t.Fatal("expected index not fresh")
	}
	if len(got.Catalog.Functions) != 1 || got.Catalog.Functions[0].FunctionSlug != "seeded" {
		t.Fatalf("got %#v", got.Catalog.Functions)
	}
}

func TestPropertyCatalogCacheStaleIndexAndUpdatedAtDiscardsEntries(t *testing.T) {
	dir := t.TempDir()

	cache, err := NewPropertyCatalogCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := cache.path("example.com")
	stale := catalogCacheFile{
		Property:  "example.com",
		UpdatedAt: time.Now().Add(-2 * catalogCacheTTL),
		IndexedAt: time.Now().Add(-2 * catalogCacheTTL),
		Catalog: foundry.AgentFunctionList{
			Functions: []foundry.AgentFunctionItem{
				{FunctionSlug: "a"},
				{FunctionSlug: "b"},
			},
		},
	}
	raw, err := json.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok := cache.Load("example.com")
	if !ok {
		t.Fatal("expected cache hit")
	}
	if got.IndexFresh {
		t.Fatal("expected index not fresh")
	}
	if len(got.Catalog.Functions) != 0 {
		t.Fatalf("expected entries discarded when index and UpdatedAt are stale, got %#v", got.Catalog.Functions)
	}
}
