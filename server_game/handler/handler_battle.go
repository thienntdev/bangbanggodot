package handler

import (
	"fmt"
	"log"
	"math"
	"math/rand"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func (c *WSConn) memberExternalID(room *game.Room, charID uint32) uint32 {
	if room != nil && room.Battle != nil {
		if st := room.Battle.GetMemberState(charID); st != nil && st.TankExternalID != 0 {
			return st.TankExternalID
		}
	}
	return 0
}

func translateTankSkills(extID uint32, skills [4]uint32) [4]uint32 {
	if extID == 0 {
		return skills
	}
	for i := 0; i < 4; i++ {
		skills[i] = game.TranslateSkinSkill(extID, skills[i])
	}
	return skills
}

func (c *WSConn) applyMemberMove(roomID uint32, targetID uint32, destX, destY, speed int16, moveType uint8, nowMS int64) {
	if moveType == 5 || speed <= 0 {
		c.roomMgr.SetMemberPos(roomID, targetID, destX, destY)
		return
	}
	curX, curY := c.roomMgr.GetMemberPosAt(roomID, targetID, nowMS)
	dist := math.Hypot(float64(destX-curX), float64(destY-curY))
	durMS := int64(math.Round(dist * 1000.0 / float64(speed)))
	if durMS <= 0 {
		c.roomMgr.SetMemberPos(roomID, targetID, destX, destY)
		return
	}
	c.roomMgr.SetMemberMotion(roomID, targetID, curX, curY, destX, destY, nowMS, durMS)
}

// executeActorSkill validates guards, cooldowns, MP, runs ActorBehavior.OnUseSkill,
// updates MP, and dispatches the resulting battle actions for both human players and AI bots.
func (c *WSConn) buildActorSnapshots(room *game.Room, bs *game.BattleState, positions map[uint32]*game.MemberPos) []game.ActorPosSnapshot {
	if room == nil || bs == nil {
		return nil
	}
	members := c.roomMgr.GetMembers(room.ID)
	nowMS := time.Now().UnixMilli()
	snaps := make([]game.ActorPosSnapshot, 0, len(members))
	for _, mid := range members {
		var px, py int16
		if positions != nil {
			if p, ok := positions[mid]; ok && p != nil {
				px, py = p.X, p.Y
			} else {
				px, py = c.roomMgr.GetMemberPosAt(room.ID, mid, nowMS)
			}
		} else {
			px, py = c.roomMgr.GetMemberPosAt(room.ID, mid, nowMS)
		}
		var hp, maxHP int32
		alive := false
		if st := bs.GetMemberState(mid); st != nil {
			hp, maxHP, alive = st.HP, st.MaxHP, st.Alive
		}
		snaps = append(snaps, game.ActorPosSnapshot{
			ID:           mid,
			TankID:       c.roomMgr.GetMemberTank(room.ID, mid),
			Camp:         c.roomMgr.GetMemberCamp(room.ID, mid),
			X:            px,
			Y:            py,
			HP:           hp,
			MaxHP:        maxHP,
			Alive:        alive,
			Airborne:     alive && bs.HasActiveEffect(mid, game.BuffEffectStun, nowMS),
			Untargetable: alive && bs.IsTargetUntargetable(mid, nowMS),
			CCImmune:     alive && bs.IsCCImmune(mid, nowMS),
			InStasis:     alive && bs.IsInStasis(mid, nowMS),
			PhysAttack:   bs.GetEffectivePhysAttack(mid, nowMS),
			PhysArmor:    bs.GetEffectivePhysArmor(mid, nowMS),
		})
	}
	return snaps
}

func (c *WSConn) executeActorSkill(room *game.Room, charID, tankID uint32, slotNo uint8, targetID uint32, destX, destY int16, nowMS int64) bool {
	return c.executeActorSkillEx(room, charID, tankID, slotNo, targetID, destX, destY, nowMS, false)
}

func (c *WSConn) executeActorSkillEx(room *game.Room, charID, tankID uint32, slotNo uint8, targetID uint32, destX, destY int16, nowMS int64, forcedBasic bool) bool {
	if room == nil || charID == 0 {
		return false
	}
	canCast := room.Battle == nil
	if room.Battle != nil {
		if forcedBasic {
			canCast = slotNo == 0 && room.Battle.CanCastForcedBasic(charID, nowMS)
		} else {
			canCast = room.Battle.CanCastSlot(charID, slotNo, nowMS) ||
				(tankID == 10000063 && (slotNo == 3 || slotNo == 10) && room.Battle.CanCastSlotUseInStun(charID, slotNo, nowMS)) ||
				(tankID == 10000066 && (slotNo == 3 || slotNo == 10) && room.Battle.CanCastSlotUseInStun(charID, slotNo, nowMS)) ||
				(tankID == 10000003 && slotNo == 1) || // Panda E iUseInStun=1
				(tankID == 10000032 && slotNo == 1) || // Teddy E iUseInStun=1
				(tankID == 10000064 && slotNo == 2 && (room.Battle == nil || !room.Battle.HasBuffFromCaster(charID, 339303, charID, nowMS))) || // Ichigo Space cleanses CC; Bankai (339303) recast is blocked by CC
				(tankID == 10000078 && (slotNo == 3 || slotNo == 10)) || // Mikasa R cleanses CC
				(tankID == 10000081 && (slotNo == 3 || slotNo == 10)) || // SwordGod R castable in CC + cleanses CC
				(tankID == 10000059 && slotNo == 2 && room.Battle.CanCastSlotUseInStun(charID, slotNo, nowMS)) || // Phoenix Space iUseInStun=1
				(tankID == 10000076 && slotNo == 2 && room.Battle.CanCastSlotUseInStun(charID, slotNo, nowMS)) || // Kaneki Space iUseInStun=1
				(tankID == 10000115 && slotNo == 2 && room.Battle.CanCastSlotUseInStun(charID, slotNo, nowMS)) || // Daredevil Space iUseInStun=1
				(tankID == 10000073 && (slotNo == 3 || slotNo == 10) && room.Battle.HasBuffFromCaster(charID, 347402, charID, nowMS)) // Baymax R toggle cancel bypasses CC/silence
		}
	}
	if room.Battle != nil && (room.Battle.IsIntroLocked(nowMS) || !room.Battle.IsAlive(charID) || room.Battle.IsFinished() || !canCast) {
		return false
	}
	slotOnCD := room.Battle != nil && room.Battle.IsSlotOnCooldown(charID, slotNo, nowMS)

	startX, startY := c.roomMgr.GetMemberPosAt(room.ID, charID, nowMS)
	cfg := game.GetTankConfig(tankID)
	if room.Battle != nil {
		if upCfg := room.Battle.GetMemberTankConfig(charID); upCfg != nil {
			cfg = upCfg
		}
	}
	var mpCost int32
	if cfg != nil {
		switch slotNo {
		case 1:
			mpCost = cfg.Skills[0].MPCost
		case 2:
			mpCost = cfg.Skills[1].MPCost
		case 3, 10:
			mpCost = cfg.Skills[3].MPCost
		}
	}
	beh := c.roomMgr.GetMemberBehavior(room.ID, charID, tankID)
	var walls []game.WallRect
	var solidWalls []game.WallRect
	var bulletWalls []game.WallRect
	var dashWalls []game.WallRect
	var dynamicWater []game.WallRect
	var bounds game.ArenaBounds
	var actors []game.ActorPosSnapshot
	var npcs []game.ActorPosSnapshot
	var physAtk float64
	var energyAtk float64
	var physArmor float64
	var energyArmor float64
	var hp, maxHP int32
	var mp int32
	var hasMP bool
	var cdrPct float64
	var fireIvMS uint32
	if room.Battle != nil {
		walls = room.Battle.MoveWalls
		solidWalls = room.Battle.Walls
		bulletWalls, dashWalls = room.Battle.SkillWallsSnapshot(nowMS)
		dynamicWater = room.Battle.DynamicWaterWallsSnapshot(nowMS)
		bounds = room.Battle.MapBounds
		actors = c.buildActorSnapshots(room, room.Battle, nil)
		npcs = room.Battle.GetNPCSnapshots()
		physAtk = room.Battle.GetEffectivePhysAttack(charID, nowMS)
		energyAtk = room.Battle.GetEffectiveEnergyAttack(charID, nowMS)
		physArmor = room.Battle.GetEffectivePhysArmor(charID, nowMS)
		energyArmor = room.Battle.GetEffectiveEnergyArmor(charID, nowMS)
		cdrPct = room.Battle.GetEffectiveCDRPct(charID)
		fireIvMS = room.Battle.GetEffectiveFireIntervalMS(charID, nowMS)
		maxHP = room.Battle.GetMemberMaxHP(charID)
		if ms := room.Battle.GetMemberState(charID); ms != nil {
			hp = ms.HP
			mp = ms.MP
			hasMP = true
		}
	}
	aimX, aimY := destX, destY
	if aimX == 0 && aimY == 0 && targetID != 0 {
		aimX, aimY = c.roomMgr.GetMemberPos(room.ID, targetID)
	}
	ctx := &game.ActorContext{
		RoomID:         room.ID,
		ActorID:        charID,
		TankID:         tankID,
		Camp:           c.roomMgr.GetMemberCamp(room.ID, charID),
		PosX:           startX,
		PosY:           startY,
		TargetX:        aimX,
		TargetY:        aimY,
		Config:         cfg,
		Walls:          walls,
		SolidWalls:     solidWalls,
		BulletWalls:    bulletWalls,
		DashWalls:      dashWalls,
		DynamicWater:   dynamicWater,
		Bounds:         bounds,
		HP:             hp,
		MaxHP:          maxHP,
		MP:             mp,
		HasMP:          hasMP,
		SlotOnCD:       slotOnCD,
		CDRPct:         cdrPct,
		FireIntervalMS: fireIvMS,
		PhysAttack:     physAtk,
		EnergyAttack:   energyAtk,
		PhysArmor:      physArmor,
		EnergyArmor:    energyArmor,
		Controlled:     room.Battle != nil && room.Battle.HasHardControl(charID, nowMS),
		Stunned:        room.Battle != nil && room.Battle.HasInterruptCC(charID, nowMS),
		SelfExiled:     room.Battle != nil && room.Battle.HasActiveEffect(charID, 56, nowMS),
		Silenced:       room.Battle != nil && room.Battle.IsSilenced(charID, nowMS),
		PreviewBuffDuration: func(tid, bid, baseMS uint32) uint32 {
			if room.Battle == nil {
				return baseMS
			}
			return room.Battle.PreviewBuffDuration(tid, charID, bid, baseMS, nowMS)
		},
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			if room.Battle == nil {
				return false
			}
			return room.Battle.HasBuffFromCaster(tid, bid, cid, nowMS)
		},
		BuffVersion: func(tid, bid uint32) uint64 {
			if room.Battle == nil {
				return 0
			}
			return room.Battle.BuffVersion(tid, bid)
		},
		TargetGen: func(tid uint32) uint32 {
			if room.Battle == nil {
				return 0
			}
			return room.Battle.GetMemberGen(tid)
		},
		IsTargetAlive: func(tid uint32) bool {
			if room.Battle == nil {
				return true
			}
			return room.Battle.IsAlive(tid)
		},
		IsTargetInStasis: func(tid uint32) bool {
			if room.Battle == nil {
				return false
			}
			return room.Battle.IsInStasis(tid, nowMS)
		},
		CanCastSlot: func(s uint8) bool {
			if room.Battle == nil {
				return true
			}
			return room.Battle.CanCastSlot(charID, s, nowMS)
		},
		Actors: actors,
		NPCs:   npcs,
	}
	if room.Battle != nil {
		room.Battle.BehaviorMu.Lock()
	}
	res := beh.OnUseSkill(ctx, slotNo, targetID, destX, destY)
	if room.Battle != nil {
		room.Battle.BehaviorMu.Unlock()
	}
	if slotOnCD && !res.BypassCooldown {
		return false
	}
	if !res.BypassMPCost && mpCost > 0 && room.Battle != nil && !room.Battle.HasEnoughMP(charID, mpCost) {
		return false
	}
	hasAction := len(res.Fires) > 0 || len(res.Skills) > 0 || len(res.AreaHits) > 0 ||
		len(res.Moves) > 0 || len(res.Buffs) > 0 || len(res.Objects) > 0 ||
		len(res.Shields) > 0 || len(res.SlotSwaps) > 0
	if hasAction && room.Battle != nil {
		if rmBuff, ok := room.Battle.ConsumeStealth30105(charID, nowMS); ok {
			res.Buffs = append(res.Buffs, rmBuff)
		}
	}
	if !res.BypassMPCost && mpCost > 0 && room.Battle != nil && hasAction {
		if newMP, ok := room.Battle.ConsumeMP(charID, mpCost); ok {
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneMP([]struct {
				ObjID uint32
				MP    int32
			}{{charID, newMP}}))
		}
	}
	c.dispatchActionResult(room, charID, tankID, slotNo, res)

	// Ensure bots and taunt-forced basics respect attack speed cooldown even on tanks whose slot 0 omits Cooldowns.
	if (game.IsBotID(charID) || forcedBasic) && slotNo == 0 && hasAction && room.Battle != nil && !room.Battle.IsSlotOnCooldown(charID, 0, nowMS) {
		fireCD := uint32(500)
		if cfg != nil && cfg.FireRateMS > 0 {
			fireCD = uint32(cfg.FireRateMS)
		}
		fireCD = game.GetGamePace().ScaleFireRateMS(fireCD)
		room.Battle.SetSlotCooldown(charID, 0, fireCD, nowMS)
	}
	return hasAction
}

const dispatchNonSkillSlot uint8 = 255

func (c *WSConn) syncMemberMaxHPAndNotify(room *game.Room, members []uint32, targetID uint32, nowMS int64) {
	if room == nil || room.Battle == nil || targetID == 0 {
		return
	}
	newMaxHP, newHP, hpChanged, maxChanged := room.Battle.SyncMemberMaxHP(targetID, nowMS)
	if !maxChanged {
		return
	}
	c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyAttrChange(targetID, 3, newMaxHP))
	if hpChanged {
		c.broadcast.SendToAll(members, 0, protocol.EncodeSyncSceneCombatEx(
			[]struct {
				ObjID uint32
				HP    int32
			}{{targetID, newHP}},
			nil, nil, nil, nil,
		))
	}
}

func (c *WSConn) triggerControlBehavior(room *game.Room, bs *game.BattleState, casterID uint32, bf game.BuffEvent, nowMS int64) {
	if room == nil || bs == nil || !bs.IsHarmfulControlBuff(casterID, bf) {
		return
	}
	tTank := c.roomMgr.GetMemberTank(room.ID, bf.TargetID)
	tBeh := c.roomMgr.GetMemberBehavior(room.ID, bf.TargetID, tTank)
	cb, ok := tBeh.(game.ControlBehavior)
	if !ok {
		return
	}
	tx, ty := c.roomMgr.GetMemberPosAt(room.ID, bf.TargetID, nowMS)
	var hp, maxHP int32
	if st := bs.GetMemberState(bf.TargetID); st != nil {
		hp = st.HP
		maxHP = st.MaxHP
	}
	_, ctrlDashWalls := bs.SkillWallsSnapshot(nowMS)
	ctrlDynWater := bs.DynamicWaterWallsSnapshot(nowMS)
	tCtx := &game.ActorContext{
		RoomID:       room.ID,
		ActorID:      bf.TargetID,
		TankID:       tTank,
		Camp:         c.roomMgr.GetMemberCamp(room.ID, bf.TargetID),
		PosX:         tx,
		PosY:         ty,
		Config:       game.GetTankConfig(tTank),
		Walls:        bs.MoveWalls,
		DashWalls:    ctrlDashWalls,
		DynamicWater: ctrlDynWater,
		Bounds:       bs.MapBounds,
		HP:           hp,
		MaxHP:        maxHP,
		CDRPct:       bs.GetEffectiveCDRPct(bf.TargetID),
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			return bs.HasBuffFromCaster(tid, bid, cid, nowMS)
		},
		BuffVersion: func(tid, bid uint32) uint64 {
			return bs.BuffVersion(tid, bid)
		},
		IsTargetAlive: func(tid uint32) bool {
			return bs.IsAlive(tid)
		},
		TargetGen: func(tid uint32) uint32 {
			return bs.GetMemberGen(tid)
		},
		Actors: c.buildActorSnapshots(room, bs, nil),
	}
	bs.BehaviorMu.Lock()
	cRes := cb.OnControl(tCtx, casterID, bf.TemplateID)
	bs.BehaviorMu.Unlock()
	if cRes.HasEffects() {
		c.dispatchActionResult(room, bf.TargetID, tTank, dispatchNonSkillSlot, cRes)
	}
}

func (c *WSConn) triggerDisplacementInterrupt(room *game.Room, bs *game.BattleState, casterID, targetID uint32, nowMS int64) {
	if room == nil || bs == nil || targetID == 0 || !bs.IsAlive(targetID) {
		return
	}
	tTank := c.roomMgr.GetMemberTank(room.ID, targetID)
	tBeh := c.roomMgr.GetMemberBehavior(room.ID, targetID, tTank)
	cb, ok := tBeh.(game.ControlBehavior)
	if !ok {
		return
	}
	tx, ty := c.roomMgr.GetMemberPosAt(room.ID, targetID, nowMS)
	var hp, maxHP int32
	if st := bs.GetMemberState(targetID); st != nil {
		hp, maxHP = st.HP, st.MaxHP
	}
	_, dispDashWalls := bs.SkillWallsSnapshot(nowMS)
	dispDynWater := bs.DynamicWaterWallsSnapshot(nowMS)
	tCtx := &game.ActorContext{
		RoomID:       room.ID,
		ActorID:      targetID,
		TankID:       tTank,
		Camp:         c.roomMgr.GetMemberCamp(room.ID, targetID),
		PosX:         tx,
		PosY:         ty,
		Config:       game.GetTankConfig(tTank),
		Walls:        bs.MoveWalls,
		DashWalls:    dispDashWalls,
		DynamicWater: dispDynWater,
		Bounds:       bs.MapBounds,
		HP:           hp,
		MaxHP:        maxHP,
		CDRPct:       bs.GetEffectiveCDRPct(targetID),
		Actors:       c.buildActorSnapshots(room, bs, nil),
	}
	bs.BehaviorMu.Lock()
	cRes := cb.OnControl(tCtx, casterID, 0)
	bs.BehaviorMu.Unlock()
	if cRes.HasEffects() {
		c.dispatchActionResult(room, targetID, tTank, dispatchNonSkillSlot, cRes)
	}
}

func (c *WSConn) onBuffApplied(room *game.Room, casterID uint32, bf game.BuffEvent, nowMS int64) {
	if room == nil || room.Battle == nil {
		return
	}
	if bf.OnApplied != nil {
		bf.OnApplied(room.Battle.BuffVersion(bf.TargetID, bf.TemplateID))
	}
	c.syncMemberMaxHPAndNotify(room, room.Members, bf.TargetID, nowMS)
	c.triggerControlBehavior(room, room.Battle, casterID, bf, nowMS)
}

