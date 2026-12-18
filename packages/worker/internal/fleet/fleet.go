package fleet

import (
	"sync"
	"time"

	"backuperrr/worker/internal/retention"
)

type Agent struct {
	ID       string
	Name     string
	Disabled bool
	MaxAge   time.Duration
}

type Fleet struct {
	mu        sync.RWMutex
	agents    map[string]Agent
	retention map[string]retention.Request
}

func New() *Fleet {
	return &Fleet{mu: sync.RWMutex{}, agents: map[string]Agent{}, retention: map[string]retention.Request{}}
}

// Update keeps agents missing from the new list.
func (f *Fleet) Update(agents []Agent, requests map[string]retention.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range agents {
		f.agents[a.Name] = a
	}
	f.retention = requests
}

func (f *Fleet) Agent(name string) (Agent, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	a, ok := f.agents[name]
	return a, ok
}

func (f *Fleet) Retention(name string) retention.Request {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.retention[name]
}
