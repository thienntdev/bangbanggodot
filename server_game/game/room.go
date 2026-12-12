package game

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

// Room represents an active game room.
type Room struct {
	ID       uint32
	Name     string
	Type     uint8  // room type (1=custom, 2=pvp, etc.)
	Mode     uint32 // game mode
	MapID    uint32
	Password uint32
	State    uint8 // 0=waiting, 1=playing
	MaxSlots uint32
	OwnerID  uint32 // char ID of room creator

	// Members tracks char IDs currently in the room.
	Members []uint32
	// MemberBriefs stores pre-encoded ROOM_CHAR_BRIEF for each member (keyed by charID).
	MemberBriefs map[uint32][]byte
	// MemberCamps stores camp (1=Camp A, 2=Camp B) for each member.
	MemberCamps map[uint32]uint8
	// MemberReady tracks ready state for each member (host is ready, guest defaults false).
	MemberReady map[uint32]bool
	// MemberPositions tracks current (X, Y) of members in battle.
	MemberPositions map[uint32]*MemberPos
	// MemberMotions tracks active forced motions (e.g. dashes/pulls) for live server interpolation.
	MemberMotions map[uint32]*MemberMotion
	// NextBullet tracks next bullet ID.
	NextBullet uint32
	// NextObject tracks next scene-object serial for add_object IDs.
	NextObject uint32
	// LoadedMembers tracks which members reported 100% loaded.
	LoadedMembers map[uint32]bool
	// PendingRejoin tracks reconnecting members still on the battle_loading screen awaiting 605 loaded=100.
	PendingRejoin map[uint32]bool
	// MemberSkills tracks skill templates [SkillE, SkillSpace, Passive, SkillR] for each member.
	MemberSkills map[uint32][4]uint32
	// MemberTankIDs tracks active TankID for each member in battle.
	MemberTankIDs map[uint32]uint32
	// MemberBehaviors tracks per-match ActorBehavior instances for each member.
	MemberBehaviors map[uint32]ActorBehavior
	// BattleStarted indicates whether 1586 has been sent for this match.
	BattleStarted bool
	// Battle holds runtime battle state (HP, bullets, timer, scores).
	Battle *BattleState
	// DisconnectedAt tracks players who disconnected during loading or mid-battle.
	DisconnectedAt map[uint32]time.Time
	// TotalDisconnectedMS tracks cumulative disconnect time (ms) per player for AFK penalty checks.
	TotalDisconnectedMS map[uint32]int64
	// Pre-battle tank selection state
	PickLocked   map[uint32]bool
	PickDone     bool
	PickType     uint8
	PickTurnCamp uint8
	PickSeq      uint64
}

// MemberPos represents a 2D coordinate in battle.
type MemberPos struct {
	X int16
	Y int16
}

// MemberMotion tracks an active linear displacement for live position interpolation.
type MemberMotion struct {
	StartX, StartY int16
	DestX, DestY   int16
	StartAt, EndAt int64
}

// RoomManager holds all active rooms in memory.
type RoomManager struct {
	mu        sync.RWMutex
	rooms     map[uint32]*Room
	nextID    uint32
	StaticDir string // path to server/public dir, used for loading map data
}

// NewRoomManager creates a new room manager.
func NewRoomManager() *RoomManager {
	return &RoomManager{
		rooms:  make(map[uint32]*Room),
		nextID: 1001,
	}
}

