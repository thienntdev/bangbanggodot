package game

import (
	"math"
	"sync"
	"time"
)

const (
	nzTankID uint32 = 10000082

	nzBasicNormal uint32 = 356100
	nzBasicForm   uint32 = 356601

	nzPassive1      uint32 = 356101
	nzPassive2      uint32 = 356102
	nzPassive3      uint32 = 356103
	nzBuffProtBasic uint32 = 356111
	nzBuffProtSkill uint32 = 356112
	nzBuffStackDmg  uint32 = 356121
	nzBuffStackSpd  uint32 = 356122

	nzSkillE       uint32 = 356201
	nzSkillEForm   uint32 = 356221
	nzSkillE2      uint32 = 356211
	nzSkillEReturn uint32 = 356501
	nzBuffESlow    uint32 = 356202
	nzBuffE2Ready  uint32 = 356205
	nzBuffECaught  uint32 = 356501

	nzSkillSpace     uint32 = 356301
	nzBuffSpVanish   uint32 = 356302
	nzBuffSpMaxHP    uint32 = 356312
	nzBuffSpAtk      uint32 = 356313
	nzBuffSpWindup   uint32 = 356314
	nzBuffSpAntiHeal uint32 = 356322
	nzBuffSpStackHP  uint32 = 356324
	nzBuffSpStackAtk uint32 = 356325

	nzSkillR     uint32 = 356401
	nzSkillRForm uint32 = 356411
	nzBuffRRoot  uint32 = 356402
	nzBuffRMark  uint32 = 356403
)

var nzFormBuffs = []uint32{
	356303, 356305, 356306, 356307, 356308,
	356309, 356310, 356311, 356312, 356313,
}

type nzFormCastState struct {
	epoch     uint64
	lx, ly    int16
	warnObjID uint32
	landed    bool
}

type nzECastState struct {
	skillID         uint32
	mu              sync.Mutex
	caught          bool
	windupCancelled bool
}

type nzRootKey struct {
	id  uint32
	gen uint32
}

type nzRootChain struct {
	mu      sync.Mutex
	visited map[nzRootKey]bool
}

func init() {
	RegisterTankBehavior(nzTankID, func() ActorBehavior {
		return &NezhaBehavior{}
	})
}

// NezhaBehavior implements Na Tra (10000082) matching nezha_actions.py + XML + garage.json.
type NezhaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch            uint64
	formUntilMS      int64
	vanishUntilMS    int64
	e2UntilMS        int64
	readyUntilMS     int64
	controlCDUntilMS int64
	dmgStacks        uint8
	dmgStackUntilMS  int64
	formCast         *nzFormCastState
	lastECast        *nzECastState
	lastRChain       *nzRootChain
	dead             bool
}

func (n *NezhaBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.epoch++
	n.formUntilMS = 0
	n.vanishUntilMS = 0
	n.e2UntilMS = 0
	n.readyUntilMS = 0
	n.controlCDUntilMS = 0
	n.dmgStacks = 0
	n.dmgStackUntilMS = 0
	n.formCast = nil
	n.lastECast = nil
	n.lastRChain = nil
	n.dead = false
}

func (n *NezhaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: nzBasicNormal, PreserveCooldown: true},
			{SlotNo: 1, SkillID: nzSkillE, PreserveCooldown: true},
			{SlotNo: 2, SkillID: nzSkillSpace, PreserveCooldown: true},
			{SlotNo: 10, SkillID: nzSkillR, PreserveCooldown: true},
		},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: nzPassive1, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: nzPassive2, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: nzPassive3, Stacks: 1},
		},
	}
}

// IsMoveLocked reports whether Nezha is stationary during windup or vanished before Space landing.
func (n *NezhaBehavior) IsMoveLocked(nowMS int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.readyUntilMS > nowMS || n.vanishUntilMS > nowMS
}

