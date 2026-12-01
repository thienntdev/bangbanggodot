package game

import (
	"sync"
	"time"
)

const (
	thorBasicNormal  = uint32(313100) // Điện Năng Chấn Đãng
	thorPassiveBuff  = uint32(313101) // Tĩnh Điện Quá Tải
	thorBuffImmune   = uint32(313121) // Miễn nhiễm đánh dấu (3s)
	thorBuffCharge1  = uint32(313131) // Siêu Năng Điện Hà tầng 1 (4s)
	thorBuffCharge2  = uint32(313132) // Siêu Năng Điện Hà tầng 2 (4s)
	thorBuffCharge3  = uint32(313133) // Siêu Năng Điện Hà tầng 3 - Choáng 1.5s
	thorSkillE       = uint32(313201) // Thiểm Điện Đạn Xạ
	thorSkillEChain  = uint32(313211) // Cầu sét nảy chuỗi
	thorSkillSpace   = uint32(313301) // Lôi Thần Chi Chùy
	thorFieldObj     = uint32(313302) // Vùng sét Lôi Thần (4s)
	thorBuffSpSlow   = uint32(313312) // Làm chậm -50% (2s)
	thorSkillR       = uint32(313401) // Lôi Điện Đả Kích (visual 500ms)
	thorSkillRObj2   = uint32(313402) // Điểm nổ sét R (600ms)
	thorBuffRStun    = uint32(313412) // Choáng 1s
)

// ThorBehavior implements TankID 10000039 (Thor / ThorActions).
type ThorBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64

	eCount        int
	eNextChargeMS int64

	spaceReady bool

	fieldActive bool
	fieldX      int16
	fieldY      int16
	fieldEndMS  int64
	fieldNextMS int64
	fieldTicks  int

	chargeStacks map[uint32]int
	chargeExpiry map[uint32]int64
	immuneUntil  map[uint32]int64
}

func init() {
	RegisterTankBehavior(10000039, func() ActorBehavior {
		return &ThorBehavior{}
	})
}

func (t *ThorBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.spawnBuffSent = false
	t.castEpoch++
	t.eCount = 2
	t.eNextChargeMS = 0
	t.spaceReady = false
	t.fieldActive = false
	t.fieldTicks = 0
	t.chargeStacks = make(map[uint32]int)
	t.chargeExpiry = make(map[uint32]int64)
	t.immuneUntil = make(map[uint32]int64)
}

func (t *ThorBehavior) applyChargeLocked(targetID uint32, now int64) []BuffEvent {
	if targetID == 0 {
		return nil
	}
	if until, ok := t.immuneUntil[targetID]; ok && now < until {
		return nil
	}
	stage := 0
	if exp, ok := t.chargeExpiry[targetID]; ok && now < exp {
		stage = t.chargeStacks[targetID]
	}

	var out []BuffEvent
	out = append(out,
		BuffEvent{TargetID: targetID, TemplateID: thorBuffCharge1, InstID: thorBuffCharge1, Remove: true},
		BuffEvent{TargetID: targetID, TemplateID: thorBuffCharge2, InstID: thorBuffCharge2, Remove: true},
	)
	if stage >= 2 {
		t.chargeStacks[targetID] = 0
		t.chargeExpiry[targetID] = 0
		t.immuneUntil[targetID] = now + 3000
		out = append(out,
			BuffEvent{TargetID: targetID, TemplateID: thorBuffImmune, InstID: thorBuffImmune, Stacks: 1, DurationMS: 3000},
			BuffEvent{TargetID: targetID, TemplateID: thorBuffCharge3, InstID: thorBuffCharge3, Stacks: 1, DurationMS: 1500},
		)
		return out
	}
	nextStage := stage + 1
	t.chargeStacks[targetID] = nextStage
	t.chargeExpiry[targetID] = now + 4000
	bid := thorBuffCharge1
	if nextStage == 2 {
		bid = thorBuffCharge2
	}
	out = append(out, BuffEvent{TargetID: targetID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 4000})
	return out
}

func (t *ThorBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.spaceReady {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   thorBasicNormal,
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
		if t.eCount <= 0 {
			return ActionResult{}
		}
		t.eCount--
		if t.eNextChargeMS == 0 {
			t.eNextChargeMS = now + 6000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: thorSkillE, CooldownMS: 3000}},
			Fires: []FireEvent{{
				Template:   thorSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      600,
				DamageMult: 1.93,
				School:     "energy",
				TargetID:   targetID,
			}},
		}
	case 2:
		return t.useSkillSpace(ctx, destX, destY)
	case 10:
		return t.useSkillR(ctx, destX, destY)
	}
	return ActionResult{}
}