// CreateRoom adds a new room and returns it.
func (m *RoomManager) CreateRoom(name string, roomType uint8, mode uint32, mapID uint32, password uint32, ownerID uint32, ownerBrief []byte) *Room {
	m.mu.Lock()
	defer m.mu.Unlock()

	id := m.nextID
	m.nextID++

	var maxSlots uint32 = 10
	switch roomType {
	case 4:
		maxSlots = 3
	case 3:
		maxSlots = 5
	}
	r := &Room{
		ID:              id,
		Name:            name,
		Type:            roomType,
		Mode:            mode,
		MapID:           mapID,
		Password:        password,
		State:           0,
		MaxSlots:        maxSlots,
		OwnerID:         ownerID,
		Members:         []uint32{ownerID},
		MemberBriefs:    map[uint32][]byte{ownerID: ownerBrief},
		MemberCamps:     map[uint32]uint8{ownerID: 1},
		MemberReady:     map[uint32]bool{ownerID: true},
		MemberPositions: make(map[uint32]*MemberPos),
		MemberMotions:   make(map[uint32]*MemberMotion),
		NextBullet:      1000,
		LoadedMembers:   make(map[uint32]bool),
	}
	m.rooms[id] = r
	return r
}

// GetRoom returns a room by ID or nil.
func (m *RoomManager) GetRoom(id uint32) *Room {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rooms[id]
}

// RemoveRoom deletes a room by ID.
func (m *RoomManager) RemoveRoom(id uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rooms, id)
}

// ListRooms returns all rooms matching the given type (0 = all).
func (m *RoomManager) ListRooms(roomType uint8) []*Room {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*Room
	for _, r := range m.rooms {
		if roomType == 0 || r.Type == roomType {
			result = append(result, r)
		}
	}
	return result
}

// UpdateMap changes the map ID for a room.
func (m *RoomManager) UpdateMap(roomID uint32, mapID uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return false
	}
	r.MapID = mapID
	return true
}

// AddMember adds a char to a room with their pre-encoded brief and assigned camp.
func (m *RoomManager) AddMember(roomID uint32, charID uint32, brief []byte, camp uint8) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return false
	}
	// Don't add duplicates
	for _, mid := range r.Members {
		if mid == charID {
			return true
		}
	}
	r.Members = append(r.Members, charID)
	if r.MemberBriefs == nil {
		r.MemberBriefs = make(map[uint32][]byte)
	}
	if r.MemberCamps == nil {
		r.MemberCamps = make(map[uint32]uint8)
	}
	if r.MemberReady == nil {
		r.MemberReady = make(map[uint32]bool)
	}
	r.MemberBriefs[charID] = brief
	r.MemberCamps[charID] = camp
	r.MemberReady[charID] = false
	return true
}

// SetMemberBrief updates the pre-encoded brief for a member (e.g. after switching camp).
func (m *RoomManager) SetMemberBrief(roomID uint32, charID uint32, brief []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if ok && r.MemberBriefs != nil {
		r.MemberBriefs[charID] = brief
	}
}

// SwitchCamp toggles a member's camp between 1 and 2.
func (m *RoomManager) SwitchCamp(roomID uint32, charID uint32) uint8 {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return 1
	}
	if r.MemberCamps == nil {
		r.MemberCamps = make(map[uint32]uint8)
	}
	current := r.MemberCamps[charID]
	if current == 0 {
		current = 1
	}
	newCamp := 3 - current
	r.MemberCamps[charID] = newCamp
	if brief, has := r.MemberBriefs[charID]; has && len(brief) >= 3 {
		brief[len(brief)-3] = newCamp
	}
	return newCamp
}

// SetMemberReady updates ready state for a member and modifies brief[0].
func (m *RoomManager) SetMemberReady(roomID uint32, charID uint32, ready bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if ok {
		if r.MemberReady == nil {
			r.MemberReady = make(map[uint32]bool)
		}
		r.MemberReady[charID] = ready
		if brief, has := r.MemberBriefs[charID]; has && len(brief) > 0 {
			if ready {
				brief[0] = 1
			} else {
				brief[0] = 0
			}
		}
	}
}

// SetMemberPos sets the battle position of a member and clears any active motion.
func (m *RoomManager) SetMemberPos(roomID uint32, charID uint32, x, y int16) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if ok {
		if r.MemberPositions == nil {
			r.MemberPositions = make(map[uint32]*MemberPos)
		}
		r.MemberPositions[charID] = &MemberPos{X: x, Y: y}
		if r.MemberMotions != nil {
			delete(r.MemberMotions, charID)
		}
	}
}

