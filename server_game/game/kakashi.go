package game

import (
	"math"
	"sync"
	"time"
)

const (
	kkBasicDart     = uint32(330100) // Thập Tự Phi Tiêu (1.0x energy)
	kkBuffEmpower   = uint32(330111) // Cường hóa Lôi Độn (2.5s)
	kkBuffMark      = uint32(330122) // Ấn Kamui (+5%/tầng, tối đa 5 tầng)
	kkBuffStealth   = uint32(330131) // Ẩn thân Thế Thân Thuật (2.5s)
	kkSkillThunder  = uint32(330141) // Lôi Độn (300px blink + 120px sét)
	kkObjThStart    = uint32(330142) // Hiệu ứng Lôi Độn điểm xuất phát (700ms)
	kkBuffThVanish  = uint32(330143) // Ẩn thân Lôi Độn (500ms)
	kkObjThEnd      = uint32(330144) // Hiệu ứng Lôi Độn điểm đáp (500ms)
	kkBuffThStun    = uint32(330145) // Tê liệt Lôi Độn (250ms)
	kkObjThWarn     = uint32(330151) // Cảnh báo Lôi Độn (450ms)
	kkSkillE        = uint32(330201) // Bí Nhẫn Đồng Thuật
	kkBuffEMark     = uint32(330202) // Dấu ấn sao chép (1s)
	kkBuffECopied   = uint32(330203) // Đang giữ chiêu sao chép
	kkSkillSpace    = uint32(330301) // Không Gian Kamui / tiền hiệu ứng mở vùng (250ms)
	kkObjKamui1     = uint32(330302) // Vùng Thần Uy 1
	kkObjKamui2     = uint32(330303) // Vùng Thần Uy 2
	kkBuffKmStop    = uint32(330304) // Bất động trong Kamui
	kkBuffKmDR      = uint32(330305) // Giảm 99% ST Vật Lý/NL & miễn ST chuẩn trong Kamui
	kkBuffKmSwap    = uint32(330307) // Đổi Space thành 330311
	kkBuffKmLock    = uint32(330308) // Khóa Space 1s đầu
	kkSkillSpClose  = uint32(330311) // Đóng Kamui sớm
	kkSkillR        = uint32(330401) // Lưỡi Đao Raikiri
	kkBuffRDash     = uint32(330402) // Trạng thái lướt R
	kkBuffDashAuto  = uint32(50353)  // Marker lướt đồng bộ client (MOVE_DASH)
	kkBuffRCounter  = uint32(330403) // Phản đòn Thế Thân (2s)
	kkSkillRImpact  = uint32(330411) // Hiệu ứng va chạm Lôi Thiết Chi Nhẫn
	kkBuffRSlow     = uint32(330412) // Làm chậm R (-50%, 2s)
	kkObjWood       = uint32(20003)  // Khúc gỗ Thế Thân (2.5s)
)

var kkPassiveBuffs = []uint32{330101, 330102, 330103}
var kkSubBuffs = []uint32{330131, 330132, 330133, 330135}

type kkBorrowSession struct {
	id              uint64
	beh             ActorBehavior
	tankID          uint32
	donorSkillID    uint32
	e1Cast          bool
	hasFollowup     bool
	pendingChains   int
	slotClosed      bool
	basicSlotActive bool
	expiresAtMS     int64
}

type borrowedBasicProvider interface {
	HasBorrowedBasicActive(nowMS int64) bool
	BorrowedBasicSlotSkillID(nowMS int64) uint32
}

type borrowedSessionHoldProvider interface {
	ShouldHoldBorrowedSession(nowMS int64) bool
}

type borrowedStealthBreaker interface {
	BreakBorrowedStealth(actorID uint32) []BuffEvent
}

type kurumiComboMemoryProvider interface {
	GetBorrowedCombo(nowMS int64) (int, int64)
	SetBorrowedCombo(count int, untilMS int64)
}

var (
	_ ControlBehavior         = (*KakashiBehavior)(nil)
	_ MoveLockable            = (*KakashiBehavior)(nil)
	_ ProjectileBlockBehavior = (*KakashiBehavior)(nil)
	_ ReflectReplyBehavior    = (*KakashiBehavior)(nil)
)

// KakashiBehavior implements TankID 10000055 (Kakashi / KakashiActions).
type KakashiBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch uint64

	readyUntilMS     int64
	readySkill       uint32
	vanishUntilMS    int64
	dashUntilMS      int64
	empoweredUntilMS int64
	passiveCDUntilMS int64
	counterUntilMS   int64
	stealthUntilMS   int64

	thunderPending bool
	thunderAtMS    int64
	thunderX       int16
	thunderY       int16

	kamuiActive      bool
	kamuiOpenMS      int64
	kamuiFieldNextMS int64
	kamuiHealNextMS  int64
	kamuiEndMS       int64
	kamuiX           int16
	kamuiY           int16
	kamuiHeals       int
	kamuiPreObjID    uint32
	kamuiObj1ID      uint32
	kamuiObj2ID      uint32
	kamuiTargets     map[uint32]bool

	borrowSerial      uint64
	slotBorrow        *kkBorrowSession
	liveBorrows       []*kkBorrowSession
	borrowedBeh       ActorBehavior
	borrowedTankID    uint32
	borrowedSkillID   uint32
	borrowedUsed      bool
	borrowCDUntilMS   int64
	borrowTickUntilMS int64
	kurumiComboCount  int
	kurumiComboUntil  int64
}

func init() {
	RegisterTankBehavior(10000055, func() ActorBehavior {
		return &KakashiBehavior{}
	})
}

func (k *KakashiBehavior) OnSpawn(ctx *ActorContext) {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.epoch++
	k.readyUntilMS = 0
	k.readySkill = 0
	k.vanishUntilMS = 0
	k.dashUntilMS = 0
	k.empoweredUntilMS = 0
	k.passiveCDUntilMS = 0
	k.counterUntilMS = 0
	k.stealthUntilMS = 0
	k.thunderPending = false
	k.kamuiActive = false
	k.kamuiPreObjID = 0
	k.kamuiObj1ID = 0
	k.kamuiObj2ID = 0
	k.kamuiTargets = nil
	k.slotBorrow = nil
	k.liveBorrows = nil
	k.borrowSerial = 0
	k.borrowedBeh = nil
	k.borrowedTankID = 0
	k.borrowedSkillID = 0
	k.borrowedUsed = false
	k.borrowCDUntilMS = 0
	k.borrowTickUntilMS = 0
	k.kurumiComboCount = 0
	k.kurumiComboUntil = 0
}

func (k *KakashiBehavior) IsMoveLocked(nowMS int64) bool {
	k.mu.Lock()
	var locked bool
	locked = k.readyUntilMS > nowMS || k.vanishUntilMS > nowMS || k.dashUntilMS > nowMS
	var behes []ActorBehavior
	if !locked {
		if k.slotBorrow != nil && !k.slotBorrow.slotClosed && k.slotBorrow.beh != nil {
			behes = append(behes, k.slotBorrow.beh)
		}
		for _, s := range k.liveBorrows {
			if s != nil && s != k.slotBorrow && s.beh != nil && nowMS < s.expiresAtMS {
				behes = append(behes, s.beh)
			}
		}
	}
	k.mu.Unlock()
	if locked {
		return true
	}
	for _, beh := range behes {
		if ml, ok := beh.(MoveLockable); ok && ml.IsMoveLocked(nowMS) {
			return true
		}
	}
	return false
}

func (k *KakashiBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	res := ActionResult{
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: kkBasicDart, PreserveCooldown: true},
			{SlotNo: 1, SkillID: kkSkillE, PreserveCooldown: true},
			{SlotNo: 2, SkillID: kkSkillSpace, PreserveCooldown: true},
		},
	}
	for _, bid := range kkPassiveBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Stacks:     1,
		})
	}
	return res
}

func (k *KakashiBehavior) effectiveEnergyAtk(ctx *ActorContext) float64 {
	if ctx != nil {
		if ctx.EnergyAttack > 0 {
			return ctx.EnergyAttack
		}
		if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
			return ctx.Config.Combat.EnergyAtk
		}
	}
	return 252
}

