package game

import (
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000075, func() ActorBehavior {
		return &LuBuBehavior{}
	})
}

// LuBuBehavior implements custom combat logic for Tank 10000075 (Lữ Bố / Lu Bu).
// Reference: BangBang_Offline/server/lubu_actions.py
//
// Lu Bu is a melee warrior with:
//   - Passive: every E/Space/R cast triggers _empower → 15% max HP shield (349112)
//   - enhanced basic buff (349111/349113/349114) + slot swap to 349121
//   - Basic (349100): melee projectile (336 range, physical); on hit splashes 96px AOE
//     Enhanced (349121): 1.5x guaranteed crit (0.5x vs structures), 480 range, 120px splash; on hit reduces all skill CDs by 1s
//   - E (349201): dash to aimed(240px, blink-style) → 50ms landing circle AOE 168px 1.55x
//   - stun(349205)+slow(349203); if landed → recast buff(349204) + swap slot to 349211
//     Recast (349211): instant 180° cone 168px 1.58x + heal 15% missing HP per target
//     CD: first=8s, recast=free (bypasses CD)
//   - Space (349301): blink to aimed(720px, blink-style) → untargetable+immune 1s
//     → landing circle AOE 192px 3.88x + stun(349322)+slow(349323). CD: 25s. Cost: 50 MP
//   - R (349401): piercing projectile 480 range 1.84x physical through_walls
//     On hit: slow(349402) + gain 20 MP. CD: 6s. Cost: 20 MP
type LuBuBehavior struct {
	DefaultBehavior
	mu             sync.Mutex
	epoch          uint64
	empowered      bool
	empowerUntil   int64
	lockedUntil    int64
	eRecast        bool // true when E recast (349204 buff) is available
	eRecastUntil   int64
	eCooldownUntil int64 // tracks E1 8000ms cooldown end to restore remaining CD after E2/expiry
	nextRegenAt    int64 // passive MP regen timer (+10 MP every 5s)
}

func (lb *LuBuBehavior) OnSpawn(ctx *ActorContext) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.epoch++
	lb.empowered = false
	lb.empowerUntil = 0
	lb.lockedUntil = 0
	lb.eRecast = false
	lb.eRecastUntil = 0
	lb.eCooldownUntil = 0
	lb.nextRegenAt = 0
}

func (lb *LuBuBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 349101, InstID: 349101, Stacks: 1},
		},
	}
}

func (lb *LuBuBehavior) IsMoveLocked(nowMS int64) bool {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	return nowMS < lb.lockedUntil
}

func (lb *LuBuBehavior) OnDead(ctx *ActorContext) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.epoch++
	lb.empowered = false
	lb.empowerUntil = 0
	lb.lockedUntil = 0
	lb.eRecast = false
	lb.eRecastUntil = 0
}

func (lb *LuBuBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	lb.mu.Lock()
	wasEmp := lb.empowered
	wasRecast := lb.eRecast
	remCD := lb.eCooldownUntil - now
	wasLocked := now < lb.lockedUntil
	lb.epoch++
	lb.empowered = false
	lb.empowerUntil = 0
	lb.lockedUntil = 0
	lb.eRecast = false
	lb.eRecastUntil = 0
	lb.mu.Unlock()

	var res ActionResult
	if wasEmp {
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 349111},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 349113},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 349114},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: 349100, PreserveCooldown: true})
	}
	if wasRecast {
		var revertCD uint32
		if remCD > 0 {
			revertCD = uint32(remCD)
		}
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 349204})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: 349201, CooldownMS: revertCD, PreserveCooldown: true, KeepServerCooldown: true})
	}
	if wasLocked {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 349302})
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: 349301})
	}
	return res
}

