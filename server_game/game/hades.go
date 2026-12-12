package game

import (
	"math"
	"sync"
	"time"
)

const (
	hdTankID uint32 = 10000092

	// Ranged skills (Sanctions / Trừng Phạt form)
	hdBasicRanged  uint32 = 367100
	hdSkillERanged uint32 = 367201
	hdSkillSp      uint32 = 367301
	hdSkillRRanged uint32 = 367401

	// Melee skills (Reaper / Thu Hoạch form)
	hdBasicMelee1    uint32 = 367110
	hdBasicMelee2    uint32 = 367130
	hdBasicMelee1Enh uint32 = 367120
	hdBasicMelee2Enh uint32 = 367140
	hdSkillEMelee    uint32 = 367601
	hdSkillRMelee    uint32 = 367501

	// Buffs
	hdBuffRangedSlow  uint32 = 367102 // -30% dmg dealt to Hades (3000ms)
	hdBuffAltNorm     uint32 = 367113 // Melee alternate AA (367130, 2000ms)
	hdBuffMeleeSlow   uint32 = 367120 // -10% MS per stack, max 5 (1500ms)
	hdBuffAltEnh      uint32 = 367124 // Enhanced melee alternate AA (367140, 2000ms)
	hdBuffESlow       uint32 = 367202 // -50% decaying MS (XML/long desc 5000ms)
	hdBuffSpTarget    uint32 = 367301 // 1000ms marker on locked target
	hdBuffSpVanish    uint32 = 367303 // 1000ms untargetable vanish on Hades (EffectType 56)
	hdBuffSpNoFear    uint32 = 367306 // 5000ms marker on locked target
	hdBuffSpRoot      uint32 = 367307 // 1500ms root on locked target
	hdBuffSpFearCharm uint32 = 367308 // Fear/charm push tick (<=300ms)
	hdBuffSpFearHaste uint32 = 367309 // +50% MS while pushed away (<=300ms)
	hdBuffSpSelfUnst  uint32 = 367310 // Self Unstoppable inside 264px domain (<=300ms)
	hdBuffSpLanding   uint32 = 367311 // 450ms landing marker on locked target
	hdBuffSpSelfMove  uint32 = 367313 // Self-move fear state paired with 367308 (<=300ms)
	hdBuffSpLockStun  uint32 = 367321 // Continuous stun when locked target escapes >264px (<=300ms)
	hdBuffMeleeA      uint32 = 367401 // Melee form marker & slot 0 indicator
	hdBuffMeleeVamp   uint32 = 367402 // Melee passive 30% lifesteal icon (handled explicitly on melee AreaHit)
	hdBuffMeleeE      uint32 = 367403 // Melee slot 1 indicator
	hdBuffMeleeR      uint32 = 367404 // Melee slot 10 indicator
	hdBuffSwitchHaste uint32 = 367405 // +100% decaying MS (3000ms)
	hdBuffSwitchDR    uint32 = 367406 // 50% DR (3000ms)
	hdBuffSwitchCCR   uint32 = 367407 // 50% CC duration reduction (3000ms)
	hdBuffRangedR     uint32 = 367501 // Ranged switch 100ms marker
	hdBuffRangedBasic uint32 = 367504 // Ranged form slot 0 indicator
	hdBuffMEEnhAA     uint32 = 367602 // 5000ms 180% lifesteal AA (triggered on HP loss)
	hdBuffMEEnhAS     uint32 = 367603 // 5000ms +150% AS in melee form (triggered on HP loss)

	// Scene objects & Effects
	hdObjSpVanish   uint32 = 367302
	hdObjSpDomain   uint32 = 367312
	hdEffectSpBlast uint32 = 367305

	// Combat constants matching XML / garage.json / hades_actions.py
	hdRangedBasicRange  int16   = 480
	hdRangedBulletLife  int64   = 700
	hdRangedBulletSpeed int16   = 686 // round(480 * 1000 / 700)
	hdMeleeRange        float64 = 168
	hdMeleeAngle        float64 = 180
	hdMeleeBasicMult    float64 = 1.0 // Effect 367111/367121 fAddVal=1 & XML/garage.json "100% energy damage"
	hdMeleeStructMult   float64 = 0.5 // Effect 367111/367115/367116/367126 nBuildingAmend=50
	hdRangedERange      float64 = 480
	hdRangedEAngle      float64 = 45
	hdRangedEMult       float64 = 1.32
	hdMeleeERadius      float64 = 192
	hdMeleeEMult        float64 = 1.67
	hdEStructMult       float64 = 0.5 // Effect 367201/367601 nBuildingAmend=50
	hdSpRange           float64 = 480
	hdSpRadius          float64 = 264
	hdSpBlastMult       float64 = 2.23
	hdSpDomainMS        int64   = 4000
	hdSkillECD          uint32  = 6000
	hdSkillSpCD         uint32  = 25000
	hdSkillRCD          uint32  = 6000
)

