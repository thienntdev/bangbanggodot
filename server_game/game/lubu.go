package game

import (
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
//     + enhanced basic buff (349111/349113/349114) + slot swap to 349121
//   - Basic (349100): melee projectile (336 range, physical); on hit splashes 96px AOE
//     Enhanced (349121): 2x power, 480 range, 120px splash; on hit reduces all skill CDs by 1s
//   - E (349201): dash to aimed(240px, blink-style) → 50ms landing circle AOE 168px 1.55x
//     + stun(349205)+slow(349203); if landed → recast buff(349204) + swap slot to 349211
//     Recast (349211): instant 180° cone 168px 1.58x + heal 15% missing HP per target
//     CD: first=8s, recast=free (bypasses CD)
//   - Space (349301): blink to aimed(720px, blink-style) → untargetable+immune 1s
//     → landing circle AOE 192px 3.88x + stun(349322)+slow(349323). CD: 25s. Cost: 50 MP
//   - R (349401): piercing projectile 480 range 1.84x physical through_walls
//     On hit: slow(349402) + gain 20 MP. CD: 6s. Cost: 20 MP
type LuBuBehavior struct {
	DefaultBehavior
	empowered    bool
	empowerUntil int64
	lockedUntil  int64
	eRecast      bool  // true when E recast (349204 buff) is available
	eRecastUntil int64
	nextRegenAt  int64 // passive MP regen timer (+10 MP every 5s)
}

func (lb *LuBuBehavior) OnSpawn(ctx *ActorContext) {
	lb.empowered = false
	lb.empowerUntil = 0
	lb.lockedUntil = 0
	lb.eRecast = false
	lb.eRecastUntil = 0
	lb.nextRegenAt = 0
}

// empower grants the passive empower state: shield (349112, 15% max HP)
// + enhanced basic buff (349111/349113/349114) + slot swap to 349121.
// Called on every E / Space / R cast (Python: lubu_actions.py line 170).
func (lb *LuBuBehavior) empower(actorID uint32) (buffs []BuffEvent, swaps []SlotSwapEvent, delayed []DelayedAction, shields []ShieldEvent) {
	until := time.Now().UnixMilli() + 5000
	lb.empowered = true
	lb.empowerUntil = until
	buffs = []BuffEvent{
		{TargetID: actorID, TemplateID: 349111, InstID: 349111, Stacks: 1, DurationMS: 5000},
		{TargetID: actorID, TemplateID: 349112, InstID: 349112, Stacks: 1, DurationMS: 1500}, // buff/buff_lvbu01 shield visual
		{TargetID: actorID, TemplateID: 349113, InstID: 349113, Stacks: 1, DurationMS: 5000},
		{TargetID: actorID, TemplateID: 349114, InstID: 349114, Stacks: 1, DurationMS: 1500}, // shield visual: 1.5s per in-game desc
	}
	shields = []ShieldEvent{
		{TargetID: actorID, MaxHPPct: 0.15}, // add_shield(349112, max_hp*0.15)
	}
	swaps = []SlotSwapEvent{
		{SlotNo: 0, SkillID: 349121}, // swap basic to enhanced
	}
	delayed = []DelayedAction{
		{
			DelayMS: 5000,
			Run: func() ActionResult {
				if !lb.empowered || lb.empowerUntil != until {
					return ActionResult{} // already consumed or refreshed by another skill
				}
				b, sw := lb.consumeEmpower(actorID)
				return ActionResult{Buffs: b, SlotSwaps: sw}
			},
		},
	}
	return
}

func (lb *LuBuBehavior) consumeEmpower(actorID uint32) ([]BuffEvent, []SlotSwapEvent) {
	lb.empowered = false
	lb.empowerUntil = 0
	buffs := []BuffEvent{
		{Remove: true, TargetID: actorID, InstID: 349111},
		{Remove: true, TargetID: actorID, InstID: 349113},
		{Remove: true, TargetID: actorID, InstID: 349114},
	}
	swaps := []SlotSwapEvent{
		{SlotNo: 0, SkillID: 349100}, // revert to normal basic
	}
	return buffs, swaps
}

func (lb *LuBuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	now := time.Now().UnixMilli()
	if now < lb.lockedUntil {
		return ActionResult{} // locked during E dash or Space blink
	}
	switch slotNo {
	case 0:
		// Basic attack: 349100 (normal, power*1) or 349121 (enhanced, power*2)
		// Python: self.shoot(349121 if enhanced else 349100, start, dest, now,
		//         power*(2 if enhanced else 1), school='physical', basic=True)
		if lb.empowered && now < lb.empowerUntil {
			startX, startY := ctx.PosX, ctx.PosY
			// Enhanced basic: 480 range (SkillTemplate 349121 FlyRange=480), 2x power
			enhDestX, enhDestY := ProjectDest(startX, startY, destX, destY, 480)
			buffs, swaps := lb.consumeEmpower(ctx.ActorID)
			fireCD := uint32(900)
			if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
				fireCD = uint32(ctx.Config.FireRateMS)
			}
			return ActionResult{
				Fires: []FireEvent{
					{
						Template:   349121,
						StartX:     startX,
						StartY:     startY,
						DestX:      enhDestX,
						DestY:      enhDestY,
						Speed:      640, // FlyRange 480 / LifeTime 750ms ≈ 640
						DamageMult: 1.5, // In-game desc: enhanced basic deals 1.5x damage
						School:     "physical",
						Basic:      true,
						ForceCrit:      true, // enhanced basic after skill always crits
					CritMultiplier: 1.5,  // in-game desc: "gây chỉ mạng 1.5 lần"
					},
				},
				Buffs:     buffs,
				SlotSwaps: swaps,
				Cooldowns: []CooldownEvent{
					{SlotNo: 0, SkillID: 349121, CooldownMS: fireCD},
				},
			}
		}
		// Normal basic: 349100, 336 range, power*1
		return lb.DefaultBehavior.OnUseSkill(ctx, 0, targetID, destX, destY)

	case 1:
		// E (349201): two modes - first cast (dash) and recast (349211 cone sweep)
		// Python: second = slot==1 and self.has_buff(349204, now)
		if lb.eRecast && now < lb.eRecastUntil {
			// E recast (349211): instant 180° cone sweep, 168 radius, 1.58x physical
			// Python: in_cone(target, start, dest, 168, 180) → damage power*D('1.58')
			//         + self.restore_hp((self.max_hp-self.hp)*D('.15'), now) per hit
			startX, startY := ctx.PosX, ctx.PosY
			sweepX, sweepY := ProjectDest(startX, startY, destX, destY, 168)
			lb.eRecast = false
			lb.eRecastUntil = 0
			// Every E/Space/R triggers empower (Python line 170)
			empBuffs, empSwaps, empDelayed, empShields := lb.empower(ctx.ActorID)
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
						Shape:      "cone",
						Template:   349211,
						StartX:     startX,
						StartY:     startY,
						DestX:      sweepX,
						DestY:      sweepY,
						Radius:     168,
						AngleDeg:   180,
						School:     "physical",
						DamageMult: GetEffectAddVal(349211, 1.58),
						HealMissingPct: 0.15, // In-game: heals 15% of MISSING HP per target hit

					},
				},
				Buffs: append(empBuffs,
					BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 349204},
				),
				SlotSwaps: append(empSwaps,
					SlotSwapEvent{SlotNo: 1, SkillID: 349201}, // revert E slot back to normal
				),
				Shields:   empShields,
				Cooldowns: []CooldownEvent{
					{SlotNo: 1, SkillID: 349201, CooldownMS: 8000},
				},
				Delayed: empDelayed,
			}
		}
		// E first cast: dash to blink_destination(start, aimed(start,dest,240))
		// Python: aimed(start,dest,240) → fixed=False → min(actual_distance, 240)
		startX, startY := ctx.PosX, ctx.PosY
		intendedX, intendedY := Aimed(startX, startY, destX, destY, 240, false)
		dashX, dashY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
		actorID := ctx.ActorID
		// Empower on every skill cast
		empBuffs, empSwaps, empDelayed, empShields := lb.empower(actorID)
		lb.lockedUntil = now + 50
		return ActionResult{
			Skills: []SkillEvent{
				{
					Template: 349201,
					StartX:   startX,
					StartY:   startY,
					DestX:    dashX,
					DestY:    dashY,
					Ready:    1,
				},
			},
			Moves: []MoveEvent{
				{DestX: dashX, DestY: dashY, Speed: 960, MoveType: 3},
			},
			Buffs:     empBuffs,
			SlotSwaps: empSwaps,
			Shields:   empShields,
			Cooldowns: []CooldownEvent{
				// Python: self.cooldowns[1] = now + self.skill_cooldown(8000)
				{SlotNo: 1, SkillID: 349201, CooldownMS: 8000},
			},
			Delayed: append(empDelayed, DelayedAction{
				DelayMS: 50, // Python: self._queue(now+50, 'lubu_arrive', self.ready)
				Run: func() ActionResult {
					var res ActionResult
					res.Skills = []SkillEvent{
						{
							Template: 349201,
							StartX:   startX,
							StartY:   startY,
							DestX:    dashX,
							DestY:    dashY,
							Ready:    0, // landing
						},
					}
					// Python: circle AOE 168 radius, power*1.55x
					// + buffs 349205 (stun) + 349203 (slow)
					res.AreaHits = []AreaHitEvent{
						{
							Shape:      "circle",
							Template:   349202,
							StartX:     dashX,
							StartY:     dashY,
							DestX:      dashX,
							DestY:      dashY,
							Radius:     168,
							School:     "physical",
							DamageMult: GetEffectAddVal(349202, 1.55),
							OnHitBuffs: []uint32{349205, 349203},
						},
					}
					// Python: if landed → grant recast buff (349204) + swap slot
					lb.eRecast = true
					lb.eRecastUntil = now + 8000 // recast available until E CD expires
					res.Buffs = []BuffEvent{
						{TargetID: actorID, TemplateID: 349204, InstID: 349204, Stacks: 1, DurationMS: 8000},
					}
					res.SlotSwaps = []SlotSwapEvent{
						{SlotNo: 1, SkillID: 349211, CooldownMS: 0},
					}
					return res
				},
			}),
		}

	case 2:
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
		lb.lockedUntil = now + 1000
		empBuffs, empSwaps, empDelayed, empShields := lb.empower(actorID)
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
					Template:   349401,
					StartX:     startX,
					StartY:     startY,
					DestX:      shotDestX,
					DestY:      shotDestY,
					Speed:      685, // FlyRange 480 / LifeTime 700ms ≈ 685
					DamageMult: rMult,
					School:     "physical",
					Basic:      true,
					Piercing:   true, // R pierces through all targets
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
//         _r_hit() for 349401 → slow debuff + MP gain.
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
		// Normal basic hit: splash AOE 96px radius around impact + gain 5 MP
		// In-game: "đánh thường trúng mục tiêu hồi 5 điểm năng lượng"
		res.Skills = []SkillEvent{
			{Template: 349100, StartX: ctx.TargetX, StartY: ctx.TargetY, DestX: ctx.TargetX, DestY: ctx.TargetY},
		}
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   349100,
			StartX:     ctx.TargetX,
			StartY:     ctx.TargetY,
			DestX:      ctx.TargetX,
			DestY:      ctx.TargetY,
			Radius:     96,
			School:     "physical",
			DamageMult: 1.0,
			Basic:      true,
		})
		res.MPGain = 5

	case 349121:
		// Enhanced basic hit: splash AOE 120px radius + reduce all skill CDs by 1s + gain 10 MP
		// In-game: "đòn đánh thường kế tiếp... hồi 10 điểm năng lượng"
		res.Skills = []SkillEvent{
			{Template: 349121, StartX: ctx.TargetX, StartY: ctx.TargetY, DestX: ctx.TargetX, DestY: ctx.TargetY},
		}
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   349121,
			StartX:     ctx.TargetX,
			StartY:     ctx.TargetY,
			DestX:      ctx.TargetX,
			DestY:      ctx.TargetY,
			Radius:     120,
			School:     "physical",
			DamageMult: 1.5, // In-game: enhanced = 1.5x
			Basic:      true,
		})
		res.MPGain = 10
		// CD reduction: subtract 1000ms from remaining cooldowns (Factor approximation)
		// Python: self.cooldowns[slot] = max(now, self.cooldowns[slot] - 1000)
		// CooldownPctEvent Factor isn't quite right for flat -1s, but we use it as an approximation
		// A factor of 0 means "set to 0" which is wrong; instead we use a flat 1s reduction
		// by scaling remaining by ~87.5% (8000ms base → 7000ms = 0.875)
		res.CooldownPcts = []CooldownPctEvent{
			{SlotNo: 1, SkillID: 349201, Factor: 0.875},
			{SlotNo: 2, SkillID: 349301, Factor: 0.96},  // 25000 * 0.96 = 24000 ≈ -1s
			{SlotNo: 10, SkillID: 349401, Factor: 0.833}, // 6000 * 0.833 = 5000 ≈ -1s
		}
	}
	return res
}

// OnTick handles passive MP regeneration: +10 MP every 5 seconds.
// In-game: "Mỗi 5 giây hồi 10 điểm năng lượng"
func (lb *LuBuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if lb.nextRegenAt == 0 {
		lb.nextRegenAt = nowMs + 5000
	}
	if nowMs >= lb.nextRegenAt {
		lb.nextRegenAt = nowMs + 5000
		return ActionResult{MPGain: 10}
	}
	return ActionResult{}
}