// empower grants the passive empower state: shield (349112, 15% max HP)
// + enhanced basic buff (349111/349113/349114, PersistTime 1500ms) + slot swap to 349121.
// Called on every E / Space / R cast (Python: lubu_actions.py line 170).
func (lb *LuBuBehavior) empower(actorID uint32) (buffs []BuffEvent, swaps []SlotSwapEvent, delayed []DelayedAction, shields []ShieldEvent) {
	lb.mu.Lock()
	until := time.Now().UnixMilli() + 1500
	ep := lb.epoch
	lb.empowered = true
	lb.empowerUntil = until
	lb.mu.Unlock()

	buffs = []BuffEvent{
		{TargetID: actorID, TemplateID: 349111, InstID: 349111, Stacks: 1, DurationMS: 1500},
		{TargetID: actorID, TemplateID: 349112, InstID: 349112, Stacks: 1, DurationMS: 1500}, // buff/buff_lvbu01 shield visual
		{TargetID: actorID, TemplateID: 349113, InstID: 349113, Stacks: 1, DurationMS: 1500},
		{TargetID: actorID, TemplateID: 349114, InstID: 349114, Stacks: 1, DurationMS: 1500},
	}
	shields = []ShieldEvent{
		{TargetID: actorID, MaxHPPct: 0.15}, // add_shield(349112, max_hp*0.15)
	}
	swaps = []SlotSwapEvent{
		{SlotNo: 0, SkillID: 349121, PreserveCooldown: true}, // swap basic to enhanced
	}
	delayed = []DelayedAction{
		{
			DelayMS: 1500,
			Run: func() ActionResult {
				lb.mu.Lock()
				if lb.epoch != ep || !lb.empowered || lb.empowerUntil != until {
					lb.mu.Unlock()
					return ActionResult{} // already consumed, refreshed, or actor died
				}
				b, sw := lb.consumeEmpowerLocked(actorID)
				lb.mu.Unlock()
				return ActionResult{Buffs: b, SlotSwaps: sw}
			},
		},
	}
	return
}

func (lb *LuBuBehavior) consumeEmpowerLocked(actorID uint32) ([]BuffEvent, []SlotSwapEvent) {
	lb.empowered = false
	lb.empowerUntil = 0
	buffs := []BuffEvent{
		{Remove: true, TargetID: actorID, InstID: 349111},
		{Remove: true, TargetID: actorID, InstID: 349113},
		{Remove: true, TargetID: actorID, InstID: 349114},
	}
	swaps := []SlotSwapEvent{
		{SlotNo: 0, SkillID: 349100, PreserveCooldown: true}, // revert to normal basic
	}
	return buffs, swaps
}

