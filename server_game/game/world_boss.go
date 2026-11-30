package game

import (
	"sync"
	"time"
)

// DefaultWorldBossMapID is the World Boss arena map ID ("Cứ Địa Lunar").
const DefaultWorldBossMapID uint32 = 40002

// WorldBossState tracks availability, configuration, and cooldown state for World Boss entry (msg 350).
type WorldBossState struct {
	mu        sync.RWMutex
	active    bool
	bossHP    int32
	maxHP     int32
	mapID     uint32
	startedAt time.Time
	cooldownS int // seconds between rounds
}

var globalWorldBossState = &WorldBossState{
	active:    true, // always active for single-player testing
	bossHP:    100000,
	maxHP:     100000,
	mapID:     DefaultWorldBossMapID,
	startedAt: time.Now(),
	cooldownS: 60,
}

// GetWorldBossState returns the shared World Boss availability and configuration state.
func GetWorldBossState() *WorldBossState { return globalWorldBossState }

// IsActive reports whether World Boss entry is currently open.
func (w *WorldBossState) IsActive() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.active
}

// SetActive updates whether World Boss entry is open.
func (w *WorldBossState) SetActive(active bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.active = active
	if active {
		w.startedAt = time.Now()
	}
}

// MapID returns the configured World Boss map ID.
func (w *WorldBossState) MapID() uint32 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.mapID
}

// BossHP returns the configured World Boss HP.
func (w *WorldBossState) BossHP() int32 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.bossHP
}

// MaxHP returns the configured World Boss maximum HP.
func (w *WorldBossState) MaxHP() int32 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.maxHP
}

// CooldownSeconds returns the cooldown between World Boss rounds in seconds.
func (w *WorldBossState) CooldownSeconds() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.cooldownS
}
