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
	nzBuffSpWindup   uint32 = 356314
	nzBuffSpAntiHeal uint32 = 356322

	nzSkillR     uint32 = 356401
	nzSkillRForm uint32 = 356411
	nzBuffRRoot  uint32 = 356402
	nzBuffRMark  uint32 = 356403
)

var nzFormBuffs = []uint32{
	356303, 356305, 356306, 356307, 356308,
	356309, 356310, 356311, 356324, 356325,
}

func init() {
	RegisterTankBehavior(nzTankID, func() ActorBehavior {
		return &NezhaBehavior{}
	})
}

// NezhaBehavior implements Na Tra (10000082) matching nezha_actions.py.
type NezhaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch           uint64
	formUntilMS     int64
	e2UntilMS       int64
	dmgStacks       uint8
	dmgStackUntilMS int64
}

func (n *NezhaBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.epoch++
	n.formUntilMS = 0
	n.e2UntilMS = 0
	n.dmgStacks = 0
	n.dmgStackUntilMS = 0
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
	baseAngle := math.Atan2(float64(dy-sy), float64(dx-sx))
	ang := baseAngle + degOffset*math.Pi/180.0
	tx := float64(sx) + math.Cos(ang)*dist
	ty := float64(sy) + math.Sin(ang)*dist
	return int16(math.Round(tx)), int16(math.Round(ty))
}

