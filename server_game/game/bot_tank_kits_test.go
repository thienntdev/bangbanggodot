package game

import (
	"math"
	"testing"
)

func TestBotTankPoolMatchesAllRegisteredTanks(t *testing.T) {
	if len(botTankPool) != 91 {
		t.Fatalf("expected 91 tanks in botTankPool, got %d", len(botTankPool))
	}
	seen := make(map[uint32]bool, len(botTankPool))
	for _, tid := range botTankPool {
		if seen[tid] {
			t.Fatalf("duplicate tankID %d in botTankPool", tid)
		}
		seen[tid] = true
		beh := NewTankBehavior(tid)
		if _, isDefault := beh.(*DefaultBehavior); isDefault {
			t.Fatalf("expected custom behavior for tank %d, got DefaultBehavior", tid)
		}
	}
	// Verify deterministic hash variety across sequential bot IDs
	picked := make(map[uint32]bool)
	for i := uint32(1); i <= 20; i++ {
		picked[BotTankID(BotIDMin+i)] = true
	}
	if len(picked) < 15 {
		t.Fatalf("expected diverse tank selection across 20 sequential bots, got %d unique", len(picked))
	}
}

func TestBotAll91TanksTickWithoutError(t *testing.T) {
	for _, tid := range botTankPool {
		bs := NewBattleState(60000)
		bs.IntroUntil = 0
		botID := BotIDMin + 1
		enemyID := uint32(100)
		bs.AddMember(botID, 3000, 1, tid, 400, 400)
		bs.SetMemberMP(botID, 200, 200, 5, 1000)
		bs.AddMember(enemyID, 3000, 2, 10000019, 550, 400)
		positions := map[uint32]*MemberPos{
			botID:   {X: 400, Y: 400},
			enemyID: {X: 550, Y: 400},
		}
		_, _, skills := bs.TickBots(positions, bs.StartTime+4000, func() uint32 { return 1 }, nil)
		if len(skills) == 0 {
			t.Fatalf("tank %d bot produced no combat action at 150px range", tid)
		}
		if skills[0].TargetID == 0 {
			t.Fatalf("tank %d bot skill/basic missing TargetID", tid)
		}
	}
}

func TestBotLuBuRecastAndEmpoweredBasic(t *testing.T) {
	bs := NewBattleState(60000)
	bs.IntroUntil = 0
	botID := BotIDMin + 5
	enemyID := uint32(200)
	bs.AddMember(botID, 4000, 1, 10000075, 400, 400)
	bs.SetMemberMP(botID, 100, 100, 5, 1000)
	bs.AddMember(enemyID, 4000, 2, 10000019, 520, 400)
	positions := map[uint32]*MemberPos{
		botID:   {X: 400, Y: 400},
		enemyID: {X: 520, Y: 400},
	}
	now := bs.StartTime + 4000
	bs.mu.Lock()
	// E slot on cooldown, but E2 recast buff (349204) active -> should recast E (slot 1)!
	bs.States[botID].Cooldowns[1] = now + 5000
	bs.applyBuffLocked(BuffEvent{TargetID: botID, TemplateID: 349204, InstID: 349204, DurationMS: 3000}, botID, now)
	bs.mu.Unlock()

	_, _, skills := bs.TickBots(positions, now+50, func() uint32 { return 1 }, nil)
	if len(skills) != 1 || skills[0].SlotNo != 1 || skills[0].TargetID != enemyID {
		t.Fatalf("expected Lu Bu bot to recast E (slot 1) on target %d, got %+v", enemyID, skills)
	}

	// Clear E2 buff, grant empowered basic buff (349111) at long range (400px) -> should weave slot 0
	bs.mu.Lock()
	delete(bs.States[botID].ActiveBuffs, 349204)
	bs.applyBuffLocked(BuffEvent{TargetID: botID, TemplateID: 349111, InstID: 349111, DurationMS: 3000}, botID, now)
	bs.States[botID].Cooldowns[1] = now + 5000
	bs.States[botID].Cooldowns[2] = now + 5000
	bs.States[botID].Cooldowns[10] = now + 5000
	bs.mu.Unlock()
	positions[enemyID] = &MemberPos{X: 800, Y: 400} // 400px away (< 480 empowered range)
	_, _, skills2 := bs.TickBots(positions, now+300, func() uint32 { return 2 }, nil)
	if len(skills2) != 1 || skills2[0].SlotNo != 0 {
		t.Fatalf("expected Lu Bu bot with 349111 to weave empowered basic (slot 0) at 400px, got %+v", skills2)
	}
}