func (t *ThorBehavior) useSkillSpace(ctx *ActorContext, destX, destY int16) ActionResult {
	t.spaceReady = true
	epoch := t.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: thorSkillSpace, CooldownMS: 25000}},
		Skills: []SkillEvent{{
			Template: thorSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 150,
			Run: func() ActionResult {
				t.mu.Lock()
				if t.castEpoch != epoch || !t.spaceReady {
					t.mu.Unlock()
					return ActionResult{}
				}
				t.spaceReady = false
				t.mu.Unlock()

				return ActionResult{
					Fires: []FireEvent{{
						Template:   thorSkillSpace,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      tx,
						DestY:      ty,
						Speed:      900,
						DamageMult: 1.7,
						School:     "energy",
					}},
					Delayed: []DelayedAction{{
						DelayMS: 800,
						Run: func() ActionResult {
							now := time.Now().UnixMilli()
							t.mu.Lock()
							t.fieldActive = true
							t.fieldX = tx
							t.fieldY = ty
							t.fieldEndMS = now + 4000
							t.fieldNextMS = now + 900
							t.fieldTicks = 0
							t.mu.Unlock()

							return ActionResult{
								Objects: []ObjectEvent{{
									Template:        thorFieldObj,
									PosX:            tx,
									PosY:            ty,
									Camp:            ctx.Camp,
									OwnerID:         ctx.ActorID,
									LifeMS:          4000,
									DestroyOnExpire: true,
								}},
								AreaHits: []AreaHitEvent{{
									Shape:      "circle",
									Template:   thorSkillSpace,
									StartX:     tx,
									StartY:     ty,
									DestX:      tx,
									DestY:      ty,
									Radius:     192,
									School:     "energy",
									DamageMult: 1.7,
								}},
							}
						},
					}},
				}
			},
		}},
	}
}

func (t *ThorBehavior) useSkillR(ctx *ActorContext, destX, destY int16) ActionResult {
	epoch := t.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: thorSkillR, CooldownMS: 8000}},
		Objects: []ObjectEvent{
			{Template: thorSkillR, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 500, DestroyOnExpire: true},
			{Template: thorSkillRObj2, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 600, DestroyOnExpire: true},
		},
		Delayed: []DelayedAction{{
			DelayMS: 600,
			Run: func() ActionResult {
				t.mu.Lock()
				cancelled := t.castEpoch != epoch
				t.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   thorSkillR,
						StartX:     tx,
						StartY:     ty,
						DestX:      tx,
						DestY:      ty,
						Radius:     120,
						School:     "energy",
						DamageMult: 2.29,
						OnHitBuffs: []uint32{thorBuffRStun},
					}},
				}
			},
		}},
	}
}

func (t *ThorBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case thorSkillE:
		res := ActionResult{
			Buffs: t.applyChargeLocked(targetID, now),
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   thorSkillEChain,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     336,
				School:     "energy",
				DamageMult: 1.93 * 0.75,
			}},
		}
		return res
	case thorSkillSpace:
		return ActionResult{
			Buffs: t.applyChargeLocked(targetID, now),
		}
	}
	return ActionResult{}
}

func (t *ThorBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.spaceReady && damage > 0 {
		t.spaceReady = false
		t.castEpoch++
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: thorSkillSpace}},
			Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: thorSkillSpace, CooldownMS: 10000}},
		}
	}
	return ActionResult{}
}

func (t *ThorBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	if !t.spawnBuffSent {
		t.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: thorPassiveBuff, InstID: thorPassiveBuff, Stacks: 1,
		})
	}

	if t.eNextChargeMS > 0 && nowMs >= t.eNextChargeMS {
		for t.eCount < 2 && nowMs >= t.eNextChargeMS {
			t.eCount++
			t.eNextChargeMS += 6000
		}
		if t.eCount >= 2 {
			t.eCount = 2
			t.eNextChargeMS = 0
		}
	}

	if t.fieldActive && nowMs >= t.fieldNextMS {
		t.fieldTicks++
		t.fieldNextMS += 900
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   thorFieldObj,
			StartX:     t.fieldX,
			StartY:     t.fieldY,
			DestX:      t.fieldX,
			DestY:      t.fieldY,
			Radius:     192,
			School:     "energy",
			DamageMult: 0.85,
			OnHitBuffs: []uint32{thorBuffSpSlow},
		})
		if t.fieldTicks >= 4 || nowMs >= t.fieldEndMS {
			t.fieldActive = false
		}
	}

	return res
}
