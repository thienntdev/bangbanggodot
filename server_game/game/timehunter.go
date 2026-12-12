package game

import (
	"math"
	"sync"
	"time"
)

const (
	thBasicNormal  = uint32(325100) // Chất Tử Pháo (1.0x energy)
	thSkillE       = uint32(325201) // Hồi Ngược Thời Gian
	thBuffEPhase   = uint32(325213) // Pha 2 hồi ngược (1.5s)
	thRewindObj    = uint32(325221) // Dấu ấn vị trí cũ (3.5s)
	thPassiveBuff  = uint32(325401) // Phản Chấn Thời Không
	thBuffPassFX   = uint32(325412) // Hiệu ứng phản chấn (500ms)
	thBuffPassSlow = uint32(325413) // Làm chậm -25% (1s)
	thSkillR       = uint32(325501) // Trùng Động Thời Không
	thBuffRWarp    = uint32(325502) // Mở Recast 325701 (3.5s)
	thBuffRLock    = uint32(325503) // Khóa ngắn 300ms
	thWormObj      = uint32(325504) // Hố đen trùng động (3.8s)
	thSkillRBlast  = uint32(325521) // Nổ trùng động (192px 3.24x)
	thBuffRSlow    = uint32(325522) // Làm chậm -50% (1.5s)
	thSkillSpace   = uint32(325601) // Thời Không Hắc Động
	thBuffSpDR     = uint32(325605) // Giảm 50% sát thương nhận (500ms)
	thSpaceObj     = uint32(325614) // Vùng Thời Không Hắc Động (3.2s)
	thBuffSpEnd    = uint32(325621) // Hiệu ứng kết thúc Space (100ms)
	thSkillRWarp   = uint32(325701) // Recast dịch chuyển tới trùng động
)

var thRewindBuffs = []uint32{325201, 325202, 325211, 325212}
var thSpaceSelfBuffs = []uint32{325611, 325612, 325613}
var thSpaceHitBuffs = []uint32{325601, 325603, 325604, 325607}

// TimeHunterBehavior implements TankID 10000050 (Thợ Săn Thời Gian / TimeHunterActions).
type TimeHunterBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent  bool
	passiveReadyMS int64

	rewindActive  bool
	rewindX       int16
	rewindY       int16
	rewindDmg     int32
	rewindStartMS int64
	rewindPhaseMS int64
	rewindEndMS   int64

	readySlot     uint8
	readyAtMS     int64
	channelActive bool
	channelNextMS int64
	channelTicks  int

	wormActive bool
	wormUsed   bool
	wormX      int16
	wormY      int16
	wormSlotMS int64
	wormEndMS  int64
}

func init() {
	RegisterTankBehavior(10000050, func() ActorBehavior {
		return &TimeHunterBehavior{}
	})
}

func (t *TimeHunterBehavior) IsMoveLocked(nowMS int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.readySlot != 0 || t.channelActive
}

func (t *TimeHunterBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.spawnBuffSent = false
	t.passiveReadyMS = 0
	t.rewindActive = false
	t.rewindDmg = 0
	t.rewindPhaseMS = 0
	t.rewindEndMS = 0
	t.readySlot = 0
	t.readyAtMS = 0
	t.channelActive = false
	t.channelTicks = 0
	t.wormActive = false
	t.wormUsed = false
	t.wormSlotMS = 0
	t.wormEndMS = 0
}

func (t *TimeHunterBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	t.OnSpawn(ctx)
	t.mu.Lock()
	t.spawnBuffSent = true
	t.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: thPassiveBuff, InstID: thPassiveBuff, Stacks: 1}},
	}
}

func (t *TimeHunterBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.readySlot != 0 || t.channelActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   thBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}
	case 1:
		return t.useSkillELocked(ctx, now)
	case 2:
		return t.useSkillSpaceLocked(ctx, now)
	case 10:
		if t.wormActive && !t.wormUsed && now < t.wormSlotMS {
			if math.Hypot(float64(t.wormX-ctx.PosX), float64(t.wormY-ctx.PosY)) > 600 {
				return ActionResult{}
			}
			return t.useRWarpLocked(ctx, now)
		}
		if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 480 {
			return ActionResult{}
		}
		return t.useSkillRLocked(ctx, destX, destY, now)
	}
	return ActionResult{}
}