func (k *KakashiBehavior) triggerSubstitute(ctx *ActorContext, now int64, lethal bool) ActionResult {
	if lethal {
		k.passiveCDUntilMS = now + 30000
	}
	k.stealthUntilMS = now + 2500
	woodHP := ctx.MaxHP
	if woodHP <= 0 {
		if ctx.Config != nil && ctx.Config.HP > 0 {
			woodHP = ctx.Config.HP
		} else {
			woodHP = 3000
		}
	}
	res := ActionResult{
		ImmuneMS:  500,
		CleanseCC: lethal,
		Skills: []SkillEvent{{
			Template: 330101,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Objects: []ObjectEvent{{
			Template:         kkObjWood,
			ObjectKind:       5,
			PosX:             ctx.PosX,
			PosY:             ctx.PosY,
			Camp:             ctx.Camp,
			OwnerID:          ctx.ActorID,
			LifeMS:           2500,
			DestroyOnExpire:  true,
			RegisterNPC:      true,
			SpawnHP:          woodHP,
			SpawnMaxHP:       woodHP,
			SpawnArmor:       int32(ctx.PhysArmor),
			SpawnEnergyArmor: int32(ctx.EnergyArmor),
		}},
	}
	for _, bid := range kkSubBuffs {
		dur := uint32(2500)
		switch bid {
		case 330132:
			dur = 500
		case 330135:
			dur = 1000
		}
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Stacks:     1,
			DurationMS: dur,
		})
	}
	return res
}

func (k *KakashiBehavior) activeBorrowedBasicSessionLocked(nowMS int64) *kkBorrowSession {
	for i := len(k.liveBorrows) - 1; i >= 0; i-- {
		s := k.liveBorrows[i]
		if s == nil {
			continue
		}
		held := false
		if hp, ok := s.beh.(borrowedSessionHoldProvider); ok && hp.ShouldHoldBorrowedSession(nowMS) {
			held = true
		}
		if nowMS >= s.expiresAtMS && !held {
			continue
		}
		if bp, ok := s.beh.(borrowedBasicProvider); ok && bp.HasBorrowedBasicActive(nowMS) {
			return s
		}
	}
	return nil
}

func (k *KakashiBehavior) desiredSlot0SkillLocked(nowMS int64) uint32 {
	if s := k.activeBorrowedBasicSessionLocked(nowMS); s != nil {
		if bp, ok := s.beh.(borrowedBasicProvider); ok {
			if sk := bp.BorrowedBasicSlotSkillID(nowMS); sk != 0 {
				return sk
			}
		}
		return kkBasicDart
	}
	if k.empoweredUntilMS > nowMS {
		return kkSkillThunder
	}
	return kkBasicDart
}

func hasSlot0Swap(swaps []SlotSwapEvent) bool {
	for _, sw := range swaps {
		if sw.SlotNo == 0 {
			return true
		}
	}
	return false
}

func (k *KakashiBehavior) syncKurumiFromBehaviorLocked(beh ActorBehavior, nowMS int64) {
	if km, ok := beh.(kurumiComboMemoryProvider); ok {
		k.kurumiComboCount, k.kurumiComboUntil = km.GetBorrowedCombo(nowMS)
	}
}

func (k *KakashiBehavior) applyKurumiMemoryLocked(beh ActorBehavior, nowMS int64) {
	if km, ok := beh.(kurumiComboMemoryProvider); ok {
		if k.kurumiComboUntil > nowMS && k.kurumiComboCount > 0 {
			km.SetBorrowedCombo(k.kurumiComboCount, k.kurumiComboUntil)
		} else {
			k.kurumiComboCount = 0
			k.kurumiComboUntil = 0
		}
	}
}

func (k *KakashiBehavior) appendBreakStealth(ctx *ActorContext, now int64, res *ActionResult, skipSess *kkBorrowSession, includeBorrowed bool) {
	if k.stealthUntilMS > now {
		k.stealthUntilMS = 0
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   ctx.ActorID,
			TemplateID: kkBuffStealth,
			InstID:     kkBuffStealth,
		})
	}
	if !includeBorrowed {
		return
	}
	for _, s := range k.activeBorrowSessionsLocked() {
		if s == nil || s == skipSess {
			continue
		}
		if sb, ok := s.beh.(borrowedStealthBreaker); ok {
			res.Buffs = append(res.Buffs, sb.BreakBorrowedStealth(ctx.ActorID)...)
		}
	}
}

// skillHitBonusHandler grants +10 Chakra and +1 Kamui stack (330122) per enemy tank hit.
func (k *KakashiBehavior) skillHitBonusHandler(actorID uint32) func(int) ActionResult {
	return func(hitCount int) ActionResult {
		if hitCount <= 0 {
			return ActionResult{}
		}
		buffs := make([]BuffEvent, 0, hitCount)
		for i := 0; i < hitCount; i++ {
			buffs = append(buffs, BuffEvent{
				TargetID:   actorID,
				TemplateID: kkBuffMark,
				InstID:     kkBuffMark,
				Stacks:     0,
				DurationMS: 5000,
			})
		}
		return ActionResult{
			MPGain: int32(10 * hitCount),
			Buffs:  buffs,
		}
	}
}

// kamuiCleanupLocked tears down active Kamui objects, actor freeze/DR debuffs, and slot-2 swap.
func (k *KakashiBehavior) kamuiCleanupLocked(actorID uint32, explode bool) ActionResult {
	wasOpen := k.kamuiActive
	k.kamuiActive = false
	var res ActionResult
	if k.kamuiPreObjID != 0 {
		res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: k.kamuiPreObjID})
		k.kamuiPreObjID = 0
	}
	if k.kamuiObj1ID != 0 {
		res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: k.kamuiObj1ID, DestroyOnExpire: explode})
		k.kamuiObj1ID = 0
	}
	if k.kamuiObj2ID != 0 {
		res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: k.kamuiObj2ID})
		k.kamuiObj2ID = 0
	}
	for tid := range k.kamuiTargets {
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: tid, InstID: kkBuffKmStop},
			BuffEvent{Remove: true, TargetID: tid, InstID: kkBuffKmDR},
		)
	}
	k.kamuiTargets = nil
	if wasOpen {
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:           2,
			SkillID:          kkSkillSpace,
			PreserveCooldown: true,
		})
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: actorID, InstID: kkBuffKmDR},
			BuffEvent{Remove: true, TargetID: actorID, InstID: kkBuffKmSwap},
			BuffEvent{Remove: true, TargetID: actorID, InstID: kkBuffKmLock},
		)
	}
	return res
}

// raikiriExplosion builds the collision visual (330411) and 144px radial AOE + knockback for R (330401).
func (k *KakashiBehavior) raikiriExplosion(actorID, targetID uint32, stopX, stopY, impactX, impactY int16) ActionResult {
	var skills []SkillEvent
	if targetID != 0 {
		skills = []SkillEvent{{
			Template: kkSkillRImpact,
			TargetID: targetID,
			StartX:   stopX,
			StartY:   stopY,
			DestX:    impactX,
			DestY:    impactY,
		}}
	}
	return ActionResult{
		Skills: skills,
		AreaHits: []AreaHitEvent{
			{
				Shape:                    "circle",
				Template:                 kkSkillR,
				StartX:                   stopX,
				StartY:                   stopY,
				DestX:                    stopX,
				DestY:                    stopY,
				Radius:                   144,
				School:                   "energy",
				DamageMult:               1.75,
				OnHitBuffs:               []uint32{kkBuffRSlow},
				PushTargets:              true,
				PushDist:                 72,
				PushSpeed:                480,
				PushMoveType:             1,
				RequireHPLossForCallback: true,
				OnAreaHit:                k.skillHitBonusHandler(actorID),
			},
			{
				Shape:      "circle",
				Template:   kkSkillR,
				StartX:     stopX,
				StartY:     stopY,
				DestX:      stopX,
				DestY:      stopY,
				Radius:     144,
				School:     "true",
				DamageMult: 0.50,
			},
		},
	}
}