var (
	hdEMarks            = []uint32{367203, 367204, 367205, 367206}
	hdSwitchClearBuffs  = []uint32{367401, 367402, 367403, 367404, 367504, 367113, 367124}
	hdRespawnClearBuffs = []uint32{367401, 367402, 367403, 367404, 367113, 367124, 367602, 367603, 367303}
	hdSwitchSharedBuffs = []uint32{367405, 367406, 367407}
)

func init() {
	RegisterTankBehavior(hdTankID, func() ActorBehavior { return &HadesBehavior{} })
}

// HadesBehavior implements Hades (10000092) dual-form Reaper/Sanctions mechanics,
// independent E cooldown banks, and Space Target-Lock / Vanish / Fear Domain.
type HadesBehavior struct {
	DefaultBehavior
	mu             sync.Mutex
	melee          bool
	eBankEndMS     [2]int64 // 0=ranged, 1=melee independent E end timestamps
	ready          bool
	vanishing      bool
	readyEpoch     uint64 // cancels un-arrived vanish/arrive on death or respawn
	spawnGen       uint64 // tracks respawn generation for Domain self 367310 (domain stays alive 4s across respawn)
	vanishObjID    uint32
	altNormUntilMS int64
	altEnhUntilMS  int64
	enhUntilMS     int64
}

var (
	_ ActorBehavior       = (*HadesBehavior)(nil)
	_ MoveLockable        = (*HadesBehavior)(nil)
	_ SpawnResultBehavior = (*HadesBehavior)(nil)
)

func hdScaledCD(baseCD uint32, cdrPct float64) uint32 {
	if baseCD == 0 || cdrPct <= 0 {
		return baseCD
	}
	scaled := uint32(float64(baseCD) * (1.0 - cdrPct))
	if scaled < 500 {
		scaled = 500
	}
	return scaled
}

func hdRemainingMS(endMS, nowMS int64) uint32 {
	if endMS <= nowMS {
		return 0
	}
	return uint32(endMS - nowMS)
}

func (h *HadesBehavior) bankIdx() int {
	if h.melee {
		return 1
	}
	return 0
}

func (h *HadesBehavior) currentBasicLocked(nowMS int64) uint32 {
	if !h.melee {
		return hdBasicRanged
	}
	enhanced := nowMS < h.enhUntilMS
	if enhanced {
		if nowMS < h.altEnhUntilMS {
			return hdBasicMelee2Enh
		}
		return hdBasicMelee1Enh
	}
	if nowMS < h.altNormUntilMS {
		return hdBasicMelee2
	}
	return hdBasicMelee1
}

func (h *HadesBehavior) currentELocked() uint32 {
	if h.melee {
		return hdSkillEMelee
	}
	return hdSkillERanged
}

func (h *HadesBehavior) currentRLocked() uint32 {
	if h.melee {
		return hdSkillRMelee
	}
	return hdSkillRRanged
}

// IsMoveLocked locks Hades movement during Space 10ms windup and 1000ms vanish (Python _speed = 0).
func (h *HadesBehavior) IsMoveLocked(nowMS int64) bool {
	h.mu.Lock()
	locked := h.ready || h.vanishing
	h.mu.Unlock()
	return locked
}

func (h *HadesBehavior) OnSpawn(ctx *ActorContext) {
	h.mu.Lock()
	h.melee = false
	h.ready = false
	h.vanishing = false
	h.readyEpoch++
	h.spawnGen++
	h.vanishObjID = 0
	h.altNormUntilMS = 0
	h.altEnhUntilMS = 0
	h.enhUntilMS = 0
	h.mu.Unlock()
}