func (n *NezhaBehavior) isFormActiveLocked(now int64) bool {
	return n.formUntilMS > now
}

func nzProtectionBuffs(actorID uint32) []BuffEvent {
	return []BuffEvent{
		{TargetID: actorID, TemplateID: nzBuffProtBasic, Stacks: 1, DurationMS: 1500},
		{TargetID: actorID, TemplateID: nzBuffProtSkill, Stacks: 1, DurationMS: 1500},
	}
}

func nzRotatedTarget(sx, sy, dx, dy int16, dist float64, degOffset float64) (int16, int16) {
	ang := math.Atan2(float64(dy-sy), float64(dx-sx)) + degOffset*math.Pi/180.0
	return int16(math.Round(float64(sx) + dist*math.Cos(ang))),
		int16(math.Round(float64(sy) + dist*math.Sin(ang)))
}

func nzIsInsideBounds(x, y int16, b ArenaBounds) bool {
	if b.Right <= b.Left || b.Bottom <= b.Top {
		return true
	}
	return inBoundsForTank(x, y, b)
}

func nzClearFormBuffs(actorID uint32) []BuffEvent {
	all := append([]uint32{}, nzFormBuffs...)
	all = append(all, nzBuffSpVanish, nzBuffSpStackHP, nzBuffSpStackAtk)
	buffs := make([]BuffEvent, 0, len(all))
	for _, bid := range all {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: bid})
	}
	return buffs
}

func (n *NezhaBehavior) buildReturnRing(actorID uint32, sx, sy, cx, cy int16, eCast *nzECastState) ActionResult {
	if n.dead || eCast == nil {
		return ActionResult{}
	}
	return ActionResult{
		Fires: []FireEvent{{
			Template:            nzSkillEReturn,
			StartX:              sx,
			StartY:              sy,
			DestX:               cx,
			DestY:               cy,
			Speed:               300,
			LifeMS:              2000,
			School:              "physical",
			ReturnToCaster:      true,
			IgnoreActors:        true,
			ThroughWalls:        true,
			SkipProjectileBlock: true,
			SkipDirectDamage:    true,
			KeepAliveFullLife:   true,
			HitRadius:           48,
			OnEnd: func(ix, iy int16) ActionResult {
				return n.onReturnRingCaught(actorID, eCast)
			},
		}},
	}
}

func (n *NezhaBehavior) onReturnRingCaught(actorID uint32, eCast *nzECastState) ActionResult {
	if eCast == nil {
		return ActionResult{}
	}
	eCast.mu.Lock()
	if eCast.caught {
		eCast.mu.Unlock()
		return ActionResult{}
	}
	eCast.caught = true
	eCast.mu.Unlock()

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.dead {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	cdSkill := nzSkillE
	if n.isFormActiveLocked(now) {
		cdSkill = nzSkillEForm
	}
	e2Active := n.e2UntilMS > now
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   actorID,
			TemplateID: nzBuffECaught,
			Stacks:     1,
			DurationMS: 500,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:     1,
			SkillID:    cdSkill,
			CooldownMS: 1500,
			ServerOnly: e2Active,
		}},
	}
}

