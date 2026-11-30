package game

// ---------------------------------------------------------------------------
// Borrowed E System (Kakashi / DarkKnight)
// ---------------------------------------------------------------------------
// Python ref: borrowed_e.py + borrowed_e_rules.py
//
// Tank 10000005 (DarkKnight / Kakashi) has a unique skill E that "borrows"
// another tank's E ability.  In Python this is implemented via heavy
// metaprogramming (dynamic class creation, descriptor protocol, proxied
// attribute access).  In Go we model it as a data-driven framework.
//
// NOTE: Individual tank skill implementations are DEFERRED per user request.
// This file provides the configuration tables, session state, and dispatch
// framework only.
// ---------------------------------------------------------------------------

const (
	// KakashiTankID is the base tank ID for the Kakashi / DarkKnight tank.
	KakashiTankID uint32 = 10000005
)

// BorrowedESession holds per-cast runtime state for a single borrowed-E usage.
// In Python this is the BorrowedE instance with its session dict.
type BorrowedESession struct {
	DonorTankID uint32                 // the tank whose E was borrowed
	Serial      int                    // activation serial number
	Used        bool                   // true once the borrowed E was fired
	Generation  int64                  // timestamp of creation (ms)
	Memory      map[string]interface{} // persistent state across casts (per donor)
}

// BorrowedEDonorConfig describes how a specific donor tank's E behaves when
// borrowed by Kakashi.  Built from borrowed_e_rules.py tables.
type BorrowedEDonorConfig struct {
	DonorTankID        uint32   // tank_id - 10000000 (e.g. 31 for tank 10000031)
	DisabledPassives   []string // passive methods to suppress on the proxy
	CooldownRefundRate float64  // multiplier for E cooldown refund (0 = no refund)
	HasCustomCast      bool     // true if this donor has a custom cast override
	HasCustomHit       bool     // true if this donor has a custom hit override
	HasCustomDeal      bool     // true if this donor has a custom deal-damage override
}

// BorrowedEMemoryFields maps donor tank_id (minus 10000000) to the list of
// per-cast persistent state keys.  Python: MEMORY dict.
//   44 (Naruto): e_hits
//   60 (tank 60): turret_marks
//   95 (Kurumi): combo_count, combo_until
var BorrowedEMemoryFields = map[uint32][]string{
	44: {"e_hits"},
	60: {"turret_marks"},
	95: {"combo_count", "combo_until"},
}

// BorrowedECooldownRefund maps donor tank_id (minus 10000000) to the cooldown
// refund scaling factor.  Python: cooldown refund map.
// Only these tanks get E cooldown refunds when borrowed.
var BorrowedECooldownRefund = map[uint32]float64{
	8:   1.0,
	31:  1.25,
	36:  1.0,
	44:  2.0,
	58:  1.25,
	63:  1.0,
	76:  1.0,
	82:  1.0,
	86:  10.0 / 6.0,
	105: 1.0,
	112: 1.0,
}

// BorrowedEDisabledPassives maps donor tank_id (minus 10000000) to the passive
// methods that should be suppressed when their E is borrowed.
// Python ref: borrowed_e_rules.disabled dict.
var BorrowedEDisabledPassives = map[uint32][]string{
	2:   {"passive_buff"},
	5:   {"passive_buff"},
	8:   {"passive_attack"},
	18:  {"passive_buff"},
	26:  {"passive_buff"},
	31:  {"passive_attack", "passive_buff"},
	36:  {"passive_buff"},
	42:  {"passive_buff"},
	44:  {"passive_attack"},
	51:  {"passive_buff"},
	58:  {"passive_buff"},
	63:  {"passive_attack", "passive_buff"},
	67:  {"passive_buff"},
	76:  {"passive_buff"},
	77:  {"passive_buff"},
	82:  {"passive_attack"},
	86:  {"passive_buff"},
	95:  {"passive_attack", "passive_buff"},
	104: {"passive_buff"},
	105: {"passive_buff"},
	108: {"passive_attack"},
	112: {"passive_buff"},
	115: {"passive_buff"},
}

