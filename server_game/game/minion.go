package game

import (
	"sync"
	"time"
)

const (
	mnBasicBanana  = uint32(335100) // Banana (1.0x physical)
	mnObjPart      = uint32(335101) // Linh kiện rơi ra (5s)
	mnSkillE       = uint32(335201) // Gelu Paor!
	mnBulletTurret = uint32(335211) // Đạn pháo đài (0.5x physical)
	mnObjTurret    = uint32(20006)  // Pháo đài hỏa tiễn (20s)
	mnSkillSpace   = uint32(335301) // BEE DO BEE DO! (3.98x physical, 240px)
	mnObjPrepare2  = uint32(335304) // Cảnh báo Space (1s)
	mnObjDevice    = uint32(20007)  // Thiết bị BEE DO (3s)
	mnBuffDevSlow1 = uint32(335313) // Giảm 75% tốc chạy (3s)
	mnBuffDevSlow2 = uint32(335314) // Giảm 75% tốc đánh (3s)
	mnBuffDevDR    = uint32(335315) // Giảm 25% sát thương nhận (3s)
	mnSkillR       = uint32(335401) // Súng Đóng Băng (1.99x physical, 600x96)
	mnBuffRFreeze  = uint32(335402) // Đóng băng (1.25s)
)

type mnTurretState struct {
	x      int16
	y      int16
	nextMS int64
	ticks  int
}

type mnDeviceState struct {
	x       int16
	y       int16
	startMS int64
	endMS   int64
	started bool
}

// MinionBehavior implements TankID 10000060 (Minion / MinionActions).
type MinionBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	eCount        int
	eNextChargeMS int64

	turrets []mnTurretState
	devices []mnDeviceState

	readyActive bool
	readyAtMS   int64
	readyDestX  int16
	readyDestY  int16
}

func init() {
	RegisterTankBehavior(10000060, func() ActorBehavior {
		return &MinionBehavior{}
	})
}

func (m *MinionBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.eCount = 2
	m.eNextChargeMS = 0
	m.turrets = nil
	m.devices = nil
	m.readyActive = false
}

func (m *MinionBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Cooldowns: []CooldownEvent{{
			SlotNo:     1,
			SkillID:    mnSkillE,
			CooldownMS: 0,
		}},
	}
}

func (m *MinionBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	wasReady := m.readyActive
	m.readyActive = false
	m.turrets = nil
	m.devices = nil
	if wasReady {
		return ActionResult{
			SkillStops: []SkillStopEvent{{
				CasterID: ctx.ActorID,
				SkillID:  mnSkillR,
			}},
		}
	}
	return ActionResult{}
}

func (m *MinionBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.readyActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   mnBasicBanana,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if m.eCount <= 0 {
			return ActionResult{}
		}
		m.eCount--
		if m.eNextChargeMS == 0 {
			m.eNextChargeMS = now + 6000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		m.turrets = append(m.turrets, mnTurretState{
			x:      lx,
			y:      ly,
			nextMS: now + 1000,
			ticks:  0,
		})
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    mnSkillE,
				CooldownMS: 1000,
			}},
			Skills: []SkillEvent{{
				Template: mnSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			Objects: []ObjectEvent{{
				Template:        mnObjTurret,
				PosX:            lx,
				PosY:            ly,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          20000,
				ObjectKind:      5,
				DestroyOnExpire: true,
			}},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		m.devices = append(m.devices, mnDeviceState{
			x:       tx,
			y:       ty,
			startMS: now + 1000,
			endMS:   now + 4000,
		})
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    mnSkillSpace,
				CooldownMS: 25000,
			}},
			Skills: []SkillEvent{{
				Template: mnSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects: []ObjectEvent{
				{Template: mnSkillSpace, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 1000, ObjectKind: 4, DestroyOnExpire: true},
				{Template: mnObjPrepare2, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 4000, ObjectKind: 4},
			},
		}

	case 3, 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		m.readyActive = true
		m.readyAtMS = now + 600
		m.readyDestX = tx
		m.readyDestY = ty
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    mnSkillR,
				CooldownMS: 8000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: mnSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
		}
	}

	return ActionResult{}
}