// SetMemberMotion records an active timed displacement from (startX,startY) to (destX,destY)
// while committing the destination in MemberPositions.
func (m *RoomManager) SetMemberMotion(roomID uint32, charID uint32, startX, startY, destX, destY int16, startAtMS, durationMS int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return
	}
	if r.MemberPositions == nil {
		r.MemberPositions = make(map[uint32]*MemberPos)
	}
	r.MemberPositions[charID] = &MemberPos{X: destX, Y: destY}
	if durationMS > 0 && (startX != destX || startY != destY) {
		if r.MemberMotions == nil {
			r.MemberMotions = make(map[uint32]*MemberMotion)
		}
		r.MemberMotions[charID] = &MemberMotion{
			StartX:  startX,
			StartY:  startY,
			DestX:   destX,
			DestY:   destY,
			StartAt: startAtMS,
			EndAt:   startAtMS + durationMS,
		}
	} else if r.MemberMotions != nil {
		delete(r.MemberMotions, charID)
	}
}

// HasActiveMotion reports whether a member is currently mid-displacement at nowMS.
func (m *RoomManager) HasActiveMotion(roomID uint32, charID uint32, nowMS int64) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok || r.MemberMotions == nil {
		return false
	}
	mot := r.MemberMotions[charID]
	return mot != nil && mot.EndAt > mot.StartAt && nowMS < mot.EndAt
}

// GetMemberPosAt returns the live interpolated position of a member during an active dash/pull,
// or the static position if no motion is active.
func (m *RoomManager) GetMemberPosAt(roomID uint32, charID uint32, nowMS int64) (int16, int16) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if ok {
		if r.MemberMotions != nil {
			if mot := r.MemberMotions[charID]; mot != nil && mot.EndAt > mot.StartAt && nowMS < mot.EndAt {
				frac := float64(nowMS-mot.StartAt) / float64(mot.EndAt-mot.StartAt)
				if frac < 0 {
					frac = 0
				} else if frac > 1 {
					frac = 1
				}
				ix := int16(math.Round(float64(mot.StartX) + float64(mot.DestX-mot.StartX)*frac))
				iy := int16(math.Round(float64(mot.StartY) + float64(mot.DestY-mot.StartY)*frac))
				return ix, iy
			}
		}
		if r.MemberPositions != nil {
			if pos, has := r.MemberPositions[charID]; has {
				return pos.X, pos.Y
			}
		}
	}
	return 250, 350
}

// GetMemberPos returns the battle position of a member.
func (m *RoomManager) GetMemberPos(roomID uint32, charID uint32) (int16, int16) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if ok && r.MemberPositions != nil {
		if pos, has := r.MemberPositions[charID]; has {
			return pos.X, pos.Y
		}
	}
	return 250, 350
}

// NextBulletID returns the next unique bullet ID for this room.
func (m *RoomManager) NextBulletID(roomID uint32) uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if ok {
		r.NextBullet++
		return r.NextBullet
	}
	return 1
}

// NextObjectID returns the next unique scene-object ID for this room.
// Object IDs use (kind<<26)|serial; kind=5 for scene objects visible via add_npc/1556.
func (m *RoomManager) NextObjectID(roomID uint32) uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if ok {
		r.NextObject++
		return (5 << 26) | r.NextObject
	}
	return (5 << 26) | 1
}

// MarkLoaded records that a player reached 100% loaded.
func (m *RoomManager) MarkLoaded(roomID uint32, charID uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if ok {
		if r.LoadedMembers == nil {
			r.LoadedMembers = make(map[uint32]bool)
		}
		r.LoadedMembers[charID] = true
	}
}

// AllLoaded returns true if every member in the room has reported 100% loaded.
func (m *RoomManager) AllLoaded(roomID uint32) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok || len(r.Members) == 0 {
		return false
	}
	for _, mid := range r.Members {
		if !r.LoadedMembers[mid] {
			return false
		}
	}
	return true
}