// findImmediateDashEnemy checks only targets already overlapping Kakashi (<= hitRadius) at cast start.
func findImmediateDashEnemy(ctx *ActorContext, hitRadius float64) (uint32, int16, int16, bool) {
	if ctx == nil {
		return 0, 0, 0, false
	}
	bestDist := hitRadius + 0.001
	var bestID uint32
	var bx, by int16
	for _, a := range ctx.Actors {
		if !a.Alive || a.ID == ctx.ActorID || a.Camp == ctx.Camp || a.Untargetable || a.InStasis {
			continue
		}
		d := math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY))
		if d < bestDist {
			bestDist = d
			bestID = a.ID
			bx, by = a.X, a.Y
		}
	}
	for _, n := range ctx.NPCs {
		if !n.Alive || n.Camp == ctx.Camp || n.Untargetable || n.InStasis || n.IsStructure || !n.IsCombatTarget {
			continue
		}
		d := math.Hypot(float64(n.X-ctx.PosX), float64(n.Y-ctx.PosY))
		if d < bestDist {
			bestDist = d
			bestID = n.ID
			bx, by = n.X, n.Y
		}
	}
	if bestID == 0 {
		return 0, 0, 0, false
	}
	return bestID, bx, by, true
}

func mergeKakashiActionResult(dst, src *ActionResult) {
	if src == nil || !src.HasEffects() {
		return
	}
	dst.Fires = append(dst.Fires, src.Fires...)
	dst.AreaHits = append(dst.AreaHits, src.AreaHits...)
	dst.Skills = append(dst.Skills, src.Skills...)
	dst.Moves = append(dst.Moves, src.Moves...)
	dst.Cooldowns = append(dst.Cooldowns, src.Cooldowns...)
	dst.Buffs = append(dst.Buffs, src.Buffs...)
	dst.SlotSwaps = append(dst.SlotSwaps, src.SlotSwaps...)
	dst.Objects = append(dst.Objects, src.Objects...)
	dst.Delayed = append(dst.Delayed, src.Delayed...)
	dst.Shields = append(dst.Shields, src.Shields...)
	dst.Heals = append(dst.Heals, src.Heals...)
	dst.TargetSetHPs = append(dst.TargetSetHPs, src.TargetSetHPs...)
	dst.CooldownPcts = append(dst.CooldownPcts, src.CooldownPcts...)
	dst.SkillStops = append(dst.SkillStops, src.SkillStops...)
	dst.TargetMPs = append(dst.TargetMPs, src.TargetMPs...)
	dst.AbsorbWaves = append(dst.AbsorbWaves, src.AbsorbWaves...)
	dst.DashImpacts = append(dst.DashImpacts, src.DashImpacts...)
	dst.EraseProjectiles = append(dst.EraseProjectiles, src.EraseProjectiles...)
	dst.TargetImmunes = append(dst.TargetImmunes, src.TargetImmunes...)
	dst.FreezeCooldownTargetIDs = append(dst.FreezeCooldownTargetIDs, src.FreezeCooldownTargetIDs...)
	dst.UnfreezeCooldownTargetIDs = append(dst.UnfreezeCooldownTargetIDs, src.UnfreezeCooldownTargetIDs...)
	dst.CleanseTargetIDs = append(dst.CleanseTargetIDs, src.CleanseTargetIDs...)
	dst.PrivateFrames = append(dst.PrivateFrames, src.PrivateFrames...)
	dst.ExpiredBullets = append(dst.ExpiredBullets, src.ExpiredBullets...)
	dst.MPGain += src.MPGain
	dst.HealSelfMaxPct += src.HealSelfMaxPct
	dst.HealSelfMissingPct += src.HealSelfMissingPct
	dst.HealSelfFlat += src.HealSelfFlat
	if src.SetSelfHP > 0 {
		dst.SetSelfHP = src.SetSelfHP
	}
	if src.CleanseCC {
		dst.CleanseCC = true
	}
	if src.ClearImmune {
		dst.ClearImmune = true
	}
	if src.ImmuneMS > dst.ImmuneMS {
		dst.ImmuneMS = src.ImmuneMS
	}
	if src.ClearDamageReduce {
		dst.ClearDamageReduce = true
	}
	if src.DamageReduceMS > dst.DamageReduceMS {
		dst.DamageReduceMS = src.DamageReduceMS
		dst.DamageReducePct = src.DamageReducePct
	}
}

func (k *KakashiBehavior) syncBorrowMirrorLocked() {
	if k.slotBorrow != nil && !k.slotBorrow.slotClosed {
		k.borrowedBeh = k.slotBorrow.beh
		k.borrowedTankID = k.slotBorrow.tankID
		k.borrowedSkillID = k.slotBorrow.donorSkillID
		k.borrowedUsed = k.slotBorrow.e1Cast && !k.slotBorrow.hasFollowup && k.slotBorrow.pendingChains == 0
		return
	}
	k.borrowedUsed = true
	if n := len(k.liveBorrows); n > 0 && k.liveBorrows[n-1] != nil {
		last := k.liveBorrows[n-1]
		k.borrowedBeh = last.beh
		k.borrowedTankID = last.tankID
		k.borrowedSkillID = last.donorSkillID
		return
	}
	k.borrowedBeh = nil
	k.borrowedTankID = 0
	k.borrowedSkillID = 0
}

func (k *KakashiBehavior) activeBorrowSessionsLocked() []*kkBorrowSession {
	if k.slotBorrow == nil && len(k.liveBorrows) == 0 {
		return nil
	}
	seen := make(map[*kkBorrowSession]bool, len(k.liveBorrows)+1)
	var out []*kkBorrowSession
	if k.slotBorrow != nil {
		seen[k.slotBorrow] = true
		out = append(out, k.slotBorrow)
	}
	for _, s := range k.liveBorrows {
		if s != nil && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func (k *KakashiBehavior) finalizeBorrowSlotLocked(actorID uint32, s *kkBorrowSession, res *ActionResult, now int64, addSwap bool) {
	if s == nil || s.slotClosed {
		return
	}
	s.slotClosed = true
	s.hasFollowup = false
	if k.slotBorrow == s {
		k.slotBorrow = nil
	}
	remCD := uint32(0)
	if k.borrowCDUntilMS > now {
		remCD = uint32(k.borrowCDUntilMS - now)
	}
	if addSwap {
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:             1,
			SkillID:            kkSkillE,
			CooldownMS:         remCD,
			PreserveCooldown:   false,
			KeepServerCooldown: true,
		})
	}
	res.Cooldowns = append(res.Cooldowns, CooldownEvent{
		SlotNo:        1,
		SkillID:       kkSkillE,
		CooldownMS:    remCD,
		ExactCooldown: true,
		ClearCooldown: remCD == 0,
		ServerOnly:    true,
	})
	hasRemoveCopied := false
	for _, bf := range res.Buffs {
		if bf.Remove && bf.TargetID == actorID && (bf.InstID == kkBuffECopied || bf.TemplateID == kkBuffECopied) {
			hasRemoveCopied = true
			break
		}
	}
	if !hasRemoveCopied {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: actorID, InstID: kkBuffECopied})
	}
	k.syncBorrowMirrorLocked()
}

func canAsyncFollowupTank(tankID uint32) bool {
	switch tankID {
	case 10000059, 10000070, 10000075, 10000083: // Phoenix (dash OnAreaHit), Deadpool (bullet hit), Lu Bu (50ms Delayed), Strange (50ms Delayed)
		return true
	}
	return false
}

