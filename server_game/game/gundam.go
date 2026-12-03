package game

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000019, func() ActorBehavior {
		return &GundamBehavior{}
	})
}

// GundamBehavior implements custom combat logic for Tank 10000019 (Gundam).
// Reference: BangBang_Offline/server/gundam_actions.py
type GundamBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch       uint64
	readySerial uint64
	readyUntil  int64

	hasCurPos   bool
	curX        int16
	curY        int16
	eTargetID   uint32
	eDestX      int16
	eDestY      int16
	eTargetDead bool

	comboTarget uint32
	comboCount  int
	comboUntil  int64
}

func (g *GundamBehavior) OnSpawn(ctx *ActorContext) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.epoch++
	g.readySerial = 0
	g.readyUntil = 0
	g.hasCurPos = true
	g.curX = ctx.PosX
	g.curY = ctx.PosY
	g.eTargetID = 0
	g.eTargetDead = false
	g.comboTarget = 0
	g.comboCount = 0
	g.comboUntil = 0
}

func (g *GundamBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli()
	if now < g.readyUntil || ctx.SlotOnCD {
		return ActionResult{} // locked while charging Space laser or slot on cooldown
	}
	if slotNo != 1 && destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{} // Python: start == dest
	}
	epoch := g.epoch

	switch slotNo {
	case 0:
		// Basic attack: fast blue laser (302600, speed_multiplier=2 -> 1000, range 552, 1.5x energy, basic=true)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 552, false)
		if ctx.Config != nil && ctx.Config.NormalBullet.Range > 0 {
			tx, ty = ProjectDest(ctx.PosX, ctx.PosY, destX, destY, ctx.Config.NormalBullet.Range)
		}
		fireCD := uint32(450)
		if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		return ActionResult{
			Fires: []FireEvent{
				{
					Template:   302600,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Speed:      1000,
					DamageMult: GetEffectAddVal(302600, 1.5),
					School:     "energy",
					Basic:      true,
				},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 0, SkillID: 302600, CooldownMS: fireCD},
			},
		}

	case 1:
		// E (302701): Lock-on missile volley (requires targetID; XML iCount=4, iInterval=500ms, iRange=600)
		// Python: power * D(self.effects[302701]['fAddVal']) per missile, school='energy', basic=True
		if targetID == 0 {
			return ActionResult{}
		}
		var maxRange float64 = 600
		if st, ok := GetSkillTemplate(302701); ok && st.Range > 0 && st.Range < 30000 {
			maxRange = float64(st.Range)
		}
		for _, a := range ctx.Actors {
			if a.ID == targetID {
				if !a.Alive || a.Camp == ctx.Camp || math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > maxRange {
					return ActionResult{}
				}
				destX, destY = a.X, a.Y
				break
			}
		}
		startX, startY := ctx.PosX, ctx.PosY
		g.hasCurPos = true
		g.curX, g.curY = startX, startY
		g.eTargetID = targetID
		g.eDestX, g.eDestY = destX, destY
		g.eTargetDead = false
		missileMult := GetEffectAddVal(302701, 0.90)
		var cd uint32 = 6000
		count := 4
		interval := 500
		if st, ok := GetSkillTemplate(302701); ok && st.CoolTime > 0 {
			cd = st.CoolTime
		}
		delayed := make([]DelayedAction, 0, count)
		for i := 1; i <= count; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: i * interval,
				Run: func() ActionResult {
					g.mu.Lock()
					valid := g.epoch == epoch && !g.eTargetDead
					sx, sy := startX, startY
					if g.hasCurPos {
						sx, sy = g.curX, g.curY
					}
					dx, dy := g.eDestX, g.eDestY
					g.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					return ActionResult{
						Fires: []FireEvent{
							{
								Template:   302701,
								StartX:     sx,
								StartY:     sy,
								DestX:      dx,
								DestY:      dy,
								Speed:      857, // XML 302701: FlyRange 600 / LifeTime 700ms ≈ 857 px/s
								LifeMS:     700,
								DamageMult: missileMult,
								School:     "energy",
								Basic:      true,
								TargetID:   targetID,
							},
						},
					}
				},
			})
		}
		return ActionResult{
			Skills: []SkillEvent{
				{
					Template: 302701,
					TargetID: targetID,
					StartX:   startX,
					StartY:   startY,
					DestX:    destX,
					DestY:    destY,
				},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 1, SkillID: 302701, CooldownMS: cd},
			},
			Delayed: delayed,
		}

	case 2:
		// Space (302801): Windup (ready=1, stop move) -> ReadyTime later fire laser beam (ready=0)
		// Python: power * D(self.effects[302801]['fAddVal']), school='energy', beam/rect area
		startX, startY := ctx.PosX, ctx.PosY
		beamLen := int16(528)
		beamMult := GetEffectAddVal(302801, 4.45)
		if eff, ok := GetEffectTemplate(302801); ok && eff.Range1 > 0 {
			beamLen = int16(eff.Range1)
		}
		var cd uint32 = 25000
		readyMS := 500
		if st, ok := GetSkillTemplate(302801); ok {
			if st.CoolTime > 0 {
				cd = st.CoolTime
			}
			if st.ReadyTime > 0 {
				readyMS = int(st.ReadyTime)
			}
		}
		beamDestX, beamDestY := ProjectDest(startX, startY, destX, destY, beamLen)
		g.readySerial++
		serial := g.readySerial
		g.readyUntil = now + int64(readyMS)
		return ActionResult{
			Moves: []MoveEvent{
				{DestX: startX, DestY: startY, Speed: 0, MoveType: 5},
			},
			Skills: []SkillEvent{
				{
					Template: 302801,
					StartX:   startX,
					StartY:   startY,
					DestX:    beamDestX,
					DestY:    beamDestY,
					Ready:    1,
				},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 2, SkillID: 302801, CooldownMS: cd},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: readyMS,
					Run: func() ActionResult {
						g.mu.Lock()
						valid := g.epoch == epoch && g.readySerial == serial
						if valid {
							g.readyUntil = 0
						}
						g.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Skills: []SkillEvent{
								{
									Template: 302801,
									StartX:   startX,
									StartY:   startY,
									DestX:    beamDestX,
									DestY:    beamDestY,
									Ready:    0,
								},
							},
							// Beam sweeps a 528x72 rectangle (Python: gundam_actions.py)
							AreaHits: []AreaHitEvent{
								{
									Shape:      "rect",
									Template:   302801,
									StartX:     startX,
									StartY:     startY,
									DestX:      beamDestX,
									DestY:      beamDestY,
									Radius:           float64(beamLen),
									HalfWidth:        36,
									School:           "energy",
									DamageMult:       beamMult,
									StructureDmgMult: 0.5, // XML EffectTemplate 302801 nBuildingAmend = 50
								},
							},
						}
					},
				},
			},
		}

	case 3, 10:
		// R (302901): Fires 302911 projectile forward + recoil dash backward (speed 960, clipped by walls)
		// Python: power * D(self.effects[302911]['fAddVal']), school='energy'
		shotRange := int16(552)
		var cd uint32 = 8000
		if st, ok := GetSkillTemplate(302901); ok {
			if st.CoolTime > 0 {
				cd = st.CoolTime
			}
			if st.Range > 0 && st.Range < 30000 {
				shotRange = int16(st.Range)
			}
		}
		recoilDist := int16(300)
		if eff, ok := GetEffectTemplate(302902); ok && eff.EffectValB > 0 {
			recoilDist = int16(eff.EffectValB)
		}
		rMult := GetEffectAddVal(302911, 1.22)
		shotDestX, shotDestY := ProjectDest(ctx.PosX, ctx.PosY, destX, destY, shotRange)
		recoilIntendedX, recoilIntendedY := ProjectDest(ctx.PosX, ctx.PosY, destX, destY, -recoilDist)
		recoilX, recoilY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, recoilIntendedX, recoilIntendedY, ctx.Bounds)
		return ActionResult{
			Fires: []FireEvent{
				{
					Template:   302911,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      shotDestX,
					DestY:      shotDestY,
					Speed:      1840, // XML 302911: FlyRange 552 / LifeTime 300ms = 1840 px/s
					DamageMult: rMult,
					School:     "energy",
					Basic:      true,
				},
			},
			Moves: []MoveEvent{
				{DestX: recoilX, DestY: recoilY, Speed: 960, MoveType: 3},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 10, SkillID: 302901, CooldownMS: cd},
			},
		}

	default:
		return g.DefaultBehavior.OnUseSkill(ctx, slotNo, targetID, destX, destY)
	}
}