func (h *HadesBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	nowMS := time.Now().UnixMilli()
	var buffs []BuffEvent
	for _, tid := range hdRespawnClearBuffs {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: tid})
	}
	buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: hdBuffRangedBasic, InstID: hdBuffRangedBasic})
	eRem := hdRemainingMS(h.eBankEndMS[0], nowMS)
	swaps := []SlotSwapEvent{
		{SlotNo: 0, SkillID: hdBasicRanged, PreserveCooldown: true},
		{SlotNo: 1, SkillID: hdSkillERanged, CooldownMS: eRem},
		{SlotNo: 2, SkillID: hdSkillSp, PreserveCooldown: true},
		{SlotNo: 10, SkillID: hdSkillRRanged, PreserveCooldown: true},
	}
	return ActionResult{
		Buffs:     buffs,
		SlotSwaps: swaps,
	}
}

func (h *HadesBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	changed := false
	if h.altNormUntilMS > 0 && nowMS >= h.altNormUntilMS {
		h.altNormUntilMS = 0
		changed = true
	}
	if h.altEnhUntilMS > 0 && nowMS >= h.altEnhUntilMS {
		h.altEnhUntilMS = 0
		changed = true
	}
	if h.enhUntilMS > 0 && nowMS >= h.enhUntilMS {
		h.enhUntilMS = 0
		changed = true
	}
	if !changed || !h.melee {
		return ActionResult{}
	}
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: h.currentBasicLocked(nowMS), PreserveCooldown: true},
		},
	}
}

func (h *HadesBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx == nil || template != hdBasicRanged {
		return ActionResult{}
	}
	var res ActionResult
	if !ctx.NonTankTarget && targetID != 0 {
		res.Buffs = []BuffEvent{
			{TargetID: targetID, TemplateID: hdBuffRangedSlow, InstID: hdBuffRangedSlow, DurationMS: 3000},
		}
	}
	if !ctx.AttackerDead {
		res.CooldownPcts = []CooldownPctEvent{
			{SlotNo: 10, SkillID: h.currentRLocked(), Factor: 0.85},
		}
	}
	return res
}

func (h *HadesBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	h.mu.Lock()
	if !h.ready && !h.vanishing {
		h.mu.Unlock()
		return ActionResult{}
	}
	h.ready = false
	h.vanishing = false
	h.readyEpoch++
	vObjID := h.vanishObjID
	h.vanishObjID = 0
	h.mu.Unlock()

	res := ActionResult{
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, InstID: hdBuffSpVanish},
		},
	}
	if vObjID != 0 {
		res.Objects = []ObjectEvent{
			{Remove: true, ObjectKind: 4, ObjectID: vObjID},
		}
	}
	return res
}