func nzRootAndSpread(casterID uint32, camp uint8, tid uint32, gen uint32, chain *nzRootChain, buffVer func(uint32, uint32) uint64, hasBuffFrom func(uint32, uint32, uint32) bool) ActionResult {
	if chain == nil || tid == 0 {
		return ActionResult{}
	}
	key := nzRootKey{id: tid, gen: gen}
	chain.mu.Lock()
	seen := chain.visited[key]
	chain.mu.Unlock()
	if seen || (hasBuffFrom != nil && hasBuffFrom(tid, nzBuffRMark, 0)) {
		return ActionResult{}
	}

	var rootVer uint64
	var rootApplied bool
	return ActionResult{
		Buffs: []BuffEvent{
			{
				TargetID:   tid,
				TemplateID: nzBuffRRoot,
				Stacks:     1,
				DurationMS: 1000,
				OnApplied: func(ver uint64) {
					rootApplied = true
					rootVer = ver
					chain.mu.Lock()
					chain.visited[key] = true
					chain.mu.Unlock()
				},
			},
			{
				TargetID:    tid,
				TemplateID:  nzBuffRMark,
				Stacks:      1,
				DurationMS:  5000,
				RequireBuff: nzBuffRRoot,
			},
		},
		Delayed: []DelayedAction{{
			DelayMS:     1000,
			RunEvenDead: true,
			RunEx: func(live *DelayedContext) ActionResult {
				if !rootApplied || live == nil {
					return ActionResult{}
				}
				if live.IsTargetAlive != nil && !live.IsTargetAlive(tid) {
					return ActionResult{}
				}
				if live.TargetGen != nil && live.TargetGen(tid) != gen {
					return ActionResult{}
				}
				if live.BuffVersion != nil && live.BuffVersion(tid, nzBuffRRoot) != rootVer {
					return ActionResult{}
				}
				var tx, ty int16
				found := false
				for _, a := range live.Actors {
					if a.ID == tid {
						if !a.Alive || a.Untargetable {
							return ActionResult{}
						}
						tx, ty = a.X, a.Y
						found = true
						break
					}
				}
				if !found {
					return ActionResult{}
				}
				var out ActionResult
				for _, other := range live.Actors {
					if other.ID == tid || other.ID == casterID || !other.Alive || other.Untargetable || other.Camp == camp {
						continue
					}
					if math.Hypot(float64(other.X-tx), float64(other.Y-ty)) > 144.0 {
						continue
					}
					oGen := uint32(0)
					if live.TargetGen != nil {
						oGen = live.TargetGen(other.ID)
					}
					sub := nzRootAndSpread(casterID, camp, other.ID, oGen, chain, live.BuffVersion, live.HasBuffFrom)
					out.Buffs = append(out.Buffs, sub.Buffs...)
					out.Delayed = append(out.Delayed, sub.Delayed...)
				}
				return out
			},
		}},
	}
}

