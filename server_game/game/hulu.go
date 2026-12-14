package game

import (
	"math"
	"sync"
	"time"
)

const (
	huluBasicNormal = uint32(311100) // Lá Hồ Lô (đạn năng lượng cơ bản)
	huluPassiveBuff = uint32(311101) // Hóa Sinh Thuật (buff nội tại)
	huluPassiveHeal = uint32(311111) // Xung hồi máu Hóa Sinh Thuật
	huluSkillE      = uint32(311201) // Cức Thứ Thủy Thuẫn (khiên + tăng công)
	huluBuffEAtk    = uint32(311202) // +10% Attack (6s)
	huluBuffEEgAtk  = uint32(311203) // +10% EnergyAtk (6s)
	huluBuffEConv   = uint32(311204) // Chuyển hóa khiên mỗi 1200ms
	huluSkillSpace  = uint32(311301) // Thanh Mộc Bảo Hồ (vùng hồi máu 4s)
	huluBuffSpDR    = uint32(311312) // Giảm 25% sát thương nhận (550ms)
	huluBuffSpCC    = uint32(311313) // Bá Thể - miễn khống chế (550ms)
	huluSkillR       = uint32(311401) // Y Dạng Họa Hồ (triệu hồi trụ 20017)
	huluTurretNPC    = uint32(20017)  // AINpc trụ Y Dạng Họa Hồ
	huluTurretRay    = uint32(311411) // Hồ Lô Kích Quang (tia laser trụ R)
	huluBuffRSlow    = uint32(311412) // Làm chậm -25%..50% (2s, 5 stack)
	huluBuffRReveal  = uint32(311421) // Trinh sát tàng hình trụ R (10s)
	huluBuffRevealed = uint32(311422) // Hiện hình (trúng soi từ trụ R, 0.3s pulse)
)

// HuluBehavior implements TankID 10000037 (Hồ Lô / HuluActions).
type HuluBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	passiveNextMS int64

	eShieldActive   bool
	eShieldRemain   float64
	eConvertPerTick float64
	eShieldTarget   uint32
	eNextConvertMS  int64
	eConvertTicks   int

	spaceActive     bool
	spaceEndMS      int64
	spaceNextHealMS int64
	spaceX          int16
	spaceY          int16

	turretActive       bool
	turretEpoch        uint32
	turretObjID        uint32
	turretSeenAlive    bool
	turretEndMS        int64
	turretNextTickMS   int64
	turretRevealNextMS int64
	turretTicks        int
	turretX            int16
	turretY            int16
}

func init() {
	RegisterTankBehavior(10000037, func() ActorBehavior {
		return &HuluBehavior{}
	})
}

func huluEnergyAtk(ctx *ActorContext) float64 {
	if ctx != nil && ctx.EnergyAttack > 0 {
		return ctx.EnergyAttack
	}
	energyAtk, _ := huluStats(ctx)
	return energyAtk
}

func huluStats(ctx *ActorContext) (energyAtk, maxHP float64) {
	energyAtk = 227
	maxHP = 2525
	if ctx != nil && ctx.Config != nil {
		if ctx.Config.Combat.EnergyAtk > 0 {
			energyAtk = float64(ctx.Config.Combat.EnergyAtk)
		}
		if ctx.Config.HP > 0 {
			maxHP = float64(ctx.Config.HP)
		}
	}
	return energyAtk, maxHP
}

func (h *HuluBehavior) OnSpawn(ctx *ActorContext) {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now().UnixMilli()
	h.spawnBuffSent = false
	h.passiveNextMS = now + 3000

	h.eShieldActive = false
	h.eShieldRemain = 0
	h.eConvertPerTick = 0
	h.eShieldTarget = 0
	h.eNextConvertMS = 0
	h.eConvertTicks = 0

	h.spaceActive = false
	h.spaceEndMS = 0
	h.spaceNextHealMS = 0
	h.spaceX = 0
	h.spaceY = 0

	h.turretActive = false
	h.turretEpoch++
	h.turretObjID = 0
	h.turretSeenAlive = false
	h.turretEndMS = 0
	h.turretNextTickMS = 0
	h.turretRevealNextMS = 0
	h.turretTicks = 0
	h.turretX = 0
	h.turretY = 0
}