// sanitizeBorrowedSessionLocked rewrites donor slot 1 cooldowns/swaps into Kakashi's E (330201),
// preserves Kakashi's copy cooldown, and recursively wraps donor async callbacks.
func (k *KakashiBehavior) sanitizeBorrowedSessionLocked(actorID uint32, s *kkBorrowSession, res ActionResult, now int64, holdAsync bool) ActionResult {
	if s == nil {
		return res
	}
	k.syncKurumiFromBehaviorLocked(s.beh, now)

	remCD := uint32(0)
	if k.borrowCDUntilMS > now {
		remCD = uint32(k.borrowCDUntilMS - now)
	}

	if len(res.CooldownPcts) > 0 {
		filteredPcts := make([]CooldownPctEvent, 0, len(res.CooldownPcts))
		for _, cp := range res.CooldownPcts {
			if cp.SlotNo == 0 {
				filteredPcts = append(filteredPcts, cp)
			}
		}
		res.CooldownPcts = filteredPcts
	}

	hasReturnSwap := false
	outSwaps := make([]SlotSwapEvent, 0, len(res.SlotSwaps))
	for _, sw := range res.SlotSwaps {
		if sw.SlotNo == 0 {
			if bp, ok := s.beh.(borrowedBasicProvider); ok && bp.HasBorrowedBasicActive(now) {
				if sk := bp.BorrowedBasicSlotSkillID(now); sk != 0 {
					sw.SkillID = sk
				} else {
					sw.SkillID = k.desiredSlot0SkillLocked(now)
				}
			} else {
				sw.SkillID = k.desiredSlot0SkillLocked(now)
			}
			outSwaps = append(outSwaps, sw)
			continue
		}
		if sw.SlotNo != 1 {
			outSwaps = append(outSwaps, sw)
			continue
		}
		if s.slotClosed {
			// Slot 1 already reverted to Kakashi's 330201 (e.g., StoneGod auto-emerge at +4s after 3s timeout swap);
			// strip late donor slot-1 swaps.
			continue
		}
		if sw.SkillID != 0 && sw.SkillID != s.donorSkillID && sw.SkillID != kkSkillE {
			s.hasFollowup = true
			sw.PreserveCooldown = false
			sw.KeepServerCooldown = true
			outSwaps = append(outSwaps, sw)
		} else {
			hasReturnSwap = true
			sw.SkillID = kkSkillE
			sw.CooldownMS = remCD
			sw.PreserveCooldown = false
			sw.KeepServerCooldown = true
			outSwaps = append(outSwaps, sw)
		}
	}
	if bp, ok := s.beh.(borrowedBasicProvider); ok {
		nowBasic := bp.HasBorrowedBasicActive(now)
		if nowBasic != s.basicSlotActive {
			s.basicSlotActive = nowBasic
			if !hasSlot0Swap(outSwaps) {
				outSwaps = append(outSwaps, SlotSwapEvent{
					SlotNo:           0,
					SkillID:          k.desiredSlot0SkillLocked(now),
					PreserveCooldown: true,
				})
			}
		}
	}
	res.SlotSwaps = outSwaps

	filteredCD := make([]CooldownEvent, 0, len(res.Cooldowns))
	wantSlot0 := k.desiredSlot0SkillLocked(now)
	for _, cd := range res.Cooldowns {
		if cd.SlotNo == 0 {
			if wantSlot0 != 0 {
				cd.SkillID = wantSlot0
			}
			filteredCD = append(filteredCD, cd)
		}
	}
	res.Cooldowns = filteredCD

	if !s.slotClosed && !hasReturnSwap && !s.hasFollowup && s.pendingChains > 0 {
		for _, ss := range res.SkillStops {
			if ss.SkillID != 0 && ss.SkillID != s.donorSkillID && ss.SkillID != kkSkillE {
				s.hasFollowup = true
				break
			}
		}
	}

	trackPending := !s.slotClosed && !hasReturnSwap && (s.hasFollowup || holdAsync || canAsyncFollowupTank(s.tankID))
	if len(res.Delayed) > 0 {
		wrapped := make([]DelayedAction, 0, len(res.Delayed))
		for _, da := range res.Delayed {
			orig := da
			countsPending := trackPending
			if countsPending {
				s.pendingChains++
			}
			runWrapped := func(live *DelayedContext) ActionResult {
				var inner ActionResult
				if orig.RunEx != nil {
					inner = orig.RunEx(live)
				} else if orig.Run != nil {
					inner = orig.Run()
				}
				k.mu.Lock()
				defer k.mu.Unlock()
				if countsPending && s.pendingChains > 0 {
					s.pendingChains--
				}
				return k.sanitizeBorrowedSessionLocked(actorID, s, inner, time.Now().UnixMilli(), countsPending)
			}
			wrapped = append(wrapped, DelayedAction{
				DelayMS:     orig.DelayMS,
				RunEvenDead: orig.RunEvenDead,
				Run:         func() ActionResult { return runWrapped(nil) },
				RunEx:       runWrapped,
			})
		}
		res.Delayed = wrapped
	}

	if len(res.AreaHits) > 0 {
		for idx := range res.AreaHits {
			ah := &res.AreaHits[idx]
			if ah.OnAreaHit != nil {
				origHit := ah.OnAreaHit
				countsPending := trackPending
				if countsPending {
					s.pendingChains++
				}
				ah.OnAreaHit = func(hitCount int) ActionResult {
					inner := origHit(hitCount)
					k.mu.Lock()
					defer k.mu.Unlock()
					if countsPending && s.pendingChains > 0 {
						s.pendingChains--
					}
					return k.sanitizeBorrowedSessionLocked(actorID, s, inner, time.Now().UnixMilli(), countsPending)
				}
			}
			if ah.OnAreaHitHPLoss != nil {
				orig := ah.OnAreaHitHPLoss
				ah.OnAreaHitHPLoss = func(hpHits int) ActionResult {
					inner := orig(hpHits)
					k.mu.Lock()
					defer k.mu.Unlock()
					return k.sanitizeBorrowedSessionLocked(actorID, s, inner, time.Now().UnixMilli(), false)
				}
			}
			if ah.OnAreaHitTargets != nil {
				orig := ah.OnAreaHitTargets
				ah.OnAreaHitTargets = func(targets []uint32) ActionResult {
					inner := orig(targets)
					k.mu.Lock()
					defer k.mu.Unlock()
					return k.sanitizeBorrowedSessionLocked(actorID, s, inner, time.Now().UnixMilli(), false)
				}
			}
			if ah.OnAreaHitMonsters != nil {
				orig := ah.OnAreaHitMonsters
				ah.OnAreaHitMonsters = func(monsters []uint32) ActionResult {
					inner := orig(monsters)
					k.mu.Lock()
					defer k.mu.Unlock()
					return k.sanitizeBorrowedSessionLocked(actorID, s, inner, time.Now().UnixMilli(), false)
				}
			}
			if ah.OnTargetHitResult != nil {
				orig := ah.OnTargetHitResult
				ah.OnTargetHitResult = func(outcomes []AreaTargetOutcome) ActionResult {
					inner := orig(outcomes)
					k.mu.Lock()
					defer k.mu.Unlock()
					return k.sanitizeBorrowedSessionLocked(actorID, s, inner, time.Now().UnixMilli(), false)
				}
			}
		}
	}

	if len(res.DashImpacts) > 0 {
		for idx := range res.DashImpacts {
			di := &res.DashImpacts[idx]
			countsPending := !di.SkipOnMiss && trackPending
			if di.OnImpact != nil {
				orig := di.OnImpact
				if countsPending {
					s.pendingChains++
				}
				di.OnImpact = func(ix, iy, sx, sy int16) ActionResult {
					inner := orig(ix, iy, sx, sy)
					k.mu.Lock()
					defer k.mu.Unlock()
					if countsPending && s.pendingChains > 0 {
						s.pendingChains--
					}
					return k.sanitizeBorrowedSessionLocked(actorID, s, inner, time.Now().UnixMilli(), countsPending)
				}
			}
			if di.OnImpactTarget != nil {
				orig := di.OnImpactTarget
				if countsPending && di.OnImpact == nil {
					s.pendingChains++
				}
				di.OnImpactTarget = func(tid uint32, ix, iy, sx, sy int16) ActionResult {
					inner := orig(tid, ix, iy, sx, sy)
					k.mu.Lock()
					defer k.mu.Unlock()
					if countsPending && di.OnImpact == nil && s.pendingChains > 0 {
						s.pendingChains--
					}
					return k.sanitizeBorrowedSessionLocked(actorID, s, inner, time.Now().UnixMilli(), countsPending)
				}
			}
		}
	}

	// Bullet-based E2 recast unlock (Deadpool E1 344201 -> OnBulletHit unlocks 344202):
	// keep slotBorrow open until bullet hits or finishes flying.
	if holdAsync && s.tankID == dpTankID && len(res.Fires) > 0 && !s.slotClosed && !s.hasFollowup && !hasReturnSwap {
		for idx := range res.Fires {
			fe := &res.Fires[idx]
			if fe.Template != dpSkillE1 {
				continue
			}
			origEnd := fe.OnEnd
			origBlocked := fe.OnBlocked
			s.pendingChains++
			settled := false
			settleOnce := func() ActionResult {
				k.mu.Lock()
				defer k.mu.Unlock()
				if !settled {
					settled = true
					if s.pendingChains > 0 {
						s.pendingChains--
					}
				}
				return k.sanitizeBorrowedSessionLocked(actorID, s, ActionResult{}, time.Now().UnixMilli(), false)
			}
			fe.OnEnd = func(ex, ey int16) ActionResult {
				var inner ActionResult
				if origEnd != nil {
					inner = origEnd(ex, ey)
				}
				resSettle := settleOnce()
				mergeKakashiActionResult(&inner, &resSettle)
				return inner
			}
			fe.OnBlocked = func() ActionResult {
				var inner ActionResult
				if origBlocked != nil {
					inner = origBlocked()
				}
				resSettle := settleOnce()
				mergeKakashiActionResult(&inner, &resSettle)
				return inner
			}
		}
	}

	if hasReturnSwap {
		k.finalizeBorrowSlotLocked(actorID, s, &res, now, false)
	} else if !s.slotClosed && !s.hasFollowup && s.pendingChains == 0 {
		// Top E1 cast (no followup/async chain like TimeHunter/IronMan) OR final async E1/E2 settlement with no followup.
		k.finalizeBorrowSlotLocked(actorID, s, &res, now, true)
	} else {
		k.syncBorrowMirrorLocked()
	}
	return res
}

