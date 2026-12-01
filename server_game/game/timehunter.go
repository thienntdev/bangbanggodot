package game

import (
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
	castEpoch      uint64
	passiveReadyMS int64

	rewindActive bool
	rewindX      int16
	rewindY      int16
	rewindDmg    int32

	readySlot     uint8
	channelActive bool
	channelNextMS int64
	channelTicks  int

	wormActive bool
	wormUsed   bool
	wormX      int16
	wormY      int16
	wormEndMS  int64
}

func init() {
	RegisterTankBehavior(10000050, func() ActorBehavior {
		return &TimeHunterBehavior{}
	})
}

func (t *TimeHunterBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.spawnBuffSent = false
	t.castEpoch++
	t.passiveReadyMS = 0
	t.rewindActive = false
	t.rewindDmg = 0
	t.readySlot = 0
	t.channelActive = false
	t.channelTicks = 0
	t.wormActive = false
	t.wormUsed = false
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
		if t.wormActive && !t.wormUsed && now < t.wormEndMS {
			return t.useRWarpLocked(ctx)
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
	epoch := t.castEpoch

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
		Delayed: []DelayedAction{
			{
				DelayMS: 2000,
				Run: func() ActionResult {
					t.mu.Lock()
					ok := t.castEpoch == epoch && t.rewindActive
					t.mu.Unlock()
					if !ok {
						return ActionResult{}
					}
					return ActionResult{
						Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: thBuffEPhase, InstID: thBuffEPhase, Stacks: 1, DurationMS: 1500}},
					}
				},
			},
			{
				DelayMS: 3500,
				Run: func() ActionResult {
					t.mu.Lock()
					if t.castEpoch != epoch || !t.rewindActive {
						t.mu.Unlock()
						return ActionResult{}
					}
					t.rewindActive = false
					rx, ry := t.rewindX, t.rewindY
					dmg := t.rewindDmg
					t.rewindDmg = 0
					t.mu.Unlock()

					lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, rx, ry, ctx.Bounds)
					maxHP := float64(2800)
					if ctx != nil && ctx.Config != nil && ctx.Config.HP > 0 {
						maxHP = float64(ctx.Config.HP)
					}
					healPct := float64(dmg) / maxHP
					if healPct > 1.0 {
						healPct = 1.0
					}

					var rm []BuffEvent
					for _, bid := range append(thRewindBuffs, thBuffEPhase) {
						rm = append(rm, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true})
					}
					return ActionResult{
						Moves:          []MoveEvent{{DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
						HealSelfMaxPct: healPct,
						Buffs:          rm,
					}
				},
			},
		},
	}
}

func (t *TimeHunterBehavior) useSkillSpaceLocked(ctx *ActorContext, now int64) ActionResult {
	t.readySlot = 2
	epoch := t.castEpoch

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
		Delayed: []DelayedAction{{
			DelayMS: 200,
			Run: func() ActionResult {
				t.mu.Lock()
				if t.castEpoch != epoch || t.readySlot != 2 {
					t.mu.Unlock()
					return ActionResult{}
				}
				t.readySlot = 0
				t.channelActive = true
				t.channelNextMS = time.Now().UnixMilli() + 300
				t.channelTicks = 0
				t.mu.Unlock()

				return ActionResult{
					Skills: []SkillEvent{{Template: thSkillSpace, TargetID: ctx.ActorID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY}},
					Buffs:  []BuffEvent{{TargetID: ctx.ActorID, TemplateID: thBuffSpDR, InstID: thBuffSpDR, Stacks: 1, DurationMS: 500}},
					AreaHits: []AreaHitEvent{{
						Shape:        "circle",
						Template:     thSkillSpace,
						StartX:       ctx.PosX,
						StartY:       ctx.PosY,
						DestX:        ctx.PosX,
						DestY:        ctx.PosY,
						Radius:       264,
						OnHitBuffs:   thSpaceHitBuffs,
						PushTargets:  true,
						PushDestX:    ctx.PosX,
						PushDestY:    ctx.PosY,
						PushSpeed:    90,
						PushMoveType: 1,
					}},
				}
			},
		}},
	}
}