func (h *HuluBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	h.mu.Lock()
	h.spawnBuffSent = true
	h.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: huluPassiveBuff, InstID: huluPassiveBuff, Stacks: 1,
		}},
	}
}

func (h *HuluBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo: 0, SkillID: huluBasicNormal, CooldownMS: ctx.FireIntervalMS, ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   huluBasicNormal,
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
		return h.useSkillE(ctx, targetID, destX, destY, now)
	case 2:
		return h.useSkillSpace(ctx, destX, destY, now)
	case 10:
		return h.useSkillR(ctx, destX, destY, now)
	}
	return ActionResult{}
}

func (h *HuluBehavior) useSkillE(ctx *ActorContext, targetID uint32, destX, destY int16, now int64) ActionResult {
	if targetID == 0 || targetID == huluSkillE {
		targetID = ctx.ActorID
	} else if targetID != ctx.ActorID && len(ctx.Actors) > 0 {
		validAlly := false
		for _, a := range ctx.Actors {
			if a.ID == targetID && a.Alive && a.Camp == ctx.Camp && math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 480 {
				validAlly = true
				break
			}
		}
		if !validAlly {
			return ActionResult{}
		}
	}
	energyAtk := huluEnergyAtk(ctx)
	shieldAmt := math.Round(2.25 * energyAtk)

	h.eShieldActive = true
	h.eShieldRemain = shieldAmt
	h.eConvertPerTick = 0.45 * energyAtk
	h.eShieldTarget = targetID
	h.eNextConvertMS = now + 1200
	h.eConvertTicks = 0

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: huluSkillE, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: huluSkillE,
			TargetID: targetID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    destX,
			DestY:    destY,
		}},
		Shields: []ShieldEvent{{
			TargetID:   targetID,
			TemplateID: huluSkillE,
			Amount:     int32(shieldAmt),
			DurationMS: 6000,
		}},
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: huluSkillE, InstID: huluSkillE, Stacks: 1, DurationMS: 6000},
			{TargetID: targetID, TemplateID: huluBuffEAtk, InstID: huluBuffEAtk, Stacks: 1, DurationMS: 6000},
			{TargetID: targetID, TemplateID: huluBuffEEgAtk, InstID: huluBuffEEgAtk, Stacks: 1, DurationMS: 6000},
			{TargetID: targetID, TemplateID: huluBuffEConv, InstID: huluBuffEConv, Stacks: 1, DurationMS: 6000},
		},
	}
}

func (h *HuluBehavior) useSkillSpace(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	dx, dy := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
	h.spaceActive = true
	h.spaceEndMS = now + 4000
	h.spaceNextHealMS = now + 500
	h.spaceX = dx
	h.spaceY = dy

	res := ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: huluSkillSpace, CooldownMS: 25000}},
		Skills: []SkillEvent{{
			Template: huluSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    dx,
			DestY:    dy,
		}},
		Objects: []ObjectEvent{{
			Template:        huluSkillSpace,
			PosX:            dx,
			PosY:            dy,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          4000,
			DestroyOnExpire: true,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:     "circle",
			Template:  huluSkillSpace,
			StartX:    dx,
			StartY:    dy,
			DestX:     dx,
			DestY:     dy,
			Radius:    264,
			School:    "energy",
			NoDamage:  true,
			AllyBuffs: []uint32{huluBuffSpDR, huluBuffSpCC},
		}},
	}
	return res
}

func huluRevealPulseArea(x, y int16) AreaHitEvent {
	return AreaHitEvent{
		Shape:       "circle",
		Template:    huluBuffRReveal,
		StartX:      x,
		StartY:      y,
		DestX:       x,
		DestY:       y,
		Radius:      480,
		ExactCenter: true,
		NoDamage:    true,
		SkipNPCs:    true,
		ConditionalBuffs: []BuffEvent{{
			TemplateID: huluBuffRevealed,
			InstID:     huluBuffRevealed,
			Stacks:     1,
			DurationMS: 300,
		}},
	}
}

