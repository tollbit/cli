package connect

import (
	"strings"

	"github.com/tollbit/cli/internal/client/foundry"
)

// FindFunction matches by functionSlug (preferred) or display name, case-insensitive.
func FindFunction(list foundry.AgentFunctionList, name string) (foundry.AgentFunctionItem, bool) {
	needle := strings.ToLower(strings.TrimSpace(name))
	if needle == "" {
		return foundry.AgentFunctionItem{}, false
	}
	for _, fn := range list.Functions {
		if strings.ToLower(fn.FunctionSlug) == needle || strings.ToLower(fn.Name) == needle {
			return fn, true
		}
	}
	return foundry.AgentFunctionItem{}, false
}

// MergeCatalogItems adds functions results into a combined lookup list (dedupe by partner/function slug).
func MergeCatalogItems(index, extra foundry.AgentFunctionList) foundry.AgentFunctionList {
	seen := make(map[string]struct{})
	var out []foundry.AgentFunctionItem
	add := func(items []foundry.AgentFunctionItem) {
		for _, it := range items {
			key := strings.ToLower(it.PartnerSlug + "/" + it.FunctionSlug)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, it)
		}
	}
	add(index.Functions)
	add(extra.Functions)
	hash := index.Hash
	if hash == "" {
		hash = extra.Hash
	}
	return foundry.AgentFunctionList{Hash: hash, Functions: out}
}