// finishThunderLocked executes the 50ms Thunder windup completion or CC cancel.
func (k *KakashiBehavior) finishThunderLocked(actorID uint32, camp uint8, startX, startY, lx, ly int16, ep uint64, controlled bool) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.epoch != ep {
		return ActionResult{}
	}
	k.readyUntilMS = 0
	k.readySkill = 0
	if controlled {
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: kkSkillThunder}},
		}
	}
	tNow := time.Now().UnixMilli()
	k.vanishUntilMS = tNow + 500
	k.thunderPending = true
	k.thunderAtMS = tNow + 500
	k.thunderX = lx
	k.thunderY = ly
	return ActionResult{
		ImmuneMS: 500,
		Moves: []MoveEvent{{
			TargetID: 0,
			DestX:    lx,
			DestY:    ly,
			Speed:    0,
			MoveType: 5,
		}},
		Buffs: []BuffEvent{
			{TargetID: actorID, TemplateID: kkBuffThVanish, InstID: kkBuffThVanish, Stacks: 1, DurationMS: 500},
		},
		Objects: []ObjectEvent{
			{Template: kkObjThStart, PosX: startX, PosY: startY, Camp: camp, OwnerID: actorID, LifeMS: 700, DestroyOnExpire: true},
			{Template: kkObjThEnd, PosX: lx, PosY: ly, Camp: camp, OwnerID: actorID, LifeMS: 500, DestroyOnExpire: true},
		},
		Skills: []SkillEvent{{
			Template: kkSkillThunder,
			TargetID: actorID,
			StartX:   startX,
			StartY:   startY,
			DestX:    lx,
			DestY:    ly,
			Ready:    0,
		}},
	}
}

