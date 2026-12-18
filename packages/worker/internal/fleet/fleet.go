// Package fleet holds what the controller last said about its agents. The worker uses it only
// to add repos, pick stale thresholds and raise retention; losing it never deletes anything.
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

// Update merges the controller's list. Agents missing from it are kept: the worker never
// forgets a repo because the controller did.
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