func (t *TimeHunterBehavior) useSkillELocked(ctx *ActorContext, now int64) ActionResult {
	t.rewindActive = true
	t.rewindX = ctx.PosX
	t.rewindY = ctx.PosY
	t.rewindDmg = 0
	t.rewindStartMS = now
	t.rewindPhaseMS = now + 2000
	t.rewindEndMS = now + 3500

	var buffs []BuffEvent
	for _, bid := range thRewindBuffs {
		dur := uint32(3500)
		if bid == 325212 {
			dur = 2000
		}
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: dur})
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: thSkillE, CooldownMS: 8000}},
		Skills:       []SkillEvent{{Template: thSkillE, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY}},
		Objects:      []ObjectEvent{{Template: thRewindObj, PosX: ctx.PosX, PosY: ctx.PosY, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3500, DestroyOnExpire: true}},
		Buffs:        buffs,
	}
}

func (t *TimeHunterBehavior) useSkillSpaceLocked(ctx *ActorContext, now int64) ActionResult {
	t.readySlot = 2
	t.readyAtMS = now + 200

	var buffs []BuffEvent
	for _, bid := range thSpaceSelfBuffs {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 3200})
	}
	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: thSkillSpace, CooldownMS: 30000}},
		Skills:       []SkillEvent{{Template: thSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY, Ready: 1}},
		Moves:        []MoveEvent{{DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}},
		Objects:      []ObjectEvent{{Template: thSpaceObj, PosX: ctx.PosX, PosY: ctx.PosY, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3200, DestroyOnExpire: true}},
		Buffs:        buffs,
	}
}

func (t *TimeHunterBehavior) useSkillRLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	t.wormActive = true
	t.wormUsed = false
	t.wormX = destX
	t.wormY = destY
	t.wormSlotMS = now + 3500
	t.wormEndMS = now + 3800

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: thSkillR, CooldownMS: 8000}},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:             10,
			SkillID:            thSkillRWarp,
			KeepServerCooldown: true,
		}},
		Skills: []SkillEvent{{Template: thSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY}},
		Objects: []ObjectEvent{
			{Template: thSkillR, PosX: destX, PosY: destY, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 300, DestroyOnExpire: true},
			{Template: thWormObj, PosX: destX, PosY: destY, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3800, DestroyOnExpire: true},
		},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: thBuffRWarp, InstID: thBuffRWarp, Stacks: 1, DurationMS: 3500},
			{TargetID: ctx.ActorID, TemplateID: thBuffRLock, InstID: thBuffRLock, Stacks: 1, DurationMS: 300},
		},
	}
}

func (t *TimeHunterBehavior) useRWarpLocked(ctx *ActorContext, now int64) ActionResult {
	t.wormUsed = true
	t.readySlot = 10
	t.readyAtMS = now + 50
	wx, wy := t.wormX, t.wormY

	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           10,
			SkillID:          thSkillR,
			PreserveCooldown: true,
		}},
		Buffs:  []BuffEvent{{TargetID: ctx.ActorID, TemplateID: thBuffRWarp, InstID: thBuffRWarp, Remove: true}},
		Skills: []SkillEvent{{Template: thSkillRWarp, StartX: ctx.PosX, StartY: ctx.PosY, DestX: wx, DestY: wy, Ready: 1}},
		Moves:  []MoveEvent{{DestX: ctx.PosX, DestY: ctx.PosY, MoveType: 5}},
	}
}

func (t *TimeHunterBehavior) interruptChannelLocked(ctx *ActorContext) ActionResult {
	slot := t.readySlot
	wasChannel := t.channelActive
	t.readySlot = 0
	t.readyAtMS = 0
	t.channelActive = false

	var res ActionResult
	if slot == 10 {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: thSkillRWarp})
	} else if slot == 2 || wasChannel {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: thSkillSpace})
		for _, bid := range append(thSpaceSelfBuffs, thBuffSpDR) {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true})
		}
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffSpEnd, InstID: thBuffSpEnd, Stacks: 1, DurationMS: 100})
	}
	return res
}

