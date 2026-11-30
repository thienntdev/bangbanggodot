package game

// PveMechanicEvent represents a mechanic event to send to the client.
type PveMechanicEvent struct {
	Type   string
	Value  int
	CharID uint32
}

// PveMechanicHandler processes special chapter mechanics during PvE battles.
type PveMechanicHandler struct {
	Mechanics ChapterMechanic
	MapID     uint32
	Chapter   uint8
	// State
	HostagesRescued int
	DoorsOpened     map[int]bool
	BridgeTriggered bool
	GunsClaimedBy   map[uint32]bool // charID -> claimed
	EscortProgress  float64         // 0.0 - 1.0
	BombsDefused    int
}

// NewPveMechanicHandler initializes a PvE special mechanic handler from the chapter config.
func NewPveMechanicHandler(mapID uint32, chapter uint8) *PveMechanicHandler {
	cfg := GetPveChapterConfig(chapter)
	return &PveMechanicHandler{
		Mechanics:     cfg.Mechanics,
		MapID:         mapID,
		Chapter:       chapter,
		DoorsOpened:   make(map[int]bool),
		GunsClaimedBy: make(map[uint32]bool),
	}
}

// HasMechanic checks if a specific mechanic is active.
func (h *PveMechanicHandler) HasMechanic(m ChapterMechanic) bool {
	if h == nil {
		return false
	}
	return h.Mechanics&m != 0
}

// OnZoneTrigger handles a player entering a trigger zone.
func (h *PveMechanicHandler) OnZoneTrigger(charID uint32, zoneID int) []PveMechanicEvent {
	if h == nil {
		return nil
	}
	var events []PveMechanicEvent
	if h.HasMechanic(MechanicHostages) {
		if zoneID >= 1 && zoneID <= 3 && h.HostagesRescued < 3 {
			h.HostagesRescued++
			events = append(events, PveMechanicEvent{Type: "hostage_rescued", Value: h.HostagesRescued})
		}
	}
	if h.HasMechanic(MechanicBridge) {
		if zoneID == 10 && !h.BridgeTriggered {
			h.BridgeTriggered = true
			events = append(events, PveMechanicEvent{Type: "bridge_activated"})
		}
	}
	if h.HasMechanic(MechanicDoors) {
		if h.DoorsOpened == nil {
			h.DoorsOpened = make(map[int]bool)
		}
		if !h.DoorsOpened[zoneID] {
			h.DoorsOpened[zoneID] = true
			events = append(events, PveMechanicEvent{Type: "door_opened", Value: zoneID})
		}
	}
	if h.HasMechanic(MechanicGunClaim) {
		if h.GunsClaimedBy == nil {
			h.GunsClaimedBy = make(map[uint32]bool)
		}
		if zoneID >= 20 && zoneID <= 25 && !h.GunsClaimedBy[charID] {
			h.GunsClaimedBy[charID] = true
			events = append(events, PveMechanicEvent{Type: "gun_claimed", CharID: charID})
		}
	}
	return events
}

// OnEscortTick updates escort progress.
func (h *PveMechanicHandler) OnEscortTick(deltaMS int64, enemiesNearby int) []PveMechanicEvent {
	if h == nil || !h.HasMechanic(MechanicEscort) || h.EscortProgress >= 1.0 || deltaMS <= 0 {
		return nil
	}
	speed := 0.001 // progress per ms when no enemies
	if enemiesNearby > 0 {
		speed = 0 // escort stops when enemies nearby
	}
	h.EscortProgress += speed * float64(deltaMS)
	if h.EscortProgress >= 1.0 {
		h.EscortProgress = 1.0
		return []PveMechanicEvent{{Type: "escort_complete"}}
	}
	return nil
}

// OnBombInteract handles bomb puzzle interactions.
func (h *PveMechanicHandler) OnBombInteract(charID uint32, bombID int) []PveMechanicEvent {
	if h == nil || !h.HasMechanic(MechanicBombPuzzle) {
		return nil
	}
	h.BombsDefused++
	return []PveMechanicEvent{{Type: "bomb_defused", Value: h.BombsDefused, CharID: charID}}
}

// IsComplete checks if all mechanics for the chapter are satisfied.
func (h *PveMechanicHandler) IsComplete() bool {
	if h == nil {
		return true
	}
	if h.HasMechanic(MechanicHostages) && h.HostagesRescued < 3 {
		return false
	}
	if h.HasMechanic(MechanicEscort) && h.EscortProgress < 1.0 {
		return false
	}
	return true
}
