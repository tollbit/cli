package connect

import (
	"context"
	"strings"

	"github.com/tollbit/cli/internal/client/foundry"
)

// SeedCatalogFromSearch writes search-result functions into the per-property
// catalog cache without changing IndexedAt. Incomplete items (missing partner
// slug, function slug, or base URL) are skipped so connect can still fall back
// to ListFunctions for a full item.
func SeedCatalogFromSearch(ctx context.Context, baseDir string, functions []foundry.AgentFunctionItem) error {
	if len(functions) == 0 {
		return nil
	}
	byProperty := make(map[string][]foundry.AgentFunctionItem)
	for _, fn := range functions {
		if !seedableCatalogItem(fn) {
			continue
		}
		property, err := foundry.ParsePropertyHost(fn.Property)
		if err != nil {
			continue
		}
		byProperty[property] = append(byProperty[property], fn)
	}
	if len(byProperty) == 0 {
		return nil
	}
	cache, err := NewPropertyCatalogCache(baseDir)
	if err != nil {
		return err
	}
	for property, items := range byProperty {
		loaded, _ := cache.Load(property)
		merged := MergeCatalogItems(loaded.Catalog, foundry.AgentFunctionList{Functions: items})
		if len(merged.Functions) == len(loaded.Catalog.Functions) {
			continue
		}
		if err := cache.Save(ctx, property, merged, loaded.IndexedAt); err != nil {
			return err
		}
	}
	return nil
}

func seedableCatalogItem(fn foundry.AgentFunctionItem) bool {
	return strings.TrimSpace(fn.PartnerSlug) != "" &&
		strings.TrimSpace(fn.FunctionSlug) != "" &&
		strings.TrimSpace(fn.BaseURL) != ""
}