// OnUseSkill handles Na Tra basic attacks and skills across base and Three-Head Six-Arms forms.
func (n *NezhaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	if n.dead || n.vanishUntilMS > now || n.readyUntilMS > now {
		return ActionResult{}
	}
	if ctx.PosX == destX && ctx.PosY == destY {
		return ActionResult{}
	}

	epoch := n.epoch
	inForm := n.isFormActiveLocked(now)

	switch slotNo {
	case 0:
		if inForm {
			budget := &VolleyBudget{PerTargetDecay: 0.70}
			var fires []FireEvent
			for deg := -160; deg <= 160; deg += 40 {
				tx, ty := nzRotatedTarget(ctx.PosX, ctx.PosY, destX, destY, 480, float64(deg))
				fires = append(fires, FireEvent{
					Template:         nzBasicForm,
					StartX:           ctx.PosX,
					StartY:           ctx.PosY,
					DestX:            tx,
					DestY:            ty,
					Speed:            686,
					LifeMS:           700,
					DamageMult:       0.5,
					StructureDmgMult: 0.5,
					ForceCrit:        true,
					School:           "physical",
					Basic:            true,
					Budget:           budget,
				})
			}
			return ActionResult{
				Skills: []SkillEvent{{
					Template: nzBasicForm,
					TargetID: targetID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    destX,
					DestY:    destY,
				}},
				Fires: fires,
			}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   nzBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      686,
				LifeMS:     700,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if n.e2UntilMS > now {
			n.e2UntilMS = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 240, true)
			lx, ly := ClearTankLeapLanding(ctx.DashWalls, ctx.DynamicWater, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
			restoreSkill := nzSkillE
			if inForm {
				restoreSkill = nzSkillEForm
			}
			var buffs []BuffEvent
			if !ctx.IsBorrowed {
				buffs = append(buffs, nzProtectionBuffs(ctx.ActorID)...)
			}
			buffs = append(buffs, BuffEvent{
				Remove:     true,
				TargetID:   ctx.ActorID,
				TemplateID: nzBuffE2Ready,
			})
			return ActionResult{
				BypassCooldown: true,
				Skills: []SkillEvent{{
					Template: nzSkillE2,
					TargetID: targetID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    lx,
					DestY:    ly,
				}},
				Moves: []MoveEvent{{
					TargetID: 0,
					DestX:    lx,
					DestY:    ly,
					Speed:    720,
					MoveType: 3,
				}},
				Buffs: buffs,
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:           1,
					SkillID:          restoreSkill,
					PreserveCooldown: true,
				}},
			}
		}

		tpl := nzSkillE
		angles := []float64{0}
		if inForm {
			tpl = nzSkillEForm
			angles = []float64{0, 120, -120}
		}
		eCast := &nzECastState{skillID: tpl}
		n.lastECast = eCast
		n.e2UntilMS = now + 3000
		n.readyUntilMS = now + 50
		sx, sy := ctx.PosX, ctx.PosY
		var buffs []BuffEvent
		if !ctx.IsBorrowed {
			buffs = append(buffs, nzProtectionBuffs(ctx.ActorID)...)
		}
		buffs = append(buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: nzBuffE2Ready,
			Stacks:     1,
			DurationMS: 3000,
		})

		fireE := func(fx, fy int16) ActionResult {
			budget := &VolleyBudget{RepeatHitScale: 0.2}
			fires := make([]FireEvent, 0, len(angles))
			for _, deg := range angles {
				tx, ty := nzRotatedTarget(fx, fy, destX, destY, 480, deg)
				fires = append(fires, FireEvent{
					Template:         tpl,
					StartX:           fx,
					StartY:           fy,
					DestX:            tx,
					DestY:            ty,
					Speed:            800,
					LifeMS:           600,
					HitRadius:        36,
					DamageMult:       2.12,
					School:           "physical",
					Piercing:         false,
					ThroughWalls:     true,
					BlowOnEnd:        true,
					EmitNPCBulletHit: true,
					Budget:           budget,
					OnEnd: func(ix, iy int16) ActionResult {
						n.mu.Lock()
						defer n.mu.Unlock()
						return n.buildReturnRing(ctx.ActorID, ix, iy, fx, fy, eCast)
					},
				})
			}
			return ActionResult{
				Skills: []SkillEvent{{
					Template: tpl,
					TargetID: targetID,
					StartX:   fx,
					StartY:   fy,
					DestX:    destX,
					DestY:    destY,
				}},
				Fires: fires,
			}
		}

		return ActionResult{
			Skills: []SkillEvent{{
				Template: tpl,
				TargetID: targetID,
				StartX:   sx,
				StartY:   sy,
				DestX:    destX,
				DestY:    destY,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    tpl,
				CooldownMS: 8000,
				ServerOnly: true,
			}},
			Buffs: buffs,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:             1,
				SkillID:            nzSkillE2,
				KeepServerCooldown: true,
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 50,
					RunEx: func(live *DelayedContext) ActionResult {
						n.mu.Lock()
						cancelled := n.epoch != epoch || n.dead || n.lastECast != eCast || eCast.windupCancelled
						n.readyUntilMS = 0
						if cancelled {
							n.mu.Unlock()
							return ActionResult{}
						}
						if live != nil && live.Controlled {
							eCast.windupCancelled = true
							n.mu.Unlock()
							return ActionResult{
								SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: tpl}},
							}
						}
						n.mu.Unlock()
						fx, fy := sx, sy
						if live != nil && (live.PosX != 0 || live.PosY != 0) {
							fx, fy = live.PosX, live.PosY
						}
						return fireE(fx, fy)
					},
				},
				{
					DelayMS: 3000,
					Run: func() ActionResult {
						n.mu.Lock()
						defer n.mu.Unlock()
						if n.epoch != epoch || n.dead || n.lastECast != eCast || n.e2UntilMS == 0 || n.e2UntilMS > time.Now().UnixMilli() {
							return ActionResult{}
						}
						n.e2UntilMS = 0
						restoreSkill := nzSkillE
						if n.isFormActiveLocked(time.Now().UnixMilli()) {
							restoreSkill = nzSkillEForm
						}
						return ActionResult{
							Buffs: []BuffEvent{{
								Remove:     true,
								TargetID:   ctx.ActorID,
								TemplateID: nzBuffE2Ready,
							}},
							SlotSwaps: []SlotSwapEvent{{
								SlotNo:           1,
								SkillID:          restoreSkill,
								PreserveCooldown: true,
							}},
						}
					},
				},
			},
		}

	case 2:
		if inForm || n.formCast != nil || !nzIsInsideBounds(destX, destY, ctx.Bounds) {
			return ActionResult{}
		}
		if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 720.0 {
			return ActionResult{}
		}
		lx, ly := ClearTankLeapLanding(ctx.DashWalls, ctx.DynamicWater, ctx.PosX, ctx.PosY, destX, destY, ctx.Bounds)
		formCast := &nzFormCastState{epoch: epoch, lx: lx, ly: ly}
		n.formCast = formCast
		n.readyUntilMS = now + 100

		return ActionResult{
			Skills: []SkillEvent{{
				Template: nzSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
				Ready:    1,
			}},
			Buffs: nzProtectionBuffs(ctx.ActorID),
			Objects: []ObjectEvent{{
				Template:   nzBuffSpWindup,
				ObjectKind: 4,
				PosX:       lx,
				PosY:       ly,
				Camp:       ctx.Camp,
				OwnerID:    ctx.ActorID,
				LifeMS:     1200,
				OnSpawned: func(objID uint32) {
					n.mu.Lock()
					if n.formCast == formCast {
						formCast.warnObjID = objID
					}
					n.mu.Unlock()
				},
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 100,
					RunEx: func(live *DelayedContext) ActionResult {
						n.mu.Lock()
						cancelled := n.epoch != epoch || n.formCast != formCast || n.dead
						n.readyUntilMS = 0
						if cancelled {
							n.mu.Unlock()
							return ActionResult{}
						}
						if live != nil && live.Controlled {
							n.formCast = nil
							warnID := formCast.warnObjID
							n.mu.Unlock()
							res := ActionResult{
								SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: nzSkillSpace}},
								Cooldowns: []CooldownEvent{{
									SlotNo:     2,
									SkillID:    nzSkillSpace,
									CooldownMS: 30000,
								}},
							}
							if warnID != 0 {
								res.Objects = []ObjectEvent{{Remove: true, ObjectID: warnID, ObjectKind: 4}}
							}
							return res
						}
						n.vanishUntilMS = time.Now().UnixMilli() + 1000
						n.mu.Unlock()
						return ActionResult{
							ImmuneMS:           1000,
							CleanseCC:          true,
							HealSelfMissingPct: 0.40,
							Buffs: []BuffEvent{{
								TargetID:   ctx.ActorID,
								TemplateID: nzBuffSpVanish,
								Stacks:     1,
								DurationMS: 1000,
							}},
							Moves: []MoveEvent{{
								TargetID: 0,
								DestX:    lx,
								DestY:    ly,
								Speed:    0,
								MoveType: 5,
							}},
						}
					},
				},
				{
					DelayMS: 1100,
					Run: func() ActionResult {
						n.mu.Lock()
						defer n.mu.Unlock()
						if n.epoch != epoch || n.formCast != formCast || n.dead {
							return ActionResult{}
						}
						nowLand := time.Now().UnixMilli()
						n.vanishUntilMS = 0
						n.formUntilMS = nowLand + 12000
						formCast.landed = true

						formBuffs := make([]BuffEvent, 0, len(nzFormBuffs)+1)
						formBuffs = append(formBuffs, BuffEvent{
							Remove:     true,
							TargetID:   ctx.ActorID,
							TemplateID: nzBuffSpVanish,
						})
						for _, bid := range nzFormBuffs {
							formBuffs = append(formBuffs, BuffEvent{
								TargetID:   ctx.ActorID,
								TemplateID: bid,
								Stacks:     1,
								DurationMS: 12000,
							})
						}
						swaps := []SlotSwapEvent{
							{SlotNo: 0, SkillID: nzBasicForm, PreserveCooldown: true},
							{SlotNo: 10, SkillID: nzSkillRForm, PreserveCooldown: true},
						}
						if n.e2UntilMS <= nowLand {
							swaps = append(swaps, SlotSwapEvent{SlotNo: 1, SkillID: nzSkillEForm, PreserveCooldown: true})
						}

						res := ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:       "circle",
								Template:    nzSkillSpace,
								StartX:      lx,
								StartY:      ly,
								DestX:       lx,
								DestY:       ly,
								Radius:      216,
								ExactCenter: true,
								School:      "physical",
								DamageMult:  2.1,
								OnHitBuffs:  []uint32{nzBuffSpAntiHeal},
								OnAreaHit: func(hitCount int) ActionResult {
									c := hitCount
									if c > 3 {
										c = 3
									}
									if c <= 0 {
										return ActionResult{}
									}
									return ActionResult{
										HealSelfMissingPct: 1.0 - math.Pow(0.8, float64(c)),
										Buffs: []BuffEvent{
											{
												TargetID:   ctx.ActorID,
												TemplateID: nzBuffSpStackHP,
												Stacks:     uint8(c),
												DurationMS: 12000,
												PreAreaHit: true,
											},
											{
												TargetID:   ctx.ActorID,
												TemplateID: nzBuffSpStackAtk,
												Stacks:     uint8(c),
												DurationMS: 12000,
											},
										},
									}
								},
							}},
							Buffs:     formBuffs,
							SlotSwaps: swaps,
						}
						if formCast.warnObjID != 0 {
							res.Objects = []ObjectEvent{{
								Remove:          true,
								DestroyOnExpire: true,
								ObjectID:        formCast.warnObjID,
								ObjectKind:      4,
							}}
						}
						return res
					},
				},
				{
					DelayMS: 13100,
					Run: func() ActionResult {
						n.mu.Lock()
						defer n.mu.Unlock()
						if n.epoch != epoch || n.formCast != formCast || n.dead {
							return ActionResult{}
						}
						nowEnd := time.Now().UnixMilli()
						n.formUntilMS = 0
						n.vanishUntilMS = 0
						n.formCast = nil
						swaps := []SlotSwapEvent{
							{SlotNo: 0, SkillID: nzBasicNormal, PreserveCooldown: true},
							{SlotNo: 10, SkillID: nzSkillR, PreserveCooldown: true},
						}
						if n.e2UntilMS <= nowEnd {
							swaps = append(swaps, SlotSwapEvent{SlotNo: 1, SkillID: nzSkillE, PreserveCooldown: true})
						}
						return ActionResult{
							Buffs:     nzClearFormBuffs(ctx.ActorID),
							SlotSwaps: swaps,
							Cooldowns: []CooldownEvent{{
								SlotNo:     2,
								SkillID:    nzSkillSpace,
								CooldownMS: 30000,
							}},
						}
					},
				},
			},
		}

	case 3, 10:
		tpl := nzSkillR
		angles := []float64{0}
		if inForm {
			tpl = nzSkillRForm
			angles = []float64{0, 120, -120}
		}
		chain := &nzRootChain{visited: make(map[nzRootKey]bool)}
		n.lastRChain = chain
		sharedVisited := make(map[uint32]bool)
		fires := make([]FireEvent, 0, len(angles))
		for _, deg := range angles {
			rx, ry := nzRotatedTarget(ctx.PosX, ctx.PosY, destX, destY, 480, deg)
			fires = append(fires, FireEvent{
				Template:     tpl,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        rx,
				DestY:        ry,
				Speed:        600,
				LifeMS:       800,
				HitRadius:    36,
				DamageMult:   1.69,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
				ChainVisited: sharedVisited,
			})
		}
		return ActionResult{
			Skills: []SkillEvent{{
				Template: tpl,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    tpl,
				CooldownMS: 8000,
			}},
			Buffs: nzProtectionBuffs(ctx.ActorID),
			Fires: fires,
		}
	}

	return ActionResult{}
}