func (k *KakashiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	isEarlyClose := slotNo == 2 && k.kamuiActive
	isBorrowedCast := slotNo == 1 && k.slotBorrow != nil && !k.slotBorrow.slotClosed
	if ctx.SlotOnCD && !isEarlyClose && !isBorrowedCast {
		return ActionResult{}
	}
	if !isEarlyClose && (k.readyUntilMS > now || k.vanishUntilMS > now || k.dashUntilMS > now) {
		return ActionResult{}
	}
	if !isEarlyClose && (slotNo == 0 || slotNo == 3 || slotNo == 10) && destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if basicSess := k.activeBorrowedBasicSessionLocked(now); basicSess != nil {
			borrowedCtx := *ctx
			borrowedCtx.TankID = basicSess.tankID
			borrowedCtx.Config = ctx.Config
			borrowedCtx.SlotOnCD = false
			borrowedCtx.IsBorrowed = true
			bRes := basicSess.beh.OnUseSkill(&borrowedCtx, 0, targetID, destX, destY)
			if bRes.HasEffects() {
				bRes.BypassMPCost = true
				bRes = k.sanitizeBorrowedSessionLocked(ctx.ActorID, basicSess, bRes, now, false)
				k.appendBreakStealth(ctx, now, &bRes, basicSess, true)
				return bRes
			}
		}
		if k.empoweredUntilMS > now {
			k.empoweredUntilMS = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 300, false)
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
			ep := k.epoch
			actorID := ctx.ActorID
			camp := ctx.Camp
			startX, startY := ctx.PosX, ctx.PosY
			k.readyUntilMS = now + 50
			k.readySkill = kkSkillThunder

			thunderFn := func(live *DelayedContext) ActionResult {
				return k.finishThunderLocked(actorID, camp, startX, startY, lx, ly, ep, live != nil && live.Controlled)
			}
			res := ActionResult{
				BypassMPCost: true,
				Cooldowns: []CooldownEvent{{
					SlotNo:        0,
					SkillID:       kkBasicDart,
					CooldownMS:    BasicFireCooldownMS(ctx),
					ExactCooldown: true,
				}},
				SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: kkBasicDart, PreserveCooldown: true}},
				Moves: []MoveEvent{{
					TargetID: 0,
					DestX:    startX,
					DestY:    startY,
					Speed:    0,
					MoveType: 5,
				}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: actorID, InstID: kkBuffEmpower},
				},
				Objects: []ObjectEvent{
					{Template: kkObjThWarn, PosX: lx, PosY: ly, Camp: camp, OwnerID: actorID, LifeMS: 450, DestroyOnExpire: true},
				},
				Skills: []SkillEvent{{
					Template: kkSkillThunder,
					TargetID: actorID,
					StartX:   startX,
					StartY:   startY,
					DestX:    lx,
					DestY:    ly,
					Ready:    1,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 50,
					Run:     func() ActionResult { return thunderFn(nil) },
					RunEx:   thunderFn,
				}},
			}
			k.appendBreakStealth(ctx, now, &res, nil, true)
			return res
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       kkBasicDart,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   kkBasicDart,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      583,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}
		k.appendBreakStealth(ctx, now, &res, nil, true)
		return res

	case 1:
		// Execute previously borrowed E skill (supports multi-stage E1 -> E2 swaps and lingering borrows)
		if k.slotBorrow != nil && !k.slotBorrow.slotClosed {
			sess := k.slotBorrow
			// While E1 has been cast and async follow-up hasn't unlocked (e.g. Lu Bu 50ms windup), reject duplicate presses.
			if sess.e1Cast && !sess.hasFollowup {
				return ActionResult{}
			}
			wasE1 := !sess.e1Cast
			hadFollowup := sess.hasFollowup

			borrowedCtx := *ctx
			borrowedCtx.TankID = sess.tankID
			borrowedCtx.Config = ctx.Config // borrowed_e.py: retain Kakashi's stats
			borrowedCtx.SlotOnCD = false
			borrowedCtx.IsBorrowed = true
			res := sess.beh.OnUseSkill(&borrowedCtx, 1, targetID, destX, destY)
			if !res.HasEffects() {
				return ActionResult{}
			}

			sess.e1Cast = true
			if hadFollowup {
				// Consuming E2 ends the follow-up readiness until/unless donor returns another follow-up swap.
				sess.hasFollowup = false
			}
			sess.expiresAtMS = now + 6000
			if sess.expiresAtMS > k.borrowTickUntilMS {
				k.borrowTickUntilMS = sess.expiresAtMS
			}
			if wasE1 {
				alreadyLive := false
				for _, ls := range k.liveBorrows {
					if ls == sess {
						alreadyLive = true
						break
					}
				}
				if !alreadyLive {
					k.liveBorrows = append(k.liveBorrows, sess)
				}
			}

			k.empoweredUntilMS = now + 2500
			res.BypassMPCost = true
			res.BypassCooldown = true
			res = k.sanitizeBorrowedSessionLocked(ctx.ActorID, sess, res, now, hadFollowup || (wasE1 && canAsyncFollowupTank(sess.tankID)))

			if !hasSlot0Swap(res.SlotSwaps) {
				res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
					SlotNo:           0,
					SkillID:          k.desiredSlot0SkillLocked(now),
					PreserveCooldown: true,
				})
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: kkBuffEmpower, InstID: kkBuffEmpower, Stacks: 1, DurationMS: 2500,
			})
			k.appendBreakStealth(ctx, now, &res, sess, true)
			return res
		}

		// Copy target tank's E skill (960px range, non-Kakashi living visible tank)
		var targetTankID uint32
		if len(ctx.Actors) > 0 {
			for _, a := range ctx.Actors {
				if a.ID == targetID && a.Alive && a.TankID != 0 && a.TankID != 10000055 {
					if a.Camp != ctx.Camp && a.Untargetable {
						break
					}
					if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 960 {
						targetTankID = a.TankID
					}
					break
				}
			}
			if targetTankID == 0 {
				return ActionResult{}
			}
		}

		k.empoweredUntilMS = now + 2500
		k.borrowCDUntilMS = now + int64(ScaleCooldownMS(10000, ctx.CDRPct))
		res := ActionResult{
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: kkBuffEmpower, InstID: kkBuffEmpower, Stacks: 1, DurationMS: 2500},
			},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: k.desiredSlot0SkillLocked(now), PreserveCooldown: true}},
			Skills: []SkillEvent{{
				Template: kkSkillE,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
		}
		if targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: kkBuffEMark,
				Stacks:     1,
				DurationMS: 1000,
			})
		}
		if targetTankID != 0 {
			donorCfg := GetTankConfig(targetTankID)
			if donorCfg != nil && donorCfg.Skills[0].SkillID != 0 {
				targetE := donorCfg.Skills[0].SkillID
				beh := NewTankBehavior(targetTankID)
				spawnCtx := *ctx
				spawnCtx.TankID = targetTankID
				spawnCtx.Config = donorCfg
				spawnCtx.IsBorrowed = true
				beh.OnSpawn(&spawnCtx)
				k.applyKurumiMemoryLocked(beh, now)

				k.borrowSerial++
				sess := &kkBorrowSession{
					id:           k.borrowSerial,
					beh:          beh,
					tankID:       targetTankID,
					donorSkillID: targetE,
				}
				k.slotBorrow = sess
				k.syncBorrowMirrorLocked()

				res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: kkSkillE, CooldownMS: 10000, ServerOnly: true}}
				res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
					SlotNo:             1,
					SkillID:            targetE,
					KeepServerCooldown: true,
				})
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: kkBuffECopied,
					InstID:     kkBuffECopied,
					Stacks:     1,
					DurationMS: 0,
				})
			} else {
				res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: kkSkillE, CooldownMS: 10000}}
			}
		} else {
			res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: kkSkillE, CooldownMS: 10000}}
		}
		k.appendBreakStealth(ctx, now, &res, nil, true)
		return res

	case 2:
		if k.kamuiActive {
			if now < k.kamuiOpenMS+1000 {
				return ActionResult{}
			}
			res := k.kamuiCleanupLocked(ctx.ActorID, false)
			res.BypassMPCost = true
			res.BypassCooldown = true
			return res
		}

		ep := k.epoch
		actorID := ctx.ActorID
		camp := ctx.Camp
		posX, posY := ctx.PosX, ctx.PosY
		k.readyUntilMS = now + 50
		k.readySkill = kkSkillSpace
		k.empoweredUntilMS = now + 2500

		kamuiReadyFn := func(live *DelayedContext) ActionResult {
			k.mu.Lock()
			defer k.mu.Unlock()
			if k.epoch != ep {
				return ActionResult{}
			}
			k.readyUntilMS = 0
			k.readySkill = 0
			k.kamuiPreObjID = 0
			if live != nil && live.Controlled {
				return ActionResult{
					SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: kkSkillSpace}},
				}
			}
			return ActionResult{
				Skills: []SkillEvent{{
					Template: kkSkillSpace,
					TargetID: actorID,
					StartX:   posX,
					StartY:   posY,
					DestX:    posX,
					DestY:    posY,
					Ready:    0,
				}},
				Objects: []ObjectEvent{{
					Template:        kkSkillSpace,
					PosX:            posX,
					PosY:            posY,
					Camp:            camp,
					OwnerID:         actorID,
					LifeMS:          250,
					DestroyOnExpire: false,
					OnSpawned: func(objID uint32) {
						k.mu.Lock()
						if k.epoch == ep {
							k.kamuiPreObjID = objID
						}
						k.mu.Unlock()
					},
				}},
				Delayed: []DelayedAction{{
					DelayMS: 250,
					Run: func() ActionResult {
						k.mu.Lock()
						defer k.mu.Unlock()
						if k.epoch != ep {
							return ActionResult{}
						}
						tNow := time.Now().UnixMilli()
						k.kamuiActive = true
						k.kamuiOpenMS = tNow
						k.kamuiFieldNextMS = tNow
						k.kamuiHealNextMS = tNow + 1000
						k.kamuiEndMS = tNow + 3000
						k.kamuiX = posX
						k.kamuiY = posY
						k.kamuiHeals = 0
						k.kamuiObj1ID = 0
						k.kamuiObj2ID = 0
						k.kamuiTargets = make(map[uint32]bool)
						var openObjs []ObjectEvent
						if k.kamuiPreObjID != 0 {
							openObjs = append(openObjs, ObjectEvent{Remove: true, ObjectID: k.kamuiPreObjID})
							k.kamuiPreObjID = 0
						}
						openObjs = append(openObjs,
							ObjectEvent{
								Template:        kkObjKamui1,
								PosX:            posX,
								PosY:            posY,
								Camp:            camp,
								OwnerID:         actorID,
								LifeMS:          3000,
								DestroyOnExpire: true,
								OnSpawned: func(objID uint32) {
									k.mu.Lock()
									k.kamuiObj1ID = objID
									k.mu.Unlock()
								},
							},
							ObjectEvent{
								Template:        kkObjKamui2,
								PosX:            posX,
								PosY:            posY,
								Camp:            camp,
								OwnerID:         actorID,
								LifeMS:          3000,
								DestroyOnExpire: false,
								OnSpawned: func(objID uint32) {
									k.mu.Lock()
									k.kamuiObj2ID = objID
									k.mu.Unlock()
								},
							},
						)
						return ActionResult{
							SlotSwaps: []SlotSwapEvent{
								{SlotNo: 2, SkillID: kkSkillSpClose, CooldownMS: 1000, KeepServerCooldown: true},
							},
							Buffs: []BuffEvent{
								{TargetID: actorID, TemplateID: kkBuffKmSwap, InstID: kkBuffKmSwap, Stacks: 1, DurationMS: 3000},
								{TargetID: actorID, TemplateID: kkBuffKmLock, InstID: kkBuffKmLock, Stacks: 1, DurationMS: 1000},
							},
							Objects: openObjs,
						}
					},
				}},
			}
		}

		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    kkSkillSpace,
				CooldownMS: 30000,
			}},
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: k.desiredSlot0SkillLocked(now), PreserveCooldown: true},
			},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    posX,
				DestY:    posY,
				Speed:    0,
				MoveType: 5,
			}},
			Buffs: []BuffEvent{
				{TargetID: actorID, TemplateID: kkBuffEmpower, InstID: kkBuffEmpower, Stacks: 1, DurationMS: 2500},
			},
			Skills: []SkillEvent{{
				Template: kkSkillSpace,
				TargetID: actorID,
				StartX:   posX,
				StartY:   posY,
				DestX:    posX,
				DestY:    posY,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run:     func() ActionResult { return kamuiReadyFn(nil) },
				RunEx:   kamuiReadyFn,
			}},
		}
		k.appendBreakStealth(ctx, now, &res, nil, true)
		return res

	case 3, 10:
		k.empoweredUntilMS = now + 2500
		k.counterUntilMS = now + 2000
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		lx, ly := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

		hitEnemyID, hitX, hitY, foundContact := findImmediateDashEnemy(ctx, 48)
		endX, endY := lx, ly
		if foundContact {
			endX, endY = ctx.PosX, ctx.PosY
		}

		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    kkSkillR,
				CooldownMS: 8000,
			}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: k.desiredSlot0SkillLocked(now), PreserveCooldown: true}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: kkBuffEmpower, InstID: kkBuffEmpower, Stacks: 1, DurationMS: 2500},
				{TargetID: ctx.ActorID, TemplateID: kkBuffRCounter, InstID: kkBuffRCounter, Stacks: 1, DurationMS: 2000},
			},
			Skills: []SkillEvent{{
				Template: kkSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    endX,
				DestY:    endY,
			}},
		}
		if foundContact {
			res.Moves = []MoveEvent{{
				TargetID: 0,
				DestX:    endX,
				DestY:    endY,
				Speed:    0,
				MoveType: 5,
				SendStop: true,
			}}
			exp := k.raikiriExplosion(ctx.ActorID, hitEnemyID, endX, endY, hitX, hitY)
			res.Skills = append(res.Skills, exp.Skills...)
			res.AreaHits = append(res.AreaHits, exp.AreaHits...)
		} else {
			dist := math.Hypot(float64(endX-ctx.PosX), float64(endY-ctx.PosY))
			unscaledDur := int64(math.Round(dist * 1000.0 / 720.0))
			if unscaledDur < 1 {
				unscaledDur = 1
			}
			scaledDur := GetGamePace().ScaleDashDuration(unscaledDur)
			if scaledDur < 50 {
				scaledDur = 50
			}
			res.Moves = []MoveEvent{{
				TargetID: 0,
				DestX:    endX,
				DestY:    endY,
				Speed:    720,
				MoveType: 3,
			}}
			ep := k.epoch
			actorID := ctx.ActorID
			k.dashUntilMS = now + scaledDur
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: actorID, TemplateID: kkBuffRDash, InstID: kkBuffRDash, Stacks: 1, DurationMS: uint32(scaledDur + 100)},
				BuffEvent{TargetID: actorID, TemplateID: kkBuffDashAuto, InstID: kkBuffDashAuto, Stacks: 1, DurationMS: uint32(scaledDur + 100)},
			)
			res.DashImpacts = []DashImpactEvent{{
				Camp:            ctx.Camp,
				StartX:          ctx.PosX,
				StartY:          ctx.PosY,
				DestX:           endX,
				DestY:           endY,
				Radius:          48,
				DurationMS:      unscaledDur,
				RequireBuff:     kkBuffRDash,
				IncludeMonsters: true,
				SkipOnMiss:      true,
				OnImpactTarget: func(hitTargetID uint32, impactX, impactY, stopX, stopY int16) ActionResult {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.epoch != ep || k.dashUntilMS == 0 {
						return ActionResult{}
					}
					k.dashUntilMS = 0
					out := k.raikiriExplosion(actorID, hitTargetID, stopX, stopY, impactX, impactY)
					out.Moves = []MoveEvent{{
						TargetID: 0,
						DestX:    stopX,
						DestY:    stopY,
						Speed:    0,
						MoveType: 5,
						SendStop: true,
					}}
					out.Buffs = []BuffEvent{
						{Remove: true, TargetID: actorID, InstID: kkBuffRDash},
						{Remove: true, TargetID: actorID, InstID: kkBuffDashAuto},
					}
					return out
				},
			}}
		}
		k.appendBreakStealth(ctx, now, &res, nil, true)
		return res
	}

	return ActionResult{}
}

