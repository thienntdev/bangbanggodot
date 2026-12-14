package game

import (
	"math"
	"sync"
	"time"
)

const (
	krTankID uint32 = 10000095

	krBasicNormal uint32 = 370100
	krBasicBeam   uint32 = 370210
	krBasicEnh    uint32 = 370220

	krSkillE     uint32 = 370201
	krBuffESpeed uint32 = 370202
	krBuffEBeam  uint32 = 370203
	krBuffEClone uint32 = 370204
	krBuffCombo1 uint32 = 370205
	krBuffCombo2 uint32 = 370206
	krBuffEEnh   uint32 = 370207
	krBuffECrit  uint32 = 370209
	krBuffESlow  uint32 = 370221
	krBuffEVis   uint32 = 370231

	krSkillSpace  uint32 = 370301
	krObjSpWarn   uint32 = 370305
	krBuffSpSil   uint32 = 370306
	krObjSpVisual uint32 = 370307

	krSkillR      uint32 = 370401
	krObjRClone   uint32 = 370402
	krObjRFX      uint32 = 370403
	krBuffRClone  uint32 = 370404
	krSkillRBeam  uint32 = 370211
	krSkillRExpl  uint32 = 370411
)

var krFieldDebuffs = []uint32{370302, 370303, 370304, 370308}

func init() {
	RegisterTankBehavior(krTankID, func() ActorBehavior {
		return &KurumiBehavior{}
	})
}

// KurumiBehavior implements Kurumi (10000095) matching kurumi_actions.py.
type KurumiBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch       uint64
	beamUntil   int64
	enhUntil    int64
	slotSwapped bool
	comboCount  int
	comboUntil  int64

	spaceEpoch  uint64
	windupUntil int64

	cloneID        uint32
	cloneDead      bool
	cloneExploded  bool
	clonePosX      int16
	clonePosY      int16
	cloneBeamUntil int64
	cloneNextAtk   int64
}

func (k *KurumiBehavior) OnSpawn(ctx *ActorContext) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.epoch++
	k.beamUntil = 0
	k.enhUntil = 0
	k.slotSwapped = false
	k.comboCount++ // bumped below via swapEpoch if field exists -> instead use spaceEpoch/epoch
	k.comboCount = 0
	k.comboUntil = 0
	k.spaceEpoch++
	k.windupUntil = 0
	k.cloneID = 0
	k.cloneDead = false
	k.cloneExploded = false
	k.cloneBeamUntil = 0
	k.cloneNextAtk = 0
}

func (k *KurumiBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: krBasicNormal, PreserveCooldown: true}},
	}
}

func (k *KurumiBehavior) IsMoveLocked(nowMS int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.windupUntil > nowMS
}

func (k *KurumiBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !ctx.Killed {
		return ActionResult{}
	}
	wasSwapped := k.slotSwapped
	wasWindup := k.windupUntil > 0
	k.epoch++
	k.spaceEpoch++
	k.windupUntil = 0
	k.beamUntil = 0
	k.enhUntil = 0
	k.slotSwapped = false
	k.comboCount = 0
	k.comboUntil = 0
	var res ActionResult
	if wasWindup {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: krSkillSpace})
	}
	if wasSwapped {
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEBeam},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEEnh},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffECrit},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEVis},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: krBasicNormal, PreserveCooldown: true, KeepServerCooldown: true})
	}
	return res
}

func (k *KurumiBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.windupUntil <= 0 {
		return ActionResult{}
	}
	k.windupUntil = 0
	k.spaceEpoch++
	return ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: krSkillSpace}},
	}
}