// OnBulletHit handles E slow + return ring spawn and R root + finite 144px chain spread.
func (n *NezhaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case nzSkillE, nzSkillEForm:
		n.mu.Lock()
		eCast := n.lastECast
		ret := n.buildReturnRing(ctx.ActorID, ctx.HitX, ctx.HitY, ctx.PosX, ctx.PosY, eCast)
		n.mu.Unlock()
		if !ctx.NonTankTarget && targetID != 0 {
			ret.Buffs = append(ret.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: nzBuffESlow,
				Stacks:     1,
				DurationMS: 2000,
			})
		}
		return ret

	case nzSkillR, nzSkillRForm:
		if ctx.NonTankTarget || targetID == 0 {
			return ActionResult{}
		}
		n.mu.Lock()
		chain := n.lastRChain
		if chain == nil {
			chain = &nzRootChain{visited: make(map[nzRootKey]bool)}
		}
		n.mu.Unlock()
		var gen uint32
		if ctx.TargetGen != nil {
			gen = ctx.TargetGen(targetID)
		}
		return nzRootAndSpread(ctx.ActorID, ctx.Camp, targetID, gen, chain, ctx.BuffVersion, ctx.HasBuffFrom)
	}
	return ActionResult{}
}

// nzTriggersControlPassive matches Python battle_runtime.py received_control for Nezha passive 356103:
// only Stun (30), Root (36), or BanSkills/BanActions (35/66) with ValB==0 or bit 8 set.
// Displacement pushes (templateID==0), stasis/exile (EffectType 56), and Space-only bans (ValB=4) must NOT proc 356103.
func nzTriggersControlPassive(templateID uint32) bool {
	tpl, hasTpl := GetBuffTemplate(templateID)
	if !hasTpl {
		return false
	}
	if tpl.EffectType == BuffEffectStun || tpl.EffectType == BuffEffectRoot {
		return true
	}
	if tpl.EffectType == BuffEffectBanSkills || tpl.EffectType == BuffEffectBanActions {
		valB := int32(tpl.EffectValB)
		return valB == 0 || (valB&8) != 0
	}
	return false
}

