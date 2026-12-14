package handler

import (
	"testing"
	"time"
)

func TestKakashiDispatch_StrangeE1E2AndShadowDeath(t *testing.T) {
	c, room, roomMgr, bs, cap := setupKakashiDispatchRoom("kakashi-strange", 201, 10000083, 620, 500)
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000055, 1, 201, 620, 500, now) {
		t.Fatalf("expected Kakashi copy Strange E")
	}
	cap.drain()
	beforeHP := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000055, 1, 0, 620, 500, now) {
		t.Fatalf("expected Kakashi cast Strange E1")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(25 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= beforeHP {
		t.Fatalf("expected Strange E1 to deal real HP damage to enemy 201 (%d -> %d)", beforeHP, bs.States[201].HP)
	}
	if _, leaked := bs.States[101].ActiveBuffs[357101]; leaked {
		t.Fatalf("expected NO Strange passive reveal buff 357101 on Kakashi")
	}
	if _, leaked := bs.States[101].ActiveBuffs[357111]; leaked {
		t.Fatalf("expected NO Strange passive shield buff 357111 on Kakashi")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if s2 := findWireSwap(swaps, 1, 357211); s2 == nil {
		t.Fatalf("expected wire 1579 swap to Strange E2 357211, got %+v", swaps)
	}
	shadowID := uint32(0)
	for id, npc := range bs.NPCs {
		if npc != nil && npc.OwnerID == 101 && npc.Template == 357201 {
			shadowID = id
			break
		}
	}
	if shadowID == 0 {
		t.Fatalf("expected Strange E1 Shadow NPC spawned for Kakashi")
	}
	px1, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if px1 <= 500 {
		t.Fatalf("expected Kakashi blinked forward toward (620,500), got x=%d", px1)
	}

	// Wait >1s so Strange allows E2 recast, then cast E2 -> blinks back to shadow (500,500) and closes slot 1 -> 330201.
	time.Sleep(1050 * time.Millisecond)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000055, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi cast Strange E2")
	}
	for i := 0; i < 5; i++ {
		time.Sleep(25 * time.Millisecond)
		c.processTick(room)
	}
	swapsE2, _ := collectWireSwapAndCD(t, cap.drain())
	if ret := findWireSwap(swapsE2, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
		t.Fatalf("expected E2 return swap 330201 with copy CD, got %+v", swapsE2)
	}
	px2, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if px2 >= px1 {
		t.Fatalf("expected E2 blink back near Shadow origin x=500 (< %d), got x=%d", px1, px2)
	}

	// Verify premature Shadow death also closes slot 1 back to 330201 cleanly.
	c2, room2, _, bs2, cap2 := setupKakashiDispatchRoom("kakashi-strange-kill", 201, 10000083, 620, 500)
	_ = c2.executeActorSkill(room2, 101, 10000055, 1, 201, 620, 500, time.Now().UnixMilli())
	_ = c2.executeActorSkill(room2, 101, 10000055, 1, 0, 620, 500, time.Now().UnixMilli())
	for i := 0; i < 5; i++ {
		time.Sleep(25 * time.Millisecond)
		c2.processTick(room2)
	}
	cap2.drain()
	for id, npc := range bs2.NPCs {
		if npc != nil && npc.OwnerID == 101 && npc.Template == 357201 {
			npc.HP = 0
			npc.Alive = false
			_ = id
		}
	}
	time.Sleep(110 * time.Millisecond)
	c2.processTick(room2)
	swapsKill, _ := collectWireSwapAndCD(t, cap2.drain())
	if ret := findWireSwap(swapsKill, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
		t.Fatalf("expected Shadow NPC death to swap slot 1 back to 330201 with copy CD, got %+v", swapsKill)
	}
}

func TestKakashiDispatch_PhoenixHitE2AndMissClose(t *testing.T) {
	// 1. Hit path -> unlocks E2 (334023) -> cast E2 -> closes back to 330201.
	c, room, _, bs, cap := setupKakashiDispatchRoom("kakashi-phoenix-hit", 201, 10000059, 620, 500)
	if !c.executeActorSkill(room, 101, 10000055, 1, 201, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi copy Phoenix E")
	}
	cap.drain()
	beforeHP := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000055, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Phoenix E1 dash")
	}
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= beforeHP {
		t.Fatalf("expected Phoenix E1 dash to damage enemy 201")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if s2 := findWireSwap(swaps, 1, 334023); s2 == nil {
		t.Fatalf("expected wire 1579 swap to Phoenix E2 334023, got %+v", swaps)
	}
	if !c.executeActorSkill(room, 101, 10000055, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Phoenix E2 recast to succeed")
	}
	swaps2, _ := collectWireSwapAndCD(t, cap.drain())
	if ret := findWireSwap(swaps2, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
		t.Fatalf("expected Phoenix E2 return swap 330201 with copy CD, got %+v", swaps2)
	}

	// 2. Miss path -> copy enemy at (1200,500) within 960px, dash opposite direction (200,200) -> misses completely -> immediately closes back to 330201 without 3s hang.
	cm, roomM, _, _, capM := setupKakashiDispatchRoom("kakashi-phoenix-miss", 201, 10000059, 1200, 500)
	_ = cm.executeActorSkill(roomM, 101, 10000055, 1, 201, 1200, 500, time.Now().UnixMilli())
	capM.drain()
	if !cm.executeActorSkill(roomM, 101, 10000055, 1, 0, 200, 200, time.Now().UnixMilli()) {
		t.Fatalf("expected Phoenix E1 dash on miss")
	}
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		cm.processTick(roomM)
	}
	swapsM, _ := collectWireSwapAndCD(t, capM.drain())
	if findWireSwap(swapsM, 1, 334023) != nil {
		t.Fatalf("expected Phoenix miss NOT to swap to 334023, got %+v", swapsM)
	}
	if ret := findWireSwap(swapsM, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
		t.Fatalf("expected Phoenix miss to close slot 1 immediately back to 330201, got %+v", swapsM)
	}
}