func (k *KurumiBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	var res ActionResult
	if ctx != nil && (ctx.Controlled || ctx.Silenced) && k.windupUntil > 0 {
		k.windupUntil = 0
		k.spaceEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: krSkillSpace})
	}
	if k.slotSwapped && nowMS >= k.beamUntil && nowMS >= k.enhUntil {
		k.slotSwapped = false
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: krBasicNormal, PreserveCooldown: true, KeepServerCooldown: true})
	}
	if k.cloneID == 0 || k.cloneExploded || ctx == nil {
		return res
	}

	var cloneSnap *ActorPosSnapshot
	for i := range ctx.NPCs {
		if ctx.NPCs[i].ID == k.cloneID {
			cloneSnap = &ctx.NPCs[i]
			break
		}
	}
	if cloneSnap == nil || !cloneSnap.Alive || cloneSnap.HP <= 0 {
		k.cloneDead = true
		k.cloneExploded = true
		k.cloneID = 0
		expl := k.cloneExplodeResult(k.clonePosX, k.clonePosY)
		res.Skills = append(res.Skills, expl.Skills...)
		res.AreaHits = append(res.AreaHits, expl.AreaHits...)
		return res
	}

	k.clonePosX = cloneSnap.X
	k.clonePosY = cloneSnap.Y

	if nowMS < k.cloneNextAtk {
		return res
	}
	k.cloneNextAtk = nowMS + 1000

	isBeam := k.cloneBeamUntil > nowMS
	atkRange := 432.0
	if isBeam {
		atkRange = 600.0
	}
	bestID, ex, ey, found := ctx.NearestEnemy(k.clonePosX, k.clonePosY, atkRange)
	if !found || bestID == 0 {
		return res
	}

	if isBeam {
		tx, ty := Aimed(k.clonePosX, k.clonePosY, ex, ey, 600, true)
		res.Skills = append(res.Skills, SkillEvent{Template: krSkillRBeam, StartX: k.clonePosX, StartY: k.clonePosY, DestX: tx, DestY: ty})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:            "rect",
			Template:         krSkillRBeam,
			StartX:           k.clonePosX,
			StartY:           k.clonePosY,
			DestX:            tx,
			DestY:            ty,
			Radius:           600,
			HalfWidth:        48,
			ExactCenter:      true,
			School:           "physical",
			DamageMult:       1.125, // 50% clone attack * 2.25
			StructureDmgMult: 0.5,
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					CooldownPcts: []CooldownPctEvent{{SlotNo: 1, SkillID: krSkillE, ReduceMS: uint32(500 * hitCount)}},
				}
			},
		})
		return res
	}

	tx, ty := Aimed(k.clonePosX, k.clonePosY, ex, ey, 550, false)
	res.Fires = append(res.Fires, FireEvent{
		Template:   krBasicNormal,
		StartX:     k.clonePosX,
		StartY:     k.clonePosY,
		DestX:      tx,
		DestY:      ty,
		Speed:      1179,
		DamageMult: 0.75, // 50% clone attack * 1.5
		School:     "physical",
		Basic:      true,
	})
	return res
}

func (k *KurumiBehavior) cloneExplodeResult(cx, cy int16) ActionResult {
	return ActionResult{
		Skills: []SkillEvent{{Template: krSkillRExpl, StartX: cx, StartY: cy, DestX: cx, DestY: cy}},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   krSkillRExpl,
			StartX:     cx,
			StartY:     cy,
			DestX:      cx,
			DestY:      cy,
			Radius:     144,
			School:     "physical",
			DamageMult: 1.035, // 50% clone attack * 2.07
		}},
	}
}

func (k *KurumiBehavior) currentBasicLocked(now int64) uint32 {
	if k.enhUntil > now {
		return krBasicEnh
	}
	if k.beamUntil > now {
		return krBasicBeam
	}
	return krBasicNormal
}

func (k *KurumiBehavior) HasBorrowedBasicActive(nowMS int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.enhUntil > nowMS || k.beamUntil > nowMS
}

func (k *KurumiBehavior) BorrowedBasicSlotSkillID(nowMS int64) uint32 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.currentBasicLocked(nowMS)
}

func (k *KurumiBehavior) GetBorrowedCombo(nowMS int64) (int, int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.comboUntil > 0 && nowMS >= k.comboUntil {
		k.comboCount = 0
		k.comboUntil = 0
	}
	return k.comboCount, k.comboUntil
}

func (k *KurumiBehavior) SetBorrowedCombo(count int, untilMS int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.comboCount = count
	k.comboUntil = untilMS
}