func (h *HadesBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil || ctx.SlotOnCD {
		return ActionResult{}
	}
	h.mu.Lock()
	castBlocked := h.ready || h.vanishing
	h.mu.Unlock()
	if castBlocked {
		return ActionResult{}
	}
	nowMS := time.Now().UnixMilli()

	switch slotNo {
	case 0:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		fireCD := uint32(750)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = ctx.FireIntervalMS
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}

		if !h.melee {
			aimX, aimY := ProjectDest(ctx.PosX, ctx.PosY, destX, destY, hdRangedBasicRange)
			return ActionResult{
				Fires: []FireEvent{
					{
						Template:   hdBasicRanged,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      aimX,
						DestY:      aimY,
						Speed:      hdRangedBulletSpeed,
						LifeMS:     hdRangedBulletLife,
						DamageMult: 1.0,
						School:     "energy",
						Basic:      true,
					},
				},
				Cooldowns: []CooldownEvent{
					{SlotNo: 0, SkillID: hdBasicRanged, CooldownMS: fireCD, ExactCooldown: exactFireCD},
				},
			}
		}

		enhanced := nowMS < h.enhUntilMS
		castSkill := h.currentBasicLocked(nowMS)
		lifesteal := 0.30
		if enhanced {
			lifesteal = 1.80
		}

		var buffs []BuffEvent
		altTpl := hdBuffAltNorm
		altActive := nowMS < h.altNormUntilMS
		if enhanced {
			altTpl = hdBuffAltEnh
			altActive = nowMS < h.altEnhUntilMS
		}
		if altActive {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: altTpl})
			if enhanced {
				h.altEnhUntilMS = 0
			} else {
				h.altNormUntilMS = 0
			}
		} else {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: altTpl, InstID: altTpl, DurationMS: 2000})
			if enhanced {
				h.altEnhUntilMS = nowMS + 2000
			} else {
				h.altNormUntilMS = nowMS + 2000
			}
		}
		nextSkill := h.currentBasicLocked(nowMS)

		return ActionResult{
			Skills: []SkillEvent{
				{Template: castSkill, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY},
			},
			AreaHits: []AreaHitEvent{
				{
					Shape:             "cone",
					Template:          castSkill,
					StartX:            ctx.PosX,
					StartY:            ctx.PosY,
					DestX:             destX,
					DestY:             destY,
					Radius:            hdMeleeRange,
					AngleDeg:          hdMeleeAngle,
					ExactCenter:       true,
					School:            "energy",
					DamageMult:        hdMeleeBasicMult,
					StructureDmgMult:  hdMeleeStructMult,
					Basic:             true,
					Lifesteal:         lifesteal,
					NPCLifesteal:      true,
					OnHitBuffs:        []uint32{hdBuffMeleeSlow},
					MarkBuff:          hdEMarks[0],
					MarkRequireCaster: true,
					MarkBonusMult:     1.5,
				},
			},
			Buffs: buffs,
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: nextSkill, PreserveCooldown: true},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 0, SkillID: nextSkill, CooldownMS: fireCD, ExactCooldown: exactFireCD},
			},
		}

	case 1:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		eSkill := h.currentELocked()
		scaledECD := hdScaledCD(hdSkillECD, ctx.CDRPct)
		h.eBankEndMS[h.bankIdx()] = nowMS + int64(scaledECD)

		if !h.melee {
			hitBuffs := make([]uint32, 0, 1+len(hdEMarks))
			hitBuffs = append(hitBuffs, hdBuffESlow)
			hitBuffs = append(hitBuffs, hdEMarks...)
			return ActionResult{
				Skills: []SkillEvent{
					{Template: hdSkillERanged, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY},
				},
				AreaHits: []AreaHitEvent{
					{
						Shape:            "cone",
						Template:         hdSkillERanged,
						StartX:           ctx.PosX,
						StartY:           ctx.PosY,
						DestX:            destX,
						DestY:            destY,
						Radius:           hdRangedERange,
						AngleDeg:         hdRangedEAngle,
						ExactCenter:      true,
						School:           "energy",
						DamageMult:       hdRangedEMult,
						StructureDmgMult: hdEStructMult,
						OnHitBuffs:       hitBuffs,
					},
				},
				Cooldowns: []CooldownEvent{
					{SlotNo: 1, SkillID: eSkill, CooldownMS: hdSkillECD},
				},
			}
		}

		actorID := ctx.ActorID
		return ActionResult{
			Skills: []SkillEvent{
				{Template: hdSkillEMelee, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY},
			},
			AreaHits: []AreaHitEvent{
				{
					Shape:                    "circle",
					Template:                 hdSkillEMelee,
					StartX:                   ctx.PosX,
					StartY:                   ctx.PosY,
					DestX:                    destX,
					DestY:                    destY,
					Radius:                   hdMeleeERadius,
					ExactCenter:              true,
					School:                   "energy",
					DamageMult:               hdMeleeEMult,
					StructureDmgMult:         hdEStructMult,
					RequireHPLossForCallback: true,
					CountNPCHitsInCallback:   true,
					OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
						if hpLossCount <= 0 {
							return ActionResult{}
						}
						tNow := time.Now().UnixMilli()
						h.enhUntilMS = tNow + 5000
						return ActionResult{
							Buffs: []BuffEvent{
								{TargetID: actorID, TemplateID: hdBuffMEEnhAA, InstID: hdBuffMEEnhAA, DurationMS: 5000},
								{TargetID: actorID, TemplateID: hdBuffMEEnhAS, InstID: hdBuffMEEnhAS, DurationMS: 5000},
							},
							SlotSwaps: []SlotSwapEvent{
								{SlotNo: 0, SkillID: h.currentBasicLocked(tNow), PreserveCooldown: true},
							},
						}
					},
				},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 1, SkillID: eSkill, CooldownMS: hdSkillECD},
			},
		}

	case 2:
		targX, targY, validTarget := validateHadesSpaceTarget(ctx, targetID, destX, destY)
		if !validTarget {
			return ActionResult{}
		}
		actorID := ctx.ActorID
		camp := ctx.Camp
		startX, startY := ctx.PosX, ctx.PosY
		castBounds := ctx.Bounds
		castDashWalls := ctx.DashWalls

		h.mu.Lock()
		h.ready = true
		h.vanishing = false
		h.readyEpoch++
		h.vanishObjID = 0
		epoch := h.readyEpoch
		domainGen := h.spawnGen
		h.mu.Unlock()

		vanishRun := func() ActionResult {
			h.mu.Lock()
			if h.readyEpoch != epoch || !h.ready {
				h.mu.Unlock()
				return ActionResult{}
			}
			h.ready = false
			h.vanishing = true
			h.mu.Unlock()
			return ActionResult{
				ImmuneMS: 1000,
				Buffs: []BuffEvent{
					{TargetID: actorID, TemplateID: hdBuffSpVanish, InstID: hdBuffSpVanish, DurationMS: 1000},
				},
				Objects: []ObjectEvent{
					{
						ObjectKind: 4,
						Template:   hdObjSpVanish,
						PosX:       startX,
						PosY:       startY,
						Camp:       camp,
						OwnerID:    actorID,
						LifeMS:     1000,
						OnSpawned: func(objID uint32) {
							h.mu.Lock()
							if h.readyEpoch == epoch && h.vanishing {
								h.vanishObjID = objID
							}
							h.mu.Unlock()
						},
					},
				},
			}
		}

		arriveRun := func(live *DelayedContext) ActionResult {
			h.mu.Lock()
			if h.readyEpoch != epoch || !h.vanishing {
				h.mu.Unlock()
				return ActionResult{}
			}
			h.ready = false
			h.vanishing = false
			h.vanishObjID = 0
			h.mu.Unlock()

			cleanup := ActionResult{
				Buffs: []BuffEvent{
					{Remove: true, TargetID: actorID, InstID: hdBuffSpVanish},
				},
			}

			tx, ty, ok := resolveLiveTargetPos(live, targetID, targX, targY)
			if !ok {
				return cleanup
			}

			dashWalls := castDashWalls
			bounds := castBounds
			if live != nil {
				if len(live.DashWalls) > 0 {
					dashWalls = live.DashWalls
				}
				if live.Bounds.Right > live.Bounds.Left && live.Bounds.Bottom > live.Bounds.Top {
					bounds = live.Bounds
				}
			}
			arrX, arrY := ClearTankLanding(dashWalls, startX, startY, tx, ty, bounds)
			escaped := false
			domainRes := h.buildDomainTick(actorID, camp, targetID, domainGen, arrX, arrY, hdSpDomainMS, true, &escaped, live)

			res := ActionResult{
				Moves: append([]MoveEvent{{DestX: arrX, DestY: arrY, Speed: 0, MoveType: 5}}, domainRes.Moves...),
				Buffs: append([]BuffEvent{
					{Remove: true, TargetID: actorID, InstID: hdBuffSpVanish},
					{TargetID: targetID, TemplateID: hdBuffSpLanding, InstID: hdBuffSpLanding, DurationMS: 450},
				}, domainRes.Buffs...),
				AreaHits: []AreaHitEvent{
					{
						Shape:            "circle",
						Template:         hdEffectSpBlast,
						StartX:           arrX,
						StartY:           arrY,
						DestX:            arrX,
						DestY:            arrY,
						Radius:           hdSpRadius,
						ExactCenter:      true,
						School:           "energy",
						DamageMult:       hdSpBlastMult,
						StructureDmgMult: 1.0,
					},
				},
				Objects: []ObjectEvent{
					{
						ObjectKind:      4,
						Template:        hdObjSpDomain,
						PosX:            arrX,
						PosY:            arrY,
						Camp:            camp,
						OwnerID:         actorID,
						LifeMS:          int(hdSpDomainMS),
						DestroyOnExpire: false,
					},
				},
				Delayed: domainRes.Delayed,
			}
			return res
		}

		return ActionResult{
			Moves: []MoveEvent{
				{DestX: startX, DestY: startY, Speed: 0, MoveType: 5},
			},
			Skills: []SkillEvent{
				{Template: hdSkillSp, TargetID: targetID, StartX: startX, StartY: startY, DestX: targX, DestY: targY},
			},
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: hdBuffSpTarget, InstID: hdBuffSpTarget, DurationMS: 1000},
				{TargetID: targetID, TemplateID: hdBuffSpNoFear, InstID: hdBuffSpNoFear, DurationMS: 5000},
				{TargetID: targetID, TemplateID: hdBuffSpRoot, InstID: hdBuffSpRoot, DurationMS: 1500},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 2, SkillID: hdSkillSp, CooldownMS: hdSkillSpCD},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 10,
					Run:     vanishRun,
					RunEx:   func(live *DelayedContext) ActionResult { return vanishRun() },
				},
				{
					DelayMS: 1010,
					Run:     func() ActionResult { return arriveRun(nil) },
					RunEx:   arriveRun,
				},
			},
		}

	case 10, 3:
		castRSkill := h.currentRLocked()
		h.melee = !h.melee
		newBasic := h.currentBasicLocked(nowMS)
		newE := h.currentELocked()
		newR := h.currentRLocked()
		eRem := hdRemainingMS(h.eBankEndMS[h.bankIdx()], nowMS)
		scaledRCD := hdScaledCD(hdSkillRCD, ctx.CDRPct)

		var buffs []BuffEvent
		for _, tid := range hdSwitchClearBuffs {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: tid})
		}
		if h.melee {
			for _, tid := range []uint32{hdBuffMeleeA, hdBuffMeleeVamp, hdBuffMeleeE, hdBuffMeleeR} {
				buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tid, InstID: tid})
			}
		} else {
			h.altNormUntilMS = 0
			h.altEnhUntilMS = 0
			buffs = append(buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: hdBuffRangedR, InstID: hdBuffRangedR, DurationMS: 100},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: hdBuffRangedBasic, InstID: hdBuffRangedBasic},
			)
		}
		for _, tid := range hdSwitchSharedBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tid, InstID: tid, DurationMS: 3000})
		}

		return ActionResult{
			Skills: []SkillEvent{
				{Template: castRSkill, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY},
			},
			Buffs: buffs,
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: newBasic, PreserveCooldown: true},
				{SlotNo: 1, SkillID: newE, CooldownMS: eRem},
				{SlotNo: 10, SkillID: newR, CooldownMS: scaledRCD},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 10, SkillID: newR, CooldownMS: scaledRCD, ExactCooldown: true},
			},
		}
	}
	return ActionResult{}
}

