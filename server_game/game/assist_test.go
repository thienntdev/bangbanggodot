package game

import "testing"

func TestAssistBulletKillWithinWindow(t *testing.T) {
	bs := NewBattleState(60000)
	bs.AddMember(1, 1000, 1, 10000019, 100, 100)  // killer
	bs.AddMember(2, 1000, 1, 10000036, 150, 100)  // assister A
	bs.AddMember(3, 1000, 1, 10000019, 180, 100)  // assister B
	bs.AddMember(4, 1000, 1, 10000019, 200, 100)  // non-contributor teammate
	bs.AddMember(10, 500, 2, 10000019, 300, 100)  // victim (camp 2)

	base := bs.StartTime
	bs.mu.Lock()
	bs.recordAssistDamageLocked(10, 3, 100, base+1000) // B hits at +1s
	bs.recordAssistDamageLocked(10, 2, 80, base+2000)  // A hits at +2s
	bs.recordAssistDamageLocked(10, 1, 50, base+2500)  // killer hits at +2.5s

	var res TickResult
	bs.handlePlayerKillDeathLocked(10, 1, 3001, 300, 100, base+4000, false, &res)
	bs.mu.Unlock()

	if len(res.Deaths) != 1 {
		t.Fatalf("expected 1 death, got %d", len(res.Deaths))
	}
	got := res.Deaths[0].AssistIDs
	if len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("expected sorted assists [2 3], got %v", got)
	}
	if bs.States[1].Assists != 0 {
		t.Fatalf("killer should not get assist, got %d", bs.States[1].Assists)
	}
	if bs.States[2].Assists != 1 || bs.States[3].Assists != 1 {
		t.Fatalf("expected A=1, B=1 assists, got A=%d B=%d", bs.States[2].Assists, bs.States[3].Assists)
	}
	if bs.States[4].Assists != 0 {
		t.Fatalf("non-contributor should have 0 assists, got %d", bs.States[4].Assists)
	}
}

func TestAssistWindowExpiryShieldAndLifeClear(t *testing.T) {
	bs := NewBattleState(60000)
	bs.AddMember(1, 1000, 1, 10000019, 100, 100) // killer
	bs.AddMember(2, 1000, 1, 10000036, 150, 100) // expired hit
	bs.AddMember(3, 1000, 1, 10000019, 180, 100) // shield-only hit (hpLoss == 0)
	bs.AddMember(4, 1000, 1, 10000019, 200, 100) // valid recent hit
	bs.AddMember(10, 500, 2, 10000019, 300, 100) // victim

	base := bs.StartTime
	bs.mu.Lock()
	bs.recordAssistDamageLocked(10, 2, 100, base+1000) // expires after 5000ms
	bs.recordAssistDamageLocked(10, 3, 0, base+5500)   // 0 HP loss (absorbed by shield)
	bs.recordAssistDamageLocked(10, 4, 40, base+4500)  // within 5000ms of +7000

	var res1 TickResult
	bs.handlePlayerKillDeathLocked(10, 1, 3001, 300, 100, base+7000, false, &res1)

	if got := res1.Deaths[0].AssistIDs; len(got) != 1 || got[0] != 4 {
		t.Fatalf("expected only [4] to assist, got %v", got)
	}
	if bs.States[2].Assists != 0 || bs.States[3].Assists != 0 {
		t.Fatalf("expected expired/shield-only players to have 0 assists, got 2=%d 3=%d", bs.States[2].Assists, bs.States[3].Assists)
	}

	// Respawn victim in next life and verify old contributors were cleared
	bs.States[10].Alive = true
	bs.States[10].HP = 500
	var res2 TickResult
	bs.handlePlayerKillDeathLocked(10, 1, 3001, 300, 100, base+8000, false, &res2)
	bs.mu.Unlock()

	if len(res2.Deaths[0].AssistIDs) != 0 {
		t.Fatalf("expected 0 assists after previous death cleared contributors, got %v", res2.Deaths[0].AssistIDs)
	}
	if bs.States[4].Assists != 1 {
		t.Fatalf("expected player 4 assists to stay 1, got %d", bs.States[4].Assists)
	}
}

func TestAssistViaAOEAndDoTKills(t *testing.T) {
	bs := NewBattleState(60000)
	bs.AddMember(1, 1000, 1, 10000019, 100, 100)
	bs.AddMember(2, 1000, 1, 10000036, 150, 100)
	bs.AddMember(10, 100, 2, 10000019, 200, 100)

	positions := map[uint32]*MemberPos{
		1:  {X: 100, Y: 100},
		2:  {X: 150, Y: 100},
		10: {X: 200, Y: 100},
	}

	now := bs.StartTime + 1000
	bs.mu.Lock()
	bs.recordAssistDamageLocked(10, 2, 50, now)
	bs.mu.Unlock()

	// Kill via AOE from player 1
	aoeRes, hitPlayers := bs.ApplyAreaHit(1, 1, AreaHitEvent{
		Shape:      "circle",
		Template:   999001,
		StartX:     200,
		StartY:     100,
		DestX:      200,
		DestY:      100,
		Radius:     50,
		School:     "physical",
		DamageMult: 3.0,
	}, positions, now+500)

	if len(hitPlayers) != 1 || hitPlayers[0] != 10 {
		t.Fatalf("expected AOE to hit player 10, got %v", hitPlayers)
	}
	if len(aoeRes.Deaths) != 1 {
		t.Fatalf("expected AOE to kill player 10, got %d deaths", len(aoeRes.Deaths))
	}
	if got := aoeRes.Deaths[0].AssistIDs; len(got) != 1 || got[0] != 2 {
		t.Fatalf("expected AOE death assist [2], got %v", got)
	}
	if bs.States[2].Assists != 1 {
		t.Fatalf("expected player 2 assists=1, got %d", bs.States[2].Assists)
	}

	// Respawn victim, apply DoT kill from player 2 while player 1 chipped HP
	bs.mu.Lock()
	bs.States[10].Alive = true
	bs.States[10].HP = 30
	bs.recordAssistDamageLocked(10, 1, 20, now+2000)
	dotRes := &TickResult{}
	bs.applyPeriodicBuffTickLocked(10, bs.States[10], ActiveBuff{
		TemplateID: 888001,
		CasterID:   2,
		EffectValA: -100,
		Stacks:     1,
	}, now+2500, dotRes)
	bs.mu.Unlock()

	if len(dotRes.Deaths) != 1 {
		t.Fatalf("expected DoT to kill player 10, got %d deaths", len(dotRes.Deaths))
	}
	if got := dotRes.Deaths[0].AssistIDs; len(got) != 1 || got[0] != 1 {
		t.Fatalf("expected DoT death assist [1], got %v", got)
	}
	if bs.States[1].Assists != 1 || bs.States[2].Kills != 1 {
		t.Fatalf("expected player 1 assists=1 and player 2 kills=1, got 1.Assists=%d 2.Kills=%d", bs.States[1].Assists, bs.States[2].Kills)
	}
}
