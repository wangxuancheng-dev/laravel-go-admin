package payagg

import (
	"sort"
	"strings"
	"sync"
)

var (
	mu      sync.RWMutex
	drivers = map[string]Driver{}
)

// Register adds a channel driver. Later registrations with the same name replace.
func Register(d Driver) {
	if d == nil {
		return
	}
	name := strings.TrimSpace(d.Name())
	if name == "" {
		return
	}
	mu.Lock()
	drivers[name] = d
	mu.Unlock()
}

// Named returns the driver registered under name, or nil.
func Named(name string) Driver {
	mu.RLock()
	defer mu.RUnlock()
	return drivers[strings.TrimSpace(name)]
}

// All returns registered drivers sorted by name.
func All() []Driver {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Driver, 0, len(drivers))
	for _, d := range drivers {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out
}