// OnControl triggers Hong Lien Hoa Sinh (356103) and immediately interrupts active windup on Stun/Charm/Exile.
func (n *NezhaBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now().UnixMilli()
	if n.dead {
		return ActionResult{}
	}

	var out ActionResult
	if n.readyUntilMS > now {
		tpl, hasTpl := GetBuffTemplate(templateID)
		if (hasTpl && (tpl.EffectType == BuffEffectStun || tpl.EffectType == BuffEffectCharm)) ||
			templateID == 357402 || templateID == 487402 || templateID == 488402 {
			n.readyUntilMS = 0
			if n.formCast != nil && !n.formCast.landed {
				warnID := n.formCast.warnObjID
				n.formCast = nil
				out.SkillStops = append(out.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: nzSkillSpace})
				if warnID != 0 {
					out.Objects = append(out.Objects, ObjectEvent{Remove: true, ObjectID: warnID, ObjectKind: 4})
				}
				out.Cooldowns = append(out.Cooldowns, CooldownEvent{
					SlotNo:     2,
					SkillID:    nzSkillSpace,
					CooldownMS: 30000,
				})
			} else if n.lastECast != nil && !n.lastECast.windupCancelled {
				n.lastECast.windupCancelled = true
				out.SkillStops = append(out.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: n.lastECast.skillID})
			}
		}
	}

	if ctx.IsBorrowed || !nzTriggersControlPassive(templateID) {
		return out
	}

	if now < n.controlCDUntilMS {
		return out
	}
	n.controlCDUntilMS = now + 3000
	eSkill := nzSkillE
	rSkill := nzSkillR
	if n.isFormActiveLocked(now) {
		eSkill = nzSkillEForm
		rSkill = nzSkillRForm
	}
	out.HealSelfMissingPct = 0.10
	out.CooldownPcts = []CooldownPctEvent{
		{SlotNo: 1, SkillID: eSkill, TotalReducePct: 0.10, ServerOnly: n.e2UntilMS > now},
		{SlotNo: 2, SkillID: nzSkillSpace, TotalReducePct: 0.10},
		{SlotNo: 10, SkillID: rSkill, TotalReducePct: 0.10},
	}
	return out
}

