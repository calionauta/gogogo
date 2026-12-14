package rbac

import (
	"maps"
	"sync"
)

var (
	publicWriteMu       sync.RWMutex
	publicWriteRegistry = map[string]string{}
)

// RegisterPublicWrite opts a mutating route pattern out of the anonymous-write
// check in TestNoMutatingRouteIsAnonymous. Every entry requires a non-empty
// review reason explaining how anonymous abuse is mitigated (for example,
// signed guest cookie + per-guest rate limits + explicit anonymous policy).
func RegisterPublicWrite(pattern, reason string) {
	if pattern == "" {
		panic("rbac: RegisterPublicWrite with empty pattern")
	}
	if reason == "" {
		panic("rbac: RegisterPublicWrite requires a non-empty reason")
	}
	publicWriteMu.Lock()
	publicWriteRegistry[pattern] = reason
	publicWriteMu.Unlock()
}

// PublicWrites returns a copy of all explicitly registered public-write route
// patterns mapped to their review reasons.
func PublicWrites() map[string]string {
	publicWriteMu.RLock()
	defer publicWriteMu.RUnlock()
	out := make(map[string]string, len(publicWriteRegistry))
	maps.Copy(out, publicWriteRegistry)
	return out
}