func TestKakashiDispatch_EdwinaChannelAndCancel(t *testing.T) {
	c, room, _, bs, cap := setupKakashiDispatchRoom("kakashi-edwina", 201, 10000066, 560, 500)
	bs.SetMemberMP(101, 600, 600, 0, 0)
	_ = c.executeActorSkill(room, 101, 10000055, 1, 201, 560, 500, time.Now().UnixMilli())
	cap.drain()
	beforeHP := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000055, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E channel start")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if s2 := findWireSwap(swaps, 1, 341221); s2 == nil {
		t.Fatalf("expected swap to Edwina E2 cancel 341221, got %+v", swaps)
	}
	// Tick ~1.6s -> at least 1 damage pulse at +1000ms, verify no passive buff 341101/341111
	for i := 0; i < 16; i++ {
		time.Sleep(105 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= beforeHP {
		t.Fatalf("expected Edwina E periodic AoE to deal real HP damage (%d -> %d)", beforeHP, bs.States[201].HP)
	}
	for _, bid := range []uint32{341101, 341111, 341112} {
		if _, leaked := bs.States[101].ActiveBuffs[bid]; leaked {
			t.Fatalf("expected NO Edwina passive buff %d on Kakashi", bid)
		}
	}
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000055, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E2 cancel after 1s to succeed")
	}
	swapsEnd, _ := collectWireSwapAndCD(t, cap.drain())
	if ret := findWireSwap(swapsEnd, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
		t.Fatalf("expected Edwina E2 cancel to return 330201 with copy CD, got %+v", swapsEnd)
	}
}

func TestKakashiDispatch_NarutoSlot0AndKurumi3Hit(t *testing.T) {
	c, room, _, bs, cap := setupKakashiDispatchRoom("kakashi-naruto-slot0", 201, 10000044, 650, 500)
	_ = c.executeActorSkill(room, 101, 10000055, 1, 201, 650, 500, time.Now().UnixMilli())
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000055, 1, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto E cast")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if s0 := findWireSwap(swaps, 0, 318211); s0 == nil {
		t.Fatalf("expected Naruto E to swap slot 0 to 318211 (before Thunder 330141), got %+v", swaps)
	}
	// Fire 4 slot-0 shots via executeActorSkill while Lôi Độn timer is active
	for i := 1; i <= 4; i++ {
		if !c.executeActorSkill(room, 101, 10000055, 0, 201, 650, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected Naruto borrowed slot 0 shot %d to fire", i)
		}
		if bs.States[101].Cooldowns[0] != 0 {
			bs.States[101].Cooldowns[0] = 0
		}
	}
	swapsAfter, _ := collectWireSwapAndCD(t, cap.drain())
	if s0 := findWireSwap(swapsAfter, 0, 330141); s0 == nil {
		t.Fatalf("expected slot 0 to return to Lôi Độn 330141 after 4th Naruto shot while buff active, got %+v", swapsAfter)
	}

	// Kurumi 3-copy combo over real BattleState + HP heal on 3rd empowered hit
	ck, roomK, _, bsK, capK := setupKakashiDispatchRoom("kakashi-kurumi-combo", 201, 10000095, 650, 500)
	for step := 1; step <= 3; step++ {
		if step > 1 {
			bsK.States[101].Cooldowns[1] = 0
		}
		if !ck.executeActorSkill(roomK, 101, 10000055, 1, 201, 650, 500, time.Now().UnixMilli()) {
			t.Fatalf("Kurumi step %d copy failed", step)
		}
		capK.drain()
		if !ck.executeActorSkill(roomK, 101, 10000055, 1, 0, 500, 350, time.Now().UnixMilli()) {
			t.Fatalf("Kurumi step %d cast E failed", step)
		}
		wantSlot0 := uint32(370210)
		if step == 3 {
			wantSlot0 = 370220
		}
		swK, _ := collectWireSwapAndCD(t, capK.drain())
		if findWireSwap(swK, 0, wantSlot0) == nil {
			t.Fatalf("Kurumi step %d expected wire slot 0 swap to %d, got %+v", step, wantSlot0, swK)
		}
		if step == 3 {
			bsK.States[101].HP = 1500
		}
		beforeHP := bsK.States[201].HP
		beforeSelfHP := bsK.States[101].HP
		if !ck.executeActorSkill(roomK, 101, 10000055, 0, 0, 650, 500, time.Now().UnixMilli()) {
			t.Fatalf("Kurumi step %d basic beam failed", step)
		}
		if bsK.States[201].HP >= beforeHP {
			t.Fatalf("Kurumi step %d expected beam to damage enemy (%d -> %d)", step, beforeHP, bsK.States[201].HP)
		}
		if step == 3 && bsK.States[101].HP <= beforeSelfHP {
			t.Fatalf("Kurumi step 3 expected empowered hit to heal Kakashi (%d -> %d)", beforeSelfHP, bsK.States[101].HP)
		}
		bsK.States[101].Cooldowns[0] = 0
	}
}