// dispatchActionResult broadcasts fires, skills, moves, buffs, cooldowns, slot swaps and schedules delayed actions.
func (c *WSConn) dispatchActionResult(room *game.Room, charID, tankID uint32, slotNo uint8, res game.ActionResult) {
	extID := c.memberExternalID(room, charID)
	if room == nil {
		return
	}
	if slotNo == 0 && room.Battle != nil && len(res.Fires) > 0 && res.Fires[0].Basic && !res.Fires[0].SkipMapAmmo {
		immFires, delFires, removeBuffs := room.Battle.ConsumeMapAmmoShotEx(charID, res.Fires[0], time.Now().UnixMilli())
		if len(immFires) > 0 {
			res.Fires = append(res.Fires, immFires...)
		}
		for idx, df := range delFires {
			shot := df
			dirX := shot.DestX - shot.StartX
			dirY := shot.DestY - shot.StartY
			delayMS := (idx + 1) * 100
			res.Delayed = append(res.Delayed, game.DelayedAction{
				DelayMS: delayMS,
				Run: func() game.ActionResult {
					sx, sy := c.roomMgr.GetMemberPosAt(room.ID, charID, time.Now().UnixMilli())
					shot.StartX = sx
					shot.StartY = sy
					shot.DestX = sx + dirX
					shot.DestY = sy + dirY
					return game.ActionResult{Fires: []game.FireEvent{shot}}
				},
			})
		}
		if len(removeBuffs) > 0 {
			res.Buffs = append(res.Buffs, removeBuffs...)
		}
	}
	for _, ev := range res.Fires {
		// Clip bullet destination to static map walls for server flight, and also clip visual 1562 endpoint to destructible NPCs
		// so the client bullet animation stops cleanly at obstacles instead of flying through them before 1564 arrives.
		destX, destY := ev.DestX, ev.DestY
		hitStatic := false
		if room.Battle != nil && ev.TargetID == 0 && (!ev.Piercing || ev.StopAtWalls) && !ev.ThroughWalls {
			if hit, frac := game.SegmentHitsWall(room.Battle.Walls, float64(ev.StartX), float64(ev.StartY), float64(ev.DestX), float64(ev.DestY)); hit && frac <= 1.0 {
				hitStatic = true
				destX = ev.StartX + int16(math.Round(float64(ev.DestX-ev.StartX)*frac))
				destY = ev.StartY + int16(math.Round(float64(ev.DestY-ev.StartY)*frac))
			}
			if dynWalls := room.Battle.DynamicWaterWallsSnapshot(time.Now().UnixMilli()); len(dynWalls) > 0 {
				if hit, frac := game.SegmentHitsWall(dynWalls, float64(ev.StartX), float64(ev.StartY), float64(destX), float64(destY)); hit && frac <= 1.0 {
					hitStatic = true
					destX = ev.StartX + int16(math.Round(float64(destX-ev.StartX)*frac))
					destY = ev.StartY + int16(math.Round(float64(destY-ev.StartY)*frac))
				}
			}
		}
		visDestX, visDestY := destX, destY
		if room.Battle != nil && ev.TargetID == 0 && !ev.Piercing && !ev.IgnoreActors && !ev.SkipNPCs {
			camp := c.roomMgr.GetMemberCamp(room.ID, charID)
			if cx, cy, hitNPC := room.Battle.ClipBulletNPCFilterEx(ev.StartX, ev.StartY, destX, destY, camp, ev.OnlyEnemyAndMonsters, ev.OnlyEnemyAndSummons, ev.SkipStructures, ev.OnlyCombatTargets, ev.SkipNPCTemplates); hitNPC {
				visDestX, visDestY = cx, cy
			}
		}
		bulletID := c.roomMgr.NextBulletID(room.ID)
		if ev.OnSpawned != nil {
			ev.OnSpawned(bulletID)
		}
		visTemplate := game.TranslateSkinSkill(extID, ev.Template)
		pace := game.GetGamePace()
		fireSpeed := pace.ScaleSkillBulletSpeed(ev.Speed)
		if slotNo == 0 || ev.Basic {
			fireSpeed = pace.ScaleBasicBulletSpeed(ev.Speed)
		}
		if room.Battle != nil && fireSpeed > 0 {
			if scale := room.Battle.GetBulletSpeedScale(charID, time.Now().UnixMilli()); scale != 1.0 {
				scaled := int16(math.Round(float64(fireSpeed) * scale))
				if scaled < 1 {
					scaled = 1
				}
				fireSpeed = scaled
			}
		}
		shooterID := charID
		if ev.ShooterID != 0 {
			shooterID = ev.ShooterID
		}
		fireFrame := protocol.EncodeSyncSceneFire(bulletID, shooterID, ev.StartX, ev.StartY, visDestX, visDestY, fireSpeed, visTemplate)
		c.broadcast.SendToAll(room.Members, 0, fireFrame)
		log.Printf("[%s] player %d (tank=%d) fired bullet %d (slot=%d, template=%d, speed=%d) from (%d,%d) to (%d,%d)", c.role, charID, tankID, bulletID, slotNo, ev.Template, fireSpeed, ev.StartX, ev.StartY, destX, destY)

		// Register bullet for collision tracking
		if room.Battle != nil && !ev.SkipCollision {
			camp := c.roomMgr.GetMemberCamp(room.ID, charID)
			dx := float64(destX - ev.StartX)
			dy := float64(destY - ev.StartY)
			dist := math.Hypot(dx, dy)
			speedPPS := float64(fireSpeed) // pixels per second
			var lifeMS int64 = 3000        // default 3s max life
			if ev.LifeMS > 0 {
				lifeMS = ev.LifeMS
				if !ev.KeepAliveFullLife && speedPPS > 0 && dist > 1 {
					if minTravelMS := int64(math.Ceil(dist / speedPPS * 1000)); minTravelMS > lifeMS {
						if minTravelMS > 5000 {
							minTravelMS = 5000
						}
						if minTravelMS > lifeMS {
							lifeMS = minTravelMS
						}
					}
				}
			} else if speedPPS > 0 {
				lifeMS = int64(dist / speedPPS * 1000)
				if lifeMS < 50 {
					lifeMS = 50
				}
				if lifeMS > 5000 {
					lifeMS = 5000
				}
			}
			// Determine damage school ("energy" vs "physical")
			school := ev.School
			if school == "" {
				if eff, ok := game.GetEffectTemplate(ev.Template); ok && eff.HarmType == 2 {
					school = "energy"
				} else {
					school = "physical"
				}
			}
			// Get attacker power & pierce snapshot for the resolved school
			var power float64 = 100
			var pierce float64 = 0
			tankCfg := room.Battle.GetMemberTankConfig(charID)
			if tankCfg == nil {
				tankCfg = game.GetTankConfig(tankID)
			}
			if tankCfg != nil {
				if school == "energy" {
					power = tankCfg.Combat.EnergyAtk
					pierce = tankCfg.Combat.EnergyPen
				} else {
					power = tankCfg.Combat.Attack
					pierce = tankCfg.Combat.Pierce
				}
				if power <= 0 {
					power = 100
				}
			}
			dmgMult := ev.DamageMult
			if ev.RawOverride > 0 {
				power = ev.RawOverride
				dmgMult = 1.0
			}
			isBasic := slotNo == 0 || ev.Basic
			_, basicLS, skillLS := room.Battle.GetBuildCombatMods(charID)
			ls := skillLS
			if isBasic {
				ls = basicLS
			}
			ls += ev.Lifesteal // add per-skill lifesteal (e.g. Zhao Yun passive)
			room.Battle.AddBullet(&game.BulletFlight{
				ID:                   bulletID,
				OwnerID:              charID,
				Camp:                 camp,
				Template:             ev.Template,
				StartX:               float64(ev.StartX),
				StartY:               float64(ev.StartY),
				DestX:                float64(destX),
				DestY:                float64(destY),
				Speed:                speedPPS,
				StartTime:            time.Now().UnixMilli(),
				LifeMS:               lifeMS,
				Power:                power,
				School:               school,
				Pierce:               pierce,
				DamageMult:           dmgMult,
				Basic:                isBasic,
				ForceCrit:            ev.ForceCrit,
				Reflected:            ev.Reflected,
				CritMultiplier:       ev.CritMultiplier,
				AllyHealMult:         ev.AllyHealMult,
				Piercing:             ev.Piercing,
				PierceDecay:          ev.PierceDecay,
				ThroughWalls:         ev.ThroughWalls,
				StopAtWalls:          ev.StopAtWalls,
				OnlyEnemyAndMonsters: ev.OnlyEnemyAndMonsters,
				OnlyEnemyAndSummons:  ev.OnlyEnemyAndSummons,
				OnlyCombatTargets:    ev.OnlyCombatTargets,
				SkipStructures:       ev.SkipStructures,
				SkipNPCs:             ev.SkipNPCs,
				SkipNPCTemplates:     ev.SkipNPCTemplates,
				StructureDmgMult:     ev.StructureDmgMult,
				IgnoreArmor:          ev.IgnoreArmor,
				IgnoreActors:         ev.IgnoreActors,
				HitsWall:             hitStatic,
				BlowOnEnd:            ev.BlowOnEnd,
				ExplodeOnExpire:      ev.ExplodeOnExpire,
				ProximityScaleRef:    ev.ProximityScaleRef,
				HitRadius:            ev.HitRadius,
				MinionDmgMult:        ev.MinionDmgMult,
				TargetID:             ev.TargetID,
				HomingInterceptable:  ev.HomingInterceptable,
				ReturnToCaster:       ev.ReturnToCaster,
				BlockEndsBullet:      ev.BlockEndsBullet,
				SkipProjectileBlock:  ev.SkipProjectileBlock,
				KeepAliveFullLife:    ev.KeepAliveFullLife,
				OnEnd:                ev.OnEnd,
				OnBlocked:            ev.OnBlocked,
				Lifesteal:            ls,
				MissingHPLifesteal:   ev.MissingHPLifesteal,
				NonTankLifestealHalf: ev.NonTankLifestealHalf,
				LowHPThreshold:       ev.LowHPThreshold,
				LowHPBonusMult:       ev.LowHPBonusMult,
				Budget:               ev.Budget,
				PreHitBuffs:          ev.PreHitBuffs,
				PreMissingPct:        ev.PreMissingPct,
				RawFixed:             ev.RawFixed,
				SkipDirectDamage:     ev.SkipDirectDamage,
				EmitNPCBulletHit:     ev.EmitNPCBulletHit,
				MarkBuff:             ev.MarkBuff,
				MarkRequireCaster:    ev.MarkRequireCaster,
				MarkBonusMult:        ev.MarkBonusMult,
				MarkStackBuff:        ev.MarkStackBuff,
				MarkStackPerStack:    ev.MarkStackPerStack,
				ConsumeMarkOnHit:     ev.ConsumeMarkOnHit,
				ChainVisited:         ev.ChainVisited,
				ChainHop:             ev.ChainHop,
			})
		}
	}
	nowMS := time.Now().UnixMilli()
	for _, sw := range res.SlotSwaps {
		swSlot := game.NormalizeCooldownSlot(sw.SlotNo)
		var endMS uint64
		if sw.PreserveCooldown && sw.KeepServerCooldown && room.Battle != nil {
			if existingEnd, ok := room.Battle.GetActiveCooldowns(charID, nowMS)[swSlot]; ok && existingEnd > nowMS {
				endMS = uint64(existingEnd)
			}
		} else if sw.CooldownMS > 0 {
			endMS = uint64(nowMS + int64(sw.CooldownMS))
			if room.Battle != nil && !sw.KeepServerCooldown {
				room.Battle.SetSlotCooldownExact(charID, swSlot, sw.CooldownMS, nowMS)
			}
		} else if sw.PreserveCooldown {
			if room.Battle != nil {
				if existingEnd, ok := room.Battle.GetActiveCooldowns(charID, nowMS)[swSlot]; ok && existingEnd > nowMS {
					endMS = uint64(existingEnd)
				}
			}
		} else if !sw.KeepServerCooldown {
			// CooldownMS == 0 → reset server-side cooldown for this slot (e.g. E recast bypass)
			if room.Battle != nil {
				room.Battle.ClearSlotCooldown(charID, swSlot)
			}
		}
		swCount := int8(-1)
		if sw.HasCount {
			swCount = sw.Count
		}
		swapFrame := protocol.EncodeNotifySwapSkillEx(game.TranslateSkinSkill(extID, sw.SkillID), swSlot, swCount, endMS, sw.NextChargeMS)
		c.broadcast.SendTo(charID, swapFrame)
	}
	for _, cd := range res.Cooldowns {
		cdSlot := game.NormalizeCooldownSlot(cd.SlotNo)
		effCD := cd.CooldownMS
		if !cd.ExactCooldown && effCD > 0 && cdSlot == 0 {
			effCD = game.GetGamePace().ScaleFireRateMS(effCD)
		}
		if room.Battle != nil {
			if !cd.ExactCooldown {
				cdrPct := room.Battle.GetEffectiveCDRPct(charID)
				if cdrPct > 0 && effCD > 0 {
					effCD = game.ScaleCooldownMS(effCD, cdrPct)
				}
			}
			if cd.CooldownMS > 0 {
				room.Battle.SetSlotCooldownExact(charID, cdSlot, effCD, nowMS)
			} else if cd.ClearCooldown || !cd.HasCount {
				room.Battle.ClearSlotCooldown(charID, cdSlot)
			}
			if cd.SkillID != 0 {
				room.Battle.SetSlotSkillID(charID, cdSlot, cd.SkillID)
			}
		}
		if cd.ServerOnly {
			continue
		}
		cdCount := int8(-1)
		if cd.HasCount {
			cdCount = cd.Count
		}
		var endTimeMS uint64
		if effCD > 0 {
			endTimeMS = uint64(nowMS + int64(effCD))
		} else if cd.HasCount && room.Battle != nil {
			if existingEnd, ok := room.Battle.GetActiveCooldowns(charID, nowMS)[cdSlot]; ok && existingEnd > nowMS {
				endTimeMS = uint64(existingEnd)
			}
		}
		cdFrame := protocol.EncodeNotifySkillCooldownEx(charID, game.TranslateSkinSkill(extID, cd.SkillID), cdSlot, cdCount, endTimeMS, cd.NextChargeMS)
		c.broadcast.SendToAll(room.Members, 0, cdFrame)
	}
	preAppliedHealMod := false
	if room.Battle != nil {
		if res.CleanseCC {
			for _, rm := range room.Battle.Cleanse(charID, nowMS) {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyRemoveBuff(rm.TargetID, rm.InstID))
			}
		}
		for _, ctid := range res.CleanseTargetIDs {
			for _, rm := range room.Battle.Cleanse(ctid, nowMS) {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyRemoveBuff(rm.TargetID, rm.InstID))
			}
		}
		for _, b := range res.Buffs {
			if !b.PreAreaHit {
				continue
			}
			instID := b.InstID
			if instID == 0 {
				instID = b.TemplateID
			}
			if b.Remove {
				room.Battle.ApplyBuff(b, charID, nowMS)
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyRemoveBuff(b.TargetID, instID))
				c.syncMemberMaxHPAndNotify(room, room.Members, b.TargetID, nowMS)
				continue
			}
			applied, dur, stacks := room.Battle.ApplyBuff(b, charID, nowMS)
			if !applied {
				if b.OnRejected != nil {
					if rejRes := b.OnRejected(); rejRes.HasEffects() {
						c.dispatchActionResult(room, charID, tankID, dispatchNonSkillSlot, rejRes)
					}
				}
				continue
			}
			if stacks == 0 {
				stacks = 1
			}
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyAddBuff(b.TargetID, game.TranslateSkinBuff(extID, b.TemplateID), instID, stacks, charID, dur))
			c.onBuffApplied(room, charID, b, nowMS)
		}
		if res.HealSelfMaxPct > 0 {
			for _, b := range res.Buffs {
				if !b.Remove && b.TemplateID == 350111 && b.TargetID == charID {
					applied, dur, stacks := room.Battle.ApplyBuff(b, charID, nowMS)
					if applied {
						preAppliedHealMod = true
						c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyAddBuff(b.TargetID, game.TranslateSkinBuff(extID, b.TemplateID), b.TemplateID, stacks, charID, dur))
						c.onBuffApplied(room, charID, b, nowMS)
					}
				}
			}
			if newHP, actualHeal, ok := room.Battle.HealMaxHPPct(charID, res.HealSelfMaxPct, nowMS); ok {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneCombatEx(
					[]struct {
						ObjID uint32
						HP    int32
					}{{charID, newHP}},
					nil, nil, nil, nil,
				))
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncHpChange([]protocol.HpDelta{
					{ObjID: charID, Delta: actualHeal, CasterID: charID},
				}))
			}
		}
		if res.HealSelfMissingPct > 0 {
			if newHP, actualHeal, ok := room.Battle.HealMissingHPPct(charID, res.HealSelfMissingPct, nowMS); ok {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneCombatEx(
					[]struct {
						ObjID uint32
						HP    int32
					}{{charID, newHP}},
					nil, nil, nil, nil,
				))
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncHpChange([]protocol.HpDelta{
					{ObjID: charID, Delta: actualHeal, CasterID: charID},
				}))
			}
		}
		if res.HealSelfFlat > 0 {
			if newHP, actualHeal, ok := room.Battle.HealFlat(charID, res.HealSelfFlat, nowMS); ok {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneCombatEx(
					[]struct {
						ObjID uint32
						HP    int32
					}{{charID, newHP}},
					nil, nil, nil, nil,
				))
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncHpChange([]protocol.HpDelta{
					{ObjID: charID, Delta: actualHeal, CasterID: charID},
				}))
			}
		}
		if len(res.Heals) > 0 {
			for _, h := range res.Heals {
				if h.TargetID == 0 {
					continue
				}
				var newHP, actualHeal int32
				var ok bool
				if h.Amount > 0 {
					newHP, actualHeal, ok = room.Battle.HealFlatFrom(h.TargetID, charID, h.Amount, nowMS)
				} else if h.MaxHPPct > 0 {
					newHP, actualHeal, ok = room.Battle.HealMaxHPPct(h.TargetID, h.MaxHPPct, nowMS)
				}
				if ok {
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneCombatEx(
						[]struct {
							ObjID uint32
							HP    int32
						}{{h.TargetID, newHP}},
						nil, nil, nil, nil,
					))
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncHpChange([]protocol.HpDelta{
						{ObjID: h.TargetID, Delta: actualHeal, CasterID: charID},
					}))
				}
			}
		}
		if res.SetSelfHP > 0 {
			if newHP, delta, ok := room.Battle.SetHP(charID, res.SetSelfHP); ok {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneCombatEx(
					[]struct {
						ObjID uint32
						HP    int32
					}{{charID, newHP}},
					nil, nil, nil, nil,
				))
				if delta != 0 {
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncHpChange([]protocol.HpDelta{
						{ObjID: charID, Delta: delta, CasterID: charID},
					}))
				}
			}
		}
		if len(res.TargetSetHPs) > 0 {
			for _, sh := range res.TargetSetHPs {
				if sh.TargetID == 0 || sh.HP <= 0 {
					continue
				}
				if newHP, delta, ok := room.Battle.SetHP(sh.TargetID, sh.HP); ok {
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneCombatEx(
						[]struct {
							ObjID uint32
							HP    int32
						}{{sh.TargetID, newHP}},
						nil, nil, nil, nil,
					))
					if delta != 0 {
						c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncHpChange([]protocol.HpDelta{
							{ObjID: sh.TargetID, Delta: delta, CasterID: charID},
						}))
					}
				}
			}
		}
		if res.ClearImmune {
			room.Battle.SetDamageImmune(charID, 0, nowMS)
		} else if res.ImmuneMS > 0 {
			room.Battle.SetDamageImmune(charID, res.ImmuneMS, nowMS)
		}
		for _, ti := range res.TargetImmunes {
			if ti.TargetID != 0 && ti.DurationMS > 0 {
				room.Battle.SetDamageImmune(ti.TargetID, ti.DurationMS, nowMS)
			}
		}
		if res.ClearDamageReduce {
			room.Battle.SetDamageReduce(charID, 0, 0, nowMS)
		} else if res.DamageReduceMS > 0 && res.DamageReducePct > 0 {
			room.Battle.SetDamageReduce(charID, res.DamageReducePct, res.DamageReduceMS, nowMS)
		}
		if len(res.Shields) > 0 {
			var shieldChanges []struct {
				ObjID  uint32
				Shield int32
			}
			var convHPChanges []struct {
				ObjID uint32
				HP    int32
			}
			for _, sh := range res.Shields {
				var newShield int32
				var ok bool
				if sh.ConvertToHP && sh.TemplateID != 0 {
					var healed, newHP int32
					var depleted bool
					newShield, healed, newHP, depleted, ok = room.Battle.ConvertNamedShieldToHP(sh.TargetID, sh.TemplateID, sh.Amount, sh.MaxHPPct, nowMS)
					if ok && healed > 0 {
						convHPChanges = append(convHPChanges, struct {
							ObjID uint32
							HP    int32
						}{sh.TargetID, newHP})
						c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncHpChange([]protocol.HpDelta{
							{ObjID: sh.TargetID, Delta: healed, CasterID: charID},
						}))
					}
					if ok && depleted {
						var rmBids []uint32
						switch sh.TemplateID {
						case 378202:
							rmBids = []uint32{378202, 378203}
						case 311201:
							rmBids = []uint32{311201}
						}
						for _, bid := range rmBids {
							if removed, _, _ := room.Battle.ApplyBuff(game.BuffEvent{Remove: true, TargetID: sh.TargetID, TemplateID: bid}, sh.TargetID, nowMS); removed {
								c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyRemoveBuff(sh.TargetID, bid))
							}
						}
					}
				} else if sh.DecayOnly && sh.TemplateID != 0 {
					newShield, _, ok = room.Battle.ShrinkNamedShield(sh.TargetID, sh.TemplateID, sh.Amount, nowMS)
				} else if sh.TemplateID != 0 {
					newShield, ok = room.Battle.AddNamedShieldEx(sh.TargetID, sh.CasterID, sh.TemplateID, sh.Amount, sh.MaxHPPct, sh.DurationMS, sh.StepHP, sh.MaxRewards, nowMS)
				} else {
					newShield, ok = room.Battle.AddShieldAt(sh.TargetID, sh.Amount, sh.MaxHPPct, nowMS)
				}
				if ok {
					shieldChanges = append(shieldChanges, struct {
						ObjID  uint32
						Shield int32
					}{sh.TargetID, newShield})
					if newShield == 0 {
						for _, rm := range room.Battle.ClearZeroShieldBuffs(sh.TargetID) {
							c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyRemoveBuff(rm.TargetID, rm.InstID))
						}
					}
				}
			}
			if len(shieldChanges) > 0 || len(convHPChanges) > 0 {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneCombatEx(convHPChanges, nil, nil, nil, shieldChanges))
			}
		}
		for _, cp := range res.CooldownPcts {
			var (
				cd game.CooldownEvent
				ok bool
			)
			if cp.TotalReducePct > 0 {
				var baseCD uint32
				if st, hasST := game.GetSkillTemplate(cp.SkillID); hasST && st.CoolTime > 0 {
					baseCD = st.CoolTime
				}
				if baseCD > 0 {
					cdrPct := room.Battle.GetEffectiveCDRPct(charID)
					effTotal := float64(baseCD) * (1.0 - cdrPct)
					if effTotal < 500 {
						effTotal = 500
					}
					reduceMS := uint32(math.Round(effTotal * cp.TotalReducePct))
					cd, ok = room.Battle.ReduceSlotCooldown(charID, cp.SlotNo, cp.SkillID, reduceMS, nowMS)
				}
			} else if cp.ReduceMS > 0 {
				cd, ok = room.Battle.ReduceSlotCooldown(charID, cp.SlotNo, cp.SkillID, cp.ReduceMS, nowMS)
			} else {
				cd, ok = room.Battle.ScaleSlotCooldown(charID, cp.SlotNo, cp.SkillID, cp.Factor, nowMS)
			}
			if ok && !cp.ServerOnly {
				cdFrame := protocol.EncodeNotifySkillCooldown(charID, game.TranslateSkinSkill(extID, cd.SkillID), cd.SlotNo, uint64(nowMS+int64(cd.CooldownMS)))
				c.broadcast.SendToAll(room.Members, 0, cdFrame)
			}
		}
	}
	if len(res.AreaHits) > 0 && room.Battle != nil {
		camp := c.roomMgr.GetMemberCamp(room.ID, charID)
		members := c.roomMgr.GetMembers(room.ID)
		positions := make(map[uint32]*game.MemberPos, len(members))
		for _, mid := range members {
			x, y := c.roomMgr.GetMemberPosAt(room.ID, mid, nowMS)
			positions[mid] = &game.MemberPos{X: x, Y: y}
		}
		for _, area := range res.AreaHits {
			tickRes, hitPlayers := room.Battle.ApplyAreaHit(charID, camp, area, positions, nowMS)
			c.broadcastTickResult(room, room.Battle, members, tickRes)
			for _, targetID := range hitPlayers {
				for _, buffTpl := range area.OnHitBuffs {
					onHitEv := game.BuffEvent{TargetID: targetID, TemplateID: buffTpl, InstID: buffTpl}
					applied, dur, stacks := room.Battle.ApplyBuff(onHitEv, charID, nowMS)
					if applied {
						bf := protocol.EncodeNotifyAddBuff(targetID, game.TranslateSkinBuff(extID, buffTpl), buffTpl, stacks, charID, dur)
						c.broadcast.SendToAll(members, 0, bf)
						c.onBuffApplied(room, charID, onHitEv, nowMS)
					}
				}
				for _, cb := range area.ConditionalBuffs {
					cb.TargetID = targetID
					if cb.InstID == 0 {
						cb.InstID = cb.TemplateID
					}
					applied, dur, stacks := room.Battle.ApplyBuff(cb, charID, nowMS)
					if applied {
						bf := protocol.EncodeNotifyAddBuff(targetID, game.TranslateSkinBuff(extID, cb.TemplateID), cb.TemplateID, stacks, charID, dur)
						c.broadcast.SendToAll(members, 0, bf)
						c.onBuffApplied(room, charID, cb, nowMS)
					}
				}
			}
			if area.OnAreaHitHPLoss != nil && tickRes.AreaHPLossHits > 0 {
				room.Battle.BehaviorMu.Lock()
				cbRes := area.OnAreaHitHPLoss(tickRes.AreaHPLossHits)
				room.Battle.BehaviorMu.Unlock()
				c.dispatchActionResult(room, charID, tankID, slotNo, cbRes)
			}
			if area.OnAreaHit != nil {
				hitCount := len(hitPlayers)
				if area.CountNPCHitsInCallback {
					hitCount += tickRes.AreaNPCsHit
				}
				room.Battle.BehaviorMu.Lock()
				cbRes := area.OnAreaHit(hitCount)
				room.Battle.BehaviorMu.Unlock()
				c.dispatchActionResult(room, charID, tankID, slotNo, cbRes)
			}
			if area.OnAreaHitTargets != nil && len(hitPlayers) > 0 {
				room.Battle.BehaviorMu.Lock()
				cbRes := area.OnAreaHitTargets(hitPlayers)
				room.Battle.BehaviorMu.Unlock()
				c.dispatchActionResult(room, charID, tankID, slotNo, cbRes)
			}
			if area.OnAreaHitMonsters != nil && len(tickRes.AreaHitMonsters) > 0 {
				room.Battle.BehaviorMu.Lock()
				cbRes := area.OnAreaHitMonsters(tickRes.AreaHitMonsters)
				room.Battle.BehaviorMu.Unlock()
				c.dispatchActionResult(room, charID, tankID, slotNo, cbRes)
			}
			if area.OnTargetHitResult != nil && len(tickRes.AreaTargetOutcomes) > 0 {
				room.Battle.BehaviorMu.Lock()
				cbRes := area.OnTargetHitResult(tickRes.AreaTargetOutcomes)
				room.Battle.BehaviorMu.Unlock()
				c.dispatchActionResult(room, charID, tankID, slotNo, cbRes)
			}
		}
	}
	// Process SkillStops (msg 1583) BEFORE res.Skills so canceling previous looping clip never cuts the new skill visual.
	for _, ss := range res.SkillStops {
		visSkill := game.TranslateSkinSkill(extID, ss.SkillID)
		c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifySkillStop(ss.CasterID, visSkill))
	}
	for _, sk := range res.Skills {
		visSkill := game.TranslateSkinSkill(extID, sk.Template)
		skillFrame := protocol.EncodeSyncSceneSkill(charID, sk.TargetID, visSkill, sk.StartX, sk.StartY, sk.DestX, sk.DestY, sk.Ready)
		c.broadcast.SendToAll(room.Members, 0, skillFrame)
		log.Printf("[%s] player %d (tank=%d) cast skill %d (slot=%d, target=%d, ready=%d) from (%d,%d) to (%d,%d)", c.role, charID, tankID, visSkill, slotNo, sk.TargetID, sk.Ready, sk.StartX, sk.StartY, sk.DestX, sk.DestY)
	}
	for _, mv := range res.Moves {
		mvTarget := charID
		if mv.TargetID != 0 {
			mvTarget = mv.TargetID
		}
		isNPCTarget := mvTarget != charID && room.Battle != nil && room.Battle.HasLivingNPC(mvTarget)
		if mvTarget != charID && !isNPCTarget && room.Battle != nil && room.Battle.ShouldBlockDisplacement(charID, mvTarget, nowMS) {
			continue
		}
		pace := game.GetGamePace()
		mvSpeed := pace.ScaleDashSpeed(mv.Speed)
		fromX, fromY := mv.FromX, mv.FromY
		if mv.UseThrowPacket && fromX == 0 && fromY == 0 {
			fromX, fromY = c.roomMgr.GetMemberPosAt(room.ID, mvTarget, nowMS)
		}
		if mv.UseThrowPacket && mv.ThrowDurationMS > 0 && !isNPCTarget {
			if d := math.Hypot(float64(mv.DestX-fromX), float64(mv.DestY-fromY)); d > 0 {
				exactSpd := int16(math.Round(d * 1000.0 / float64(mv.ThrowDurationMS)))
				if exactSpd < 1 {
					exactSpd = 1
				}
				mvSpeed = exactSpd
			}
		}
		if isNPCTarget {
			if mv.MoveType == 3 {
				mvSpeed = pace.ScaleMoveSpeed(mv.Speed)
			}
			if mv.Speed > 0 || mv.MoveType == 5 || mv.MoveType == 0 {
				room.Battle.SetNPCMove(mvTarget, mv.DestX, mv.DestY, mvSpeed, mv.MoveType, nowMS)
			}
			moveFrame := protocol.EncodeSyncSceneMove(mvTarget, mv.DestX, mv.DestY, mvSpeed, 0, mv.MoveType)
			c.broadcast.SendToAll(room.Members, 0, moveFrame)
			if mv.SendStop {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyStopMove(room.ID, mvTarget, mv.DestX, mv.DestY))
			}
			continue
		}
		if mv.Speed > 0 || mv.MoveType == 5 {
			c.applyMemberMove(room.ID, mvTarget, mv.DestX, mv.DestY, mvSpeed, mv.MoveType, nowMS)
			if mv.MoveType == 5 && room.Battle != nil {
				room.Battle.SnapBotNav(mvTarget, mv.DestX, mv.DestY, nowMS)
			}
		}
		if mv.UseThrowPacket {
			throwDur := mv.ThrowDurationMS
			if throwDur == 0 && mvSpeed > 0 {
				d := math.Hypot(float64(mv.DestX-fromX), float64(mv.DestY-fromY))
				if d > 0 {
					throwDur = uint32(math.Round(d * 1000.0 / float64(mvSpeed)))
				}
			}
			if throwDur < 50 {
				throwDur = 50
			}
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyObjThrow(mvTarget, fromX, fromY, mv.DestX, mv.DestY, throwDur, mv.ThrowType))
		} else {
			moveFrame := protocol.EncodeSyncSceneMove(mvTarget, mv.DestX, mv.DestY, mvSpeed, 0, mv.MoveType)
			c.broadcast.SendToAll(room.Members, 0, moveFrame)
			if mv.SendStop {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyStopMove(room.ID, mvTarget, mv.DestX, mv.DestY))
			}
		}
		if mvTarget != charID && (mv.MoveType == 1 || mv.MoveType == 4) && room.Battle != nil {
			if c.roomMgr.GetMemberCamp(room.ID, mvTarget) != c.roomMgr.GetMemberCamp(room.ID, charID) {
				c.triggerDisplacementInterrupt(room, room.Battle, charID, mvTarget, nowMS)
			}
		}
	}
	for _, bf := range res.Buffs {
		if bf.PreAreaHit {
			continue
		}
		if preAppliedHealMod && !bf.Remove && bf.TemplateID == 350111 && bf.TargetID == charID {
			continue
		}
		instID := bf.InstID
		if instID == 0 {
			instID = bf.TemplateID
		}
		if bf.Remove {
			if room.Battle != nil {
				preShield := room.Battle.GetMemberShield(bf.TargetID)
				room.Battle.ApplyBuff(bf, charID, nowMS)
				postShield := room.Battle.GetMemberShield(bf.TargetID)
				if postShield != preShield {
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneCombatEx(nil, nil, nil, nil, []struct {
						ObjID  uint32
						Shield int32
					}{{bf.TargetID, postShield}}))
				}
			}
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyRemoveBuff(bf.TargetID, instID))
			c.syncMemberMaxHPAndNotify(room, room.Members, bf.TargetID, nowMS)
			continue
		}
		dur := bf.DurationMS
		stacks := bf.Stacks
		if room.Battle != nil {
			var applied bool
			applied, dur, stacks = room.Battle.ApplyBuff(bf, charID, nowMS)
			if !applied {
				if bf.TargetID != 0 && room.Battle.HasLivingNPC(bf.TargetID) && (bf.TemplateID == 344211 || bf.TemplateID == 344205) {
					if tpl, ok := game.GetBuffTemplate(bf.TemplateID); ok && dur == 0 && tpl.PersistTime > 0 {
						dur = uint32(tpl.PersistTime)
					}
					if stacks == 0 {
						stacks = 1
					}
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyAddBuff(bf.TargetID, game.TranslateSkinBuff(extID, bf.TemplateID), instID, stacks, charID, dur))
				}
				continue
			}
		}
		if stacks == 0 {
			stacks = 1
		}
		if room.Battle != nil && bf.AllowNPCTarget && room.Battle.GetMemberState(bf.TargetID) == nil {
			continue
		}
		c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyAddBuff(bf.TargetID, game.TranslateSkinBuff(extID, bf.TemplateID), instID, stacks, charID, dur))
		if (bf.TemplateID == 357402 || bf.TemplateID == 329304) && room.Battle != nil {
			tx, ty := c.roomMgr.GetMemberPosAt(room.ID, bf.TargetID, nowMS)
			c.applyMemberMove(room.ID, bf.TargetID, tx, ty, 0, 5, nowMS)
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneMove(bf.TargetID, tx, ty, 0, 0, 5))
		}
		c.onBuffApplied(room, charID, bf, nowMS)
	}
	for _, ftid := range res.FreezeCooldownTargetIDs {
		if room.Battle == nil || ftid == 0 {
			continue
		}
		tTank := c.roomMgr.GetMemberTank(room.ID, ftid)
		var behSnap interface{}
		if tBeh := c.roomMgr.GetMemberBehavior(room.ID, ftid, tTank); tBeh != nil {
			if fb, ok := tBeh.(game.CooldownFreezeBehavior); ok {
				room.Battle.BehaviorMu.Lock()
				behSnap = fb.SnapshotCooldowns(nowMS)
				room.Battle.BehaviorMu.Unlock()
			}
		}
		room.Battle.FreezeActorCooldowns(ftid, behSnap, nowMS)
		c.triggerDisplacementInterrupt(room, room.Battle, charID, ftid, nowMS)
	}
	for _, utid := range res.UnfreezeCooldownTargetIDs {
		if room.Battle == nil || utid == 0 {
			continue
		}
		restored, behSnap, ok := room.Battle.PopFrozenActorCooldowns(utid, nowMS)
		if !ok {
			continue
		}
		tTank := c.roomMgr.GetMemberTank(room.ID, utid)
		extT := c.memberExternalID(room, utid)
		sentSlots := make(map[uint8]bool)
		if behSnap != nil {
			if tBeh := c.roomMgr.GetMemberBehavior(room.ID, utid, tTank); tBeh != nil {
				if fb, ok2 := tBeh.(game.CooldownFreezeBehavior); ok2 {
					room.Battle.BehaviorMu.Lock()
					behCDs := fb.RestoreCooldowns(behSnap, nowMS)
					room.Battle.BehaviorMu.Unlock()
					for _, cd := range behCDs {
						cdSlot := game.NormalizeCooldownSlot(cd.SlotNo)
						sentSlots[cdSlot] = true
						endMS := uint64(0)
						if exEnd, hasEx := restored[cdSlot]; hasEx && exEnd > nowMS {
							endMS = uint64(exEnd)
						} else if cd.CooldownMS > 0 {
							endMS = uint64(nowMS + int64(cd.CooldownMS))
						}
						cnt := int8(-1)
						if cd.HasCount {
							cnt = cd.Count
						}
						c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifySkillCooldownEx(
							utid, game.TranslateSkinSkill(extT, cd.SkillID), cdSlot, cnt, endMS, cd.NextChargeMS,
						))
					}
				}
			}
		}
		tSkills := game.TankSkillsMap[tTank]
		for slot, endMS := range restored {
			if sentSlots[slot] || endMS <= nowMS {
				continue
			}
			rawSkill := room.Battle.GetSlotSkillID(utid, slot)
			if rawSkill == 0 {
				switch slot {
				case 0:
					if len(tSkills) > 2 && tSkills[2]%10 == 1 {
						rawSkill = tSkills[2] - 1
					} else if len(tSkills) > 0 && tSkills[0]%100 == 1 {
						rawSkill = tSkills[0] - 101
					}
				case 1:
					rawSkill = tSkills[0]
				case 2:
					rawSkill = tSkills[1]
				case 3, 10:
					rawSkill = tSkills[3]
				}
			}
			if rawSkill == 0 {
				continue
			}
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifySkillCooldownEx(
				utid, game.TranslateSkinSkill(extT, rawSkill), slot, -1, uint64(endMS), 0,
			))
		}
	}
	for _, w := range res.AbsorbWaves {
		if room.Battle != nil && w.DurationMS > 0 {
			room.Battle.AddAbsorbWave(game.AbsorbWave{
				OwnerID:     charID,
				Camp:        w.Camp,
				StartX:      float64(w.StartX),
				StartY:      float64(w.StartY),
				DestX:       float64(w.DestX),
				DestY:       float64(w.DestY),
				StartAt:     nowMS,
				EndAt:       nowMS + w.DurationMS,
				Radius:      w.Radius,
				RequireBuff: w.RequireBuff,
			})
		}
	}
	for _, d := range res.DashImpacts {
		if room.Battle != nil && d.DurationMS > 0 {
			room.Battle.AddDashImpact(game.DashImpact{
				OwnerID:         charID,
				Camp:            d.Camp,
				StartX:          float64(d.StartX),
				StartY:          float64(d.StartY),
				DestX:           float64(d.DestX),
				DestY:           float64(d.DestY),
				StartAt:         nowMS,
				LastAt:          nowMS,
				EndAt:           nowMS + game.GetGamePace().ScaleDashDuration(d.DurationMS),
				Radius:          d.Radius,
				RequireBuff:     d.RequireBuff,
				IncludeMonsters: d.IncludeMonsters,
				SkipOnMiss:      d.SkipOnMiss,
				OnImpact:        d.OnImpact,
				OnImpactTarget:  d.OnImpactTarget,
			})
		}
	}
	for _, obj := range res.Objects {
		if obj.Remove {
			targetObjID := obj.ObjectID
			if targetObjID == 0 {
				targetObjID = obj.OwnerID
			}
			if targetObjID != 0 {
				if room.Battle != nil && obj.ObjectKind == 5 {
					room.Battle.RemoveNPC(targetObjID)
				}
				if room.Battle != nil && obj.Template == 353201 && obj.OwnerID != 0 {
					room.Battle.ClearDynamicWaterWalls(obj.OwnerID)
				}
				if obj.Blow {
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneBlownBullet(targetObjID))
				} else if obj.DestroyOnExpire {
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneDel([]uint32{targetObjID}))
				} else {
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneExpiredBullet(targetObjID))
				}
			}
			continue
		}
		if obj.ShouldSpawn != nil && !obj.ShouldSpawn() {
			continue
		}
		if obj.RegisterNPC && !obj.AllowWhenOwnerDead && obj.OwnerID != 0 && room.Battle != nil && !room.Battle.IsAlive(obj.OwnerID) {
			continue
		}
		objID := c.roomMgr.NextObjectID(room.ID)
		visTemplate := game.TranslateSkinObject(extID, obj.Template)
		kind := game.ResolveObjectKind(visTemplate, obj.ObjectKind, obj.DestroyOnExpire)
		objID = (uint32(kind) << 26) | (objID & 0x03FFFFFF)
		if obj.RegisterNPC && room.Battle != nil {
			pvpKind := obj.SpawnPvpKind
			if pvpKind == "" {
				pvpKind = "shadow"
			}
			room.Battle.AddSummonedNPC(objID, visTemplate, obj.PosX, obj.PosY, obj.SpawnHP, obj.SpawnMaxHP, obj.SpawnArmor, obj.SpawnEnergyArmor, obj.Camp, obj.OwnerID, pvpKind)
			if obj.IncomingDmgMult > 0 {
				room.Battle.SetNPCIncomingDmgMult(objID, obj.IncomingDmgMult)
			}
			if obj.SpawnDecayPct > 0 {
				room.Battle.SetNPCDecay(objID, obj.SpawnDecayPct, nowMS)
			}
		}
		if obj.Template == 353201 && room.Battle != nil && obj.LifeMS > 0 {
			room.Battle.AddDynamicWaterWallOwned(obj.OwnerID, obj.PosX, obj.PosY, 72, int64(obj.LifeMS), nowMS)
		}
		if obj.OnSpawned != nil {
			obj.OnSpawned(objID)
		}
		if (obj.ShouldSpawn != nil && !obj.ShouldSpawn()) || (obj.RegisterNPC && !obj.AllowWhenOwnerDead && obj.OwnerID != 0 && room.Battle != nil && !room.Battle.IsAlive(obj.OwnerID)) {
			if obj.RegisterNPC && room.Battle != nil {
				room.Battle.RemoveNPC(objID)
			}
			continue
		}
		var objFrame []byte
		if obj.RegisterNPC || obj.SpawnHP > 0 {
			spHP := obj.SpawnHP
			if spHP <= 0 {
				spHP = 1
			}
			spMaxHP := obj.SpawnMaxHP
			if spMaxHP < spHP {
				spMaxHP = spHP
			}
			objFrame = protocol.EncodeAddOwnedNpc(0, objID, visTemplate, obj.PosX, obj.PosY, spHP, obj.Camp, spMaxHP, obj.OwnerID)
		} else {
			objFrame = protocol.EncodeAddObject(0, objID, visTemplate, obj.PosX, obj.PosY, obj.Camp, obj.OwnerID)
		}
		c.broadcast.SendToAll(room.Members, 0, objFrame)
		for _, bid := range obj.InitBuffs {
			buffDur := uint32(obj.LifeMS)
			if buffDur == 0 {
				if tpl, ok := game.GetBuffTemplate(bid); ok && tpl.PersistTime > 0 {
					buffDur = uint32(tpl.PersistTime)
				}
			}
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifyAddBuff(objID, game.TranslateSkinBuff(extID, bid), bid, 1, objID, buffDur))
		}
		log.Printf("[%s] player %d added object %d (template=%d) at (%d,%d) life=%dms", c.role, charID, objID, visTemplate, obj.PosX, obj.PosY, obj.LifeMS)
		if obj.LifeMS > 0 && !obj.SkipAutoRemove {
			expireID := objID
			destroy := obj.DestroyOnExpire
			regNPC := obj.RegisterNPC
			time.AfterFunc(time.Duration(obj.LifeMS)*time.Millisecond, func() {
				r := c.roomMgr.GetRoom(room.ID)
				if r == nil {
					return
				}
				if regNPC && r.Battle != nil {
					r.Battle.RemoveNPC(expireID)
				}
				// DestroyOnExpire uses m_delVec so client plays SceneItem remove FX (e.g. sceneItem_si_lvbu02)
				var expFrame []byte
				if destroy {
					expFrame = protocol.EncodeSyncSceneDel([]uint32{expireID})
				} else {
					expFrame = protocol.EncodeSyncSceneExpiredBullet(expireID)
				}
				c.broadcast.SendToAll(r.Members, 0, expFrame)
			})
		}
	}
	// Process MPGain from ActionResult (e.g. Lu Bu passive regen, hit MP recovery)
	if res.MPGain > 0 && room.Battle != nil {
		if newMP, ok := room.Battle.AddMP(charID, res.MPGain); ok {
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneMP([]struct {
				ObjID uint32
				MP    int32
			}{{charID, newMP}}))
		}
	} else if res.MPGain < 0 && room.Battle != nil {
		if newMP, ok := room.Battle.ConsumeMP(charID, -res.MPGain); ok {
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneMP([]struct {
				ObjID uint32
				MP    int32
			}{{charID, newMP}}))
		}
	}
	if len(res.TargetMPs) > 0 && room.Battle != nil {
		var mpUpdates []struct {
			ObjID uint32
			MP    int32
		}
		for _, tm := range res.TargetMPs {
			if tm.TargetID == 0 || tm.Delta == 0 {
				continue
			}
			newMP, ok := room.Battle.AddMP(tm.TargetID, tm.Delta)
			if ok {
				mpUpdates = append(mpUpdates, struct {
					ObjID uint32
					MP    int32
				}{tm.TargetID, newMP})
			}
		}
		if len(mpUpdates) > 0 {
			c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneMP(mpUpdates))
		}
	}
	for _, ev := range res.EraseProjectiles {
		if room.Battle != nil {
			for _, bid := range room.Battle.EraseEnemyProjectiles(ev, nowMS) {
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneExpiredBullet(bid))
			}
		}
	}
	if len(res.ExpiredBullets) > 0 {
		if room.Battle != nil {
			room.Battle.RemoveBullets(res.ExpiredBullets)
		}
		c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneExpiredBullets(res.ExpiredBullets))
	}
	for _, msgID := range res.PrivateFrames {
		c.broadcast.SendTo(charID, protocol.BuildFrame(int16(msgID), 0, nil))
	}
	for _, d := range res.Delayed {
		if d.Run == nil && d.RunEx == nil {
			continue
		}
		delay := time.Duration(d.DelayMS) * time.Millisecond
		fn := d.Run
		fnEx := d.RunEx
		time.AfterFunc(delay, func() {
			r := c.roomMgr.GetRoom(room.ID)
			if r == nil {
				return
			}
			if r.Battle != nil && ((!d.RunEvenDead && !r.Battle.IsAlive(charID)) || r.Battle.IsFinished()) {
				return
			}
			var liveCtx *game.DelayedContext
			if fnEx != nil {
				execNow := time.Now().UnixMilli()
				lx, ly := c.roomMgr.GetMemberPosAt(r.ID, charID, execNow)
				var solidWalls []game.WallRect
				var bulletWalls []game.WallRect
				var dashWalls []game.WallRect
				var dynamicWater []game.WallRect
				var bounds game.ArenaBounds
				var controlled bool
				var cdr float64
				var liveMP, liveHP, liveMaxHP int32
				var liveHasMP bool
				var livePhysAtk, liveEnergyAtk float64
				var liveActors []game.ActorPosSnapshot
				var liveNPCs []game.ActorPosSnapshot
				if r.Battle != nil {
					solidWalls = r.Battle.Walls
					bulletWalls, dashWalls = r.Battle.SkillWallsSnapshot(execNow)
					dynamicWater = r.Battle.DynamicWaterWallsSnapshot(execNow)
					bounds = r.Battle.MapBounds
					controlled = r.Battle.HasHardControl(charID, execNow)
					cdr = r.Battle.GetEffectiveCDRPct(charID)
					if st := r.Battle.GetMemberState(charID); st != nil {
						liveHP = st.HP
						liveMaxHP = st.MaxHP
						if st.MaxMP > 0 {
							liveHasMP = true
							liveMP = st.MP
						}
					}
					livePhysAtk = r.Battle.GetEffectivePhysAttack(charID, execNow)
					liveEnergyAtk = r.Battle.GetEffectiveEnergyAttack(charID, execNow)
					liveActors = c.buildActorSnapshots(r, r.Battle, nil)
					liveNPCs = r.Battle.GetNPCSnapshots()
				}
				liveCtx = &game.DelayedContext{
					PosX:          lx,
					PosY:          ly,
					SolidWalls:    solidWalls,
					BulletWalls:   bulletWalls,
					DashWalls:     dashWalls,
					DynamicWater:  dynamicWater,
					Bounds:        bounds,
					Controlled:    controlled,
					Stunned:       r.Battle != nil && r.Battle.HasInterruptCC(charID, execNow),
					SelfExiled:    r.Battle != nil && r.Battle.HasActiveEffect(charID, 56, execNow),
					Silenced:      r.Battle != nil && r.Battle.IsSilenced(charID, execNow),
					CDRPct:        cdr,
					MP:            liveMP,
					HasMP:         liveHasMP,
					HP:            liveHP,
					MaxHP:         liveMaxHP,
					PhysAttack:    livePhysAtk,
					EnergyAttack:  liveEnergyAtk,
					Actors:        liveActors,
					NPCs:          liveNPCs,
					IsTargetAlive: func(tid uint32) bool { return r.Battle == nil || r.Battle.IsAlive(tid) },
					IsTargetInStasis: func(tid uint32) bool {
						return r.Battle != nil && r.Battle.IsInStasis(tid, execNow)
					},
					TargetGen: func(tid uint32) uint32 {
						if r.Battle == nil {
							return 0
						}
						return r.Battle.GetMemberGen(tid)
					},
					CanCastSlot: func(s uint8) bool {
						return r.Battle == nil || r.Battle.CanCastSlot(charID, s, execNow)
					},
					HasBuffFrom: func(tid, buffTpl, cid uint32) bool {
						return r.Battle == nil || r.Battle.HasBuffFromCaster(tid, buffTpl, cid, execNow)
					},
					BuffVersion: func(tid, buffTpl uint32) uint64 {
						if r.Battle == nil {
							return 0
						}
						return r.Battle.BuffVersion(tid, buffTpl)
					},
					HasNamedShield: func(buffTpl uint32) bool {
						return r.Battle == nil || r.Battle.HasNamedShield(charID, buffTpl, execNow)
					},
				}
			}
			if r.Battle != nil {
				r.Battle.BehaviorMu.Lock()
			}
			var delayedRes game.ActionResult
			if fnEx != nil {
				delayedRes = fnEx(liveCtx)
			} else {
				delayedRes = fn()
			}
			if r.Battle != nil {
				r.Battle.BehaviorMu.Unlock()
			}
			c.dispatchActionResult(r, charID, tankID, slotNo, delayedRes)
		})
	}
}