func (lb *LuBuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	now := time.Now().UnixMilli()
	lb.mu.Lock()
	if now < lb.lockedUntil {
		lb.mu.Unlock()
		return ActionResult{} // locked during E dash or Space blink
	}
	lb.mu.Unlock()
	switch slotNo {
	case 0:
		if ctx.SlotOnCD {
			return ActionResult{}
		}
		// Basic attack: 349100 (normal, power*1) or 349121 (enhanced, guaranteed 1.5x crit, -50% vs structures)
		// In-game (garage.json 349101): "đòn đánh thường kế tiếp có tầm xa hơn, gây chí mạng 1,5 lần ... Sát thương chí mạng gây lên công trình giảm 50%."
		lb.mu.Lock()
		isEmp := lb.empowered && now < lb.empowerUntil
		var buffs []BuffEvent
		var swaps []SlotSwapEvent
		if isEmp {
			buffs, swaps = lb.consumeEmpowerLocked(ctx.ActorID)
		}
		lb.mu.Unlock()
		if isEmp {
			startX, startY := ctx.PosX, ctx.PosY
			// Enhanced basic: 480 range (SkillTemplate 349121 FlyRange=480), guaranteed 1.5x crit
			enhDestX, enhDestY := ProjectDest(startX, startY, destX, destY, 480)
			fireCD := BasicFireCooldownMS(ctx)
			return ActionResult{
				Fires: []FireEvent{
					{
						Template:         349121,
						StartX:           startX,
						StartY:           startY,
						DestX:            enhDestX,
						DestY:            enhDestY,
						Speed:            640, // FlyRange 480 / LifeTime 750ms ≈ 640
						DamageMult:       1.0, // 1.0x * CritMultiplier 1.5x = 1.5x guaranteed crit
						School:           "physical",
						Basic:            true,
						ForceCrit:        true,
						CritMultiplier:   1.5,
						StructureDmgMult: 0.5, // In-game text: "Sát thương chí mạng gây lên công trình giảm 50%"
					},
				},
				Buffs:     buffs,
				SlotSwaps: swaps,
				Cooldowns: []CooldownEvent{
					{SlotNo: 0, SkillID: 349100, CooldownMS: fireCD, ExactCooldown: true},
				},
			}
		}
		// Normal basic: 349100, 336 range, power*1
		baseRes := lb.DefaultBehavior.OnUseSkill(ctx, 0, targetID, destX, destY)
		if baseRes.HasEffects() {
			baseRes.Cooldowns = []CooldownEvent{{
				SlotNo:        0,
				SkillID:       349100,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}}
		}
		return baseRes

	case 1:
		// E (349201): two modes - first cast (blink after 50ms) and recast (349211 cone sweep)
		// Python: second = slot==1 and self.has_buff(349204, now)
		lb.mu.Lock()
		canRecast := lb.eRecast && now < lb.eRecastUntil
		if canRecast {
			lb.eRecast = false
			lb.eRecastUntil = 0
			remCD := lb.eCooldownUntil - now
			lb.mu.Unlock()

			// E recast (349211): instant 180° cone sweep, 168 radius, 1.58x physical
			// Python: does NOT reset 8000ms cooldown; restores remaining E1 cooldown on slot 1.
			startX, startY := ctx.PosX, ctx.PosY
			sweepX, sweepY := ProjectDest(startX, startY, destX, destY, 168)
			var empBuffs []BuffEvent
			var empSwaps []SlotSwapEvent
			var empDelayed []DelayedAction
			var empShields []ShieldEvent
			if !ctx.IsBorrowed {
				empBuffs, empSwaps, empDelayed, empShields = lb.empower(ctx.ActorID)
			}
			var revertCD uint32
			if remCD > 0 {
				revertCD = uint32(remCD)
			}
			return ActionResult{
				BypassMPCost:   true, // E recast costs 0 MP
				BypassCooldown: true, // E recast bypasses cooldown
				Skills: []SkillEvent{
					{
						Template: 349211,
						StartX:   startX,
						StartY:   startY,
						DestX:    sweepX,
						DestY:    sweepY,
					},
				},
				AreaHits: []AreaHitEvent{
					{
						Shape:            "cone",
						Template:         349211,
						StartX:           startX,
						StartY:           startY,
						DestX:            sweepX,
						DestY:            sweepY,
						Radius:           168,
						AngleDeg:         180,
						School:           "physical",
						DamageMult:       GetEffectAddVal(349211, 1.58),
						StructureDmgMult: 0.25, // In-game text: "Sát thương gây lên công trình giảm 75%"
						HealMissingPct:   0.15, // Python/in-game: heals 15% of missing HP per target hit
					},
				},
				Buffs: append(empBuffs,
					BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 349204},
				),
				SlotSwaps: append(empSwaps,
					SlotSwapEvent{SlotNo: 1, SkillID: 349201, CooldownMS: revertCD, PreserveCooldown: true, KeepServerCooldown: true},
				),
				Shields: empShields,
				Delayed: empDelayed,
			}
		}

		if ctx.SlotOnCD {
			lb.mu.Unlock()
			return ActionResult{}
		}
		// E first cast (349201): stop for 50ms windup, then blink_destination + 168px AOE 1.55x
		// Python: aimed(start, dest, 240, fixed=False) -> _queue(now+50, 'lubu_arrive')
		startX, startY := ctx.PosX, ctx.PosY
		intendedX, intendedY := Aimed(startX, startY, destX, destY, 240, false)
		dashX, dashY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
		actorID := ctx.ActorID
		ep := lb.epoch
		lb.lockedUntil = now + 50
		lb.eCooldownUntil = now + int64(ScaleCooldownMS(8000, ctx.CDRPct))
		lb.mu.Unlock()

		var empBuffs []BuffEvent
		var empSwaps []SlotSwapEvent
		var empDelayed []DelayedAction
		var empShields []ShieldEvent
		if !ctx.IsBorrowed {
			empBuffs, empSwaps, empDelayed, empShields = lb.empower(actorID)
		}
		arriveFn := func(live *DelayedContext) ActionResult {
			lb.mu.Lock()
			if lb.epoch != ep {
				lb.mu.Unlock()
				return ActionResult{}
			}
			if live != nil && live.Controlled {
				lb.lockedUntil = 0
				lb.mu.Unlock()
				return ActionResult{
					SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: 349201}},
				}
			}
			lb.lockedUntil = 0
			lb.mu.Unlock()

			return ActionResult{
				Moves: []MoveEvent{
					{DestX: dashX, DestY: dashY, Speed: 0, MoveType: 5},
				},
				Skills: []SkillEvent{
					{
						Template: 349201, // a/e/index.json: 's': 55061 (blow/skill_lvbu04)
						StartX:   startX,
						StartY:   startY,
						DestX:    dashX,
						DestY:    dashY,
					},
				},
				AreaHits: []AreaHitEvent{
					{
						Shape:            "circle",
						Template:         349202,
						StartX:           dashX,
						StartY:           dashY,
						DestX:            dashX,
						DestY:            dashY,
						Radius:           168,
						School:           "physical",
						DamageMult:       GetEffectAddVal(349202, 1.55),
						StructureDmgMult: 0.25, // In-game text: "Sát thương gây lên công trình giảm 75%"
						OnHitBuffs:       []uint32{349205, 349203},
						OnAreaHit: func(hitCount int) ActionResult {
							if hitCount <= 0 {
								return ActionResult{} // Python: only grant 349204 if landed
							}
							hitNow := time.Now().UnixMilli()
							recastUntil := hitNow + 3000 // BuffTemplate 349204 PersistTime = 3000ms
							lb.mu.Lock()
							if lb.epoch != ep {
								lb.mu.Unlock()
								return ActionResult{}
							}
							lb.eRecast = true
							lb.eRecastUntil = recastUntil
							lb.mu.Unlock()

							return ActionResult{
								Buffs: []BuffEvent{
									{TargetID: actorID, TemplateID: 349204, InstID: 349204, Stacks: 1, DurationMS: 3000},
								},
								SlotSwaps: []SlotSwapEvent{
									{SlotNo: 1, SkillID: 349211, CooldownMS: 0, KeepServerCooldown: true},
								},
								Delayed: []DelayedAction{
									{
										DelayMS: 3000,
										Run: func() ActionResult {
											lb.mu.Lock()
											if lb.epoch != ep || !lb.eRecast || lb.eRecastUntil != recastUntil {
												lb.mu.Unlock()
												return ActionResult{}
											}
											lb.eRecast = false
											lb.eRecastUntil = 0
											remCD := lb.eCooldownUntil - time.Now().UnixMilli()
											lb.mu.Unlock()
											var revertCD uint32
											if remCD > 0 {
												revertCD = uint32(remCD)
											}
											return ActionResult{
												SlotSwaps: []SlotSwapEvent{
													{SlotNo: 1, SkillID: 349201, CooldownMS: revertCD, PreserveCooldown: true, KeepServerCooldown: true},
												},
											}
										},
									},
								},
							}
						},
					},
				},
			}
		}
		return ActionResult{
			Buffs:     empBuffs,
			SlotSwaps: empSwaps,
			Shields:   empShields,
			Cooldowns: []CooldownEvent{
				{SlotNo: 1, SkillID: 349201, CooldownMS: 8000},
			},
			Delayed: append(empDelayed, DelayedAction{
				DelayMS: 50, // Python: self._queue(now+50, 'lubu_arrive', self.ready)
				Run:     func() ActionResult { return arriveFn(nil) },
				RunEx:   arriveFn,
			}),
		}

	case 2:
		if ctx.SlotOnCD {
			return ActionResult{}
		}
		// Space (349301): blink to aimed(720px, blink-style) → untargetable + immune 1s
		// Python: aimed(start,dest,720) → fixed=False → blink to min(dist, 720)
		//         untargetable=True, damage_immune=True, cc_immune during slot==2
		//         object 349311 at dest, buff 349302
		//         1000ms later landing AOE 192 radius 3.88x + 349322 + 349323
		startX, startY := ctx.PosX, ctx.PosY
		intendedX, intendedY := Aimed(startX, startY, destX, destY, 720, false)
		blinkX, blinkY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
		actorID := ctx.ActorID
		camp := ctx.Camp
		lb.mu.Lock()
		ep := lb.epoch
		lb.lockedUntil = now + 1000
		lb.mu.Unlock()
		var empBuffs []BuffEvent
		var empSwaps []SlotSwapEvent
		var empDelayed []DelayedAction
		var empShields []ShieldEvent
		if !ctx.IsBorrowed {
			empBuffs, empSwaps, empDelayed, empShields = lb.empower(actorID)
		}
		return ActionResult{
			ImmuneMS: 1000,
			Skills: []SkillEvent{
				{
					Template: 349301,
					StartX:   startX,
					StartY:   startY,
					DestX:    blinkX,
					DestY:    blinkY,
					Ready:    1,
				},
			},
			Objects: []ObjectEvent{
				{Template: 349311, PosX: blinkX, PosY: blinkY, Camp: camp, OwnerID: actorID, LifeMS: 1000, DestroyOnExpire: true},
			},
			Buffs: append(empBuffs,
				BuffEvent{TargetID: actorID, TemplateID: 349302, InstID: 349302, Stacks: 1, DurationMS: 1000},
			),
			SlotSwaps: empSwaps,
			Shields:   empShields,
			Cooldowns: []CooldownEvent{
				{SlotNo: 2, SkillID: 349301, CooldownMS: 25000},
			},
			Delayed: append(empDelayed, DelayedAction{
				DelayMS: 1000,
				Run: func() ActionResult {
					lb.mu.Lock()
					if lb.epoch != ep {
						lb.mu.Unlock()
						return ActionResult{}
					}
					lb.mu.Unlock()
					return ActionResult{
						Moves: []MoveEvent{
							{DestX: blinkX, DestY: blinkY, Speed: 0, MoveType: 5},
						},
						// Python: circle AOE 192 radius, power*3.88x
						AreaHits: []AreaHitEvent{
							{
								Shape:      "circle",
								Template:   349321,
								StartX:     blinkX,
								StartY:     blinkY,
								DestX:      blinkX,
								DestY:      blinkY,
								Radius:     192,
								School:     "physical",
								DamageMult: GetEffectAddVal(349321, 3.88),
								OnHitBuffs: []uint32{349322, 349323},
							},
						},
						Buffs: []BuffEvent{
							{Remove: true, TargetID: actorID, InstID: 349302},
						},
					}
				},
			}),
		}

	case 3, 10:
		if ctx.SlotOnCD {
			return ActionResult{}
		}
		// R (349401): piercing projectile 480 range, 1.84x physical, through_walls
		// Python: self.shoot(349401, start, dest, now, power*D('1.84'),
		//         school='physical', through_walls=True)
		// On hit: piercing_step → _r_hit → damage + buff 349402 (slow) + gain 20 MP
		startX, startY := ctx.PosX, ctx.PosY
		shotRange := int16(480)
		var cd uint32 = 6000
		if st, ok := GetSkillTemplate(349401); ok {
			if st.CoolTime > 0 {
				cd = st.CoolTime
			}
			if st.FlyRange > 0 && st.FlyRange < 30000 {
				shotRange = int16(st.FlyRange)
			}
		}
		rMult := GetEffectAddVal(349401, 1.84)
		shotDestX, shotDestY := ProjectDest(startX, startY, destX, destY, shotRange)
		empBuffs, empSwaps, empDelayed, empShields := lb.empower(ctx.ActorID)
		return ActionResult{
			Fires: []FireEvent{
				{
					Template:         349401,
					StartX:           startX,
					StartY:           startY,
					DestX:            shotDestX,
					DestY:            shotDestY,
					Speed:            685, // FlyRange 480 / LifeTime 700ms ≈ 685
					DamageMult:       rMult,
					School:           "physical",
					Basic:            false, // In-game text: "Tính chất: Kỹ năng"
					Piercing:         true,  // R pierces through all targets
					ThroughWalls:     true,  // Python: through_walls=True
					StructureDmgMult: 0.25,  // In-game text: "Sát thương gây lên công trình giảm 75%"
				},
			},
			Buffs:     empBuffs,
			SlotSwaps: empSwaps,
			Shields:   empShields,
			Cooldowns: []CooldownEvent{
				{SlotNo: 10, SkillID: 349401, CooldownMS: cd},
			},
			Delayed: empDelayed,
		}

	default:
		return lb.DefaultBehavior.OnUseSkill(ctx, slotNo, targetID, destX, destY)
	}
}