// ResetLoaded clears the loaded map for a new match.
func (m *RoomManager) ResetLoaded(roomID uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if ok {
		r.LoadedMembers = make(map[uint32]bool)
		r.PendingRejoin = make(map[uint32]bool)
		r.BattleStarted = false
	}
}

// IsMemberLoaded reports whether charID has finished loading for the current match.
func (m *RoomManager) IsMemberLoaded(roomID, charID uint32) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok || r.LoadedMembers == nil {
		return false
	}
	return r.LoadedMembers[charID] && (r.PendingRejoin == nil || !r.PendingRejoin[charID])
}

// BeginRejoinLoad marks a reconnecting member as loading battle assets before entering the live arena.
func (m *RoomManager) BeginRejoinLoad(roomID, charID uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return
	}
	if r.PendingRejoin == nil {
		r.PendingRejoin = make(map[uint32]bool)
	}
	if r.LoadedMembers == nil {
		r.LoadedMembers = make(map[uint32]bool)
	}
	r.PendingRejoin[charID] = true
	r.LoadedMembers[charID] = false
}

// FinishRejoinLoad clears PendingRejoin for charID and marks them loaded.
// Returns true if charID was actively waiting for a rejoin snapshot.
func (m *RoomManager) FinishRejoinLoad(roomID, charID uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok || r.PendingRejoin == nil || !r.PendingRejoin[charID] {
		return false
	}
	delete(r.PendingRejoin, charID)
	if r.LoadedMembers == nil {
		r.LoadedMembers = make(map[uint32]bool)
	}
	r.LoadedMembers[charID] = true
	return true
}

// ActiveBattleRecipients returns room members excluding those still loading for battle rejoin.
func (m *RoomManager) ActiveBattleRecipients(roomID uint32) []uint32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return nil
	}
	if len(r.PendingRejoin) == 0 {
		res := make([]uint32, len(r.Members))
		copy(res, r.Members)
		return res
	}
	res := make([]uint32, 0, len(r.Members))
	for _, mid := range r.Members {
		if !r.PendingRejoin[mid] {
			res = append(res, mid)
		}
	}
	return res
}

// SetBattleStarted atomically checks and marks the battle as started. Returns true if this call changed it from false to true.
func (m *RoomManager) SetBattleStarted(roomID uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok || r.BattleStarted {
		return false
	}
	r.BattleStarted = true
	return true
}

// GetMemberCamp returns the camp for a member (1 or 2).
func (m *RoomManager) GetMemberCamp(roomID uint32, charID uint32) uint8 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok || r.MemberCamps == nil {
		return 1
	}
	camp, ok := r.MemberCamps[charID]
	if !ok || camp == 0 {
		return 1
	}
	return camp
}

// GetMembers returns a copy of room members.
func (m *RoomManager) GetMembers(roomID uint32) []uint32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return nil
	}
	members := make([]uint32, len(r.Members))
	copy(members, r.Members)
	return members
}

// StartPickPhase initializes pre-battle tank selection for roomID, pre-locking bots.
func (m *RoomManager) StartPickPhase(roomID uint32, pickType uint8) (uint64, []uint32, uint8, uint8) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[roomID]
	if r == nil {
		return 0, nil, 0, 0
	}
	r.PickSeq++
	r.PickDone = false
	r.PickType = pickType
	r.PickLocked = make(map[uint32]bool, len(r.Members))
	var preLocked []uint32
	var c1Open, c2Open uint8
	for _, mid := range r.Members {
		if IsBotID(mid) {
			r.PickLocked[mid] = true
			preLocked = append(preLocked, mid)
		} else {
			if r.MemberCamps[mid] == 2 {
				c2Open++
			} else {
				c1Open++
			}
		}
	}
	turnCamp := uint8(1)
	turnCount := c1Open
	if c1Open == 0 && c2Open > 0 {
		turnCamp = 2
		turnCount = c2Open
	}
	r.PickTurnCamp = turnCamp
	return r.PickSeq, preLocked, turnCamp, turnCount
}