func (g *GundamBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	var res ActionResult
	if template == 302911 {
		// R active: 50% slow for 2s
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: targetID, TemplateID: 302912, InstID: 302912, Stacks: 1, DurationMS: 2000,
		})
	}
	// Primary attacks (Basic 302600, E 302701, R 302911) build 3-hit mark; extra missile 302602 does not recurse
	if template != 302600 && template != 302701 && template != 302911 {
		return res
	}
	now := time.Now().UnixMilli()
	if g.comboTarget != targetID || now >= g.comboUntil {
		g.comboCount = 0
	}
	g.comboTarget = targetID
	g.comboCount++
	g.comboUntil = now + 1000 // BuffTemplate 302601 iPersistTime = 1000ms

	// Clear previous mark rings (302601, 302602)
	res.Buffs = append(res.Buffs,
		BuffEvent{Remove: true, TargetID: targetID, InstID: 302601},
		BuffEvent{Remove: true, TargetID: targetID, InstID: 302602},
	)
	if g.comboCount >= 3 {
		g.comboCount = 0
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: targetID, TemplateID: 302612, InstID: 302612, Stacks: 1, DurationMS: 500,
		})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   302611,
			TargetID:   targetID,
			StartX:     ctx.TargetX,
			StartY:     ctx.TargetY,
			DestX:      ctx.TargetX,
			DestY:      ctx.TargetY,
			Radius:     40,
			School:     "energy",
			DamageMult: GetEffectAddVal(302611, 1.5),
			Basic:      true,
		})
	} else {
		markID := uint32(302600 + g.comboCount) // 302601 or 302602
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: targetID, TemplateID: markID, InstID: markID, Stacks: 1, DurationMS: 1000,
		})
	}

	// 25% chance to fire an extra homing missile (302602)
	if rand.Float64() < 0.25 {
		res.Fires = append(res.Fires, FireEvent{
			Template:   302602,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.TargetX,
			DestY:      ctx.TargetY,
			Speed:      857,
			LifeMS:     700,
			DamageMult: GetEffectAddVal(302701, 0.90),
			School:     "energy",
			Basic:      true,
			TargetID:   targetID,
		})
	}
	return res
}

func (g *GundamBehavior) IsMoveLocked(nowMS int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.readyUntil > 0 && nowMS < g.readyUntil
}

func (g *GundamBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	if ctx != nil {
		g.hasCurPos = true
		g.curX = ctx.PosX
		g.curY = ctx.PosY
		if g.eTargetID != 0 {
			for _, a := range ctx.Actors {
				if a.ID == g.eTargetID {
					if !a.Alive {
						g.eTargetDead = true
					} else {
						g.eDestX, g.eDestY = a.X, a.Y
					}
					break
				}
			}
		}
	}

	if g.readyUntil > 0 && nowMS < g.readyUntil && ctx != nil && ctx.Controlled {
		g.readySerial++
		g.readyUntil = 0
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: 302801}},
			Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: 302801, CooldownMS: 10000}},
		}
	}
	return ActionResult{}
}

func (g *GundamBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	wasCharging := g.readyUntil > 0
	g.epoch++
	g.readySerial++
	g.readyUntil = 0
	g.comboTarget = 0
	g.comboCount = 0
	g.comboUntil = 0
	if wasCharging {
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: 302801}},
		}
	}
	return ActionResult{}
}
