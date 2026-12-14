package game

import (
	"math"
	"sync"
	"time"
)

const (
	tfBasicNormal  = uint32(324100) // Cơ Quan Pháo (1.0x energy)
	tfPassiveBuff  = uint32(324101) // Thương Pháo Chuyên Gia
	tfBuffPassPen  = uint32(324111) // Xuyên EnergyDef +10%/tầng (3 tầng, 5s)
	tfBuffPassSpd  = uint32(324112) // +10% tốc chạy/tầng (3 tầng, 5s)
	tfSkillE       = uint32(324201) // Điện Từ Xung Kích Đạn (xuyên tường, 144px 2.12x)
	tfBuffESlow    = uint32(324202) // Làm chậm -50% (2s)
	tfBuffEMark    = uint32(324203) // Dấu ấn Điện Từ (2s)
	tfSkillSpace   = uint32(324301) // Tụ Năng Quang Thúc Pháo (192px 2.5x + 15% MaxHP)
	tfBuffSpStun   = uint32(324313) // Choáng 0.5s
	tfSkillR       = uint32(324401) // Hấp Năng Kích Quang Pháo (xuyên tường, xuyên địch, HitRadius 84, 1.92x)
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
	readyAtMS     int64
	readyDestX    int16
	readyDestY    int16

	beamAtMS int64
	beamX    int16
	beamY    int16

	rCount        int
	rNextChargeMS int64
	rChargeCDMS   int64

	eMarks map[uint32]int64
	rMarks map[uint32]int64
}

func init() {
	RegisterTankBehavior(10000049, func() ActorBehavior {
		return &TransformerBehavior{}
	})
}

func tfScaleCD(baseMS int64, cdrPct float64) int64 {
	if cdrPct <= 0 {
		return baseMS
	}
	if cdrPct > 0.40 {
		cdrPct = 0.40
	}
	scaled := int64(math.Round(float64(baseMS) * (1.0 - cdrPct)))
	if scaled < 500 {
		return 500
	}
	return scaled
}

func (t *TransformerBehavior) ensureMapsLocked() {
	if t.eMarks == nil {
		t.eMarks = make(map[uint32]int64)
	}
	if t.rMarks == nil {
		t.rMarks = make(map[uint32]int64)
	}
}

func (t *TransformerBehavior) IsMoveLocked(nowMS int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.readySlot != 0
}

func (t *TransformerBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.spawnBuffSent = false
	t.castEpoch++
	t.readySlot = 0
	t.readyAtMS = 0
	t.beamAtMS = 0
	t.rCount = 2
	t.rNextChargeMS = 0
	t.rChargeCDMS = tfScaleCD(6000, ctx.CDRPct)
	t.eMarks = make(map[uint32]int64)
	t.rMarks = make(map[uint32]int64)
}

func (t *TransformerBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	t.OnSpawn(ctx)
	t.mu.Lock()
	t.spawnBuffSent = true
	t.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: tfPassiveBuff, InstID: tfPassiveBuff, Stacks: 1}},
		Cooldowns: []CooldownEvent{{
			SlotNo:       10,
			SkillID:      tfSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        2,
			NextChargeMS: 0,
		}},
	}
}

func tfPassiveGainBuffs(actorID uint32) []BuffEvent {
	return []BuffEvent{
		{TargetID: actorID, TemplateID: tfBuffPassPen, InstID: tfBuffPassPen, Stacks: 0, DurationMS: 5000},
		{TargetID: actorID, TemplateID: tfBuffPassSpd, InstID: tfBuffPassSpd, Stacks: 0, DurationMS: 5000},
	}
}

func (t *TransformerBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensureMapsLocked()

	if ctx.SlotOnCD || t.readySlot != 0 {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       tfBasicNormal,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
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
		return t.useReadySkillLocked(ctx, 1, tfSkillE, 8000, 720, destX, destY, now)
	case 2:
		if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 960 {
			return ActionResult{}
		}
		return t.useReadySkillLocked(ctx, 2, tfSkillSpace, 20000, 960, destX, destY, now)
	case 3, 10:
		if t.rCount <= 0 {
			return ActionResult{}
		}
		t.rCount--
		t.rChargeCDMS = tfScaleCD(6000, ctx.CDRPct)
		if t.rNextChargeMS == 0 {
			t.rNextChargeMS = now + t.rChargeCDMS
		}
		return t.useReadySkillLocked(ctx, 10, tfSkillR, 3000, 720, destX, destY, now)
	}
	return ActionResult{}
}