func TestBotRetreatMobilityAimsAwayFromEnemy(t *testing.T) {
	bs := NewBattleState(60000)
	botID := BotIDMin + 7
	bs.AddMember(botID, 5000, 1, 10000075, 500, 500)
	bs.States[botID].HP = 1000 // low HP -> retreat
	positions := map[uint32]*MemberPos{
		botID: {X: 500, Y: 500},
		200:   {X: 650, Y: 500}, // enemy to the right
	}
	dx, dy, ok := botMobilityDest(bs, positions, botID, bs.States[botID], 500, 500, 650, 500, 200, 500, true, 300, false, true)
	if !ok {
		t.Fatalf("expected valid retreat mobility destination")
	}
	if float64(dx) >= 500 || math.Abs(float64(dy)-500) > 50 {
		t.Fatalf("expected retreat dash left (<500), got (%d,%d)", dx, dy)
	}
}

func TestBotStealthHoldSupportAllyHealAndCCRespect(t *testing.T) {
	bs := NewBattleState(60000)
	bs.IntroUntil = 0
	// Chopper heals low-HP ally with targetID
	botID := BotIDMin + 9
	allyID := uint32(50)
	enemyID := uint32(200)
	bs.AddMember(botID, 3000, 1, 10000029, 400, 400)
	bs.SetMemberMP(botID, 200, 200, 5, 1000)
	bs.AddMember(allyID, 3000, 1, 10000019, 500, 400)
	bs.States[allyID].HP = 900 // 30% HP
	bs.AddMember(enemyID, 3000, 2, 10000019, 700, 400)
	positions := map[uint32]*MemberPos{
		botID:   {X: 400, Y: 400},
		allyID:  {X: 500, Y: 400},
		enemyID: {X: 700, Y: 400},
	}
	_, _, skills := bs.TickBots(positions, bs.StartTime+4000, func() uint32 { return 1 }, nil)
	if len(skills) != 1 || skills[0].TargetID != allyID || (skills[0].SlotNo != 1 && skills[0].SlotNo != 2) {
		t.Fatalf("expected Chopper bot to heal low-HP ally %d, got %+v", allyID, skills)
	}

	// Assassin stealth holds fire at long range
	now := bs.StartTime + 5000
	bs.States[botID].TankID = 10000048
	bs.mu.Lock()
	bs.applyBuffLocked(BuffEvent{TargetID: botID, TemplateID: 322201, InstID: 322201, DurationMS: 4000}, botID, now)
	bs.mu.Unlock()
	if !BotHoldStealth(bs, bs.States[botID], GetTankConfig(10000048), 400, false, false, now) {
		t.Fatalf("expected Assassin in stealth at 400px to hold fire")
	}

	// Stunned bot does not emit actions
	bs.mu.Lock()
	bs.applyBuffLocked(BuffEvent{TargetID: botID, TemplateID: 216, InstID: 216, DurationMS: 2000}, enemyID, now)
	bs.mu.Unlock()
	if canCastSlotLocked(bs.States[botID], 1, now+100) || canCastSlotLocked(bs.States[botID], 0, now+100) {
		t.Fatalf("expected stunned bot cannot cast slot 0 or 1")
	}
}