// IsCampMateTankTaken reports whether another member on the same camp already picked tankID.
func (m *RoomManager) IsCampMateTankTaken(roomID, charID, tankID uint32) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r := m.rooms[roomID]
	if r == nil || tankID == 0 {
		return false
	}
	myCamp := r.MemberCamps[charID]
	if myCamp == 0 {
		myCamp = 1
	}
	for _, mid := range r.Members {
		if mid == charID {
			continue
		}
		camp := r.MemberCamps[mid]
		if camp == 0 {
			camp = 1
		}
		if camp == myCamp && r.MemberTankIDs[mid] == tankID {
			return true
		}
	}
	return false
}

// LockMemberPick marks charID as locked and returns (allLocked, nextTurnCamp, nextTurnCount).
func (m *RoomManager) LockMemberPick(roomID, charID uint32) (bool, uint8, uint8) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[roomID]
	if r == nil || r.PickDone {
		return false, 0, 0
	}
	if r.PickLocked == nil {
		r.PickLocked = make(map[uint32]bool)
	}
	r.PickLocked[charID] = true
	var c1Open, c2Open uint8
	for _, mid := range r.Members {
		if !r.PickLocked[mid] {
			if r.MemberCamps[mid] == 2 {
				c2Open++
			} else {
				c1Open++
			}
		}
	}
	if c1Open == 0 && c2Open == 0 {
		r.PickDone = true
		return true, 0, 0
	}
	if r.PickType == 9 {
		cur := r.PickTurnCamp
		if cur == 1 && c1Open == 0 && c2Open > 0 {
			r.PickTurnCamp = 2
			return false, 2, c2Open
		}
		if cur == 2 && c2Open == 0 && c1Open > 0 {
			r.PickTurnCamp = 1
			return false, 1, c1Open
		}
	}
	return false, 0, 0
}

// ForceFinishPick marks PickDone if seq matches and picking hasn't finished yet.
func (m *RoomManager) ForceFinishPick(roomID uint32, seq uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[roomID]
	if r == nil || r.PickSeq != seq || r.PickDone {
		return false
	}
	r.PickDone = true
	return true
}

// GetMemberBriefs returns pre-encoded briefs for all members in order.
func (m *RoomManager) GetMemberBriefs(roomID uint32) [][]byte {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return nil
	}
	briefs := make([][]byte, 0, len(r.Members))
	for _, mid := range r.Members {
		if b, ok := r.MemberBriefs[mid]; ok {
			briefs = append(briefs, b)
		}
	}
	return briefs
}

// SetMemberSkills records the skill templates for a member.
func (m *RoomManager) SetMemberSkills(roomID uint32, charID uint32, skills [4]uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return
	}
	if r.MemberSkills == nil {
		r.MemberSkills = make(map[uint32][4]uint32)
	}
	r.MemberSkills[charID] = skills
}

// GetMemberSkills returns the skill templates for a member.
func (m *RoomManager) GetMemberSkills(roomID uint32, charID uint32) [4]uint32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok || r.MemberSkills == nil {
		return [4]uint32{1001, 1002, 1003, 1004}
	}
	sk, ok := r.MemberSkills[charID]
	if !ok {
		return [4]uint32{1001, 1002, 1003, 1004}
	}
	return sk
}

// SetMemberTank stores the active TankID for a member in battle.
func (m *RoomManager) SetMemberTank(roomID uint32, charID uint32, tankID uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return
	}
	if r.MemberTankIDs == nil {
		r.MemberTankIDs = make(map[uint32]uint32)
	}
	r.MemberTankIDs[charID] = tankID
}

