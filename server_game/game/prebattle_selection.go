package game

import (
	"log"
)

// ---------------------------------------------------------------------------
// Pre-Battle Tank Selection (ranked mode)
// ---------------------------------------------------------------------------
// Python ref: prebattle_selection.py
//
// In ranked mode the server grants each player ~60 seconds to pick a different
// tank before the battle starts.  During that window the client sends C215
// (select tank) and C614 (confirm / lock-in).
//
// Frame building helpers live in the handler package (which already imports
// both game and protocol) to avoid an import cycle.
// ---------------------------------------------------------------------------

// SelectSeconds is already declared in ranked_system.go (= 60).

// PreBattleState tracks the selection window for one player.
type PreBattleState struct {
	Remaining      int    // seconds left in the selection window
	OriginalTankID uint32 // the tank_id before selection began
	OriginalExt    uint32 // original external_id (skin)
	OriginalSkin   uint8  // original skin_frame_type
	OriginalHalo   uint32 // original halo_id
	Confirmed      bool   // true once player locks in
}

// UseTank applies a tank record onto a character, mirroring Python's use_tank.
// It updates the character's battle tank fields to match the selected tank.
func UseTank(c *Character, tank *PlayerTank) {
	if c == nil || tank == nil {
		return
	}
	// Find matching tank in character's tank list and mark as battle-active
	for i := range c.Tanks {
		if c.Tanks[i].TankID == tank.TankID {
			c.Tanks[i].ExtFlag |= 4 // mark as battle-active (bit 2 = JOIN_BATTLE)
			break
		}
	}
}

// BeginPreBattle initialises the selection window for a character.
// Returns the PreBattleState that should be stored with the room/session.
func BeginPreBattle(c *Character) *PreBattleState {
	if c == nil {
		return nil
	}
	// Find the character's current primary tank (the one with JOIN_BATTLE flag)
	var primaryTankID, primaryExt, primaryHalo uint32
	var primarySkin uint8
	for _, t := range c.Tanks {
		if (t.ExtFlag & 4) != 0 { // JOIN_BATTLE
			primaryTankID = t.TankID
			primaryExt = t.ExternalID
			primarySkin = t.SkinFrameType
			primaryHalo = t.HaloID
			break
		}
	}
	if primaryTankID == 0 && len(c.Tanks) > 0 {
		primaryTankID = c.Tanks[0].TankID
		primaryExt = c.Tanks[0].ExternalID
		primarySkin = c.Tanks[0].SkinFrameType
		primaryHalo = c.Tanks[0].HaloID
	}

	return &PreBattleState{
		Remaining:      SelectSeconds,
		OriginalTankID: primaryTankID,
		OriginalExt:    primaryExt,
		OriginalSkin:   primarySkin,
		OriginalHalo:   primaryHalo,
	}
}

// SelectTank validates and applies a tank pick during the pre-battle window.
// Python ref: select(state, payload, records, supported)
//
// Parameters:
//   - c: the character making the selection
//   - tankID: the requested tank_id
//   - contType: container type (from client)
//   - pbs: the PreBattleState for this player
//
// Returns true if the selection was valid and applied.
func SelectTank(c *Character, tankID uint32, contType uint32, pbs *PreBattleState) bool {
	if c == nil || pbs == nil || pbs.Confirmed {
		return false
	}

	// Find the requested tank in the player's inventory
	var found *PlayerTank
	for i := range c.Tanks {
		if c.Tanks[i].TankID == tankID {
			found = &c.Tanks[i]
			break
		}
	}
	if found == nil {
		log.Printf("[prebattle] char %d requested tank %d not owned", c.CharID, tankID)
		return false
	}

	// Apply the selection
	UseTank(c, found)
	return true
}

// RestorePrimary reverts the character to their original tank when the
// selection timer expires without confirmation.
func RestorePrimary(c *Character, pbs *PreBattleState) {
	if c == nil || pbs == nil || pbs.Confirmed {
		return
	}
	// Find the original tank and re-apply it
	for i := range c.Tanks {
		if c.Tanks[i].TankID == pbs.OriginalTankID {
			UseTank(c, &c.Tanks[i])
			return
		}
	}
}
