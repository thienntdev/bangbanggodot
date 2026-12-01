package game

import (
	"sync"
	"time"
)

const (
	tfBasicNormal  = uint32(324100) // Cơ Quan Pháo (1.0x energy)
	tfPassiveBuff  = uint32(324101) // Thương Pháo Chuyên Gia
	tfBuffPassPen  = uint32(324111) // Xuyên EnergyDef +10%/tầng (3 tầng, 5s)
	tfBuffPassSpd  = uint32(324112) // +10% tốc chạy/tầng (3 tầng, 5s)
	tfSkillE       = uint32(324201) // Điện Từ Xung Kích Đạn (144px 2.12x)
	tfBuffESlow    = uint32(324202) // Làm chậm -50% (2s)
	tfBuffEMark    = uint32(324203) // Dấu ấn Điện Từ (2s)
	tfSkillSpace   = uint32(324301) // Tụ Năng Quang Thúc Pháo (192px 2.5x)
	tfBuffSpStun   = uint32(324313) // Choáng 0.5s
	tfSkillR       = uint32(324401) // Hấp Năng Kích Quang Pháo (xuyên 1.92x)
	tfBuffRMark    = uint32(324402) // Dấu ấn R (1s)
	tfBuffRHitFX   = uint32(324403) // Hiệu ứng trúng R (400ms)
	tfBuffRSlow    = uint32(324404) // Làm chậm -50% (2s)
	tfBuffReactStn = uint32(324411) // Choáng phản ứng E<->R (1s)
	tfBuffReactAmp = uint32(324413) // Tăng 50% sát thương Space (3s)
)

// TransformerBehavior implements TankID 10000049 (Transformer / TransformerActions).
type TransformerBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64
	readySlot     uint8

	rCount        int
	rNextChargeMS int64

	eMarks map[uint32]int64
	rMarks map[uint32]int64
}

func init() {
	RegisterTankBehavior(10000049, func() ActorBehavior {
		return &TransformerBehavior{}
	})
}

func (t *TransformerBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.spawnBuffSent = false
	t.castEpoch++
	t.readySlot = 0
	t.rCount = 2
	t.rNextChargeMS = 0
	t.eMarks = make(map[uint32]int64)
	t.rMarks = make(map[uint32]int64)
}

func tfPassiveGainBuffs(actorID uint32) []BuffEvent {
	return []BuffEvent{
		{TargetID: actorID, TemplateID: tfBuffPassPen, InstID: tfBuffPassPen, Stacks: 1, DurationMS: 5000},
		{TargetID: actorID, TemplateID: tfBuffPassSpd, InstID: tfBuffPassSpd, Stacks: 1, DurationMS: 5000},
	}
}

func (t *TransformerBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.readySlot != 0 {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   tfBasicNormal,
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
		return t.useReadySkillLocked(ctx, 1, tfSkillE, 8000, 720, destX, destY)
	case 2:
		return t.useReadySkillLocked(ctx, 2, tfSkillSpace, 20000, 960, destX, destY)
	case 10:
		if t.rCount <= 0 {
			return ActionResult{}
		}
		t.rCount--
		if t.rNextChargeMS == 0 {
			t.rNextChargeMS = now + 6000
		}
		return t.useReadySkillLocked(ctx, 10, tfSkillR, 3000, 720, destX, destY)
	}
	return ActionResult{}
}

