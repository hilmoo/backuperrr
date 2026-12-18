package board

import (
	"slices"
	"strings"
	"sync"
)

type Kind string

const (
	RepoStale            Kind = "repo_stale"
	SnapshotDateMismatch Kind = "snapshot_date_mismatch"
	PruneFailed          Kind = "prune_failed"
	CheckFailed          Kind = "check_failed"
	CopyFailed           Kind = "copy_failed"
)

type Alert struct {
	Repo    string
	Kind    Kind
	Message string
	Open    bool
}

type key struct {
	repo string
	kind Kind
}

type Board struct {
	mu      sync.Mutex
	pending map[key]Alert
}

func New() *Board {
	return &Board{mu: sync.Mutex{}, pending: map[key]Alert{}}
}

func (b *Board) Open(repo string, kind Kind, message string) {
	b.set(Alert{Repo: repo, Kind: kind, Message: message, Open: true})
}

func (b *Board) Close(repo string, kind Kind) {
	b.set(Alert{Repo: repo, Kind: kind, Message: "resolved", Open: false})
}

func (b *Board) set(a Alert) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending[key{repo: a.Repo, kind: a.Kind}] = a
}

func (b *Board) Pending() []Alert {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Alert, 0, len(b.pending))
	for _, a := range b.pending {
		out = append(out, a)
	}
	slices.SortFunc(out, func(x, y Alert) int {
		if c := strings.Compare(x.Repo, y.Repo); c != 0 {
			return c
		}
		return strings.Compare(string(x.Kind), string(y.Kind))
	})
	return out
}

// Sent keeps an alert that changed since Pending returned it.
func (b *Board) Sent(alerts []Alert) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, a := range alerts {
		k := key{repo: a.Repo, kind: a.Kind}
		if b.pending[k] == a {
			delete(b.pending, k)
		}
	}
}