// OnBulletHit handles per-hit effects for Lu Bu projectiles.
// Python: _flight() for 349100/349121 → splash AOE + CD reduction;
//
//	_r_hit() for 349401 → slow debuff + MP gain.
func (lb *LuBuBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	var res ActionResult
	switch template {
	case 349401:
		// R piercing hit: apply stun debuff (349402, 1s) + gain 20 MP
		// In-game: "Định Thân chúng 1 giây" + "Mỗi mục tiêu trúng phải hồi 20 điểm năng lượng"
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: targetID, TemplateID: 349402, InstID: 349402, Stacks: 1, DurationMS: 1000,
		})
		res.MPGain = 20

	case 349100:
		// Normal basic hit: splash AOE 96px radius around exact impact center (excluding primary target) + gain 5 MP
		// Python: center = point_at(start, end, hit); math.dist(center, victim.pos) <= 96
		cx, cy := ctx.HitX, ctx.HitY
		if cx == 0 && cy == 0 {
			cx, cy = ctx.TargetX, ctx.TargetY
		}
		res.Skills = []SkillEvent{
			{Template: 349100, StartX: cx, StartY: cy, DestX: cx, DestY: cy},
		}
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:           "circle",
			Template:        349100,
			StartX:          cx,
			StartY:          cy,
			DestX:           cx,
			DestY:           cy,
			Radius:          96,
			School:          "physical",
			DamageMult:      1.0,
			Basic:           true,
			ExcludeTargetID: targetID,
			ExactCenter:     true,
		})
		res.MPGain = 5

	case 349121:
		// Enhanced basic hit: guaranteed 1.5x crit (-50% vs structures) splash 120px around exact impact center + -1000ms CD + 15 MP
		cx, cy := ctx.HitX, ctx.HitY
		if cx == 0 && cy == 0 {
			cx, cy = ctx.TargetX, ctx.TargetY
		}
		res.Skills = []SkillEvent{
			{Template: 349121, StartX: cx, StartY: cy, DestX: cx, DestY: cy},
		}
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:            "circle",
			Template:         349121,
			StartX:           cx,
			StartY:           cy,
			DestX:            cx,
			DestY:            cy,
			Radius:           120,
			School:           "physical",
			DamageMult:       1.0,
			Basic:            true,
			ForceCrit:        true,
			CritMultiplier:   1.5,
			StructureDmgMult: 0.5,
			ExcludeTargetID:  targetID,
			ExactCenter:      true,
		})
		res.MPGain = 15
		if !ctx.ShieldBlocked {
			lb.mu.Lock()
			if lb.eCooldownUntil > 0 {
				lb.eCooldownUntil -= 1000
			}
			lb.mu.Unlock()
			res.CooldownPcts = []CooldownPctEvent{
				{SlotNo: 1, SkillID: 349201, ReduceMS: 1000},
				{SlotNo: 2, SkillID: 349301, ReduceMS: 1000},
				{SlotNo: 10, SkillID: 349401, ReduceMS: 1000},
			}
		}
	}
	return res
}

// OnTick handles passive MP regeneration: +10 MP every 5 seconds.
// In-game: "Mỗi 5 giây hồi 10 điểm năng lượng"
func (lb *LuBuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx != nil && ctx.IsBorrowed {
		return ActionResult{}
	}
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if lb.nextRegenAt == 0 {
		lb.nextRegenAt = nowMs + 5000
	}
	if nowMs >= lb.nextRegenAt {
		lb.nextRegenAt = nowMs + 5000
		return ActionResult{MPGain: 10}
	}
	return ActionResult{}
}