// handleVersion handles message 52 → responds with 903

func (c *WSConn) resolveMemberName(charID uint32) string {
	if game.IsBotID(charID) {
		return game.BotDisplayName(charID)
	}
	if ch := c.store.GetCharacter(charID); ch != nil {
		return ch.Name
	}
	return fmt.Sprintf("Player_%d", charID)
}

func (c *WSConn) buildSceneStatFrame(room *game.Room, bs *game.BattleState) []byte {
	members := c.roomMgr.GetMembers(room.ID)
	entries := make([]protocol.SceneStatEntry, 0, len(members))
	for _, mid := range members {
		st := bs.GetMemberState(mid)
		var entry protocol.SceneStatEntry
		entry.AcctID = mid
		entry.BattleLevel = 1
		if st != nil {
			entry.Deaths = st.Deaths
			entry.Kills = st.Kills
			entry.TotalKills = st.Kills
			entry.Assists = st.Assists
			entry.DamageOut = st.DamageOut
			entry.DamageIn = st.DamageIn
		}
		entries = append(entries, entry)
	}
	return protocol.EncodeNotifySceneStat(entries)
}

// startBattle transitions all players in a room into the battle arena.
func (c *WSConn) startBattle(room *game.Room) {
	members := c.roomMgr.GetMembers(room.ID)
	log.Printf("[battle] ⚔️ starting battle for room %d (map=%d, %d members: %v)", room.ID, room.MapID, len(members), members)

	// Gather TankBattleInfo for all members
	tanks := make([]*protocol.TankBattleInfo, 0, len(members))
	for idx, mid := range members {
		char := c.store.GetCharacter(mid)
		name := c.resolveMemberName(mid)
		var tankLvl uint8 = 1
		var activeTankID uint32 = 10000019
		if game.IsBotID(mid) {
			activeTankID = game.BotTankID(mid)
			tankLvl = 6
		} else if char != nil {
			name = char.Name
			var activeTank *game.PlayerTank
			for i := range char.Tanks {
				if char.Tanks[i].ExtFlag&2 != 0 {
					activeTank = &char.Tanks[i]
					break
				}
			}
			if activeTank == nil && len(char.Tanks) > 0 {
				activeTank = &char.Tanks[0]
			}
			var stthLvl uint8
			if activeTank != nil {
				tankLvl = activeTank.TankLevel
				stthLvl = activeTank.StthLevel
				activeTankID = activeTank.TankID
			}
			_ = stthLvl
		}

		var stthLvlBattle uint8
		if char := c.store.GetCharacter(mid); char != nil {
			for i := range char.Tanks {
				if char.Tanks[i].TankID == activeTankID {
					stthLvlBattle = char.Tanks[i].StthLevel
					break
				}
			}
		}
		tankCfg := game.GetTankConfigWithUpgrade(activeTankID, tankLvl, stthLvlBattle)
		var build game.BattleBuildBonus
		if game.IsBotID(mid) {
			build = game.ComputeBotBuild(activeTankID, game.PickBotSkinExternalID(mid, activeTankID))
		} else {
			build = game.ComputePlayerBuildForMode(c.store, c.crystalMgr, c.talentMgr, mid, activeTankID, game.IsPveRoom(room))
		}
		finalHP := int32(float64(tankCfg.HP+build.FlatHP) * (1.0 + build.PctHP))
		if finalHP < 100 {
			finalHP = tankCfg.HP
		}
		finalMP := tankCfg.MP + build.FlatMP
		if finalMP < 0 {
			finalMP = tankCfg.MP
		}
		pace := game.GetGamePace()
		finalMoveSpeed := pace.ScaleMoveSpeed(int16(float64(tankCfg.MoveSpeed) * (1.0 + build.PctMoveSpeed)))
		finalFireRate := tankCfg.FireRateMS
		if build.PctFireRate > 0 && finalFireRate > 150 {
			finalFireRate = int16(float64(finalFireRate) / (1.0 + build.PctFireRate))
			if finalFireRate < 150 {
				finalFireRate = 150
			}
		}
		if finalFireRate > 0 {
			finalFireRate = int16(pace.ScaleFireRateMS(uint32(finalFireRate)))
		}
		tankSkills := tankCfg.SkillArray()
		c.roomMgr.SetMemberTank(room.ID, mid, activeTankID)
		c.roomMgr.SetMemberSkills(room.ID, mid, tankSkills)
		beh := c.roomMgr.InitMemberBehavior(room.ID, mid, activeTankID)

		camp := c.roomMgr.GetMemberCamp(room.ID, mid)

		// Get spawn position from map.json chunk tag 3 first, then fallback to static table
		var spawnPt game.Point
		if pts := game.LoadMapCampSpawns(c.roomMgr.StaticDir, room.MapID, camp); len(pts) > 0 {
			spawnPt = pts[idx%len(pts)]
		} else {
			spawnCfg := game.GetMapSpawnConfig(room.MapID)
			spawnPt = spawnCfg.Spawn(camp, idx)
		}
		spawnX, spawnY := spawnPt.X, spawnPt.Y
		c.roomMgr.SetMemberPos(room.ID, mid, spawnX, spawnY)
		beh.OnSpawn(&game.ActorContext{
			RoomID:  room.ID,
			ActorID: mid,
			TankID:  activeTankID,
			Camp:    camp,
			PosX:    spawnX,
			PosY:    spawnY,
			Config:  tankCfg,
		})

		tInfo := &protocol.TankBattleInfo{
			ObjID:       mid, // ObjID matches account_oid so tanks.has(self_id) in Godot client succeeds
			AcctOid:     mid,
			X:           spawnX,
			Y:           spawnY,
			HP:          finalHP,
			MaxHP:       finalHP,
			Star:        1,
			Camp:        camp,
			Name:        name,
			LifeCount:   3,
			BattleExp:   0,
			BattleLevel: 1,
			TankLevel:   tankLvl,
			MP: func() int32 {
				if game.StartsZeroMP(activeTankID) {
					return 0
				}
				return finalMP
			}(),
			MaxMP:            finalMP,
			Shield:           0,
			FireRate:         finalFireRate,
			MoveSpeed:        finalMoveSpeed,
			NormalBullet:     game.TranslateSkinSkill(build.ExternalID, tankCfg.NormalBullet.Template),
			Skills:           translateTankSkills(build.ExternalID, tankSkills),
			ActiveGuildSkill: build.ActiveGuildSkill,
		}
		tanks = append(tanks, tInfo)
	}

	now := uint32(time.Now().Unix())

	// Initialize battle state with HP + timer
	durMS, winTarget, modeType := game.GetMapBattleRule(room.MapID)
	battleState := game.NewBattleState(durMS)
	battleState.MapID = room.MapID
	battleState.ModeType = modeType
	battleState.WinTarget = winTarget
	for _, t := range tanks {
		camp := c.roomMgr.GetMemberCamp(room.ID, t.ObjID)
		battleState.AddMember(t.ObjID, t.HP, camp, 0, t.X, t.Y)
	}
	// Set tankID and spawnIndex for each member in battle state + apply pre-battle build bonuses
	campIndices := map[uint8]int{} // track per-camp index for spawn assignment
	for _, mid := range members {
		tankID := c.roomMgr.GetMemberTank(room.ID, mid)
		camp := c.roomMgr.GetMemberCamp(room.ID, mid)
		if s := battleState.GetMemberState(mid); s != nil {
			s.TankID = tankID
			s.SpawnIndex = campIndices[camp]
		}
		var build game.BattleBuildBonus
		if game.IsBotID(mid) {
			build = game.ComputeBotBuild(tankID, game.PickBotSkinExternalID(mid, tankID))
		} else {
			build = game.ComputePlayerBuildForMode(c.store, c.crystalMgr, c.talentMgr, mid, tankID, game.IsPveRoom(room))
		}
		battleState.ApplyBuildBonus(mid, build)
		if tCfg := game.GetTankConfig(tankID); tCfg != nil && (tCfg.MP+build.FlatMP) > 0 {
			mpTotal := tCfg.MP + build.FlatMP
			initMP := mpTotal
			mpRecover := int32(5)
			mpInterv := int32(1000)
			if tankID == 10000081 || tankID == 10000093 || tankID == 10000085 || tankID == 10000111 || tankID == 10000112 || tankID == 10000113 || tankID == 10000114 || game.StartsZeroMP(tankID) {
				// Sasuke (+2 MP/s), Athena (+10 MP/3s), Tsubasa (hit/catch only), Chu Du (+10 MP/3s), Time Goddess (out-of-combat +10 MP/0.5s), Night Wing (+10 MP/3s), and Optimus (Rage 0 start, -5/600ms decay) manage MP via Behavior.OnTick.
				mpRecover = 0
				mpInterv = 0
			}
			if game.StartsZeroMP(tankID) {
				initMP = 0
			}
			battleState.SetMemberMP(mid, initMP, mpTotal, mpRecover, mpInterv)
		}
		campIndices[camp]++
	}

	// Load destructible map objects (NPCs), capture flags, portals, waves, escort paths & solid walls
	if c.roomMgr.StaticDir != "" {
		battleState.NPCs = game.LoadMapNPCs(c.roomMgr.StaticDir, room.MapID)
		battleState.Flags = game.LoadMapFlags(c.roomMgr.StaticDir, room.MapID)
		mw := game.LoadMapWalls(c.roomMgr.StaticDir, room.MapID)
		battleState.Walls = mw.BulletWalls       // solid only — for bullet collision
		battleState.MoveWalls = mw.MovementWalls // solid + water — for tank movement
		battleState.MapBounds = mw.Bounds        // arena boundaries for skill/dash clamping
		battleState.AirDrops = game.LoadMapAirDrops(c.roomMgr.StaticDir, room.MapID)
		battleState.MapFeat.Portals = game.LoadMapPortals(c.roomMgr.StaticDir, room.MapID)
		battleState.MapFeat.Chunk9 = game.LoadMapChunk9Data(c.roomMgr.StaticDir, room.MapID)
		battleState.MapFeat.Zones = game.LoadMapZones(c.roomMgr.StaticDir, room.MapID)
		waves, escortPts := game.LoadMapWaveRules(c.roomMgr.StaticDir, room.MapID)
		battleState.Mode.WaveRules = waves
		battleState.Mode.EscortPath = escortPts
		battleState.Mode.PveSpawnPts = game.LoadMapCamp2Spawns(c.roomMgr.StaticDir, room.MapID)
		battleState.Mode.PveRules = game.LoadMapPveRules(c.roomMgr.StaticDir, room.MapID)
		if len(escortPts) > 0 {
			battleState.Mode.EscortX = float64(escortPts[0].X)
			battleState.Mode.EscortY = float64(escortPts[0].Y)
		}
	}

	battleState.Mode.IsPve = game.IsPveRoom(room)
	battleState.InitModeAndMapFeatures(time.Now().UnixMilli())
	room.Battle = battleState

	// For each member, send:
	// 1. NotifySelfData (1550) - their tank info
	// 2. NotifyOtherList (1551) - other players' tanks
	// 3. NotifyBattleEnter (1586) - battle start signal (triggers client.battle.started = true)
	statFrame := c.buildSceneStatFrame(room, battleState)
	for _, selfTank := range tanks {
		var others []*protocol.TankBattleInfo
		for _, other := range tanks {
			if other.ObjID != selfTank.ObjID {
				others = append(others, other)
			}
		}

		selfFrame := protocol.EncodeNotifySelfData(selfTank)
		otherFrame := protocol.EncodeNotifyOtherList(others)
		enterFrame := protocol.EncodeNotifyBattleEnter(now, 0)

		c.broadcast.SendTo(selfTank.ObjID, selfFrame)
		c.broadcast.SendTo(selfTank.ObjID, otherFrame)
		c.broadcast.SendTo(selfTank.ObjID, enterFrame)
		c.broadcast.SendTo(selfTank.ObjID, protocol.EncodeNotifyPingGateSvr(uint64(time.Now().UnixMilli()), now))
		c.broadcast.SendTo(selfTank.ObjID, statFrame)
		log.Printf("[battle] sent 1550, 1551, 1586 to player %d (%s, camp=%d)", selfTank.ObjID, selfTank.Name, selfTank.Camp)
	}

	// Apply 3s match-start intro lock + green square & protect_time shield (50353, 336302, 4083, 1)
	for _, bf := range battleState.InitIntroBuffs(3000) {
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyAddBuff(bf.TargetID, bf.TemplateID, bf.InstID, bf.Stacks, bf.TargetID, bf.DurationMS))
	}

	// Send initial dynamic PvP NPCs (Robos, Cows, Barns, Mascots, Totems, BombCarts, Towers), portals (1589), occupy flags (1565) & death round UI (1733/1734/1736)
	for _, npc := range battleState.DynamicMapSpawnNPCs() {
		c.broadcast.SendToAll(members, 0, protocol.EncodeAddNpc(room.ID, npc.ID, npc.Template, npc.X, npc.Y, npc.HP, npc.Camp, npc.MaxHP))
		for _, b := range npc.InitBuffs {
			c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyAddBuff(npc.ID, b, b, 1, npc.ID, 0xFFFFFFFF))
		}
	}
	if portals := battleState.SnapshotPortals(); len(portals) > 0 {
		pw := make([]protocol.PortalWire, len(portals))
		for i, p := range portals {
			pw[i] = protocol.PortalWire{Index: p.Index, State: p.State}
		}
		c.broadcast.SendToAll(members, 0, protocol.EncodeSyncPortalData(pw))
	}
	if flags := battleState.SnapshotFlags(); len(flags) > 0 {
		fw := make([]protocol.OccupyFlagWire, len(flags))
		for i, f := range flags {
			fw[i] = protocol.OccupyFlagWire{Index: f.Index, Camp: f.Camp, Locked: f.Locked, Progress: f.Progress}
		}
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyOccupyState(fw))
	}
	if battleState.ModeType == 4 {
		var a1, a2 uint32
		for _, mid := range members {
			if st := battleState.GetMemberState(mid); st != nil && st.Alive {
				if st.Camp == 1 {
					a1++
				} else if st.Camp == 2 {
					a2++
				}
			}
		}
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyCampWinRound(0, 0))
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyDeadModeAliveCnt(a1, a2))
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyNewRoundStart(uint32(battleState.IntroUntil/1000), 1, room.ID))
	}

	// Dispatch initial OnSpawnResult hooks (e.g. spawn shields, passive buffs, stack charges) now that room.Battle exists
	spawnActors := c.buildActorSnapshots(room, battleState, nil)
	for _, mid := range members {
		tankID := c.roomMgr.GetMemberTank(room.ID, mid)
		beh := c.roomMgr.GetMemberBehavior(room.ID, mid, tankID)
		if sb, ok := beh.(game.SpawnResultBehavior); ok {
			sx, sy := c.roomMgr.GetMemberPos(room.ID, mid)
			spCtx := &game.ActorContext{
				RoomID:  room.ID,
				ActorID: mid,
				TankID:  tankID,
				Camp:    c.roomMgr.GetMemberCamp(room.ID, mid),
				PosX:    sx,
				PosY:    sy,
				Config:  game.GetTankConfig(tankID),
				Walls:   battleState.MoveWalls,
				Bounds:  battleState.MapBounds,
				Actors:  spawnActors,
			}
			spNow := time.Now().UnixMilli()
			if st := battleState.GetMemberState(mid); st != nil {
				spCtx.HP = st.HP
				spCtx.MaxHP = st.MaxHP
				if st.MaxMP > 0 {
					spCtx.MP = st.MP
					spCtx.HasMP = true
				}
			}
			spCtx.PhysAttack = battleState.GetEffectivePhysAttack(mid, spNow)
			battleState.BehaviorMu.Lock()
			spRes := sb.OnSpawnResult(spCtx)
			battleState.BehaviorMu.Unlock()
			if spRes.HasEffects() {
				c.dispatchActionResult(room, mid, tankID, dispatchNonSkillSlot, spRes)
			}
		}
	}

	// Start battle tick loop
	go c.battleTickLoop(room)
}