// GetMemberTank returns the active TankID for a member in battle (0 if unset).
func (m *RoomManager) GetMemberTank(roomID uint32, charID uint32) uint32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok || r.MemberTankIDs == nil {
		return 0
	}
	return r.MemberTankIDs[charID]
}

// InitMemberBehavior creates and stores a fresh ActorBehavior for a member's tank in battle.
func (m *RoomManager) InitMemberBehavior(roomID uint32, charID uint32, tankID uint32) ActorBehavior {
	m.mu.Lock()
	defer m.mu.Unlock()
	beh := NewTankBehavior(tankID)
	r, ok := m.rooms[roomID]
	if ok {
		if r.MemberBehaviors == nil {
			r.MemberBehaviors = make(map[uint32]ActorBehavior)
		}
		r.MemberBehaviors[charID] = beh
	}
	return beh
}

// GetMemberBehavior returns the member's ActorBehavior (creating a default one if missing).
func (m *RoomManager) GetMemberBehavior(roomID uint32, charID uint32, tankID uint32) ActorBehavior {
	m.mu.RLock()
	r, ok := m.rooms[roomID]
	if ok && r.MemberBehaviors != nil {
		if beh, exists := r.MemberBehaviors[charID]; exists && beh != nil {
			m.mu.RUnlock()
			return beh
		}
	}
	m.mu.RUnlock()
	return m.InitMemberBehavior(roomID, charID, tankID)
}

// FindRoomByMember finds the room that contains charID.
func (m *RoomManager) FindRoomByMember(charID uint32) *Room {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, r := range m.rooms {
		for _, mid := range r.Members {
			if mid == charID {
				return r
			}
		}
	}
	return nil
}

// RemoveMember removes a char from their room and deletes the room if empty.
// Returns the room ID they were in, or 0.
func (m *RoomManager) RemoveMember(charID uint32) uint32 {
	rid, _ := m.RemoveMemberWithTransfer(charID)
	return rid
}

// TransferOwner transfers room ownership from actorID to newOwnerID if actorID is the current owner
// and newOwnerID is a member of the room.
func (m *RoomManager) TransferOwner(roomID, actorID, newOwnerID uint32) bool {
	if actorID == 0 || newOwnerID == 0 || actorID == newOwnerID {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[roomID]
	if !ok || r.OwnerID != actorID {
		return false
	}
	for _, mid := range r.Members {
		if mid == newOwnerID {
			r.OwnerID = newOwnerID
			return true
		}
	}
	return false
}

// PickBalancedCamp returns camp 1 or 2 depending on which side currently has fewer members.
func (m *RoomManager) PickBalancedCamp(roomID uint32) uint8 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[roomID]
	if !ok {
		return 2
	}
	var c1, c2 int
	for _, mid := range r.Members {
		if r.MemberCamps[mid] == 1 {
			c1++
		} else {
			c2++
		}
	}
	if c1 <= c2 {
		return 1
	}
	return 2
}

// RemoveMemberWithTransfer removes a char from their room and, if they were the owner
// and other members remain, transfers ownership to a random remaining member.
// Returns (roomID, newOwnerID). newOwnerID is 0 if no transfer occurred or room is now empty.
func (m *RoomManager) RemoveMemberWithTransfer(charID uint32) (uint32, uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rooms {
		for i, mid := range r.Members {
			if mid == charID {
				r.Members = append(r.Members[:i], r.Members[i+1:]...)
				delete(r.MemberBriefs, charID)
				delete(r.MemberCamps, charID)
				delete(r.MemberReady, charID)
				delete(r.MemberPositions, charID)
				delete(r.MemberMotions, charID)
				delete(r.LoadedMembers, charID)
				delete(r.PendingRejoin, charID)
				delete(r.MemberSkills, charID)
				delete(r.MemberTankIDs, charID)
				delete(r.MemberBehaviors, charID)
				delete(r.DisconnectedAt, charID)
				delete(r.TotalDisconnectedMS, charID)
				rid := r.ID
				var newOwner uint32
				if len(r.Members) == 0 || !hasHumanMemberLocked(r) {
					if r.Battle != nil {
						r.Battle.Stop()
					}
					delete(m.rooms, rid)
					return rid, 0
				} else if r.OwnerID == charID {
					var humans []uint32
					for _, mID := range r.Members {
						if !IsBotID(mID) {
							humans = append(humans, mID)
						}
					}
					if len(humans) > 0 {
						newOwner = humans[rand.Intn(len(humans))]
					} else {
						newOwner = r.Members[rand.Intn(len(r.Members))]
					}
					r.OwnerID = newOwner
					r.MemberReady[newOwner] = true
				}
				return rid, newOwner
			}
		}
	}
	return 0, 0
}