// OnTakeDamage handles death cleanup and skill-damage stacks (356121 +10% MoveSpd, 356122 +10% AtkSpd).
func (n *NezhaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	if ctx.Killed {
		n.dead = true
		n.epoch++
		now := time.Now().UnixMilli()
		var killRes ActionResult
		if n.readyUntilMS > now {
			n.readyUntilMS = 0
			killRes.SkillStops = append(killRes.SkillStops,
				SkillStopEvent{CasterID: ctx.ActorID, SkillID: nzSkillE},
				SkillStopEvent{CasterID: ctx.ActorID, SkillID: nzSkillSpace},
			)
		}
		if n.e2UntilMS > 0 {
			n.e2UntilMS = 0
			killRes.Buffs = append(killRes.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: nzBuffE2Ready})
			killRes.SlotSwaps = append(killRes.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: nzSkillE, PreserveCooldown: true})
		}
		if n.formCast != nil || n.formUntilMS > 0 || n.vanishUntilMS > 0 {
			if n.formCast != nil && n.formCast.warnObjID != 0 {
				killRes.Objects = append(killRes.Objects, ObjectEvent{
					Remove:     true,
					ObjectID:   n.formCast.warnObjID,
					ObjectKind: 4,
				})
			}
			n.formCast = nil
			n.formUntilMS = 0
			n.vanishUntilMS = 0
			killRes.Buffs = append(killRes.Buffs, nzClearFormBuffs(ctx.ActorID)...)
			killRes.SlotSwaps = append(killRes.SlotSwaps,
				SlotSwapEvent{SlotNo: 0, SkillID: nzBasicNormal, PreserveCooldown: true},
				SlotSwapEvent{SlotNo: 1, SkillID: nzSkillE, PreserveCooldown: true},
				SlotSwapEvent{SlotNo: 10, SkillID: nzSkillR, PreserveCooldown: true},
			)
			killRes.Cooldowns = append(killRes.Cooldowns, CooldownEvent{
				SlotNo: 2, SkillID: nzSkillSpace, CooldownMS: 30000,
			})
		}
		return killRes
	}

	if ctx.IsBorrowed || !isSkill || damage <= 0 || (ctx.HasHPLoss && ctx.HPLoss <= 0) {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	if now > n.dmgStackUntilMS {
		n.dmgStacks = 0
	}
	if n.dmgStacks < 5 {
		n.dmgStacks++
	}
	n.dmgStackUntilMS = now + 3000

	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: nzBuffStackDmg, Stacks: n.dmgStacks, DurationMS: 3000},
			{TargetID: ctx.ActorID, TemplateID: nzBuffStackSpd, Stacks: n.dmgStacks, DurationMS: 3000},
		},
	}
}