// sendRejoinBattleSnapshot sends the live battle snapshot (1550, 1551, 1586, NPCs, buffs, timers)
// once the reconnecting player finishes loading assets on the battle_loading screen (msg 605 loaded=100).
func (c *WSConn) sendRejoinBattleSnapshot(room *game.Room, charID uint32) {
	if room == nil || room.Battle == nil || room.Battle.IsFinished() {
		return
	}
	c.roomID = room.ID

	members := c.roomMgr.GetMembers(room.ID)
	var selfTank *protocol.TankBattleInfo
	var others []*protocol.TankBattleInfo

	for _, mid := range members {
		tankID := c.roomMgr.GetMemberTank(room.ID, mid)
		if tankID == 0 {
			tankID = 10000001
		}
		tankCfg := game.GetTankConfig(tankID)
		camp := c.roomMgr.GetMemberCamp(room.ID, mid)
		name := c.resolveMemberName(mid)
		var tankLvl uint8 = 1
		if ch := c.store.GetCharacter(mid); ch != nil {
			name = ch.Name
			for _, t := range ch.Tanks {
				if t.TankID == tankID {
					tankLvl = t.TankLevel
					break
				}
			}
		}
		hp := tankCfg.HP
		maxHP := tankCfg.HP
		mp := tankCfg.MP
		maxMP := tankCfg.MP
		var shield int32
		if ms := room.Battle.GetMemberState(mid); ms != nil {
			hp = ms.HP
			shield = ms.Shield
			if ms.MaxHP > 0 {
				maxHP = ms.MaxHP
			}
			if ms.MaxMP > 0 {
				mp = ms.MP
				maxMP = ms.MaxMP
			}
		}
		posX, posY := c.roomMgr.GetMemberPos(room.ID, mid)
		if posX == 0 && posY == 0 {
			posX, posY = 300, 300
		}
		tankSkills := c.roomMgr.GetMemberSkills(room.ID, mid)
		extID := c.memberExternalID(room, mid)
		guildSkillID, _ := room.Battle.GetActiveGuildSkill(mid)
		tInfo := &protocol.TankBattleInfo{
			ObjID:            mid,
			AcctOid:          mid,
			X:                posX,
			Y:                posY,
			HP:               hp,
			MaxHP:            maxHP,
			Star:             1,
			Camp:             camp,
			Name:             name,
			LifeCount:        3,
			BattleLevel:      1,
			TankLevel:        tankLvl,
			MP:               mp,
			MaxMP:            maxMP,
			Shield:           shield,
			FireRate:         int16(game.GetGamePace().ScaleFireRateMS(uint32(tankCfg.FireRateMS))),
			MoveSpeed:        game.GetGamePace().ScaleMoveSpeed(tankCfg.MoveSpeed),
			NormalBullet:     game.TranslateSkinSkill(extID, tankCfg.NormalBullet.Template),
			Skills:           translateTankSkills(extID, tankSkills),
			ActiveGuildSkill: guildSkillID,
		}
		if mid == charID {
			selfTank = tInfo
		} else {
			others = append(others, tInfo)
		}
	}

	if selfTank == nil {
		return
	}
	_ = c.SendMulti(
		protocol.EncodeNotifySelfData(selfTank),
		protocol.EncodeNotifyOtherList(others),
		protocol.EncodeNotifyBattleEnter(room.Battle.StartUnix(), 0),
		c.buildSceneStatFrame(room, room.Battle),
	)
	scores := room.Battle.GetScores()
	if room.Battle.ModeType == 4 {
		var a1, a2 uint32
		for _, mid := range members {
			if st := room.Battle.GetMemberState(mid); st != nil && st.Alive {
				if st.Camp == 1 {
					a1++
				} else if st.Camp == 2 {
					a2++
				}
			}
		}
		_ = c.Send(protocol.EncodeNotifyCampWinRound(uint32(scores[1]), uint32(scores[2])))
		_ = c.Send(protocol.EncodeNotifyDeadModeAliveCnt(a1, a2))
		_ = c.Send(protocol.EncodeNotifyNewRoundStart(uint32(room.Battle.Mode.RoundStartAt/1000), uint32(max(1, room.Battle.Mode.Round)), room.ID))
	} else if room.Battle.ModeType == 2 {
		_ = c.Send(protocol.EncodeNotifyOccupyScoreInit(uint32(scores[1]), uint32(scores[2])))
	} else if room.Battle.ModeType != 1 && room.MapID != 70 && (scores[1] > 0 || scores[2] > 0) {
		_ = c.Send(protocol.EncodeNotifyCampKillNum(scores[1], scores[2]))
	}
	if portals := room.Battle.SnapshotPortals(); len(portals) > 0 {
		pw := make([]protocol.PortalWire, len(portals))
		for i, p := range portals {
			pw[i] = protocol.PortalWire{Index: p.Index, State: p.State}
		}
		_ = c.Send(protocol.EncodeSyncPortalData(pw))
	}
	for _, npc := range room.Battle.DynamicMapSpawnNPCs() {
		_ = c.Send(protocol.EncodeAddOwnedNpc(room.ID, npc.ID, npc.Template, npc.X, npc.Y, npc.HP, npc.Camp, npc.MaxHP, npc.OwnerID))
		for _, b := range npc.InitBuffs {
			_ = c.Send(protocol.EncodeNotifyAddBuff(npc.ID, b, b, 1, npc.ID, 0xFFFFFFFF))
		}
	}
	nowMS := time.Now().UnixMilli()

	// Sync active buffs (1558) for all players
	for _, mid := range members {
		for _, b := range room.Battle.SnapshotBuffs(mid, nowMS) {
			var remMS uint32
			if b.ExpiresAt > nowMS {
				remMS = uint32(b.ExpiresAt - nowMS)
			}
			casterExt := c.memberExternalID(room, b.CasterID)
			if casterExt == 0 {
				casterExt = c.memberExternalID(room, mid)
			}
			_ = c.Send(protocol.EncodeNotifyAddBuff(mid, game.TranslateSkinBuff(casterExt, b.TemplateID), b.InstID, b.Stacks, b.CasterID, remMS))
		}
	}

	// Sync remaining skill cooldowns (1572) for the rejoining player
	selfExtID := c.memberExternalID(room, charID)
	rawSelfSkills := c.roomMgr.GetMemberSkills(room.ID, charID)
	for slot, endMS := range room.Battle.GetActiveCooldowns(charID, nowMS) {
		var skillID uint32
		if slot >= 1 && int(slot-1) < len(rawSelfSkills) {
			skillID = game.TranslateSkinSkill(selfExtID, rawSelfSkills[slot-1])
		}
		_ = c.Send(protocol.EncodeNotifySkillCooldown(charID, skillID, slot, uint64(endMS)))
	}

	// Sync dead state + remaining respawn countdown (ms) for any tank currently respawning,
	// plus destroyed/damaged MapNPCs (towers, bases, obstacles, repair boxes)
	var hpEntries []struct {
		ObjID uint32
		HP    int32
	}
	var deadNow []struct {
		ObjID uint32
		X, Y  int16
	}
	var respawnFrames [][]byte
	for _, mid := range members {
		if ms := room.Battle.GetMemberState(mid); ms != nil && !ms.Alive {
			px, py := c.roomMgr.GetMemberPos(room.ID, mid)
			if px == 0 && py == 0 {
				px, py = 300, 300
			}
			deadNow = append(deadNow, struct {
				ObjID uint32
				X, Y  int16
			}{mid, px, py})
			if ms.RespawnAt > nowMS {
				respawnFrames = append(respawnFrames, protocol.EncodeNotifyRespawnTimer(mid, int32(ms.RespawnAt-nowMS)))
			}
		}
	}
	for _, npc := range room.Battle.SnapshotNPCs() {
		if !npc.Alive {
			deadNow = append(deadNow, struct {
				ObjID uint32
				X, Y  int16
			}{npc.ID, npc.X, npc.Y})
		} else if npc.HP < npc.MaxHP {
			hpEntries = append(hpEntries, struct {
				ObjID uint32
				HP    int32
			}{npc.ID, npc.HP})
		}
	}
	if len(hpEntries) > 0 || len(deadNow) > 0 {
		_ = c.Send(protocol.EncodeSyncSceneCombatEx(hpEntries, deadNow, nil, nil, nil))
		if len(respawnFrames) > 0 {
			_ = c.SendMulti(respawnFrames...)
		}
	}
	if flags := room.Battle.SnapshotFlags(); len(flags) > 0 {
		wires := make([]protocol.OccupyFlagWire, len(flags))
		for i, f := range flags {
			wires[i] = protocol.OccupyFlagWire{
				Index: f.Index, Camp: f.Camp, Locked: f.Locked, Progress: f.Progress,
			}
		}
		_ = c.Send(protocol.EncodeNotifyOccupyState(wires))
	}
	for _, d := range room.Battle.SnapshotDrops() {
		_ = c.Send(protocol.EncodeAddDrop(room.ID, d.ID, d.Template, d.X, d.Y))
	}
	if ch := c.store.GetCharacter(charID); ch != nil {
		c.broadcast.SendToAll(members, charID, protocol.EncodeSystemTip(fmt.Sprintf("%s đã quay lại trận!", ch.Name)))
	}
	log.Printf("[battle] player %d rejoined ongoing room %d (map=%d)", charID, room.ID, room.MapID)
}