func (k *KakashiBehavior) forwardBorrowedTakeDamageLocked(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool, now int64) ActionResult {
	var res ActionResult
	sessions := k.activeBorrowSessionsLocked()
	for _, s := range sessions {
		bCtx := *ctx
		bCtx.TankID = s.tankID
		bCtx.IsBorrowed = true
		if ctx.Rescued {
			bCtx.Killed = false
		}
		bRes := s.beh.OnTakeDamage(&bCtx, attackerID, damage, isSkill)
		if bRes.HasEffects() {
			bRes = k.sanitizeBorrowedSessionLocked(ctx.ActorID, s, bRes, now, false)
			mergeKakashiActionResult(&res, &bRes)
		}
	}
	return res
}

func (k *KakashiBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	if (ctx.Killed || ctx.Rescued) && now >= k.passiveCDUntilMS {
		res := k.triggerSubstitute(ctx, now, true)
		if ctx.Rescued && !ctx.Killed {
			bRes := k.forwardBorrowedTakeDamageLocked(ctx, attackerID, damage, isSkill, now)
			mergeKakashiActionResult(&res, &bRes)
			return res
		}
		// Should only reach here if passive rescued with ctx.Killed already false, or fallback death rescue.
		return res
	}
	if ctx.Killed {
		wasEmp := k.empoweredUntilMS > 0
		wasReady := k.readyUntilMS > now
		readySk := k.readySkill
		wasOpenSlot := k.slotBorrow != nil && !k.slotBorrow.slotClosed

		res := k.kamuiCleanupLocked(ctx.ActorID, false)
		bRes := k.forwardBorrowedTakeDamageLocked(ctx, attackerID, damage, isSkill, now)
		mergeKakashiActionResult(&res, &bRes)
		if wasOpenSlot && k.slotBorrow != nil {
			k.finalizeBorrowSlotLocked(ctx.ActorID, k.slotBorrow, &res, now, true)
		}

		k.epoch++
		k.readyUntilMS = 0
		k.readySkill = 0
		k.vanishUntilMS = 0
		k.dashUntilMS = 0
		k.empoweredUntilMS = 0
		k.counterUntilMS = 0
		k.stealthUntilMS = 0
		k.thunderPending = false
		k.slotBorrow = nil
		k.liveBorrows = nil
		k.borrowTickUntilMS = 0
		k.syncBorrowMirrorLocked()

		if wasReady && readySk != 0 {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: readySk})
		}
		if wasEmp {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: kkBasicDart, PreserveCooldown: true})
		}
		return res
	}

	var res ActionResult
	if damage > 0 {
		bRes := k.forwardBorrowedTakeDamageLocked(ctx, attackerID, damage, isSkill, now)
		mergeKakashiActionResult(&res, &bRes)
	}
	if isSkill && damage > 0 && k.counterUntilMS > now {
		k.counterUntilMS = 0
		subRes := k.triggerSubstitute(ctx, now, false)
		mergeKakashiActionResult(&res, &subRes)
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:   true,
			TargetID: ctx.ActorID,
			InstID:   kkBuffRCounter,
		})
		return res
	}
	if damage > 0 && k.stealthUntilMS > now {
		k.appendBreakStealth(ctx, now, &res, nil, false)
	}
	return res
}

func (k *KakashiBehavior) OnProjectileBlocked(ctx *ActorContext, attackerID uint32, alreadyReflected bool) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if ctx == nil {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	var res ActionResult
	for _, s := range k.activeBorrowSessionsLocked() {
		pb, ok := s.beh.(ProjectileBlockBehavior)
		if !ok {
			continue
		}
		bCtx := *ctx
		bCtx.TankID = s.tankID
		bCtx.IsBorrowed = true
		bRes := pb.OnProjectileBlocked(&bCtx, attackerID, alreadyReflected)
		if bRes.HasEffects() {
			bRes = k.sanitizeBorrowedSessionLocked(ctx.ActorID, s, bRes, now, false)
			mergeKakashiActionResult(&res, &bRes)
		}
	}
	return res
}