func (k *KurumiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	epoch := k.epoch

	switch slotNo {
	case 0:
		tpl := k.currentBasicLocked(now)
		if tpl == krBasicNormal {
			if ctx.IsBorrowed {
				return ActionResult{}
			}
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 550, false)
			return ActionResult{
				Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: krBasicNormal, CooldownMS: BasicFireCooldownMS(ctx), ExactCooldown: true}},
				Fires: []FireEvent{{
					Template:   krBasicNormal,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Speed:      1179,
					DamageMult: 1.5,
					School:     "physical",
					Basic:      true,
				}},
			}
		}

		isEnh := tpl == krBasicEnh
		k.beamUntil = 0
		k.enhUntil = 0
		k.slotSwapped = false
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		var onHits []uint32
		if isEnh {
			onHits = []uint32{krBuffESlow}
		}

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: krBasicNormal, CooldownMS: BasicFireCooldownMS(ctx), ExactCooldown: true}},
			Skills:    []SkillEvent{{Template: tpl, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
			Buffs: []BuffEvent{
				{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEBeam},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEEnh},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffECrit},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEVis},
			},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: krBasicNormal, PreserveCooldown: true, KeepServerCooldown: true}},
			AreaHits: []AreaHitEvent{{
				Shape:            "rect",
				Template:         tpl,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Radius:           600,
				HalfWidth:        48,
				ExactCenter:      true,
				School:           "physical",
				DamageMult:       2.25,
				StructureDmgMult: 0.5,
				Basic:            true,
				ForceCrit:        isEnh,
				OnHitBuffs:       onHits,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					k.mu.Lock()
					defer k.mu.Unlock()
					var res ActionResult
					if !ctx.IsBorrowed {
						res.CooldownPcts = []CooldownPctEvent{{SlotNo: 1, SkillID: krSkillE, ReduceMS: uint32(500 * hitCount)}}
					}
					if isEnh {
						atk := ctx.PhysAttack
						if atk <= 0 && ctx.IsBorrowed {
							atk = ctx.EnergyAttack
						}
						if atk <= 0 && ctx.Config != nil {
							atk = float64(ctx.Config.Combat.Attack)
							if atk <= 0 && ctx.IsBorrowed {
								atk = float64(ctx.Config.Combat.EnergyAtk)
							}
						}
						if atk > 0 {
							res.HealSelfFlat = int32(math.Round(atk * 2.09))
						}
					} else {
						nowHit := time.Now().UnixMilli()
						if nowHit >= k.comboUntil {
							k.comboCount = 0
						}
						if k.comboCount < 2 {
							k.comboCount++
						}
						k.comboUntil = nowHit + 10000
						res.Buffs = []BuffEvent{
							{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffCombo1},
							{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffCombo2},
							{TargetID: ctx.ActorID, TemplateID: krBuffCombo1 + uint32(k.comboCount) - 1, Stacks: 1, DurationMS: 10000},
						}
					}
					return res
				},
			}},
		}

	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 300, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		third := k.comboCount >= 2 && now < k.comboUntil

		buffs := []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEBeam},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEEnh},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffECrit},
			{TargetID: ctx.ActorID, TemplateID: krBuffESpeed, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: krBuffEVis, Stacks: 1, DurationMS: 7000},
		}
		if k.cloneID > 0 && !k.cloneDead && !k.cloneExploded {
			k.cloneBeamUntil = now + 3000
			buffs = append(buffs, BuffEvent{TargetID: k.cloneID, TemplateID: krBuffEClone, Stacks: 1, DurationMS: 3000})
		}

		var nextBasic uint32
		if third {
			k.comboCount = 0
			k.comboUntil = 0
			k.enhUntil = now + 3000
			k.beamUntil = 0
			nextBasic = krBasicEnh
			buffs = append(buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffCombo1},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffCombo2},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: krBuffECrit, Stacks: 1, DurationMS: 3000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: krBuffEEnh, Stacks: 1, DurationMS: 3000},
			)
		} else {
			k.beamUntil = now + 3000
			k.enhUntil = 0
			nextBasic = krBasicBeam
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: krBuffEBeam, Stacks: 1, DurationMS: 3000})
		}
		k.slotSwapped = true
		expTargetMS := k.beamUntil
		if k.enhUntil > expTargetMS {
			expTargetMS = k.enhUntil
		}

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: krSkillE, CooldownMS: 6000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 960, MoveType: 4}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nextBasic, PreserveCooldown: true, KeepServerCooldown: true}},
			Delayed: []DelayedAction{{
				DelayMS: 3000,
				Run: func() ActionResult {
					k.mu.Lock()
					defer k.mu.Unlock()
					curExp := k.beamUntil
					if k.enhUntil > curExp {
						curExp = k.enhUntil
					}
					if k.epoch != epoch || !k.slotSwapped || curExp != expTargetMS {
						return ActionResult{}
					}
					k.beamUntil = 0
					k.enhUntil = 0
					k.slotSwapped = false
					return ActionResult{
						SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: krBasicNormal, PreserveCooldown: true, KeepServerCooldown: true}},
					}
				},
			}},
		}

	case 2:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		dist := math.Hypot(float64(px-ctx.PosX), float64(py-ctx.PosY))
		flightMS := int(math.Round(dist / 857.0 * 1000.0))
		k.windupUntil = now + 50
		k.spaceEpoch++
		spEpoch := k.spaceEpoch

		delayed := []DelayedAction{
			{
				DelayMS: 50,
				RunEx: func(live *DelayedContext) ActionResult {
					k.mu.Lock()
					if k.epoch != epoch || k.spaceEpoch != spEpoch {
						k.mu.Unlock()
						return ActionResult{}
					}
					k.windupUntil = 0
					k.mu.Unlock()
					if live != nil && live.Controlled {
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: krSkillSpace}},
						}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}
					return ActionResult{
						Fires: []FireEvent{{
							Template:         krSkillSpace,
							StartX:           sx,
							StartY:           sy,
							DestX:            px,
							DestY:            py,
							Speed:            857,
							SkipDirectDamage: true,
							School:           "physical",
							ThroughWalls:     true,
						}},
					}
				},
			},
			{
				DelayMS: 50 + flightMS,
				Run: func() ActionResult {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.epoch != epoch || k.spaceEpoch != spEpoch {
						return ActionResult{}
					}
					return ActionResult{
						Objects: []ObjectEvent{
							{Template: krSkillSpace, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 3000},
							{Template: krObjSpVisual, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 3000},
						},
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   krSkillSpace,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     192,
							NoDamage:   true,
							OnHitBuffs: []uint32{krBuffSpSil},
						}},
					}
				},
			},
		}
		for i := 0; i < 20; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 50 + flightMS + 150*i,
				Run: func() ActionResult {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.epoch != epoch || k.spaceEpoch != spEpoch {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   krSkillSpace,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     192,
							NoDamage:   true,
							OnHitBuffs: krFieldDebuffs,
						}},
					}
				},
			})
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: krSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: px, DestY: py, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: krSkillSpace, CooldownMS: 30000}},
			Objects: []ObjectEvent{{
				Template:        krObjSpWarn,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          1000,
			}},
			Delayed: delayed,
		}

	case 3, 10:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, px, py, ctx.Bounds)

		cloneHP := ctx.MaxHP
		if cloneHP <= 0 && ctx.Config != nil {
			cloneHP = ctx.Config.HP
		}
		if cloneHP <= 0 {
			cloneHP = 3000
		}
		var cloneArmor, cloneEA int32
		if ctx.Config != nil {
			cloneArmor = int32(math.Round(ctx.Config.Combat.Armor))
			cloneEA = int32(math.Round(ctx.Config.Combat.EnergyDef))
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: krSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: krSkillR, CooldownMS: 8000}},
			Objects: []ObjectEvent{
				{Template: krSkillR, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 1300},
				{Template: krObjRFX, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 500},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 500,
					Run: func() ActionResult {
						k.mu.Lock()
						if k.epoch != epoch {
							k.mu.Unlock()
							return ActionResult{}
						}
						k.cloneDead = false
						k.cloneExploded = false
						k.clonePosX = lx
						k.clonePosY = ly
						k.cloneNextAtk = time.Now().UnixMilli() + 1000
						k.mu.Unlock()
						return ActionResult{
							Objects: []ObjectEvent{{
								Template:         krObjRClone,
								ObjectKind:       5,
								PosX:             lx,
								PosY:             ly,
								Camp:             ctx.Camp,
								OwnerID:          ctx.ActorID,
								DestroyOnExpire:  true,
								LifeMS:           8000,
								RegisterNPC:      true,
								SpawnHP:          cloneHP,
								SpawnMaxHP:       cloneHP,
								SpawnArmor:       cloneArmor,
								SpawnEnergyArmor: cloneEA,
								IncomingDmgMult:  2.0,
								OnSpawned: func(id uint32) {
									k.mu.Lock()
									defer k.mu.Unlock()
									if k.epoch == epoch {
										k.cloneID = id
									}
								},
							}},
						}
					},
				},
				{
					DelayMS: 8500,
					Run: func() ActionResult {
						k.mu.Lock()
						defer k.mu.Unlock()
						if k.epoch != epoch || k.cloneExploded {
							return ActionResult{}
						}
						k.cloneExploded = true
						k.cloneDead = true
						k.cloneID = 0
						return k.cloneExplodeResult(k.clonePosX, k.clonePosY)
					},
				},
			},
		}
	}

	return ActionResult{}
}

func (k *KurumiBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != krBasicNormal {
		return ActionResult{}
	}
	return ActionResult{
		CooldownPcts: []CooldownPctEvent{{
			SlotNo:   1,
			SkillID:  krSkillE,
			ReduceMS: 500,
		}},
	}
}