func (n *NezhaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := n.epoch
	inForm := n.isFormActiveLocked(now)

	switch slotNo {
	case 0:
		if inForm {
			fires := make([]FireEvent, 0, 9)
			for deg := -160; deg <= 160; deg += 40 {
				tx, ty := nzRotatedTarget(ctx.PosX, ctx.PosY, destX, destY, 480, float64(deg))
				fires = append(fires, FireEvent{
					Template:   nzBasicForm,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Speed:      686,
					DamageMult: 0.5,
					School:     "physical",
					Basic:      true,
					ForceCrit:  true,
				})
			}
			return ActionResult{Fires: fires}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   nzBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      686,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if n.e2UntilMS > now {
			n.e2UntilMS = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 240, true)
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
			restoreSkill := nzSkillE
			if inForm {
				restoreSkill = nzSkillEForm
			}
			buffs := append(nzProtectionBuffs(ctx.ActorID), BuffEvent{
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
					SlotNo:     1,
					SkillID:    restoreSkill,
					CooldownMS: 0,
				}},
			}
		}

		tpl := nzSkillE
		angles := []float64{0}
		if inForm {
			tpl = nzSkillEForm
			angles = []float64{0, 120, -120}
		}
		n.e2UntilMS = now + 3000
		sx, sy := ctx.PosX, ctx.PosY
		buffs := append(nzProtectionBuffs(ctx.ActorID), BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: nzBuffE2Ready,
			Stacks:     1,
			DurationMS: 3000,
		})

		return ActionResult{
			Skills: []SkillEvent{{
				Template: tpl,
				TargetID: targetID,
				StartX:   sx,
				StartY:   sy,
				DestX:    destX,
				DestY:    destY,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    tpl,
				CooldownMS: 8000,
			}},
			Buffs: buffs,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:     1,
				SkillID:    nzSkillE2,
				CooldownMS: 0,
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 50,
					Run: func() ActionResult {
						fires := make([]FireEvent, 0, len(angles))
						for _, deg := range angles {
							tx, ty := nzRotatedTarget(sx, sy, destX, destY, 480, deg)
							fires = append(fires, FireEvent{
								Template:     tpl,
								StartX:       sx,
								StartY:       sy,
								DestX:        tx,
								DestY:        ty,
								Speed:        686,
								DamageMult:   2.12,
								School:       "physical",
								Piercing:     true,
								ThroughWalls: true,
							})
						}
						return ActionResult{Fires: fires}
					},
				},
				{
					DelayMS: 3000,
					Run: func() ActionResult {
						n.mu.Lock()
						defer n.mu.Unlock()
						if n.epoch != epoch || n.e2UntilMS == 0 {
							return ActionResult{}
						}
						n.e2UntilMS = 0
						restoreSkill := nzSkillE
						if n.isFormActiveLocked(time.Now().UnixMilli()) {
							restoreSkill = nzSkillEForm
						}
						return ActionResult{
							SlotSwaps: []SlotSwapEvent{{
								SlotNo:     1,
								SkillID:    restoreSkill,
								CooldownMS: 0,
							}},
						}
					},
				},
			},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		buffs := append(nzProtectionBuffs(ctx.ActorID), BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: nzBuffSpWindup,
			Stacks:     1,
			DurationMS: 100,
		})

		return ActionResult{
			Skills: []SkillEvent{{
				Template: nzSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    nzSkillSpace,
				CooldownMS: 30000,
			}},
			Buffs: buffs,
			Delayed: []DelayedAction{
				{
					DelayMS: 100,
					Run: func() ActionResult {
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
						if n.epoch != epoch {
							return ActionResult{}
						}
						nowLand := time.Now().UnixMilli()
						n.formUntilMS = nowLand + 12000

						formBuffs := make([]BuffEvent, 0, len(nzFormBuffs))
						for _, bid := range nzFormBuffs {
							formBuffs = append(formBuffs, BuffEvent{
								TargetID:   ctx.ActorID,
								TemplateID: bid,
								Stacks:     1,
								DurationMS: 12000,
							})
						}
						swaps := []SlotSwapEvent{
							{SlotNo: 0, SkillID: nzBasicForm, CooldownMS: 0},
							{SlotNo: 10, SkillID: nzSkillRForm, CooldownMS: 0},
						}
						if n.e2UntilMS <= nowLand {
							swaps = append(swaps, SlotSwapEvent{SlotNo: 1, SkillID: nzSkillEForm, CooldownMS: 0})
						}

						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   nzSkillSpace,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     216,
								School:     "physical",
								DamageMult: 2.1,
								OnHitBuffs: []uint32{nzBuffSpAntiHeal},
							}},
							Buffs:     formBuffs,
							SlotSwaps: swaps,
						}
					},
				},
				{
					DelayMS: 13100,
					Run: func() ActionResult {
						n.mu.Lock()
						defer n.mu.Unlock()
						if n.epoch != epoch {
							return ActionResult{}
						}
						nowEnd := time.Now().UnixMilli()
						if n.formUntilMS > nowEnd {
							return ActionResult{}
						}
						swaps := []SlotSwapEvent{
							{SlotNo: 0, SkillID: nzBasicNormal, CooldownMS: 0},
							{SlotNo: 10, SkillID: nzSkillR, CooldownMS: 0},
						}
						if n.e2UntilMS <= nowEnd {
							swaps = append(swaps, SlotSwapEvent{SlotNo: 1, SkillID: nzSkillE, CooldownMS: 0})
						}
						return ActionResult{SlotSwaps: swaps}
					},
				},
			},
		}

	case 10:
		tpl := nzSkillR
		angles := []float64{0}
		if inForm {
			tpl = nzSkillRForm
			angles = []float64{0, 120, -120}
		}
		hitSet := make(map[uint32]bool)
		areas := make([]AreaHitEvent, 0, len(angles))
		for _, deg := range angles {
			rx, ry := nzRotatedTarget(ctx.PosX, ctx.PosY, destX, destY, 480, deg)
			areas = append(areas, AreaHitEvent{
				Shape:      "rect",
				Template:   tpl,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      rx,
				DestY:      ry,
				Radius:     480,
				HalfWidth:  60,
				School:     "physical",
				DamageMult: 1.69,
				OnHitBuffs: []uint32{nzBuffRRoot, nzBuffRMark},
				HitSet:     hitSet,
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
			Buffs:    nzProtectionBuffs(ctx.ActorID),
			AreaHits: areas,
		}
	}

	return ActionResult{}
}

func (n *NezhaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case nzSkillE, nzSkillEForm:
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID:   targetID,
				TemplateID: nzBuffESlow,
				Stacks:     1,
				DurationMS: 2000,
			}},
		}
	case nzSkillEReturn:
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: nzBuffECaught,
				Stacks:     1,
				DurationMS: 500,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    nzSkillE,
				CooldownMS: 1500,
			}},
		}
	}
	return ActionResult{}
}

func (n *NezhaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if damage <= 0 {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()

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