func (k *KakashiBehavior) OnReflectReply(ctx *ActorContext, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if ctx == nil {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	var res ActionResult
	for _, s := range k.activeBorrowSessionsLocked() {
		rr, ok := s.beh.(ReflectReplyBehavior)
		if !ok {
			continue
		}
		bCtx := *ctx
		bCtx.TankID = s.tankID
		bCtx.IsBorrowed = true
		bRes := rr.OnReflectReply(&bCtx, destX, destY)
		if bRes.HasEffects() {
			bRes = k.sanitizeBorrowedSessionLocked(ctx.ActorID, s, bRes, now, false)
			mergeKakashiActionResult(&res, &bRes)
		}
	}
	return res
}

func (k *KakashiBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if ctx == nil {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	var res ActionResult
	for _, s := range k.activeBorrowSessionsLocked() {
		cb, ok := s.beh.(ControlBehavior)
		if !ok {
			continue
		}
		bCtx := *ctx
		bCtx.TankID = s.tankID
		bCtx.IsBorrowed = true
		bRes := cb.OnControl(&bCtx, casterID, templateID)
		if bRes.HasEffects() {
			bRes = k.sanitizeBorrowedSessionLocked(ctx.ActorID, s, bRes, now, false)
			mergeKakashiActionResult(&res, &bRes)
		}
	}
	return res
}

func (k *KakashiBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if ctx == nil || template == kkBasicDart || template == kkSkillThunder {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	var res ActionResult
	for _, s := range k.activeBorrowSessionsLocked() {
		bCtx := *ctx
		bCtx.TankID = s.tankID
		bCtx.IsBorrowed = true
		bRes := s.beh.OnBulletHit(&bCtx, template, targetID)
		if bRes.HasEffects() {
			bRes = k.sanitizeBorrowedSessionLocked(ctx.ActorID, s, bRes, now, false)
			mergeKakashiActionResult(&res, &bRes)
		}
		if s.tankID == dpTankID && template == dpSkillE1 && targetID != 0 && s.hasFollowup && s.expiresAtMS < now+6500 {
			s.expiresAtMS = now + 6500
			if s.expiresAtMS > k.borrowTickUntilMS {
				k.borrowTickUntilMS = s.expiresAtMS
			}
		}
	}
	return res
}

func (k *KakashiBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if ctx == nil {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	var res ActionResult
	for _, s := range k.activeBorrowSessionsLocked() {
		bCtx := *ctx
		bCtx.TankID = s.tankID
		bCtx.IsBorrowed = true
		bRes := s.beh.OnKill(&bCtx, victimID)
		if bRes.HasEffects() {
			bRes = k.sanitizeBorrowedSessionLocked(ctx.ActorID, s, bRes, now, false)
			mergeKakashiActionResult(&res, &bRes)
		}
	}
	return res
}

func (k *KakashiBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	var res ActionResult
	if ctx.Controlled {
		if k.readyUntilMS > nowMs && k.readySkill != 0 {
			k.epoch++
			sk := k.readySkill
			k.readyUntilMS = 0
			k.readySkill = 0
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
		}
		if k.dashUntilMS > 0 {
			k.dashUntilMS = 0
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffRDash},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffDashAuto},
			)
		}
	}
	if k.dashUntilMS > 0 && nowMs >= k.dashUntilMS {
		k.dashUntilMS = 0
	}
	if k.vanishUntilMS > 0 && nowMs >= k.vanishUntilMS {
		k.vanishUntilMS = 0
	}

	if k.empoweredUntilMS > 0 && nowMs >= k.empoweredUntilMS {
		k.empoweredUntilMS = 0
		if k.activeBorrowedBasicSessionLocked(nowMs) == nil {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: kkBasicDart, PreserveCooldown: true})
		}
	}

	if k.thunderPending && nowMs >= k.thunderAtMS {
		k.thunderPending = false
		k.vanishUntilMS = 0
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffThVanish})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   kkSkillThunder,
			StartX:     k.thunderX,
			StartY:     k.thunderY,
			DestX:      k.thunderX,
			DestY:      k.thunderY,
			Radius:     120,
			School:     "true",
			DamageMult: 1.0,
			Basic:      true,
			OnHitBuffs: []uint32{kkBuffThStun},
		})
	}

	if len(k.liveBorrows) > 0 {
		kept := k.liveBorrows[:0]
		for _, s := range k.liveBorrows {
			if s == nil {
				continue
			}
			holdSession := false
			if hp, ok := s.beh.(borrowedSessionHoldProvider); ok && hp.ShouldHoldBorrowedSession(nowMs) {
				holdSession = true
			} else if bp, ok := s.beh.(borrowedBasicProvider); ok && bp.HasBorrowedBasicActive(nowMs) {
				holdSession = true
			}
			if holdSession {
				if s.expiresAtMS < nowMs+1500 {
					s.expiresAtMS = nowMs + 1500
				}
				if s.expiresAtMS > k.borrowTickUntilMS {
					k.borrowTickUntilMS = s.expiresAtMS
				}
			}
			if nowMs >= s.expiresAtMS {
				if !s.slotClosed {
					k.finalizeBorrowSlotLocked(ctx.ActorID, s, &res, nowMs, true)
				}
				continue
			}
			bCtx := *ctx
			bCtx.TankID = s.tankID
			bCtx.IsBorrowed = true
			bRes := s.beh.OnTick(&bCtx, nowMs)
			if bRes.HasEffects() {
				bRes = k.sanitizeBorrowedSessionLocked(ctx.ActorID, s, bRes, nowMs, false)
				mergeKakashiActionResult(&res, &bRes)
			}
			kept = append(kept, s)
		}
		k.liveBorrows = kept
		k.syncBorrowMirrorLocked()
	}

	if k.kamuiActive {
		if nowMs >= k.kamuiFieldNextMS && nowMs < k.kamuiEndMS {
			k.kamuiFieldNextMS += 250
			if k.kamuiTargets == nil {
				k.kamuiTargets = make(map[uint32]bool)
			}
			for _, a := range ctx.Actors {
				if a.Alive && a.ID != ctx.ActorID && math.Hypot(float64(a.X-k.kamuiX), float64(a.Y-k.kamuiY)) <= 228 {
					k.kamuiTargets[a.ID] = true
				}
			}
			if math.Hypot(float64(ctx.PosX-k.kamuiX), float64(ctx.PosY-k.kamuiY)) <= 192 {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: kkBuffKmDR,
					InstID:     kkBuffKmDR,
					Stacks:     1,
					DurationMS: 300,
				})
			}
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:               "circle",
				Template:            kkSkillSpace,
				StartX:              k.kamuiX,
				StartY:              k.kamuiY,
				DestX:               k.kamuiX,
				DestY:               k.kamuiY,
				Radius:              192,
				NoDamage:            true,
				SkipCasterAllyBuffs: true,
				OnHitBuffs:          []uint32{kkBuffKmStop, kkBuffKmDR},
				AllyBuffs:           []uint32{kkBuffKmStop, kkBuffKmDR},
			})
		}
		if nowMs >= k.kamuiHealNextMS && k.kamuiHeals < 3 {
			k.kamuiHeals++
			k.kamuiHealNextMS += 1000
			if math.Hypot(float64(ctx.PosX-k.kamuiX), float64(ctx.PosY-k.kamuiY)) <= 192 {
				maxHP := float64(ctx.MaxHP)
				if maxHP <= 0 && ctx.Config != nil {
					maxHP = float64(ctx.Config.HP)
				}
				if maxHP > 0 {
					res.HealSelfMaxPct += (0.75 * k.effectiveEnergyAtk(ctx)) / maxHP
				}
			}
		}
		if nowMs >= k.kamuiEndMS {
			endRes := k.kamuiCleanupLocked(ctx.ActorID, true)
			res.Objects = append(res.Objects, endRes.Objects...)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
			res.AreaHits = append(res.AreaHits,
				AreaHitEvent{
					Shape:                    "circle",
					Template:                 kkSkillSpace,
					StartX:                   k.kamuiX,
					StartY:                   k.kamuiY,
					DestX:                    k.kamuiX,
					DestY:                    k.kamuiY,
					Radius:                   192,
					School:                   "energy",
					DamageMult:               3.39,
					RequireHPLossForCallback: true,
					OnAreaHit:                k.skillHitBonusHandler(ctx.ActorID),
				},
				AreaHitEvent{
					Shape:      "circle",
					Template:   kkSkillSpace,
					StartX:     k.kamuiX,
					StartY:     k.kamuiY,
					DestX:      k.kamuiX,
					DestY:      k.kamuiY,
					Radius:     192,
					School:     "true",
					DamageMult: 0.50,
				},
			)
		}
	}

	return res
}