func (h *HuluBehavior) useSkillR(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
	tx, ty = ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

	hp := ctx.MaxHP
	if hp <= 0 && ctx.Config != nil {
		hp = int32(ctx.Config.HP)
	}
	if hp <= 0 {
		hp = 3000
	}
	var armor, eArmor int32
	if ctx.PhysArmor > 0 || ctx.EnergyArmor > 0 {
		armor = int32(math.Round(ctx.PhysArmor))
		eArmor = int32(math.Round(ctx.EnergyArmor))
	} else if ctx.Config != nil {
		armor = int32(math.Round(ctx.Config.Combat.Armor))
		eArmor = int32(math.Round(ctx.Config.Combat.EnergyDef))
	}

	h.turretEpoch++
	epoch := h.turretEpoch
	h.turretActive = true
	h.turretObjID = 0
	h.turretSeenAlive = false
	h.turretEndMS = now + 10000
	h.turretNextTickMS = now + 1000
	h.turretRevealNextMS = now + 250
	h.turretTicks = 0
	h.turretX = tx
	h.turretY = ty

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: huluSkillR, CooldownMS: 8000}},
		Skills: []SkillEvent{{
			Template: huluSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
		}},
		Objects: []ObjectEvent{{
			Template:         huluTurretNPC,
			PosX:             tx,
			PosY:             ty,
			Camp:             ctx.Camp,
			OwnerID:          ctx.ActorID,
			LifeMS:           10000,
			DestroyOnExpire:  true,
			ObjectKind:       5,
			RegisterNPC:      true,
			SpawnHP:          hp,
			SpawnMaxHP:       hp,
			SpawnArmor:       armor,
			SpawnEnergyArmor: eArmor,
			SpawnDecayPct:    0.02,
			InitBuffs:        []uint32{huluBuffRReveal},
			OnSpawned: func(objID uint32) {
				h.mu.Lock()
				if h.turretEpoch == epoch && h.turretActive {
					h.turretObjID = objID
					h.turretSeenAlive = false
				}
				h.mu.Unlock()
			},
		}},
		AreaHits: []AreaHitEvent{huluRevealPulseArea(tx, ty)},
	}
}

func (h *HuluBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template == huluTurretRay {
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: huluBuffRSlow, InstID: huluBuffRSlow, Stacks: 0, DurationMS: 2000,
			}},
		}
	}
	return ActionResult{}
}

func (h *HuluBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.eShieldActive || h.eShieldTarget != ctx.ActorID || damage <= 0 {
		return ActionResult{}
	}
	h.eShieldRemain -= float64(damage)
	if h.eShieldRemain <= 0 {
		h.eShieldActive = false
		h.eShieldRemain = 0
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: ctx.ActorID, TemplateID: huluSkillE, InstID: huluSkillE, Remove: true,
			}},
		}
	}
	return ActionResult{}
}