func (t *TransformerBehavior) useReadySkillLocked(ctx *ActorContext, slot uint8, skillID uint32, cdMS uint32, maxRange int16, destX, destY int16, now int64) ActionResult {
	fixed := slot == 10
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, maxRange, fixed)
	t.readySlot = slot
	t.readyAtMS = now + 100
	t.readyDestX = tx
	t.readyDestY = ty

	cdEv := CooldownEvent{SlotNo: slot, SkillID: skillID, CooldownMS: cdMS}
	if slot == 10 {
		cdEv.HasCount = true
		cdEv.Count = int8(t.rCount)
		cdEv.NextChargeMS = uint64(t.rNextChargeMS)
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{cdEv},
		Skills: []SkillEvent{{
			Template: skillID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty, Ready: 1,
		}},
		Moves: []MoveEvent{{DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}},
	}
}

func (t *TransformerBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensureMapsLocked()

	now := time.Now().UnixMilli()
	switch template {
	case tfSkillE:
		cx, cy := ctx.TargetX, ctx.TargetY
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:            "circle",
				Template:         tfSkillE,
				StartX:           cx,
				StartY:           cy,
				DestX:            cx,
				DestY:            cy,
				Radius:           144,
				ExactCenter:      true,
				School:           "energy",
				DamageMult:       2.12,
				StructureDmgMult: 0.75,
				OnHitBuffs:       []uint32{tfBuffESlow, tfBuffEMark},
				OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
					if len(hitTargets) == 0 {
						return ActionResult{}
					}
					t.mu.Lock()
					defer t.mu.Unlock()
					var out ActionResult
					tNow := time.Now().UnixMilli()
					for _, tid := range hitTargets {
						t.eMarks[tid] = tNow + 2000
						out.Buffs = append(out.Buffs, tfPassiveGainBuffs(ctx.ActorID)...)
						if exp, ok := t.rMarks[tid]; ok && tNow < exp {
							t.rMarks[tid] = 0
							out.Buffs = append(out.Buffs,
								BuffEvent{TargetID: tid, TemplateID: tfBuffRMark, InstID: tfBuffRMark, Remove: true},
								BuffEvent{TargetID: tid, TemplateID: tfBuffReactStn, InstID: tfBuffReactStn, Stacks: 1, DurationMS: 1000},
								BuffEvent{TargetID: tid, TemplateID: tfBuffReactAmp, InstID: tfBuffReactAmp, Stacks: 1, DurationMS: 3000},
							)
						out.AreaHits = append(out.AreaHits, AreaHitEvent{
							Shape:          "circle",
							Template:       tfBuffReactStn,
							TargetID:       tid,
							Radius:         144,
							ExactCenter:    true,
							School:         "energy",
							TargetMaxHPPct: 0.15,
						})
						}
					}
					return out
				},
			}},
		}

	case tfSkillR:
		var res ActionResult
		if !ctx.AttackerDead {
			if t.rNextChargeMS > 0 {
				t.rNextChargeMS -= 900
				if t.rNextChargeMS <= now {
					cd := t.rChargeCDMS
					if cd <= 0 {
						cd = tfScaleCD(6000, ctx.CDRPct)
					}
					for t.rCount < 2 && t.rNextChargeMS <= now {
						t.rCount++
						t.rNextChargeMS += cd
					}
					if t.rCount >= 2 {
						t.rCount = 2
						t.rNextChargeMS = 0
					}
				}
			}
			res.Cooldowns = []CooldownEvent{{
				SlotNo:       10,
				SkillID:      tfSkillR,
				CooldownMS:   0,
				HasCount:     true,
				Count:        int8(t.rCount),
				NextChargeMS: uint64(t.rNextChargeMS),
			}}
			res.CooldownPcts = []CooldownPctEvent{{SlotNo: 1, SkillID: tfSkillE, ReduceMS: 1200}}
			res.Buffs = append(res.Buffs, tfPassiveGainBuffs(ctx.ActorID)...)
		}
		t.rMarks[targetID] = now + 1000
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: tfBuffRMark, InstID: tfBuffRMark, Stacks: 1, DurationMS: 1000},
			BuffEvent{TargetID: targetID, TemplateID: tfBuffRHitFX, InstID: tfBuffRHitFX, Stacks: 1, DurationMS: 400},
			BuffEvent{TargetID: targetID, TemplateID: tfBuffRSlow, InstID: tfBuffRSlow, Stacks: 1, DurationMS: 2000},
		)
		if exp, ok := t.eMarks[targetID]; ok && now < exp {
			t.eMarks[targetID] = 0
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: targetID, TemplateID: tfBuffEMark, InstID: tfBuffEMark, Remove: true},
				BuffEvent{TargetID: targetID, TemplateID: tfBuffReactStn, InstID: tfBuffReactStn, Stacks: 1, DurationMS: 1000},
				BuffEvent{TargetID: targetID, TemplateID: tfBuffReactAmp, InstID: tfBuffReactAmp, Stacks: 1, DurationMS: 3000},
			)
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:          "circle",
				Template:       tfBuffReactStn,
				TargetID:       targetID,
				Radius:         144,
				ExactCenter:    true,
				School:         "energy",
				TargetMaxHPPct: 0.15,
			})
		}
		return res
	}
	return ActionResult{}
}