// battleTickLoop runs the game loop at 50ms intervals, processing bullet collisions, HP, deaths, and timer.
func (c *WSConn) battleTickLoop(room *game.Room) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[battle] PANIC in battleTickLoop room %d: %v", room.ID, r)
		}
	}()
	bs := room.Battle
	if bs == nil {
		return
	}
	ticker := time.NewTicker(game.TickIntervalMS * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-bs.StopCh():
			return
		case <-ticker.C:
			c.processTick(room)
		}
	}
}

// processTick processes one game tick.
func (c *WSConn) processTick(room *game.Room) {
	bs := room.Battle
	if bs == nil {
		return
	}

	// Check if battle was force-ended (e.g. forfeit) — send settlement and stop
	if bs.IsFinished() {
		c.sendSettlement(room, bs)
		bs.Stop()
		return
	}

	// Gather live positions (including interpolated mid-dash positions)
	tickNowMS := time.Now().UnixMilli()
	members := c.roomMgr.GetMembers(room.ID)
	positions := make(map[uint32]*game.MemberPos)
	for _, mid := range members {
		x, y := c.roomMgr.GetMemberPosAt(room.ID, mid, tickNowMS)
		positions[mid] = &game.MemberPos{X: x, Y: y}
	}

	// Run tick + Bot AI
	recipients := c.roomMgr.ActiveBattleRecipients(room.ID)
	result := bs.Tick(positions)
	botLockNowMS := time.Now().UnixMilli()
	var lockedBots map[uint32]bool
	for _, mid := range members {
		mTank := c.roomMgr.GetMemberTank(room.ID, mid)
		if mBeh := c.roomMgr.GetMemberBehavior(room.ID, mid, mTank); mBeh != nil {
			if ml, ok := mBeh.(game.MoveLockable); ok && ml.IsMoveLocked(botLockNowMS) {
				if lockedBots == nil {
					lockedBots = make(map[uint32]bool)
				}
				lockedBots[mid] = true
			}
		}
	}
	bs.BotMoveLocked = lockedBots
	botMoves, botFires, botSkills := bs.TickBots(positions, time.Now().UnixMilli(), func() uint32 {
		return c.roomMgr.NextBulletID(room.ID)
	}, func(id uint32, x, y int16) {
		if !lockedBots[id] && !c.roomMgr.HasActiveMotion(room.ID, id, time.Now().UnixMilli()) {
			c.roomMgr.SetMemberPos(room.ID, id, x, y)
		}
	})
	for _, bm := range botMoves {
		c.broadcast.SendToAll(recipients, 0, protocol.EncodeSyncSceneMove(bm.BotID, bm.X, bm.Y, bm.MoveSpeed, bm.Direction, 0))
	}
	for _, bf := range botFires {
		visTpl := game.TranslateSkinSkill(c.memberExternalID(room, bf.BotID), bf.Template)
		c.broadcast.SendToAll(recipients, 0, protocol.EncodeSyncSceneFire(bf.BulletID, bf.BotID, bf.StartX, bf.StartY, bf.DestX, bf.DestY, bf.Speed, visTpl))
	}
	nowMS := time.Now().UnixMilli()
	for _, bsk := range botSkills {
		c.executeActorSkill(room, bsk.BotID, bsk.TankID, bsk.SlotNo, bsk.TargetID, bsk.DestX, bsk.DestY, nowMS)
	}
	c.broadcastTickResult(room, bs, recipients, result)

	// Run custom behavior OnTick for alive members and dead members with lingering zone work
	tickActors := c.buildActorSnapshots(room, bs, positions)
	tickNPCs := bs.GetNPCSnapshotsAt(nowMS)
	_, tickDashWalls := bs.SkillWallsSnapshot(nowMS)
	tickDynWater := bs.DynamicWaterWallsSnapshot(nowMS)
	for _, mid := range members {
		tankID := c.roomMgr.GetMemberTank(room.ID, mid)
		beh := c.roomMgr.GetMemberBehavior(room.ID, mid, tankID)
		if _, isDefault := beh.(*game.DefaultBehavior); isDefault {
			continue
		}
		alive := bs.IsAlive(mid)
		if !alive {
			dt, ok := beh.(game.DeadTickBehavior)
			if !ok || !dt.HasDeadTickWork(nowMS) {
				continue
			}
		}
		tickCfg := bs.GetMemberTankConfig(mid)
		if tickCfg == nil {
			tickCfg = game.GetTankConfig(tankID)
		}
		mx, my := c.roomMgr.GetMemberPosAt(room.ID, mid, nowMS)
		var tickHP, tickMP int32
		if ms := bs.GetMemberState(mid); ms != nil {
			tickHP = ms.HP
			tickMP = ms.MP
		}
		ctx := &game.ActorContext{
			RoomID:         room.ID,
			ActorID:        mid,
			TankID:         tankID,
			Camp:           c.roomMgr.GetMemberCamp(room.ID, mid),
			PosX:           mx,
			PosY:           my,
			Config:         tickCfg,
			Walls:          bs.MoveWalls,
			DashWalls:      tickDashWalls,
			DynamicWater:   tickDynWater,
			Bounds:         bs.MapBounds,
			HP:             tickHP,
			MaxHP:          bs.GetMemberMaxHP(mid),
			MP:             tickMP,
			HasMP:          true,
			AttackerDead:   !alive,
			Controlled:     bs.HasHardControl(mid, nowMS),
			Stunned:        bs.HasInterruptCC(mid, nowMS),
			SelfExiled:     bs.HasActiveEffect(mid, 56, nowMS),
			Silenced:       bs.IsSilenced(mid, nowMS),
			CDRPct:         bs.GetEffectiveCDRPct(mid),
			FireIntervalMS: bs.GetEffectiveFireIntervalMS(mid, nowMS),
			PhysAttack:     bs.GetEffectivePhysAttack(mid, nowMS),
			EnergyAttack:   bs.GetEffectiveEnergyAttack(mid, nowMS),
			HasBuffFrom: func(tid, bid, cid uint32) bool {
				return bs.HasBuffFromCaster(tid, bid, cid, nowMS)
			},
			BuffVersion: func(tid, bid uint32) uint64 {
				return bs.BuffVersion(tid, bid)
			},
			TargetGen: func(tid uint32) uint32 {
				return bs.GetMemberGen(tid)
			},
			IsTargetAlive: func(tid uint32) bool {
				return bs.IsAlive(tid)
			},
			IsTargetInStasis: func(tid uint32) bool {
				return bs.IsInStasis(tid, nowMS)
			},
			CanCastSlot: func(s uint8) bool {
				return bs.CanCastSlot(mid, s, nowMS)
			},
			Actors: tickActors,
			NPCs:   tickNPCs,
		}
		if _, ex, ey, ok := ctx.NearestEnemy(mx, my, 0); ok {
			ctx.TargetX = ex
			ctx.TargetY = ey
		}
		bs.BehaviorMu.Lock()
		tickRes := beh.OnTick(ctx, nowMS)
		bs.BehaviorMu.Unlock()
		if tickRes.HasEffects() {
			c.dispatchActionResult(room, mid, tankID, dispatchNonSkillSlot, tickRes)
		}
	}
}