func hasHumanMemberLocked(r *Room) bool {
	for _, mid := range r.Members {
		if !IsBotID(mid) {
			return true
		}
	}
	return false
}

// PruneOpposingBots removes AI bots on camps that have no human players when returning to the room lobby,
// keeping only the player's own 5-player team.
func (m *RoomManager) PruneOpposingBots(roomID, charID uint32) []uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[roomID]
	if r == nil {
		return nil
	}
	humanCamps := make(map[uint8]bool)
	for _, mid := range r.Members {
		if !IsBotID(mid) {
			c := r.MemberCamps[mid]
			if c == 0 {
				c = 1
			}
			humanCamps[c] = true
		}
	}
	if len(humanCamps) == 0 {
		return nil
	}
	var removed []uint32
	kept := make([]uint32, 0, len(r.Members))
	for _, mid := range r.Members {
		c := r.MemberCamps[mid]
		if c == 0 {
			c = 1
		}
		if IsBotID(mid) && !humanCamps[c] {
			removed = append(removed, mid)
			delete(r.MemberBriefs, mid)
			delete(r.MemberCamps, mid)
			delete(r.MemberReady, mid)
			delete(r.MemberPositions, mid)
			delete(r.MemberMotions, mid)
			delete(r.LoadedMembers, mid)
			delete(r.MemberSkills, mid)
			delete(r.MemberTankIDs, mid)
			delete(r.MemberBehaviors, mid)
			continue
		}
		kept = append(kept, mid)
	}
	r.Members = kept
	return removed
}

// IsPveRoom reports whether r is a PvE room (types 3, 4, 8).
func IsPveRoom(r *Room) bool {
	return r != nil && (r.Type == 3 || r.Type == 4 || r.Type == 8)
}

func hasOnlineMemberLocked(r *Room, excludeCharID uint32) bool {
	for _, mid := range r.Members {
		if mid == excludeCharID {
			continue
		}
		if _, disc := r.DisconnectedAt[mid]; !disc {
			return true
		}
	}
	return false
}

// BattleDisconnectGrace is how long a disconnected player's battle slot is held for rejoin.
const BattleDisconnectGrace = 120 * time.Second

type battleCandidate struct {
	roomID uint32
	battle *BattleState
}

func containsMemberLocked(r *Room, charID uint32) bool {
	for _, mid := range r.Members {
		if mid == charID {
			return true
		}
	}
	return false
}

func (m *RoomManager) battleCandidates(charID uint32) []battleCandidate {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var cands []battleCandidate
	for _, r := range m.rooms {
		if r.State != 1 || !containsMemberLocked(r, charID) {
			continue
		}
		cands = append(cands, battleCandidate{roomID: r.ID, battle: r.Battle})
	}
	return cands
}

// activeBattleRoom finds a non-finished State==1 room for charID without holding m.mu across bs.IsFinished().
func (m *RoomManager) activeBattleRoom(charID uint32) (uint32, *BattleState) {
	for _, cand := range m.battleCandidates(charID) {
		if cand.battle != nil && cand.battle.IsFinished() {
			continue
		}
		return cand.roomID, cand.battle
	}
	return 0, nil
}

