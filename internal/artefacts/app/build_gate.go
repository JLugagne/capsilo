package app

import (
	"sync"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type userBuilds struct {
	mu      sync.Mutex
	running map[domain.UserID]struct{}
}

func (u *userBuilds) acquire(id domain.UserID) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, busy := u.running[id]; busy {
		return false
	}
	u.running[id] = struct{}{}
	return true
}

func (u *userBuilds) release(id domain.UserID) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.running, id)
}