// broadcastTickResult broadcasts HP/shield/delta/death/respawn/score events and handles game over.
func (c *WSConn) broadcastTickResult(room *game.Room, bs *game.BattleState, members []uint32, result game.TickResult) {
	for _, bsEv := range result.BulletSteers {
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyBulletSteer(bsEv.BulletID, bsEv.StartX, bsEv.StartY, bsEv.DestX, bsEv.DestY))
	}
	if len(result.HpChanges) > 0 || len(result.Deaths) > 0 || len(result.BlownBullets) > 0 || len(result.ExpiredIDs) > 0 || len(result.Respawns) > 0 || len(result.NPCDamages) > 0 || len(result.ShieldChanges) > 0 {
		// Build combined 1564 packet
		hpEntries := make([]struct {
			ObjID uint32
			HP    int32
		}, len(result.HpChanges))
		for i, hp := range result.HpChanges {
			hpEntries[i] = struct {
				ObjID uint32
				HP    int32
			}{hp.ObjID, hp.HP}
		}
		deathEntries := make([]struct {
			ObjID uint32
			X, Y  int16
		}, 0, len(result.Deaths)+len(result.NPCDamages))
		for _, d := range result.Deaths {
			deathEntries = append(deathEntries, struct {
				ObjID uint32
				X, Y  int16
			}{d.VictimID, d.X, d.Y})
		}
		// Add destroyed NPC deaths
		for _, nd := range result.NPCDamages {
			if nd.Dead {
				deathEntries = append(deathEntries, struct {
					ObjID uint32
					X, Y  int16
				}{nd.NpcID, nd.X, nd.Y})
			}
		}
		blownIDs := make([]uint32, len(result.BlownBullets))
		for i, b := range result.BlownBullets {
			blownIDs[i] = b.BulletID
		}
		shieldEntries := make([]struct {
			ObjID  uint32
			Shield int32
		}, len(result.ShieldChanges))
		for i, s := range result.ShieldChanges {
			shieldEntries[i] = struct {
				ObjID  uint32
				Shield int32
			}{s.ObjID, s.Shield}
		}

		combatFrame := protocol.EncodeSyncSceneCombatEx(hpEntries, deathEntries, blownIDs, result.ExpiredIDs, shieldEntries)
		c.broadcast.SendToAll(members, 0, combatFrame)

		// Send damage/heal fly text (msg 1605)
		if len(result.HpDeltas) > 0 {
			deltas := make([]protocol.HpDelta, len(result.HpDeltas))
			for i, d := range result.HpDeltas {
				var fury uint8
				if d.Crit && d.Delta < 0 {
					fury = 1
				}
				deltas[i] = protocol.HpDelta{
					ObjID:    d.ObjID,
					Delta:    d.Delta,
					Fury:     fury,
					CasterID: d.CasterID,
				}
			}
			hpChangeFrame := protocol.EncodeSyncHpChange(deltas)
			c.broadcast.SendToAll(members, 0, hpChangeFrame)
		}

		// Send kill notifications + respawn timers
		for _, death := range result.Deaths {
			// Look up kill streak info from KillBanners
			var multi, streak, deadStreak uint8
			var fb bool
			for _, kb := range result.KillBanners {
				if kb.KillerID == death.KillerID && kb.VictimID == death.VictimID {
					multi = uint8(kb.MultiKill)
					streak = uint8(kb.Streak)
					deadStreak = uint8(kb.DeadStreak)
					fb = kb.FirstBlood
					break
				}
			}
			killFrame := protocol.EncodeNotifyKillInfo(death.KillerID, death.VictimID, death.SkillTpl, death.X, death.Y, multi, streak, deadStreak, fb, death.AssistIDs)
			c.broadcast.SendToAll(members, 0, killFrame)

			elapsed := bs.GetElapsedMS()
			respawnDelay := game.RespawnDelay(elapsed)
			if death.RespawnDelayMS > 0 {
				respawnDelay = death.RespawnDelayMS
			}
			respawnFrame := protocol.EncodeNotifyRespawnTimer(death.VictimID, int32(respawnDelay))
			c.broadcast.SendToAll(members, 0, respawnFrame)

			log.Printf("[battle] 💀 player %d killed by %d (skill=%d, respawn=%dms)", death.VictimID, death.KillerID, death.SkillTpl, respawnDelay)

			if death.KillerID != 0 && death.KillerID != death.VictimID && bs.IsAlive(death.KillerID) {
				killNowMS := time.Now().UnixMilli()
				kTank := c.roomMgr.GetMemberTank(room.ID, death.KillerID)
				kx, ky := c.roomMgr.GetMemberPosAt(room.ID, death.KillerID, killNowMS)
				vx, vy := death.X, death.Y
				if vx == 0 && vy == 0 {
					vx, vy = c.roomMgr.GetMemberPosAt(room.ID, death.VictimID, killNowMS)
				}
				victimMarked := false
				for _, cid := range death.OniMarkCasters {
					if cid == death.KillerID {
						victimMarked = true
						break
					}
				}
				kBeh := c.roomMgr.GetMemberBehavior(room.ID, death.KillerID, kTank)
				kCtx := &game.ActorContext{
					RoomID:               room.ID,
					ActorID:              death.KillerID,
					TankID:               kTank,
					Camp:                 c.roomMgr.GetMemberCamp(room.ID, death.KillerID),
					PosX:                 kx,
					PosY:                 ky,
					TargetX:              vx,
					TargetY:              vy,
					Config:               game.GetTankConfig(kTank),
					Walls:                bs.MoveWalls,
					Bounds:               bs.MapBounds,
					VictimBuffChecked:    true,
					VictimHasPassiveMark: victimMarked,
					Actors:               c.buildActorSnapshots(room, bs, nil),
				}
				bs.BehaviorMu.Lock()
				kRes := kBeh.OnKill(kCtx, death.VictimID)
				bs.BehaviorMu.Unlock()
				if kRes.HasEffects() {
					c.dispatchActionResult(room, death.KillerID, kTank, dispatchNonSkillSlot, kRes)
				}
			}
			// Notify non-killer mark owners (e.g. Zoro 351112 on assist/teammate/turret kill -> Python on_target_death)
			if len(death.OniMarkCasters) > 0 {
				notified := make(map[uint32]bool)
				for _, cid := range death.OniMarkCasters {
					if cid == 0 || cid == death.KillerID || cid == death.VictimID || notified[cid] || !bs.IsAlive(cid) {
						continue
					}
					notified[cid] = true
					oTank := c.roomMgr.GetMemberTank(room.ID, cid)
					killNowMS := time.Now().UnixMilli()
					ox, oy := c.roomMgr.GetMemberPosAt(room.ID, cid, killNowMS)
					vx, vy := death.X, death.Y
					if vx == 0 && vy == 0 {
						vx, vy = c.roomMgr.GetMemberPosAt(room.ID, death.VictimID, killNowMS)
					}
					oBeh := c.roomMgr.GetMemberBehavior(room.ID, cid, oTank)
					oCtx := &game.ActorContext{
						RoomID:               room.ID,
						ActorID:              cid,
						TankID:               oTank,
						Camp:                 c.roomMgr.GetMemberCamp(room.ID, cid),
						PosX:                 ox,
						PosY:                 oy,
						TargetX:              vx,
						TargetY:              vy,
						Config:               game.GetTankConfig(oTank),
						Walls:                bs.MoveWalls,
						Bounds:               bs.MapBounds,
						VictimBuffChecked:    true,
						VictimHasPassiveMark: true,
						Actors:               c.buildActorSnapshots(room, bs, nil),
					}
					bs.BehaviorMu.Lock()
					oRes := oBeh.OnKill(oCtx, death.VictimID)
					bs.BehaviorMu.Unlock()
					if oRes.HasEffects() {
						c.dispatchActionResult(room, cid, oTank, dispatchNonSkillSlot, oRes)
					}
				}
			}
			// Notify AssistBehavior owners (e.g. Zhuge +30 MP on enemy player assist within 5s window).
			if len(death.AssistIDs) > 0 {
				assistNowMS := time.Now().UnixMilli()
				for _, aid := range death.AssistIDs {
					if aid == 0 || aid == death.KillerID || aid == death.VictimID || !bs.IsAlive(aid) {
						continue
					}
					aTank := c.roomMgr.GetMemberTank(room.ID, aid)
					aBeh := c.roomMgr.GetMemberBehavior(room.ID, aid, aTank)
					ab, ok := aBeh.(game.AssistBehavior)
					if !ok {
						continue
					}
					ax, ay := c.roomMgr.GetMemberPosAt(room.ID, aid, assistNowMS)
					vx, vy := death.X, death.Y
					if vx == 0 && vy == 0 {
						vx, vy = c.roomMgr.GetMemberPosAt(room.ID, death.VictimID, assistNowMS)
					}
					aCtx := &game.ActorContext{
						RoomID:  room.ID,
						ActorID: aid,
						TankID:  aTank,
						Camp:    c.roomMgr.GetMemberCamp(room.ID, aid),
						PosX:    ax,
						PosY:    ay,
						TargetX: vx,
						TargetY: vy,
						Config:  game.GetTankConfig(aTank),
						Walls:   bs.MoveWalls,
						Bounds:  bs.MapBounds,
						Actors:  c.buildActorSnapshots(room, bs, nil),
					}
					bs.BehaviorMu.Lock()
					aRes := ab.OnAssist(aCtx, death.VictimID)
					bs.BehaviorMu.Unlock()
					if aRes.HasEffects() {
						c.dispatchActionResult(room, aid, aTank, dispatchNonSkillSlot, aRes)
					}
				}
			}
		}

		// Send score & scene stat update after kills (msg 1710 + msg 1561)
		if len(result.Deaths) > 0 || len(result.KillBanners) > 0 {
			c.broadcast.SendToAll(members, 0, c.buildSceneStatFrame(room, bs))
		}
		if (len(result.Deaths) > 0 || result.CampScoreChanged) && bs.ModeType != 1 && bs.ModeType != 2 && bs.ModeType != 4 && bs.MapID != 70 {
			scores := bs.GetScores()
			scoreFrame := protocol.EncodeNotifyCampKillNum(scores[1], scores[2])
			c.broadcast.SendToAll(members, 0, scoreFrame)
		}
		if len(result.PortalSyncs) > 0 {
			pw := make([]protocol.PortalWire, len(result.PortalSyncs))
			for i, p := range result.PortalSyncs {
				pw[i] = protocol.PortalWire{Index: p.Index, State: p.State}
			}
			c.broadcast.SendToAll(members, 0, protocol.EncodeSyncPortalData(pw))
		}
		if result.DeathRoundWin != 0 {
			c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyCampAddWinRound(result.DeathRoundWin))
		}
		if result.DeathAliveCounts != nil {
			c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyDeadModeAliveCnt(result.DeathAliveCounts[0], result.DeathAliveCounts[1]))
		}
		if result.DeathRoundStarted != nil {
			drs := result.DeathRoundStarted
			for _, mid := range members {
				if st := bs.GetMemberState(mid); st != nil {
					c.roomMgr.SetMemberPos(room.ID, mid, st.SpawnX, st.SpawnY)
					tankID := c.roomMgr.GetMemberTank(room.ID, mid)
					beh := c.roomMgr.GetMemberBehavior(room.ID, mid, tankID)
					spCtx := &game.ActorContext{
						RoomID:     room.ID,
						ActorID:    mid,
						TankID:     tankID,
						Camp:       st.Camp,
						PosX:       st.SpawnX,
						PosY:       st.SpawnY,
						HP:         st.HP,
						MaxHP:      st.MaxHP,
						MP:         st.MP,
						HasMP:      st.MaxMP > 0,
						PhysAttack: bs.GetEffectivePhysAttack(mid, time.Now().UnixMilli()),
						Config:     game.GetTankConfig(tankID),
						Walls:      bs.MoveWalls,
						Bounds:     bs.MapBounds,
						RoundReset: true,
					}
					bs.BehaviorMu.Lock()
					beh.OnSpawn(spCtx)
					var spRes game.ActionResult
					if sb, ok := beh.(game.SpawnResultBehavior); ok {
						spRes = sb.OnSpawnResult(spCtx)
					}
					bs.BehaviorMu.Unlock()
					if spRes.HasEffects() {
						c.dispatchActionResult(room, mid, tankID, dispatchNonSkillSlot, spRes)
					}
				}
			}
			c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyCampWinRound(drs.RedWins, drs.BlueWins))
			c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyDeadModeAliveCnt(drs.RedAlive, drs.BlueAlive))
			c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyNewRoundStart(drs.StartSec, uint32(drs.Round), room.ID))
			c.broadcast.SendToAll(members, 0, c.buildSceneStatFrame(room, bs))
		}

		// Send respawn/born notifications
		for _, resp := range result.Respawns {
			// Build full TankBattleInfo for 1552 (client expects m_selfData = TankInfo)
			state := bs.GetMemberState(resp.CharID)
			tankID := c.roomMgr.GetMemberTank(room.ID, resp.CharID)
			camp := c.roomMgr.GetMemberCamp(room.ID, resp.CharID)
			char := c.store.GetCharacter(resp.CharID)
			name := c.resolveMemberName(resp.CharID)
			var tankLvl uint8 = 1
			var stthLvl uint8
			if game.IsBotID(resp.CharID) {
				tankLvl = 6
			} else if char != nil {
				name = char.Name
				for i := range char.Tanks {
					if char.Tanks[i].ExtFlag&2 != 0 {
						tankLvl = char.Tanks[i].TankLevel
						stthLvl = char.Tanks[i].StthLevel
						break
					}
				}
			}
			tankCfg := game.GetTankConfigWithUpgrade(tankID, tankLvl, stthLvl)
			hp := state.MaxHP
			if state != nil {
				hp = state.HP
			}
			bornMP, bornMaxMP := tankCfg.MP, tankCfg.MP
			if state != nil {
				bornMP = state.MP
				if state.MaxMP > 0 {
					bornMaxMP = state.MaxMP
				}
			} else if game.StartsZeroMP(tankID) {
				bornMP = 0
			}
			bornTank := &protocol.TankBattleInfo{
				ObjID:       resp.CharID,
				AcctOid:     resp.CharID,
				X:           resp.X,
				Y:           resp.Y,
				HP:          hp,
				MaxHP:       state.MaxHP,
				Star:        1,
				Camp:        camp,
				Name:        name,
				LifeCount:   3,
				BattleExp:   0,
				BattleLevel: 1,
				TankLevel:   tankLvl,
				MP:          bornMP,
				MaxMP:       bornMaxMP,
				Shield:      0,
			}
			bornFrame := protocol.EncodeNotifyBorn(bornTank)
			c.broadcast.SendToAll(members, 0, bornFrame)
			c.roomMgr.SetMemberPos(room.ID, resp.CharID, resp.X, resp.Y)
			log.Printf("[battle] 🔄 player %d respawned at (%d,%d)", resp.CharID, resp.X, resp.Y)
			beh := c.roomMgr.GetMemberBehavior(room.ID, resp.CharID, tankID)
			spNowMS := time.Now().UnixMilli()
			_, spDashWalls := bs.SkillWallsSnapshot(spNowMS)
			spDynWater := bs.DynamicWaterWallsSnapshot(spNowMS)
			spCtx := &game.ActorContext{
				RoomID:       room.ID,
				ActorID:      resp.CharID,
				TankID:       tankID,
				Camp:         camp,
				PosX:         resp.X,
				PosY:         resp.Y,
				Config:       tankCfg,
				Walls:        bs.MoveWalls,
				DashWalls:    spDashWalls,
				DynamicWater: spDynWater,
				Bounds:       bs.MapBounds,
				CDRPct:       bs.GetEffectiveCDRPct(resp.CharID),
				PhysAttack:   bs.GetEffectivePhysAttack(resp.CharID, spNowMS),
				Actors:       c.buildActorSnapshots(room, bs, nil),
			}
			if state != nil {
				spCtx.HP = state.HP
				spCtx.MaxHP = state.MaxHP
				if state.MaxMP > 0 {
					spCtx.MP = state.MP
					spCtx.HasMP = true
				}
			}
			beh.OnSpawn(spCtx)
			if sb, ok := beh.(game.SpawnResultBehavior); ok {
				bs.BehaviorMu.Lock()
				spRes := sb.OnSpawnResult(spCtx)
				bs.BehaviorMu.Unlock()
				if spRes.HasEffects() {
					c.dispatchActionResult(room, resp.CharID, tankID, dispatchNonSkillSlot, spRes)
				}
			}
		}
	}

	// Send occupy flag snapshot (1565) & flag score ticks (1732)
	if len(result.FlagSnapshot) > 0 {
		wires := make([]protocol.OccupyFlagWire, len(result.FlagSnapshot))
		for i, f := range result.FlagSnapshot {
			wires[i] = protocol.OccupyFlagWire{
				Index:    f.Index,
				Camp:     f.Camp,
				Locked:   f.Locked,
				Progress: f.Progress,
			}
		}
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyOccupyState(wires))
	}
	for _, fs := range result.FlagScores {
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyOccupyScore(fs.Index, fs.Camp, fs.Gain))
	}
	for _, bf := range result.Buffs {
		instID := bf.InstID
		if instID == 0 {
			instID = bf.TemplateID
		}
		var frame []byte
		rawCaster := bf.CasterID
		if bf.Remove {
			frame = protocol.EncodeNotifyRemoveBuff(bf.TargetID, instID)
		} else {
			caster := rawCaster
			if caster == 0 {
				caster = bf.TargetID
			}
			extID := c.memberExternalID(room, caster)
			frame = protocol.EncodeNotifyAddBuff(bf.TargetID, game.TranslateSkinBuff(extID, bf.TemplateID), instID, bf.Stacks, caster, bf.DurationMS)
		}
		c.broadcast.SendToAll(members, 0, frame)
		if !bf.Remove && bf.TemplateID != 0 {
			c.triggerControlBehavior(room, bs, rawCaster, bf, time.Now().UnixMilli())
		}
	}
	for _, ac := range result.AttrChanges {
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyAttrChange(ac.CharID, ac.UpdateType, ac.Value))
	}
	for _, lv := range result.BattleLevelEvents {
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyBattleLevel(lv.ObjID, lv.Level))
	}
	for _, ex := range result.BattleExpEvents {
		c.broadcast.SendToAll([]uint32{ex.CharID}, 0, protocol.EncodeNotifyBattleExp(ex.CurExp, ex.X, ex.Y, ex.Kill))
	}
	moveNowMS := time.Now().UnixMilli()
	for _, mv := range result.Moves {
		if mv.TargetID != 0 {
			if bs.GetMemberState(mv.TargetID) != nil {
				c.applyMemberMove(room.ID, mv.TargetID, mv.DestX, mv.DestY, mv.Speed, mv.MoveType, moveNowMS)
				if mv.MoveType == 5 {
					bs.SnapBotNav(mv.TargetID, mv.DestX, mv.DestY, moveNowMS)
				}
			}
			if mv.UseThrowPacket {
				fromX, fromY := mv.FromX, mv.FromY
				throwDur := mv.ThrowDurationMS
				if throwDur < 50 {
					throwDur = 50
				}
				c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyObjThrow(mv.TargetID, fromX, fromY, mv.DestX, mv.DestY, throwDur, mv.ThrowType))
			} else {
				c.broadcast.SendToAll(members, 0, protocol.EncodeSyncSceneMove(mv.TargetID, mv.DestX, mv.DestY, mv.Speed, 0, mv.MoveType))
				if mv.SendStop && bs.GetMemberState(mv.TargetID) != nil {
					c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyStopMove(room.ID, mv.TargetID, mv.DestX, mv.DestY))
				}
			}
			if bs.GetMemberState(mv.TargetID) != nil && (mv.MoveType == 1 || mv.MoveType == 4) {
				c.triggerDisplacementInterrupt(room, bs, 0, mv.TargetID, moveNowMS)
			}
		}
	}
	for _, sk := range result.NpcSkills {
		c.broadcast.SendToAll(members, 0, protocol.EncodeSyncSceneSkill(sk.CasterID, sk.TargetID, sk.Template, sk.StartX, sk.StartY, sk.DestX, sk.DestY, 0))
	}
	for _, ob := range result.AddedObjects {
		c.broadcast.SendToAll(members, 0, protocol.EncodeAddObject(room.ID, ob.ObjectID, ob.Template, ob.PosX, ob.PosY, 0, 0))
	}
	if len(result.MpChanges) > 0 {
		mpWires := make([]struct {
			ObjID uint32
			MP    int32
		}, len(result.MpChanges))
		for i, mc := range result.MpChanges {
			mpWires[i].ObjID = mc.ObjID
			mpWires[i].MP = mc.MP
		}
		c.broadcast.SendToAll(members, 0, protocol.EncodeSyncSceneMP(mpWires))
	}
	for _, ad := range result.AirDropAlerts {
		c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyAirDropProp(room.ID, ad.DropID, ad.X, ad.Y, 0))
	}
	for _, ad := range result.AddDrops {
		c.broadcast.SendToAll(members, 0, protocol.EncodeAddDrop(room.ID, ad.DropID, ad.TemplateID, ad.X, ad.Y))
	}
	for _, npc := range result.AddedNPCs {
		c.broadcast.SendToAll(members, 0, protocol.EncodeAddNpc(room.ID, npc.ID, npc.Template, npc.X, npc.Y, npc.HP, npc.Camp, npc.MaxHP))
		for _, b := range npc.InitBuffs {
			c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyAddBuff(npc.ID, b, b, 1, npc.ID, 0xFFFFFFFF))
		}
	}
	if len(result.RemovedObjects) > 0 {
		c.broadcast.SendToAll(members, 0, protocol.EncodeSyncSceneDel(result.RemovedObjects))
	}
	for _, tf := range result.TurretFires {
		visTpl := game.TranslateSkinSkill(c.memberExternalID(room, tf.ShooterID), tf.Template)
		c.broadcast.SendToAll(members, 0, protocol.EncodeSyncSceneFire(tf.BulletID, tf.ShooterID, tf.StartX, tf.StartY, tf.DestX, tf.DestY, tf.Speed, visTpl))
	}
	var hookActors []game.ActorPosSnapshot
	if len(result.TakeDamages) > 0 || len(result.BulletHits) > 0 {
		hookActors = c.buildActorSnapshots(room, bs, nil)
	}
	killedViaTD := make(map[uint32]bool)
	for _, td := range result.TakeDamages {
		if td.Killed {
			killedViaTD[td.TargetID] = true
		}
		tdNowMS := time.Now().UnixMilli()
		tankID := c.roomMgr.GetMemberTank(room.ID, td.TargetID)
		tx, ty := c.roomMgr.GetMemberPosAt(room.ID, td.TargetID, tdNowMS)
		ax, ay := c.roomMgr.GetMemberPosAt(room.ID, td.AttackerID, tdNowMS)
		beh := c.roomMgr.GetMemberBehavior(room.ID, td.TargetID, tankID)
		var attackerAtk float64
		if td.AttackerID != 0 {
			atkTank := c.roomMgr.GetMemberTank(room.ID, td.AttackerID)
			if atkCfg := game.GetTankConfig(atkTank); atkCfg != nil {
				attackerAtk = atkCfg.Combat.Attack
			}
		}
		_, tdDashWalls := bs.SkillWallsSnapshot(tdNowMS)
		tdDynWater := bs.DynamicWaterWallsSnapshot(tdNowMS)
		ctx := &game.ActorContext{
			RoomID:       room.ID,
			ActorID:      td.TargetID,
			TankID:       tankID,
			Camp:         c.roomMgr.GetMemberCamp(room.ID, td.TargetID),
			PosX:         tx,
			PosY:         ty,
			TargetX:      ax,
			TargetY:      ay,
			Config:       game.GetTankConfig(tankID),
			Walls:        bs.MoveWalls,
			DashWalls:    tdDashWalls,
			DynamicWater: tdDynWater,
			Bounds:       bs.MapBounds,
			MaxHP:        bs.GetMemberMaxHP(td.TargetID),
			HP: func() int32 {
				if ms := bs.GetMemberState(td.TargetID); ms != nil {
					return ms.HP
				}
				return 0
			}(),
			CDRPct:          bs.GetEffectiveCDRPct(td.TargetID),
			PhysAttack:      bs.GetEffectivePhysAttack(td.TargetID, tdNowMS),
			EnergyAttack:    bs.GetEffectiveEnergyAttack(td.TargetID, time.Now().UnixMilli()),
			DamageSchool:    td.School,
			DamageReflected: td.Reflected,
			AttackerAttack:  attackerAtk,
			ShieldBroken:    td.ShieldBroken,
			BrokenShieldIDs: td.BrokenShieldIDs,
			Rescued:         td.Rescued,
			Killed:          td.Killed,
			Controlled:      bs.HasHardControl(td.TargetID, time.Now().UnixMilli()),
			Stunned:         bs.HasInterruptCC(td.TargetID, time.Now().UnixMilli()),
			SelfExiled:      bs.HasActiveEffect(td.TargetID, 56, time.Now().UnixMilli()),
			Silenced:        bs.IsSilenced(td.TargetID, time.Now().UnixMilli()),
			HPLoss:          td.HPLoss,
			HasHPLoss:       true,
			AttackerDead:    td.AttackerID != 0 && !bs.IsAlive(td.AttackerID),
			HasBuffFrom: func(tid, bid, cid uint32) bool {
				return bs.HasBuffFromCaster(tid, bid, cid, time.Now().UnixMilli())
			},
			Actors: hookActors,
		}
		bs.BehaviorMu.Lock()
		res := beh.OnTakeDamage(ctx, td.AttackerID, td.Damage, td.IsSkill)
		bs.BehaviorMu.Unlock()
		if res.HasEffects() {
			c.dispatchActionResult(room, td.TargetID, tankID, dispatchNonSkillSlot, res)
		}
		if !td.Killed && bs.IsAlive(td.TargetID) {
			victimCamp := c.roomMgr.GetMemberCamp(room.ID, td.TargetID)
			var allyActors []game.ActorPosSnapshot
			for _, mid := range members {
				if mid == td.TargetID || !bs.IsAlive(mid) || c.roomMgr.GetMemberCamp(room.ID, mid) != victimCamp {
					continue
				}
				aTank := c.roomMgr.GetMemberTank(room.ID, mid)
				aBeh := c.roomMgr.GetMemberBehavior(room.ID, mid, aTank)
				ab, ok := aBeh.(game.AllyTakeDamageBehavior)
				if !ok {
					continue
				}
				if allyActors == nil {
					allyActors = c.buildActorSnapshots(room, bs, nil)
				}
				mx, my := c.roomMgr.GetMemberPosAt(room.ID, mid, tdNowMS)
				var aHP, aMaxHP int32
				if ams := bs.GetMemberState(mid); ams != nil {
					aHP, aMaxHP = ams.HP, ams.MaxHP
				}
				aCfg := bs.GetMemberTankConfig(mid)
				if aCfg == nil {
					aCfg = game.GetTankConfig(aTank)
				}
				aCtx := &game.ActorContext{
					RoomID:       room.ID,
					ActorID:      mid,
					TankID:       aTank,
					Camp:         victimCamp,
					PosX:         mx,
					PosY:         my,
					Config:       aCfg,
					Walls:        bs.MoveWalls,
					DashWalls:    tdDashWalls,
					DynamicWater: tdDynWater,
					Bounds:       bs.MapBounds,
					HP:           aHP,
					MaxHP:        aMaxHP,
					CDRPct:       bs.GetEffectiveCDRPct(mid),
					PhysAttack:   bs.GetEffectivePhysAttack(mid, tdNowMS),
					EnergyAttack: bs.GetEffectiveEnergyAttack(mid, tdNowMS),
					HasBuffFrom: func(tid, bid, cid uint32) bool {
						return bs.HasBuffFromCaster(tid, bid, cid, tdNowMS)
					},
					BuffVersion: func(tid, bid uint32) uint64 {
						return bs.BuffVersion(tid, bid)
					},
					IsTargetAlive: func(tid uint32) bool {
						return bs.IsAlive(tid)
					},
					TargetGen: func(tid uint32) uint32 {
						return bs.GetMemberGen(tid)
					},
					Actors: allyActors,
				}
				bs.BehaviorMu.Lock()
				aRes := ab.OnAllyTakeDamage(aCtx, td.TargetID, victimCamp, td.Damage, td.Killed)
				bs.BehaviorMu.Unlock()
				if aRes.HasEffects() {
					c.dispatchActionResult(room, mid, aTank, dispatchNonSkillSlot, aRes)
				}
			}
		}
	}
	// Ensure DoT / Rescue-less deaths that emitted Deaths without TakeDamages still notify victim OnTakeDamage(Killed=true).
	for _, death := range result.Deaths {
		if killedViaTD[death.VictimID] {
			continue
		}
		vTank := c.roomMgr.GetMemberTank(room.ID, death.VictimID)
		vNowMS := time.Now().UnixMilli()
		vx, vy := c.roomMgr.GetMemberPosAt(room.ID, death.VictimID, vNowMS)
		_, vDashWalls := bs.SkillWallsSnapshot(vNowMS)
		vDynWater := bs.DynamicWaterWallsSnapshot(vNowMS)
		vBeh := c.roomMgr.GetMemberBehavior(room.ID, death.VictimID, vTank)
		vCtx := &game.ActorContext{
			RoomID:       room.ID,
			ActorID:      death.VictimID,
			TankID:       vTank,
			Camp:         c.roomMgr.GetMemberCamp(room.ID, death.VictimID),
			PosX:         vx,
			PosY:         vy,
			Config:       game.GetTankConfig(vTank),
			Walls:        bs.MoveWalls,
			DashWalls:    vDashWalls,
			DynamicWater: vDynWater,
			Bounds:       bs.MapBounds,
			CDRPct:       bs.GetEffectiveCDRPct(death.VictimID),
			Killed:       true,
		}
		bs.BehaviorMu.Lock()
		vRes := vBeh.OnTakeDamage(vCtx, death.KillerID, 0, false)
		bs.BehaviorMu.Unlock()
		if vRes.HasEffects() {
			c.dispatchActionResult(room, death.VictimID, vTank, dispatchNonSkillSlot, vRes)
		}
	}
	if len(result.Deaths) > 0 {
		tdNowMS := time.Now().UnixMilli()
		tdActors := c.buildActorSnapshots(room, bs, nil)
		_, tdDeathDashWalls := bs.SkillWallsSnapshot(tdNowMS)
		tdDeathDynWater := bs.DynamicWaterWallsSnapshot(tdNowMS)
		for _, death := range result.Deaths {
			for _, mid := range members {
				if mid == death.VictimID {
					continue
				}
				mTank := c.roomMgr.GetMemberTank(room.ID, mid)
				mBeh := c.roomMgr.GetMemberBehavior(room.ID, mid, mTank)
				tdb, ok := mBeh.(game.TargetDeathBehavior)
				if !ok {
					continue
				}
				mx, my := c.roomMgr.GetMemberPosAt(room.ID, mid, tdNowMS)
				var mHP, mMaxHP int32
				if ms := bs.GetMemberState(mid); ms != nil {
					mHP, mMaxHP = ms.HP, ms.MaxHP
				}
				tdCtx := &game.ActorContext{
					RoomID:       room.ID,
					ActorID:      mid,
					TankID:       mTank,
					Camp:         c.roomMgr.GetMemberCamp(room.ID, mid),
					PosX:         mx,
					PosY:         my,
					Config:       game.GetTankConfig(mTank),
					Walls:        bs.MoveWalls,
					DashWalls:    tdDeathDashWalls,
					DynamicWater: tdDeathDynWater,
					Bounds:       bs.MapBounds,
					HP:           mHP,
					MaxHP:        mMaxHP,
					CDRPct:       bs.GetEffectiveCDRPct(mid),
					PhysAttack:   bs.GetEffectivePhysAttack(mid, tdNowMS),
					HasBuffFrom: func(tid, bid, cid uint32) bool {
						return bs.HasBuffFromCaster(tid, bid, cid, tdNowMS)
					},
					IsTargetAlive: func(tid uint32) bool {
						return bs.IsAlive(tid)
					},
					TargetGen: func(tid uint32) uint32 {
						return bs.GetMemberGen(tid)
					},
					Actors: tdActors,
				}
				bs.BehaviorMu.Lock()
				tdRes := tdb.OnTargetDeath(tdCtx, death.VictimID)
				bs.BehaviorMu.Unlock()
				if tdRes.HasEffects() {
					c.dispatchActionResult(room, mid, mTank, dispatchNonSkillSlot, tdRes)
				}
			}
		}
	}
	for _, bh := range result.BulletHits {
		tickNowMS := time.Now().UnixMilli()
		tankID := c.roomMgr.GetMemberTank(room.ID, bh.AttackerID)
		ax, ay := c.roomMgr.GetMemberPosAt(room.ID, bh.AttackerID, tickNowMS)
		beh := c.roomMgr.GetMemberBehavior(room.ID, bh.AttackerID, tankID)
		ctx := &game.ActorContext{
			RoomID:               room.ID,
			ActorID:              bh.AttackerID,
			TankID:               tankID,
			Camp:                 c.roomMgr.GetMemberCamp(room.ID, bh.AttackerID),
			PosX:                 ax,
			PosY:                 ay,
			TargetX:              bh.TargetX,
			TargetY:              bh.TargetY,
			HitX:                 bh.HitX,
			HitY:                 bh.HitY,
			Config:               game.GetTankConfig(tankID),
			Walls:                bs.MoveWalls,
			Bounds:               bs.MapBounds,
			MaxHP:                bs.GetMemberMaxHP(bh.AttackerID),
			CDRPct:               bs.GetEffectiveCDRPct(bh.AttackerID),
			PhysAttack:           bs.GetEffectivePhysAttack(bh.AttackerID, tickNowMS),
			EnergyAttack:         bs.GetEffectiveEnergyAttack(bh.AttackerID, tickNowMS),
			PhysArmor:            bs.GetEffectivePhysArmor(bh.AttackerID, tickNowMS),
			EnergyArmor:          bs.GetEffectiveEnergyArmor(bh.AttackerID, tickNowMS),
			NonTankTarget:        bh.NonTankTarget,
			NonTankMonster:       bh.NonTankMonster,
			ShieldBlocked:        bh.ShieldBlocked,
			HPLoss:               bh.HPLoss,
			TargetPreHP:          bh.PreHP,
			HasHPLoss:            !bh.SkipDirectDamage,
			Controlled:           bs.HasHardControl(bh.AttackerID, tickNowMS),
			AttackerDead:         !bs.IsAlive(bh.AttackerID),
			TargetBuffChecked:    true,
			TargetHasPassiveMark: !bh.NonTankTarget && (bh.TargetHasPassiveMark || bs.HasBuffFromCaster(bh.TargetID, 351112, bh.AttackerID, tickNowMS)),
			PreviewBuffDuration: func(tid, bid, baseMS uint32) uint32 {
				return bs.PreviewBuffDuration(tid, bh.AttackerID, bid, baseMS, tickNowMS)
			},
			HasBuffFrom: func(tid, bid, cid uint32) bool {
				return bs.HasBuffFromCaster(tid, bid, cid, tickNowMS)
			},
			BuffVersion: func(tid, bid uint32) uint64 {
				return bs.BuffVersion(tid, bid)
			},
			IsTargetAlive: func(tid uint32) bool {
				return bs.IsAlive(tid)
			},
			IsTargetInStasis: func(tid uint32) bool {
				return bs.IsInStasis(tid, tickNowMS)
			},
			TargetGen: func(tid uint32) uint32 {
				return bs.GetMemberGen(tid)
			},
			CanCastSlot: func(s uint8) bool {
				return bs.CanCastSlot(bh.AttackerID, s, tickNowMS)
			},
			Actors:       hookActors,
			NPCs:         bs.GetNPCSnapshots(),
			ChainVisited: bh.ChainVisited,
			ChainHop:     bh.ChainHop,
			SourceGen:    bh.OwnerGen,
		}
		bs.BehaviorMu.Lock()
		res := beh.OnBulletHit(ctx, bh.Template, bh.TargetID)
		bs.BehaviorMu.Unlock()
		if res.HasEffects() {
			c.dispatchActionResult(room, bh.AttackerID, tankID, dispatchNonSkillSlot, res)
		}
	}
	for _, pb := range result.ProjectileBlocks {
		tickNowMS := time.Now().UnixMilli()
		tankID := c.roomMgr.GetMemberTank(room.ID, pb.DefenderID)
		dx, dy := c.roomMgr.GetMemberPosAt(room.ID, pb.DefenderID, tickNowMS)
		beh := c.roomMgr.GetMemberBehavior(room.ID, pb.DefenderID, tankID)
		if pbb, ok := beh.(game.ProjectileBlockBehavior); ok {
			pCtx := &game.ActorContext{
				RoomID:         room.ID,
				ActorID:        pb.DefenderID,
				TankID:         tankID,
				Camp:           c.roomMgr.GetMemberCamp(room.ID, pb.DefenderID),
				PosX:           dx,
				PosY:           dy,
				TargetX:        pb.AttackerX,
				TargetY:        pb.AttackerY,
				Config:         game.GetTankConfig(tankID),
				Walls:          bs.MoveWalls,
				Bounds:         bs.MapBounds,
				PhysAttack:     bs.GetEffectivePhysAttack(pb.DefenderID, tickNowMS),
				AttackerAttack: pb.AttackerAttack,
				IsBot:          game.IsBotID(pb.DefenderID),
				Actors:         hookActors,
			}
			bs.BehaviorMu.Lock()
			pRes := pbb.OnProjectileBlocked(pCtx, pb.AttackerID, pb.Reflected)
			bs.BehaviorMu.Unlock()
			if pRes.HasEffects() {
				c.dispatchActionResult(room, pb.DefenderID, tankID, 10, pRes)
			}
		}
	}
	for _, di := range result.DashImpactHits {
		if di.Run == nil && di.RunTarget == nil {
			continue
		}
		tankID := c.roomMgr.GetMemberTank(room.ID, di.OwnerID)
		bs.BehaviorMu.Lock()
		var res game.ActionResult
		if di.RunTarget != nil {
			res = di.RunTarget(di.TargetID, di.ImpactX, di.ImpactY, di.StopX, di.StopY)
		} else {
			res = di.Run(di.ImpactX, di.ImpactY, di.StopX, di.StopY)
		}
		bs.BehaviorMu.Unlock()
		if res.HasEffects() {
			c.dispatchActionResult(room, di.OwnerID, tankID, dispatchNonSkillSlot, res)
		}
	}
	for _, fb := range result.ForcedBasicAttacks {
		if !bs.IsAlive(fb.AttackerID) || !bs.IsAlive(fb.TargetID) {
			continue
		}
		tankID := c.roomMgr.GetMemberTank(room.ID, fb.AttackerID)
		c.executeActorSkillEx(room, fb.AttackerID, tankID, 0, fb.TargetID, fb.DestX, fb.DestY, time.Now().UnixMilli(), true)
	}

	for _, kb := range result.KillBanners {
		kName := c.resolveMemberName(kb.KillerID)
		vName := c.resolveMemberName(kb.VictimID)
		if kb.FirstBlood {
			c.broadcast.SendToAll(members, 0, protocol.EncodeSystemTip(fmt.Sprintf("🩸 Chiến Công Đầu! %s hạ gục %s!", kName, vName)))
		} else if kb.MultiKill >= 2 {
			labels := map[int32]string{2: "Double Kill!", 3: "Triple Kill!", 4: "Quadra Kill!"}
			lbl := labels[kb.MultiKill]
			if lbl == "" {
				lbl = "Penta Kill!"
			}
			c.broadcast.SendToAll(members, 0, protocol.EncodeSystemTip(fmt.Sprintf("🔥 %s — %s", kName, lbl)))
		} else if kb.Streak >= 3 {
			c.broadcast.SendToAll(members, 0, protocol.EncodeSystemTip(fmt.Sprintf("⚡ %s đang bất khả chiến bại (%d mạng liên tiếp)!", kName, kb.Streak)))
		}
	}
	for _, msg := range result.ModeAnnouncements {
		c.broadcast.SendToAll(members, 0, protocol.EncodeSystemTip(msg))
	}

	// Handle game over
	if result.GameOver {
		c.sendSettlement(room, bs)
		bs.Stop()
	}
}