// MarkBattleDisconnected holds a player's slot in an active battle or battle_loading (State == 1).
// For PvE rooms, the slot is only held if at least one other online player remains in the room;
// otherwise the PvE match is cancelled and the room is removed so the player returns to lobby.
// If still in battle_loading (Battle == nil), marks them loaded so remaining players are not blocked.
func (m *RoomManager) MarkBattleDisconnected(charID uint32) (*Room, bool) {
	for {
		rid, expectedBattle := m.activeBattleRoom(charID)
		if rid == 0 {
			return nil, false
		}
		m.mu.Lock()
		r := m.rooms[rid]
		if r == nil || r.State != 1 || r.Battle != expectedBattle || !containsMemberLocked(r, charID) {
			m.mu.Unlock()
			continue
		}
		if IsPveRoom(r) && !hasOnlineMemberLocked(r, charID) {
			if r.Battle != nil {
				r.Battle.Stop()
			}
			delete(m.rooms, r.ID)
			m.mu.Unlock()
			return nil, false
		}
		if r.DisconnectedAt == nil {
			r.DisconnectedAt = make(map[uint32]time.Time)
		}
		r.DisconnectedAt[charID] = time.Now()
		if r.Battle == nil {
			if r.LoadedMembers == nil {
				r.LoadedMembers = make(map[uint32]bool)
			}
			r.LoadedMembers[charID] = true
		} else {
			delete(r.PendingRejoin, charID)
		}
		m.mu.Unlock()
		return r, true
	}
}

// ReconnectBattleMember finds an active battle or loading room containing charID and accumulates disconnect time.
func (m *RoomManager) ReconnectBattleMember(charID uint32) *Room {
	now := time.Now()
	for {
		rid, expectedBattle := m.activeBattleRoom(charID)
		if rid == 0 {
			return nil
		}
		m.mu.Lock()
		r := m.rooms[rid]
		if r == nil || r.State != 1 || r.Battle != expectedBattle || !containsMemberLocked(r, charID) {
			m.mu.Unlock()
			continue
		}
		if discAt, ok := r.DisconnectedAt[charID]; ok {
			if r.TotalDisconnectedMS == nil {
				r.TotalDisconnectedMS = make(map[uint32]int64)
			}
			r.TotalDisconnectedMS[charID] += now.Sub(discAt).Milliseconds()
			delete(r.DisconnectedAt, charID)
		}
		if r.Battle == nil && !r.BattleStarted && r.LoadedMembers != nil {
			r.LoadedMembers[charID] = false
		}
		m.mu.Unlock()
		return r
	}
}

// IsAFK returns true if charID was disconnected for more than 50% of the match duration (elapsedMS).
func (m *RoomManager) IsAFK(roomID, charID uint32, elapsedMS int64) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r := m.rooms[roomID]
	if r == nil {
		return false
	}
	var total int64
	if r.TotalDisconnectedMS != nil {
		total = r.TotalDisconnectedMS[charID]
	}
	if discAt, ok := r.DisconnectedAt[charID]; ok {
		total += time.Since(discAt).Milliseconds()
	}
	if elapsedMS > 0 {
		return total*2 > elapsedMS
	}
	return total >= 120000
}

// PruneExpiredDisconnects removes battle members whose 120s disconnect grace has expired.
func (m *RoomManager) PruneExpiredDisconnects(roomID uint32, now time.Time) []uint32 {
	m.mu.Lock()
	r := m.rooms[roomID]
	if r == nil || len(r.DisconnectedAt) == 0 {
		m.mu.Unlock()
		return nil
	}
	var expired []uint32
	for cid, discAt := range r.DisconnectedAt {
		if now.Sub(discAt) >= BattleDisconnectGrace {
			expired = append(expired, cid)
			delete(r.DisconnectedAt, cid)
		}
	}
	m.mu.Unlock()
	for _, cid := range expired {
		m.RemoveMemberWithTransfer(cid)
	}
	return expired
}