// BorrowedECustomOverrides lists which donors have custom cast/hit/deal
// overrides.  Python ref: borrowed_e_rules.custom dict.
var BorrowedECustomOverrides = map[uint32]struct {
	Cast bool
	Hit  bool
	Deal bool
}{
	44:  {Cast: false, Hit: true, Deal: true},   // naruto hit/deal
	51:  {Cast: true, Hit: false, Deal: false},   // scatter_cast
	77:  {Cast: true, Hit: false, Deal: false},   // scatter_cast
	95:  {Cast: false, Hit: false, Deal: true},   // kurumi_damage
	104: {Cast: true, Hit: false, Deal: false},   // falcon_cast
	108: {Cast: false, Hit: false, Deal: true},   // shadow_deal
	115: {Cast: false, Hit: false, Deal: false},   // dare_cost (special)
}

// SharedFields are the fields proxied from the host actor to the borrowed-E
// view.  In Python these are the SHARED frozenset fields.
// (Listed here for documentation; Go does not need attribute proxying.)
var SharedFields = []string{
	"arena", "state", "hp", "mp", "max_hp", "max_mp",
	"pos_x", "pos_y", "angle", "speed",
	"camp", "char_id", "serial",
	"buffs", "effects", "status_effects",
	"attack", "defense", "critical", "resist",
	"skill_a_cd", "skill_b_cd", "skill_c_cd", "skill_d_cd",
}

// CachedFields are fields that remain on the proxy view, not proxied from host.
var CachedFields = []string{
	"skills", "buffs", "effects", "dash_effect",
}

// ---------------------------------------------------------------------------
// Framework methods
// ---------------------------------------------------------------------------

// NewBorrowedESession creates a session for a borrowed E activation.
func NewBorrowedESession(donorTankID uint32, serial int, nowMS int64) *BorrowedESession {
	sess := &BorrowedESession{
		DonorTankID: donorTankID,
		Serial:      serial,
		Generation:  nowMS,
		Memory:      make(map[string]interface{}),
	}
	// Initialise memory fields for this donor
	donorBase := donorTankID
	if donorBase >= 10000000 {
		donorBase -= 10000000
	}
	if fields, ok := BorrowedEMemoryFields[donorBase]; ok {
		for _, f := range fields {
			sess.Memory[f] = 0
		}
	}
	return sess
}

// GetDonorConfig returns the configuration for a given donor tank.
// If the donor has no special overrides, a default config is returned.
func GetDonorConfig(donorTankID uint32) *BorrowedEDonorConfig {
	base := donorTankID
	if base >= 10000000 {
		base -= 10000000
	}

	cfg := &BorrowedEDonorConfig{
		DonorTankID: base,
	}

	// Disabled passives
	if dp, ok := BorrowedEDisabledPassives[base]; ok {
		cfg.DisabledPassives = dp
	}

	// Cooldown refund
	if rate, ok := BorrowedECooldownRefund[base]; ok {
		cfg.CooldownRefundRate = rate
	}

	// Custom overrides
	if ov, ok := BorrowedECustomOverrides[base]; ok {
		cfg.HasCustomCast = ov.Cast
		cfg.HasCustomHit = ov.Hit
		cfg.HasCustomDeal = ov.Deal
	}

	return cfg
}

// IsKakashi returns true if the given tank_id corresponds to Kakashi/DarkKnight.
func IsKakashi(tankID uint32) bool {
	return tankID == KakashiTankID
}

// HasCooldownRefund returns true if the donor tank gets an E cooldown refund.
func HasCooldownRefund(donorTankID uint32) bool {
	base := donorTankID
	if base >= 10000000 {
		base -= 10000000
	}
	_, ok := BorrowedECooldownRefund[base]
	return ok
}

// GetCooldownRefund returns the cooldown refund scale for a donor tank.
// Returns 0 if the donor does not get refunds.
func GetCooldownRefund(donorTankID uint32) float64 {
	base := donorTankID
	if base >= 10000000 {
		base -= 10000000
	}
	if rate, ok := BorrowedECooldownRefund[base]; ok {
		return rate
	}
	return 0
}
