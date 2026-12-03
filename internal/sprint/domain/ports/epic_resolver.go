package ports

import "github.com/helmedeiros/digital-asset-capitalization/internal/sprint/domain"

// EpicResolver finds the epic each issue belongs to.
type EpicResolver interface {
	// ResolveEpics returns the epic of every given issue key that has one;
	// issues without an epic are left out of the result.
	ResolveEpics(keys []string) (map[string]domain.EpicRef, error)
}