func (t *TimeHunterBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if damage <= 0 && !ctx.Killed && !ctx.Controlled {
		return ActionResult{}
	}
	if damage > 0 && t.rewindActive {
		t.rewindDmg += damage
	}

	var res ActionResult
	if (t.readySlot != 0 || t.channelActive) && (ctx.Killed || ctx.Controlled) {
		intRes := t.interruptChannelLocked(ctx)
		res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
		res.Buffs = append(res.Buffs, intRes.Buffs...)
	}
	if ctx.Killed && t.rewindActive {
		t.rewindActive = false
		for _, bid := range append(thRewindBuffs, thBuffEPhase) {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true})
		}
	}

	now := time.Now().UnixMilli()
	if !ctx.Killed && damage > 0 && !isSkill && !ctx.AttackerDead && now >= t.passiveReadyMS {
		t.passiveReadyMS = now + 1000
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffPassFX, InstID: thBuffPassFX, Stacks: 1, DurationMS: 500})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:       "circle",
			Template:    thPassiveBuff,
			StartX:      ctx.PosX,
			StartY:      ctx.PosY,
			DestX:       ctx.PosX,
			DestY:       ctx.PosY,
			Radius:      192,
			ExactCenter: true,
			School:      "energy",
			DamageMult:  1.5,
			OnHitBuffs:  []uint32{thBuffPassSlow},
		})
	}
	return res
}

func (t *TimeHunterBehavior) buildPulseAreaHits(ctx *ActorContext, index int) []AreaHitEvent {
	var hits []AreaHitEvent
	if index == 0 {
		return []AreaHitEvent{{
			Shape:        "circle",
			Template:     thSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       264,
			ExactCenter:  true,
			NoDamage:     true,
			OnHitBuffs:   thSpaceHitBuffs,
			PushTargets:  true,
			PushDestX:    ctx.PosX,
			PushDestY:    ctx.PosY,
			PushMaxDist:  27,
			PushStopDist: 72,
			PushSpeed:    90,
			PushMoveType: 1,
		}}
	}

	var onHit []uint32
	push := false
	if index < 10 {
		onHit = thSpaceHitBuffs
		push = true
	}

	if len(ctx.Actors) == 0 && len(ctx.NPCs) == 0 {
		return []AreaHitEvent{{
			Shape:        "circle",
			Template:     thSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       264,
			ExactCenter:  true,
			School:       "energy",
			DamageMult:   1.26,
			Periodic:     true,
			OnHitBuffs:   onHit,
			PushTargets:  push,
			PushDestX:    ctx.PosX,
			PushDestY:    ctx.PosY,
			PushMaxDist:  27,
			PushStopDist: 72,
			PushSpeed:    90,
			PushMoveType: 1,
		}}
	}

	for _, a := range ctx.Actors {
		if !a.Alive || a.Camp == ctx.Camp {
			continue
		}
		d := math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY))
		if d <= 264 {
			mult := 1.26 - 0.63*d/264.0
			hits = append(hits, AreaHitEvent{
				Shape:        "circle",
				Template:     thSkillSpace,
				TargetID:     a.ID,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        ctx.PosX,
				DestY:        ctx.PosY,
				Radius:       264,
				ExactCenter:  true,
				School:       "energy",
				DamageMult:   mult,
				Periodic:     true,
				OnHitBuffs:   onHit,
				PushTargets:  push,
				PushDestX:    ctx.PosX,
				PushDestY:    ctx.PosY,
				PushMaxDist:  27,
				PushStopDist: 72,
				PushSpeed:    90,
				PushMoveType: 1,
			})
		}
	}
	for _, n := range ctx.NPCs {
		if !n.Alive || n.Camp == ctx.Camp || n.IsStructure {
			continue
		}
		d := math.Hypot(float64(n.X-ctx.PosX), float64(n.Y-ctx.PosY))
		if d <= 264 {
			mult := 1.26 - 0.63*d/264.0
			hits = append(hits, AreaHitEvent{
				Shape:        "circle",
				Template:     thSkillSpace,
				TargetID:     n.ID,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        ctx.PosX,
				DestY:        ctx.PosY,
				Radius:       264,
				ExactCenter:  true,
				School:       "energy",
				DamageMult:   mult,
				Periodic:     true,
				OnHitBuffs:   onHit,
				PushTargets:  push,
				PushDestX:    ctx.PosX,
				PushDestY:    ctx.PosY,
				PushMaxDist:  27,
				PushStopDist: 72,
				PushSpeed:    90,
				PushMoveType: 1,
			})
		}
	}
	return hits
}

