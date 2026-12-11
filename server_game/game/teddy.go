package game

import (
	"math"
	"sync"
)

func init() {
	RegisterTankBehavior(10000032, func() ActorBehavior {
		return &TeddyBehavior{}
	})
}

const (
	teddyTankID = 10000032

	// Skill IDs
	teddyBasicNormal = 306100
	teddySkillE      = 306201
	teddySkillSpace  = 306301

	// Buff IDs
	teddyBuffBasicArmor = 306101 // -20% Armor (4s)
	teddyBuffBasicEDef  = 306102 // -20% EnergyDef (4s)
	teddyBuffBasicSlow  = 306103 // -20% MoveSpeed (4s)
	teddyBuffSpaceArmor = 306311 // -40% Armor (3s)
	teddyBuffSpaceEDef  = 306321 // -40% EnergyDef (3s)
	teddyBuffSpaceSil   = 306331 // Silence / Disarm (3s)
	teddyBuffSpaceFX    = 306341 // Space explosion FX (3s)
)

// TeddyBehavior implements Teddy Bear (10000032) combat logic matching BangBang_Offline/server/teddy_actions.py.
// Damage school: energy. Resource: no Mana (MP = 0, all skills cost 0 MP). No R skill.
type TeddyBehavior struct {
	DefaultBehavior

	mu        sync.Mutex
	castEpoch uint64
}

func (tb *TeddyBehavior) OnSpawn(ctx *ActorContext) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.castEpoch++
}

func (tb *TeddyBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	switch slotNo {
	case 0:
		return tb.useBasic(ctx, targetX, targetY)
	case 1:
		return tb.useSkillE(ctx)
	case 2:
		return tb.useSkillSpace(ctx, targetX, targetY)
	}
	return ActionResult{}
}

func resolveTeddyAim(ctx *ActorContext, targetX, targetY int16) (int16, int16) {
	if targetX != 0 || targetY != 0 {
		return targetX, targetY
	}
	return ctx.TargetX, ctx.TargetY
}

func (tb *TeddyBehavior) useBasic(ctx *ActorContext, targetX, targetY int16) ActionResult {
	ax, ay := resolveTeddyAim(ctx, targetX, targetY)
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ax, ay, 408, true)
	return ActionResult{
		BypassMPCost: true,
		Fires: []FireEvent{{
			Template:   teddyBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      850,
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
	}
}

func (tb *TeddyBehavior) useSkillE(ctx *ActorContext) ActionResult {
	return ActionResult{
		BypassMPCost:   true,
		CleanseCC:      true,
		HealSelfMaxPct: 0.20,
		Cooldowns:      []CooldownEvent{{SlotNo: 1, SkillID: teddySkillE, CooldownMS: 8000}},
		Skills: []SkillEvent{{
			Template: teddySkillE,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
	}
}

func (tb *TeddyBehavior) useSkillSpace(ctx *ActorContext, targetX, targetY int16) ActionResult {
	ax, ay := resolveTeddyAim(ctx, targetX, targetY)
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ax, ay, 528, false)
	dist := math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY))
	speed := int16(math.Round(dist))
	if speed < 1 {
		speed = 1
	}
	epoch := tb.castEpoch

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: teddySkillSpace, CooldownMS: 25000}},
		Fires: []FireEvent{{
			Template:     teddySkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        destX,
			DestY:        destY,
			Speed:        speed,
			DamageMult:   0.01, // visual projectile; detonation payload handled at +1000ms
			School:       "energy",
			IgnoreActors: true,
			ThroughWalls: true,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			Run: func() ActionResult {
				tb.mu.Lock()
				cancelled := tb.castEpoch != epoch
				tb.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{
						{
							Shape:              "circle",
							Template:           teddySkillSpace,
							StartX:             destX,
							StartY:             destY,
							DestX:              destX,
							DestY:              destY,
							Radius:             216,
							School:             "energy",
							DamageMult:         3.79,
							StripEnemyDefenses: true,
						},
						{
							Shape:      "circle",
							Template:   teddySkillSpace,
							StartX:     destX,
							StartY:     destY,
							DestX:      destX,
							DestY:      destY,
							Radius:     144,
							School:     "energy",
							NoDamage:   true,
							OnHitBuffs: []uint32{teddyBuffSpaceArmor, teddyBuffSpaceEDef, teddyBuffSpaceSil, teddyBuffSpaceFX},
						},
					},
				}
			},
		}},
	}
}

func (tb *TeddyBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != teddyBasicNormal {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: teddyBuffBasicArmor, InstID: teddyBuffBasicArmor, Stacks: 1, DurationMS: 4000},
			{TargetID: targetID, TemplateID: teddyBuffBasicEDef, InstID: teddyBuffBasicEDef, Stacks: 1, DurationMS: 4000},
			{TargetID: targetID, TemplateID: teddyBuffBasicSlow, InstID: teddyBuffBasicSlow, Stacks: 1, DurationMS: 4000},
		},
	}
}

func (tb *TeddyBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.castEpoch++
	return ActionResult{}
}