func (m *MinionBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	var res ActionResult
	eRecharged := false
	for m.eNextChargeMS != 0 && m.eNextChargeMS <= nowMs {
		if m.eCount < 2 {
			m.eCount++
			eRecharged = true
		}
		if m.eCount < 2 {
			m.eNextChargeMS += 6000
		} else {
			m.eNextChargeMS = 0
		}
	}
	if eRecharged {
		remCD := uint32(0)
		if m.eNextChargeMS > nowMs {
			remCD = uint32(m.eNextChargeMS - nowMs)
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     1,
			SkillID:    mnSkillE,
			CooldownMS: remCD,
		})
	}

	if m.readyActive && nowMs >= m.readyAtMS {
		m.readyActive = false
		res.Skills = append(res.Skills, SkillEvent{
			Template: mnSkillR,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    m.readyDestX,
			DestY:    m.readyDestY,
			Ready:    0,
		})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "rect",
			Template:   mnSkillR,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      m.readyDestX,
			DestY:      m.readyDestY,
			Radius:     600,
			HalfWidth:  48,
			School:     "physical",
			DamageMult: 1.99,
			OnHitBuffs: []uint32{mnBuffRFreeze},
		})
	}

	remTurrets := m.turrets[:0]
	for i := range m.turrets {
		tr := &m.turrets[i]
		if nowMs >= tr.nextMS {
			tr.ticks++
			tr.nextMS += 1000
			_, ex, ey, found := ctx.NearestEnemy(tr.x, tr.y, 480)
			if !found && len(ctx.Actors) == 0 && (ctx.TargetX != 0 || ctx.TargetY != 0) {
				ex, ey, found = ctx.TargetX, ctx.TargetY, true
			}
			if found {
				tx, ty := Aimed(tr.x, tr.y, ex, ey, 480, false)
				res.Fires = append(res.Fires, FireEvent{
					Template:   mnBulletTurret,
					StartX:     tr.x,
					StartY:     tr.y,
					DestX:      tx,
					DestY:      ty,
					Speed:      565,
					DamageMult: 0.5,
					School:     "physical",
					Basic:      true,
				})
			}
			if tr.ticks >= 20 {
				res.Objects = append(res.Objects, ObjectEvent{
					Template:   mnObjPart,
					PosX:       tr.x,
					PosY:       tr.y,
					Camp:       ctx.Camp,
					OwnerID:    ctx.ActorID,
					LifeMS:     5000,
					ObjectKind: 4,
				})
				continue
			}
		}
		remTurrets = append(remTurrets, *tr)
	}
	m.turrets = remTurrets

	remDevices := m.devices[:0]
	for i := range m.devices {
		dv := &m.devices[i]
		if !dv.started && nowMs >= dv.startMS {
			dv.started = true
			res.DamageReducePct = 0.25
			res.DamageReduceMS = 3000
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: mnBuffDevDR,
				Stacks:     1,
				DurationMS: 3000,
			})
			res.Objects = append(res.Objects, ObjectEvent{
				Template:        mnObjDevice,
				PosX:            dv.x,
				PosY:            dv.y,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          3000,
				ObjectKind:      5,
				DestroyOnExpire: true,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   mnSkillSpace,
				StartX:     dv.x,
				StartY:     dv.y,
				DestX:      dv.x,
				DestY:      dv.y,
				Radius:     240,
				School:     "physical",
				DamageMult: 3.98,
				OnHitBuffs: []uint32{mnBuffDevSlow1, mnBuffDevSlow2},
			})
		}
		if nowMs >= dv.endMS {
			res.Objects = append(res.Objects, ObjectEvent{
				Template:   mnObjPart,
				PosX:       dv.x,
				PosY:       dv.y,
				Camp:       ctx.Camp,
				OwnerID:    ctx.ActorID,
				LifeMS:     5000,
				ObjectKind: 4,
			})
			continue
		}
		remDevices = append(remDevices, *dv)
	}
	m.devices = remDevices

	return res
}