func (h *HuluBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	var res ActionResult

	if !h.spawnBuffSent {
		h.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: huluPassiveBuff, InstID: huluPassiveBuff, Stacks: 1,
		})
	}

	// 1. Passive Hóa Sinh Thuật (311111): every 3000ms heal allies + self within 360px by 0.5 * EnergyAtk
	if h.passiveNextMS > 0 && nowMs >= h.passiveNextMS {
		h.passiveNextMS += 3000
		if h.passiveNextMS <= nowMs {
			h.passiveNextMS = nowMs + 3000
		}
		res.Skills = append(res.Skills, SkillEvent{
			Template: huluPassiveHeal,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:        "circle",
			Template:     huluPassiveHeal,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       360,
			School:       "energy",
			NoDamage:     true,
			AllyHealMult: 0.5,
		})
	}

	// 2. E Shield Conversion (311201): up to 5 ticks every 1200ms converting up to 0.45 * cast EnergyAtk
	// directly from shield bucket 311201 into flat HP via ConvertNamedShieldToHP (no EnergyAtk re-scaling).
	if h.eShieldActive && nowMs >= h.eNextConvertMS {
		h.eConvertTicks++
		h.eNextConvertMS += 1200
		perTick := h.eConvertPerTick
		if perTick <= 0 {
			perTick = 0.45 * huluEnergyAtk(ctx)
		}
		convert := math.Min(h.eShieldRemain, perTick)
		convertAmt := int32(math.Round(convert))
		if convertAmt > 0 {
			h.eShieldRemain -= float64(convertAmt)
			res.Shields = append(res.Shields, ShieldEvent{
				TargetID:    h.eShieldTarget,
				TemplateID:  huluSkillE,
				Amount:      convertAmt,
				ConvertToHP: true,
			})
		}
		if h.eShieldRemain <= 0 || h.eConvertTicks >= 5 {
			h.eShieldActive = false
			h.eShieldRemain = 0
			h.eConvertPerTick = 0
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: h.eShieldTarget, TemplateID: huluSkillE, InstID: huluSkillE, Remove: true,
			})
		}
	}

	// 3. Space Thanh Mộc Bảo Hồ (311301): every 500ms over 4000ms heals & buffs allies + self within 264px
	if h.spaceActive && nowMs >= h.spaceNextHealMS {
		h.spaceNextHealMS += 500
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:        "circle",
			Template:     huluSkillSpace,
			StartX:       h.spaceX,
			StartY:       h.spaceY,
			DestX:        h.spaceX,
			DestY:        h.spaceY,
			Radius:       264,
			School:       "energy",
			NoDamage:     true,
			AllyHealMult: 0.5,
			AllyBuffs:    []uint32{huluBuffSpDR, huluBuffSpCC},
		})
		if nowMs >= h.spaceEndMS {
			h.spaceActive = false
		}
	}

	// 4. R Turret (20017 / 311411): check alive via ctx.NPCs, pulse 480px stealth reveal every 250ms,
	// and fire 311411 every 1000ms up to 9 shots over 10000ms at nearest visible enemy within 360px.
	if h.turretActive && h.turretObjID != 0 {
		alive := false
		for _, n := range ctx.NPCs {
			if n.ID == h.turretObjID {
				alive = true
				break
			}
		}
		if alive {
			h.turretSeenAlive = true
		} else if h.turretSeenAlive {
			h.turretActive = false
			h.turretObjID = 0
			h.turretSeenAlive = false
		}
	}
	if h.turretActive && nowMs >= h.turretEndMS {
		h.turretActive = false
		h.turretObjID = 0
		h.turretSeenAlive = false
	}
	if h.turretActive {
		if nowMs >= h.turretRevealNextMS {
			h.turretRevealNextMS += 250
			if h.turretRevealNextMS <= nowMs {
				h.turretRevealNextMS = nowMs + 250
			}
			res.AreaHits = append(res.AreaHits, huluRevealPulseArea(h.turretX, h.turretY))
		}
		if nowMs >= h.turretNextTickMS {
			h.turretTicks++
			h.turretNextTickMS += 1000
			if h.turretTicks >= 10 {
				h.turretActive = false
				h.turretObjID = 0
				h.turretSeenAlive = false
			} else {
				aimX, aimY := ctx.TargetX, ctx.TargetY
				shouldFire := len(ctx.Actors) == 0
				bestDist := 360.001
				for _, a := range ctx.Actors {
					if !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
						continue
					}
					d := math.Hypot(float64(a.X-h.turretX), float64(a.Y-h.turretY))
					if d <= bestDist {
						bestDist = d
						aimX, aimY = a.X, a.Y
						shouldFire = true
					}
				}
				if shouldFire {
					tx, ty := Aimed(h.turretX, h.turretY, aimX, aimY, 360, false)
					res.Fires = append(res.Fires, FireEvent{
						ShooterID:  h.turretObjID,
						Template:   huluTurretRay,
						StartX:     h.turretX,
						StartY:     h.turretY,
						DestX:      tx,
						DestY:      ty,
						Speed:      1800,
						DamageMult: 0.5,
						School:     "energy",
						Basic:      true,
						Piercing:   true,
					})
				}
			}
		}
	}

	return res
}