func (t *TimeHunterBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	if !t.spawnBuffSent {
		t.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thPassiveBuff, InstID: thPassiveBuff, Stacks: 1})
	}

	// 1. E Rewind lifecycle (2s immunity -> 1.5s phase interruptible by silence/CC -> 3.5s rewind)
	if t.rewindActive {
		if ctx.AttackerDead || (nowMs >= t.rewindStartMS+2000 && ctx.Silenced) {
			t.rewindActive = false
			for _, bid := range append(thRewindBuffs, thBuffEPhase) {
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true})
			}
		} else {
			if t.rewindPhaseMS > 0 && nowMs >= t.rewindPhaseMS {
				t.rewindPhaseMS = 0
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffEPhase, InstID: thBuffEPhase, Stacks: 1, DurationMS: 1500})
			}
			if nowMs >= t.rewindEndMS {
				t.rewindActive = false
				rx, ry := t.rewindX, t.rewindY
				dmg := t.rewindDmg
				t.rewindDmg = 0
				lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, rx, ry, ctx.Bounds)
				maxHP := float64(2800)
				if ctx != nil && ctx.Config != nil && ctx.Config.HP > 0 {
					maxHP = float64(ctx.Config.HP)
				}
				healPct := float64(dmg) / maxHP
				if healPct > 1.0 {
					healPct = 1.0
				}
				res.Moves = append(res.Moves, MoveEvent{DestX: lx, DestY: ly, Speed: 0, MoveType: 5})
				res.HealSelfMaxPct += healPct
				for _, bid := range append(thRewindBuffs, thBuffEPhase) {
					res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true})
				}
			}
		}
	}

	// 2. R wormhole slot swap & end blast (3.5s / 3.8s)
	if t.wormActive {
		if t.wormSlotMS > 0 && nowMs >= t.wormSlotMS {
			t.wormSlotMS = 0
			if !t.wormUsed {
				t.wormUsed = true
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffRWarp, InstID: thBuffRWarp, Remove: true})
				res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
					SlotNo:           10,
					SkillID:          thSkillR,
					PreserveCooldown: true,
				})
			}
		}
		if nowMs >= t.wormEndMS {
			t.wormActive = false
			wx, wy := t.wormX, t.wormY
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "circle",
				Template:    thSkillRBlast,
				StartX:      wx,
				StartY:      wy,
				DestX:       wx,
				DestY:       wy,
				Radius:      192,
				ExactCenter: true,
				School:      "energy",
				DamageMult:  3.24,
				OnHitBuffs:  []uint32{thBuffRSlow},
			})
		}
	}

	// 3. Ready windups (Space 200ms -> pulse 0; R Warp 50ms -> blink)
	if t.readySlot != 0 {
		if ctx.Controlled || ctx.AttackerDead {
			intRes := t.interruptChannelLocked(ctx)
			res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
			res.Buffs = append(res.Buffs, intRes.Buffs...)
		} else if nowMs >= t.readyAtMS {
			slot := t.readySlot
			t.readySlot = 0
			t.readyAtMS = 0
			if slot == 10 {
				lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, t.wormX, t.wormY, ctx.Bounds)
				res.Skills = append(res.Skills, SkillEvent{Template: thSkillRWarp, StartX: ctx.PosX, StartY: ctx.PosY, DestX: lx, DestY: ly})
				res.Moves = append(res.Moves, MoveEvent{DestX: lx, DestY: ly, Speed: 0, MoveType: 5})
			} else if slot == 2 {
				t.channelActive = true
				t.channelTicks = 0
				t.channelNextMS = nowMs + 300
				res.Skills = append(res.Skills, SkillEvent{Template: thSkillSpace, TargetID: ctx.ActorID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY})
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffSpDR, InstID: thBuffSpDR, Stacks: 1, DurationMS: 500})
				res.AreaHits = append(res.AreaHits, t.buildPulseAreaHits(ctx, 0)...)
			}
		}
	}

	// 4. Space channel pulses 1..10 (every 300ms)
	if t.channelActive {
		if ctx.Controlled || ctx.AttackerDead {
			intRes := t.interruptChannelLocked(ctx)
			res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
			res.Buffs = append(res.Buffs, intRes.Buffs...)
		} else if nowMs >= t.channelNextMS {
			t.channelTicks++
			t.channelNextMS += 300
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffSpDR, InstID: thBuffSpDR, Stacks: 1, DurationMS: 500})
			res.AreaHits = append(res.AreaHits, t.buildPulseAreaHits(ctx, t.channelTicks)...)
			if t.channelTicks >= 10 {
				t.channelActive = false
				res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: thSkillSpace})
				for _, bid := range append(thSpaceSelfBuffs, thBuffSpDR) {
					res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true})
				}
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffSpEnd, InstID: thBuffSpEnd, Stacks: 1, DurationMS: 100})
			}
		}
	}

	return res
}