// sendSettlement builds and broadcasts the 1708 settlement packet.
// Uses MarkSettlementSent to prevent double-sending.
func (c *WSConn) sendSettlement(room *game.Room, bs *game.BattleState) {
	if !bs.MarkSettlementSent() {
		return // already sent
	}
	members := c.roomMgr.GetMembers(room.ID)
	winner := bs.GetWinner()
	scores := bs.GetScores()
	elapsed := int32(bs.GetElapsedMS())

	log.Printf("[battle] 🏆 game over! winner=camp%d scores=[%d,%d] elapsed=%dms", winner, scores[1], scores[2], elapsed)

	var players []protocol.SettlementPlayer
	// Also include battle states for members who might have left
	for _, mid := range members {
		state := bs.GetMemberState(mid)
		camp := c.roomMgr.GetMemberCamp(room.ID, mid)
		tankID := c.roomMgr.GetMemberTank(room.ID, mid)
		if state != nil {
			players = append(players, protocol.SettlementPlayer{
				AcctID:  mid,
				Kills:   state.Kills,
				Deaths:  state.Deaths,
				Assists: state.Assists,
				Damage:  state.DamageOut,
				Camp:    camp,
				TankID:  tankID,
			})
		}
	}

	// Compute post-battle honors (Killer, Assister, KDA/MVP, Destroyer, VictoryMvp, DefeatMvp)
	var honors protocol.HonorAwards
	var bestKills, bestKillerDmg, bestAssists, bestAssistDmg, bestDmg int32
	var bestKDA, bestWinScore, bestLoseScore float64 = -1, -1, -1
	for _, sp := range players {
		if sp.Kills > bestKills || (sp.Kills > 0 && sp.Kills == bestKills && sp.Damage > bestKillerDmg) {
			bestKills = sp.Kills
			bestKillerDmg = sp.Damage
			honors.Killer = sp.AcctID
		}
		if sp.Assists > bestAssists || (sp.Assists > 0 && sp.Assists == bestAssists && sp.Damage > bestAssistDmg) {
			bestAssists = sp.Assists
			bestAssistDmg = sp.Damage
			honors.Assister = sp.AcctID
		}
		if sp.Damage > bestDmg {
			bestDmg = sp.Damage
			honors.Destroyer = sp.AcctID
		}
		mvpScore := float64(sp.Kills*3+sp.Assists*2) + float64(sp.Damage)/1000.0 - float64(sp.Deaths)*0.5
		if mvpScore > bestKDA && (sp.Kills > 0 || sp.Assists > 0 || sp.Damage > 0) {
			bestKDA = mvpScore
			honors.KDA = sp.AcctID
		}
		score := float64(sp.Kills*3+sp.Assists*2) + float64(sp.Damage)/1000.0
		if winner != 0 && sp.Camp == winner {
			if score > bestWinScore {
				bestWinScore = score
				honors.VictoryMvp = sp.AcctID
			}
		} else if winner != 0 {
			if score > bestLoseScore {
				bestLoseScore = score
				honors.DefeatMvp = sp.AcctID
			}
		}
	}
	if honors.KDA == 0 {
		honors.KDA = honors.VictoryMvp
	}

	// Custom room (room.Type == 1): no stats, Elo, FightScore, EXP, Silver, honors, or quest progress granted.
	if room.Type == 1 {
		// Record match history for /api/match-history
		histPlayers := make([]game.MatchHistoryItem, 0, len(players))
		histIDs := make([]uint32, 0, len(players))
		for _, sp := range players {
			won := winner != 0 && sp.Camp == winner
			histPlayers = append(histPlayers, game.MatchHistoryItem{
				Win:     won,
				Kills:   int32(sp.Kills),
				Deaths:  int32(sp.Deaths),
				Assists: int32(sp.Assists),
				TankID:  c.roomMgr.GetMemberTank(room.ID, sp.AcctID),
			})
			histIDs = append(histIDs, sp.AcctID)
		}
		modeStr := "pvp"
		if game.IsPveRoom(room) {
			modeStr = "pve"
		} else if room.Type == 9 {
			modeStr = "ladder"
		}
		game.GetGlobalMatchHistory().RecordMatch(modeStr, room.MapID, uint32(elapsed), histPlayers, histIDs)

		settlementFrame := protocol.EncodeNotifySettlement(0, room.MapID, elapsed, room.Type, winner, 0, scores, players, honors)
		c.broadcast.SendToAll(members, 0, settlementFrame)
		log.Printf("[battle] custom room %d finished: skipping stats/quest rewards", room.ID)
		return
	}

	// Compute average Elo per camp for opponent-weighted Elo calculation
	campEloSum := map[uint8]int64{}
	campCount := map[uint8]int64{}
	for _, sp := range players {
		_, pElo := c.store.GetCharStatsSnapshot(sp.AcctID)
		campEloSum[sp.Camp] += int64(pElo)
		campCount[sp.Camp]++
	}
	avgCampElo := func(camp uint8) int32 {
		if campCount[camp] == 0 {
			return game.BaseFightScore
		}
		return int32(campEloSum[camp] / campCount[camp])
	}

	// === Post-battle character/tank stats, EXP, Silver & quest progress update ===
	for i := range players {
		sp := &players[i]
		if game.IsBotID(sp.AcctID) {
			continue
		}
		won := sp.Camp == winner && winner != 0
		var enemyCamp uint8 = 2
		if sp.Camp == 2 {
			enemyCamp = 1
		}
		_, oldElo := c.store.GetCharStatsSnapshot(sp.AcctID)
		c.store.RecordBattleResult(
			sp.AcctID, sp.TankID, room.Type, avgCampElo(enemyCamp), won,
			sp.Kills, sp.Assists,
			honors.Killer == sp.AcctID,
			honors.Assister == sp.AcctID,
			honors.KDA == sp.AcctID,
			honors.Destroyer == sp.AcctID,
			false,
		)
		_, newElo := c.store.GetCharStatsSnapshot(sp.AcctID)
		sp.OldElo = int16(oldElo)
		sp.NewElo = int16(newElo)
		sp.EloSectionID = uint8(game.EloSectionID(newElo))

		// AFK penalty: skip EXP, Silver, Team Merit, and PvP item drops if disconnected > 50% of match duration
		if c.roomMgr.IsAFK(room.ID, sp.AcctID, int64(elapsed)) {
			sp.ExpGained = 0
			sp.SilverGained = 0
			sp.TeamMerit = 0
			log.Printf("[battle] AFK penalty applied to char=%d in room=%d (rewards skipped)", sp.AcctID, room.ID)
			continue
		}

		// Compute character EXP & Silver reward for non-custom matches
		var baseExp, baseSilver int32 = 60, 50
		if won {
			baseExp, baseSilver = 120, 100
		} else if winner == 0 {
			baseExp, baseSilver = 80, 70
		}
		expGain := baseExp + sp.Kills*15 + sp.Assists*8
		expGain = c.store.ApplyBattleExpBonuses(sp.AcctID, expGain)
		silverGain := baseSilver + sp.Kills*10 + sp.Assists*5
		sp.ExpGained = expGain
		sp.SilverGained = silverGain

		newLvl, newExp, leveledUp := c.store.AddCharExp(sp.AcctID, expGain)
		c.store.AddCurrency(sp.AcctID, 0, 0, silverGain)
		c.store.AddTankExp(sp.AcctID, sp.TankID, uint32(expGain/2))

		// Post-battle Guild/Team merit + PvP item drops (1104 opType=7)
		var dropItems []protocol.AwardItem
		var grantRewards []game.GrantedReward
		if ch := c.store.GetCharacter(sp.AcctID); ch != nil {
			if won && (game.IsPveRoom(room) || room.Type == 2) {
				if updated := c.pveMgr.RecordPveClear(sp.AcctID, room.MapID, 3); updated != nil {
					c.broadcast.SendTo(sp.AcctID, protocol.EncodeUpdateCityInfo([]protocol.CityInfoWire{{
						CityID: updated.CityID, Value: updated.Value,
						EvalEasy: updated.EvalEasy, EvalDiff: updated.EvalDiff,
						DiffPass: updated.DiffPass, ResetTime: updated.ResetTime,
					}}))
				}
				if room.Type == 3 { // Team PvE (HERO_ROOM): grant Team Glory + bonus merit
					if g := game.GetGlobalGuildManager().AddTeamGlory(ch.CharUuid, 150); g != nil {
						c.broadcast.SendTo(sp.AcctID, protocol.EncodeNotifyUpdateGuild(g))
					}
				}
			}
			meritAdd := int32(10)
			if won {
				meritAdd = 20
			}
			if gotMerit := game.GetGlobalGuildManager().AddMemberMerit(ch.CharUuid, meritAdd); gotMerit > 0 {
				sp.TeamMerit = int16(gotMerit)
			}

			// Gold (8000005) always drops per non-custom PvP match (+150% if 2320004 Gold card active on win)
			goldCount := int32(5 + rand.Intn(6)) // 5..10
			if won {
				goldCount = int32(15 + rand.Intn(11)) // 15..25
				if c.store.ConsumeGoldDoubleOnWin(sp.AcctID) {
					goldCount = goldCount * 250 / 100
				}
			} else if winner == 0 {
				goldCount = int32(10 + rand.Intn(6)) // 10..15
			}
			dropItems = append(dropItems, protocol.AwardItem{ItemID: 8000005, Count: goldCount})
			grantRewards = append(grantRewards, game.GrantedReward{Kind: "item", ID: 8000005, Quantity: goldCount})

			// Material / PvP box drops capped at 10 matches per day
			if c.store.CanClaimPvpDropToday(sp.AcctID, 10) {
				type pvpDropSpec struct {
					tplID  uint32
					chance int
					minCnt int
					maxCnt int
				}
				pool := []pvpDropSpec{
					{3000001, 45, 2, 5}, // Mảnh Sắt
					{3000051, 40, 2, 5}, // Topaz
					{3000153, 30, 1, 2}, // Đá cường hóa
					{2004328, 20, 1, 1}, // Hộp quà PvP
				}
				if won {
					pool[3].chance = 30
				}
				for _, d := range pool {
					if rand.Intn(100) < d.chance {
						cnt := int32(d.minCnt)
						if d.maxCnt > d.minCnt {
							cnt += int32(rand.Intn(d.maxCnt - d.minCnt + 1))
						}
						dropItems = append(dropItems, protocol.AwardItem{ItemID: d.tplID, Count: cnt})
						grantRewards = append(grantRewards, game.GrantedReward{Kind: "item", ID: d.tplID, Quantity: cnt})
					}
				}
			}

			if len(grantRewards) > 0 {
				for _, f := range c.grantRewardsFrames(sp.AcctID, grantRewards, 0, 0, "", 0, false) {
					c.broadcast.SendTo(sp.AcctID, f)
				}
			}
			c.broadcast.SendTo(sp.AcctID, protocol.EncodeNotifyCharExpUpdate(uint32(newExp), expGain, 1))
			if leveledUp {
				c.broadcast.SendTo(sp.AcctID, protocol.EncodeNotifyAddLevel(sp.AcctID, uint32(newLvl), 1))
			}
			cur := protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}
			c.broadcast.SendTo(sp.AcctID, protocol.EncodeNotifyCharCurrency(&cur))
			if len(dropItems) > 0 {
				awardInfo := &protocol.SettleAwardInfo{
					Groups: []protocol.AwardGroup{{GroupType: 0, Items: dropItems}},
					Exp:    expGain,
				}
				c.broadcast.SendTo(sp.AcctID, protocol.EncodeNotifySettleAward(7, awardInfo, 1, 0))
			}
		}

		var wins uint32
		if won {
			wins = 1
		}
		updated := c.questMgr.UpdateBattleProgress(sp.AcctID,
			uint32(sp.Kills), uint32(sp.Damage), 1, wins,
			int(room.MapID), int(room.Type))
		if len(updated) > 0 {
			for _, q := range updated {
				frame := protocol.EncodeNotifyQuestUpdate(protocol.QuestData{
					QuestID: q.QuestID, State: q.State, Count: q.Count,
					Field3: q.Field3, Field4: q.Field4, Field5: q.Field5, Field6: q.Field6,
				})
				c.broadcast.SendTo(sp.AcctID, frame)
			}
		}
	}

	// Record match history for /api/match-history
	histPlayers := make([]game.MatchHistoryItem, 0, len(players))
	histIDs := make([]uint32, 0, len(players))
	for _, sp := range players {
		won := winner != 0 && sp.Camp == winner
		histPlayers = append(histPlayers, game.MatchHistoryItem{
			Win:     won,
			Kills:   int32(sp.Kills),
			Deaths:  int32(sp.Deaths),
			Assists: int32(sp.Assists),
			TankID:  c.roomMgr.GetMemberTank(room.ID, sp.AcctID),
		})
		histIDs = append(histIDs, sp.AcctID)
	}
	modeStr := "pvp"
	if game.IsPveRoom(room) {
		modeStr = "pve"
	} else if room.Type == 9 {
		modeStr = "ladder"
	}
	game.GetGlobalMatchHistory().RecordMatch(modeStr, room.MapID, uint32(elapsed), histPlayers, histIDs)

	settlementFrame := protocol.EncodeNotifySettlement(0, room.MapID, elapsed, room.Type, winner, 0, scores, players, honors)
	c.broadcast.SendToAll(members, 0, settlementFrame)
}