func (t *TransformerBehavior) useReadySkillLocked(ctx *ActorContext, slot uint8, skillID uint32, cdMS uint32, maxRange int16, destX, destY int16) ActionResult {
	t.readySlot = slot
	epoch := t.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, maxRange, false)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: slot, SkillID: skillID, CooldownMS: cdMS}},
		Skills: []SkillEvent{{
			Template: skillID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty, Ready: 1,
		}},
		Moves: []MoveEvent{{DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}},
		Delayed: []DelayedAction{{
			DelayMS: 100,
			Run: func() ActionResult {
				t.mu.Lock()
				if t.castEpoch != epoch || t.readySlot != slot {
					t.mu.Unlock()
					return ActionResult{}
				}
				t.readySlot = 0
				t.mu.Unlock()

				if slot == 2 {
					return ActionResult{
						Skills: []SkillEvent{{Template: tfSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
						Objects: []ObjectEvent{{
							Template: tfSkillSpace, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 1000, DestroyOnExpire: true,
						}},
						Delayed: []DelayedAction{{
							DelayMS: 1000,
							Run: func() ActionResult {
								t.mu.Lock()
								cancelled := t.castEpoch != epoch
								t.mu.Unlock()
								if cancelled {
									return ActionResult{}
								}
								return ActionResult{
									AreaHits: []AreaHitEvent{{
										Shape:         "circle",
										Template:      tfSkillSpace,
										StartX:        tx,
										StartY:        ty,
										DestX:         tx,
										DestY:         ty,
										Radius:        192,
										School:        "energy",
										DamageMult:    2.5,
										MarkBuff:      tfBuffReactAmp,
										MarkBonusMult: 1.5,
										OnHitBuffs:    []uint32{tfBuffSpStun},
										OnAreaHit: func(hitCount int) ActionResult {
											if hitCount <= 0 {
												return ActionResult{}
											}
											return ActionResult{Buffs: tfPassiveGainBuffs(ctx.ActorID)}
										},
									}},
								}
							},
						}},
					}
				}

				mult := 0.0
				pierce := false
				if slot == 10 {
					mult = 1.92
					pierce = true
				}
				return ActionResult{
					Skills: []SkillEvent{{Template: skillID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
					Fires: []FireEvent{{
						Template:   skillID,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      tx,
						DestY:      ty,
						Speed:      1029,
						DamageMult: mult,
						School:     "energy",
						Piercing:   pierce,
					}},
				}
			},
		}},
	}
}

func (t *TransformerBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case tfSkillE:
		t.eMarks[targetID] = now + 2000
		buffs := tfPassiveGainBuffs(ctx.ActorID)
		if exp, ok := t.rMarks[targetID]; ok && now < exp {
			t.rMarks[targetID] = 0
			buffs = append(buffs,
				BuffEvent{TargetID: targetID, TemplateID: tfBuffRMark, InstID: tfBuffRMark, Remove: true},
				BuffEvent{TargetID: targetID, TemplateID: tfBuffReactStn, InstID: tfBuffReactStn, Stacks: 1, DurationMS: 1000},
				BuffEvent{TargetID: targetID, TemplateID: tfBuffReactAmp, InstID: tfBuffReactAmp, Stacks: 1, DurationMS: 3000},
			)
		}
		return ActionResult{
			Buffs: buffs,
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   tfSkillE,
				StartX:     ctx.TargetX,
				StartY:     ctx.TargetY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Radius:     144,
				School:     "energy",
				DamageMult: 2.12,
				OnHitBuffs: []uint32{tfBuffESlow, tfBuffEMark},
			}},
		}

	case tfSkillR:
		t.rMarks[targetID] = now + 1000
		if t.rNextChargeMS > 0 {
			t.rNextChargeMS -= 900
			if t.rNextChargeMS < now {
				t.rNextChargeMS = now
			}
		}
		buffs := append(tfPassiveGainBuffs(ctx.ActorID),
			BuffEvent{TargetID: targetID, TemplateID: tfBuffRMark, InstID: tfBuffRMark, Stacks: 1, DurationMS: 1000},
			BuffEvent{TargetID: targetID, TemplateID: tfBuffRHitFX, InstID: tfBuffRHitFX, Stacks: 1, DurationMS: 400},
			BuffEvent{TargetID: targetID, TemplateID: tfBuffRSlow, InstID: tfBuffRSlow, Stacks: 1, DurationMS: 2000},
		)
		if exp, ok := t.eMarks[targetID]; ok && now < exp {
			t.eMarks[targetID] = 0
			buffs = append(buffs,
				BuffEvent{TargetID: targetID, TemplateID: tfBuffEMark, InstID: tfBuffEMark, Remove: true},
				BuffEvent{TargetID: targetID, TemplateID: tfBuffReactStn, InstID: tfBuffReactStn, Stacks: 1, DurationMS: 1000},
				BuffEvent{TargetID: targetID, TemplateID: tfBuffReactAmp, InstID: tfBuffReactAmp, Stacks: 1, DurationMS: 3000},
			)
		}
		return ActionResult{
			Buffs:        buffs,
			CooldownPcts: []CooldownPctEvent{{SlotNo: 1, SkillID: tfSkillE, Factor: 0.85}},
		}
	}
	return ActionResult{}
}

func (t *TransformerBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.readySlot != 0 && damage > 0 {
		slot := t.readySlot
		t.readySlot = 0
		t.castEpoch++
		sid := tfSkillE
		if slot == 2 {
			sid = tfSkillSpace
		} else if slot == 10 {
			sid = tfSkillR
		}
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: sid}},
		}
	}
	return ActionResult{}
}

func (t *TransformerBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	if !t.spawnBuffSent {
		t.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tfPassiveBuff, InstID: tfPassiveBuff, Stacks: 1})
	}
	if t.rNextChargeMS > 0 && nowMs >= t.rNextChargeMS {
		for t.rCount < 2 && nowMs >= t.rNextChargeMS {
			t.rCount++
			t.rNextChargeMS += 6000
		}
		if t.rCount >= 2 {
			t.rCount = 2
			t.rNextChargeMS = 0
		}
	}
	return res
}