func validateHadesSpaceTarget(ctx *ActorContext, targetID uint32, destX, destY int16) (int16, int16, bool) {
	if ctx == nil || targetID == 0 {
		return 0, 0, false
	}
	if len(ctx.Actors) > 0 {
		for _, a := range ctx.Actors {
			if a.ID == targetID {
				if !a.Alive || a.ID == ctx.ActorID || a.Camp == ctx.Camp || a.Untargetable {
					return 0, 0, false
				}
				if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > hdSpRange {
					return 0, 0, false
				}
				return a.X, a.Y, true
			}
		}
		return 0, 0, false
	}
	// Unit-test fallback when Actors snapshot is omitted.
	if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(targetID) {
		return 0, 0, false
	}
	tx, ty := ctx.TargetX, ctx.TargetY
	if tx == 0 && ty == 0 {
		tx, ty = destX, destY
	}
	if math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY)) > hdSpRange {
		return 0, 0, false
	}
	return tx, ty, true
}

func resolveLiveTargetPos(live *DelayedContext, targetID uint32, fallbackX, fallbackY int16) (int16, int16, bool) {
	if live != nil && len(live.Actors) > 0 {
		for _, a := range live.Actors {
			if a.ID == targetID {
				if !a.Alive {
					return 0, 0, false
				}
				return a.X, a.Y, true
			}
		}
		return 0, 0, false
	}
	if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
		return 0, 0, false
	}
	return fallbackX, fallbackY, true
}