func (t *TimeHunterBehavior) useSkillRLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
	t.wormActive = true
	t.wormUsed = false
	t.wormX = tx
	t.wormY = ty
	t.wormEndMS = now + 3500

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: thSkillR, CooldownMS: 8000}},
		SlotSwaps:    []SlotSwapEvent{{SlotNo: 10, SkillID: thSkillRWarp}},
		Skills:       []SkillEvent{{Template: thSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
		Objects: []ObjectEvent{
			{Template: thSkillR, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 300, DestroyOnExpire: true},
			{Template: thWormObj, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3800, DestroyOnExpire: true},
		},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: thBuffRWarp, InstID: thBuffRWarp, Stacks: 1, DurationMS: 3500},
			{TargetID: ctx.ActorID, TemplateID: thBuffRLock, InstID: thBuffRLock, Stacks: 1, DurationMS: 300},
		},
		Delayed: []DelayedAction{{
			DelayMS: 3800,
			Run: func() ActionResult {
				t.mu.Lock()
				t.wormActive = false
				t.mu.Unlock()
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   thSkillRBlast,
						StartX:     tx,
						StartY:     ty,
						DestX:      tx,
						DestY:      ty,
						Radius:     192,
						School:     "energy",
						DamageMult: 3.24,
						OnHitBuffs: []uint32{thBuffRSlow},
					}},
				}
			},
		}},
	}
}

func (t *TimeHunterBehavior) useRWarpLocked(ctx *ActorContext) ActionResult {
	t.wormUsed = true
	t.readySlot = 10
	epoch := t.castEpoch
	wx, wy := t.wormX, t.wormY

	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		SlotSwaps:      []SlotSwapEvent{{SlotNo: 10, SkillID: thSkillR}},
		Buffs:          []BuffEvent{{TargetID: ctx.ActorID, TemplateID: thBuffRWarp, InstID: thBuffRWarp, Remove: true}},
		Skills:         []SkillEvent{{Template: thSkillRWarp, StartX: ctx.PosX, StartY: ctx.PosY, DestX: wx, DestY: wy, Ready: 1}},
		Delayed: []DelayedAction{{
			DelayMS: 50,
			Run: func() ActionResult {
				t.mu.Lock()
				if t.castEpoch != epoch || t.readySlot != 10 {
					t.mu.Unlock()
					return ActionResult{}
				}
				t.readySlot = 0
				t.mu.Unlock()

				lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, wx, wy, ctx.Bounds)
				return ActionResult{
					Skills: []SkillEvent{{Template: thSkillRWarp, StartX: ctx.PosX, StartY: ctx.PosY, DestX: lx, DestY: ly}},
					Moves:  []MoveEvent{{DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
				}
			},
		}},
	}
}

func (t *TimeHunterBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if damage <= 0 {
		return ActionResult{}
	}
	if t.rewindActive {
		t.rewindDmg += damage
	}

	var res ActionResult
	if t.readySlot == 2 || t.channelActive {
		t.readySlot = 0
		t.channelActive = false
		t.castEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: thSkillSpace})
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffSpEnd, InstID: thBuffSpEnd, Stacks: 1, DurationMS: 100})
	}

	now := time.Now().UnixMilli()
	if !isSkill && now >= t.passiveReadyMS {
		t.passiveReadyMS = now + 1000
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffPassFX, InstID: thBuffPassFX, Stacks: 1, DurationMS: 500})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   thPassiveBuff,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     192,
			School:     "energy",
			DamageMult: 1.5,
			OnHitBuffs: []uint32{thBuffPassSlow},
		})
	}
	return res
}

func (t *TimeHunterBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	if !t.spawnBuffSent {
		t.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thPassiveBuff, InstID: thPassiveBuff, Stacks: 1})
	}

	if t.wormActive && nowMs >= t.wormEndMS {
		t.wormActive = false
		if !t.wormUsed {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 10, SkillID: thSkillR})
		}
	}

	if t.channelActive && nowMs >= t.channelNextMS {
		t.channelTicks++
		t.channelNextMS += 300
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffSpDR, InstID: thBuffSpDR, Stacks: 1, DurationMS: 500})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:        "circle",
			Template:     thSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       264,
			School:       "energy",
			DamageMult:   1.26,
			OnHitBuffs:   thSpaceHitBuffs,
			PushTargets:  true,
			PushDestX:    ctx.PosX,
			PushDestY:    ctx.PosY,
			PushSpeed:    90,
			PushMoveType: 1,
		})
		if t.channelTicks >= 10 {
			t.channelActive = false
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: thSkillSpace})
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: thBuffSpEnd, InstID: thBuffSpEnd, Stacks: 1, DurationMS: 100})
		}
	}

	return res
}