func (t *TransformerBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.readySlot != 0 && (ctx.Killed || ctx.Controlled) {
		slot := t.readySlot
		t.readySlot = 0
		t.readyAtMS = 0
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
		cd := t.rChargeCDMS
		if cd <= 0 {
			cd = tfScaleCD(6000, ctx.CDRPct)
		}
		for t.rCount < 2 && nowMs >= t.rNextChargeMS {
			t.rCount++
			t.rNextChargeMS += cd
		}
		if t.rCount >= 2 {
			t.rCount = 2
			t.rNextChargeMS = 0
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       10,
			SkillID:      tfSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(t.rCount),
			NextChargeMS: uint64(t.rNextChargeMS),
		})
	}

	if t.readySlot != 0 {
		if ctx.Controlled || ctx.AttackerDead {
			slot := t.readySlot
			t.readySlot = 0
			t.readyAtMS = 0
			sid := tfSkillE
			if slot == 2 {
				sid = tfSkillSpace
			} else if slot == 10 {
				sid = tfSkillR
			}
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sid})
		} else if nowMs >= t.readyAtMS {
			slot := t.readySlot
			tx, ty := t.readyDestX, t.readyDestY
			t.readySlot = 0
			t.readyAtMS = 0
			if slot == 2 {
				t.beamAtMS = nowMs + 1000
				t.beamX = tx
				t.beamY = ty
				res.Skills = append(res.Skills, SkillEvent{Template: tfSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty})
				res.Objects = append(res.Objects, ObjectEvent{
					Template: tfSkillSpace, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 1000, DestroyOnExpire: true,
				})
			} else {
				sid := tfSkillE
				mult := 0.0
				pierce := false
				skipDirect := true
				explodeOnExpire := true
				blowOnEnd := true
				hitRadius := 36.0
				structMult := 0.75
				tx, ty = Aimed(ctx.PosX, ctx.PosY, tx, ty, 720, slot == 10)
				if slot == 10 {
					sid = tfSkillR
					mult = 1.92
					pierce = true
					skipDirect = false
					explodeOnExpire = false
					blowOnEnd = false
					hitRadius = 84.0
					structMult = 0.0
				}
				res.Skills = append(res.Skills, SkillEvent{Template: sid, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty})
				res.Fires = append(res.Fires, FireEvent{
					Template:          sid,
					StartX:            ctx.PosX,
					StartY:            ctx.PosY,
					DestX:             tx,
					DestY:             ty,
					Speed:             1029,
					DamageMult:        mult,
					School:            "energy",
					Piercing:          pierce,
					ThroughWalls:      true,
					OnlyCombatTargets: true,
					SkipDirectDamage:  skipDirect,
					ExplodeOnExpire:   explodeOnExpire,
					BlowOnEnd:         blowOnEnd,
					HitRadius:         hitRadius,
					StructureDmgMult:  structMult,
				})
			}
		}
	}

	if t.beamAtMS > 0 && nowMs >= t.beamAtMS {
		t.beamAtMS = 0
		bx, by := t.beamX, t.beamY
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:             "circle",
			Template:          tfSkillSpace,
			StartX:            bx,
			StartY:            by,
			DestX:             bx,
			DestY:             by,
			Radius:            192,
			ExactCenter:       true,
			School:            "energy",
			DamageMult:        2.5,
			AddTargetMaxHPPct: 0.15,
			MarkBuff:          tfBuffReactAmp,
			MarkRequireCaster: true,
			MarkBonusMult:     1.5,
			StructureDmgMult:  0.5,
			OnHitBuffs:        []uint32{tfBuffSpStun},
			OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
				if len(hitTargets) == 0 {
					return ActionResult{}
				}
				var b []BuffEvent
				for range hitTargets {
					b = append(b, tfPassiveGainBuffs(ctx.ActorID)...)
				}
				return ActionResult{Buffs: b}
			},
		})
	}

	return res
}