func (h *HadesBehavior) buildDomainTick(
	actorID uint32,
	camp uint8,
	targetID uint32,
	domainGen uint64,
	domX, domY int16,
	remaining int64,
	initialArrival bool,
	escaped *bool,
	live *DelayedContext,
) ActionResult {
	if remaining <= 0 {
		return ActionResult{}
	}
	h.mu.Lock()
	sameGen := h.spawnGen == domainGen
	h.mu.Unlock()

	dur := remaining
	if dur > 300 {
		dur = 300
	}
	step := remaining
	if step > 250 {
		step = 250
	}

	var res ActionResult
	if live != nil && len(live.Actors) > 0 {
		for _, a := range live.Actors {
			if a.ID == actorID {
				ax, ay := a.X, a.Y
				if initialArrival {
					// On arrival tick 0, Hades blinks to (domX, domY) before MoveEvent is applied to RoomManager.
					ax, ay = domX, domY
				}
				if sameGen && a.Alive && math.Hypot(float64(ax-domX), float64(ay-domY)) <= hdSpRadius {
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID: actorID, TemplateID: hdBuffSpSelfUnst, InstID: hdBuffSpSelfUnst, DurationMS: uint32(dur),
					})
				}
				continue
			}
			if !a.Alive || a.Camp == camp {
				continue
			}
			dist := math.Hypot(float64(a.X-domX), float64(a.Y-domY))
			if a.ID == targetID {
				if dist > hdSpRadius {
					*escaped = true
				}
				if *escaped {
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID: a.ID, TemplateID: hdBuffSpLockStun, InstID: hdBuffSpLockStun, DurationMS: uint32(dur),
					})
				}
				continue
			}
			if dist > hdSpRadius || a.Untargetable || a.CCImmune {
				continue
			}
			for _, tid := range []uint32{hdBuffSpFearCharm, hdBuffSpFearHaste, hdBuffSpSelfMove} {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: a.ID, TemplateID: tid, InstID: tid, DurationMS: uint32(dur),
				})
			}
			moveSpeed := 175.0
			if tCfg := GetTankConfig(a.TankID); tCfg != nil && tCfg.MoveSpeed > 0 {
				moveSpeed = float64(tCfg.MoveSpeed)
			}
			pushSpeed := int16(math.Round(moveSpeed * 1.5))
			dirX, dirY := a.X, a.Y
			if a.X == domX && a.Y == domY {
				dirX = domX + 1
				dirY = domY
			}
			pushTotalDist := int16(math.Round(dist + float64(pushSpeed)*float64(step)/1000.0))
			rawDestX, rawDestY := Aimed(domX, domY, dirX, dirY, pushTotalDist, true)
			destX, destY := ClipTankMotion(live.DashWalls, a.X, a.Y, rawDestX, rawDestY, live.Bounds)
			res.Moves = append(res.Moves, MoveEvent{
				TargetID: a.ID,
				DestX:    destX,
				DestY:    destY,
				Speed:    pushSpeed,
				MoveType: 1,
			})
		}
	} else {
		// Unit-test fallback when live Actors snapshot is absent.
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: actorID, TemplateID: hdBuffSpSelfUnst, InstID: hdBuffSpSelfUnst, DurationMS: uint32(dur),
		})
	}

	nextRem := remaining - step
	if nextRem > 0 {
		nextTick := func(nextLive *DelayedContext) ActionResult {
			return h.buildDomainTick(actorID, camp, targetID, domainGen, domX, domY, nextRem, false, escaped, nextLive)
		}
		res.Delayed = []DelayedAction{
			{
				DelayMS:     int(step),
				RunEvenDead: true,
				Run:         func() ActionResult { return nextTick(nil) },
				RunEx:       nextTick,
			},
		}
	}
	return res
}
