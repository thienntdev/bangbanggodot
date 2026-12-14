package handler

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

type decodedSyncFire struct {
	BulletID  uint32
	ShooterID uint32
	StartX    int16
	StartY    int16
	DestX     int16
	DestY     int16
	Speed     int16
	Template  uint32
}

func collectSyncFires(t *testing.T, frames [][]byte) []decodedSyncFire {
	t.Helper()
	var out []decodedSyncFire
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgSyncSceneData {
			continue
		}
		r := protocol.NewReader(body)
		moveCnt, err := r.GetU16()
		if err != nil || moveCnt != 0 {
			continue
		}
		fireCnt, err := r.GetU16()
		if err != nil || fireCnt == 0 {
			continue
		}
		for i := uint16(0); i < fireCnt; i++ {
			bid, e1 := r.GetU32()
			sid, e2 := r.GetU32()
			sx, e3 := r.GetI16()
			sy, e4 := r.GetI16()
			dx, e5 := r.GetI16()
			dy, e6 := r.GetI16()
			spd, e7 := r.GetI16()
			tpl, e8 := r.GetU32()
			if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil || e7 != nil || e8 != nil {
				t.Fatalf("failed to decode SyncSceneData fire #%d: %v %v %v %v %v %v %v %v", i, e1, e2, e3, e4, e5, e6, e7, e8)
			}
			out = append(out, decodedSyncFire{
				BulletID:  bid,
				ShooterID: sid,
				StartX:    sx,
				StartY:    sy,
				DestX:     dx,
				DestY:     dy,
				Speed:     spd,
				Template:  tpl,
			})
		}
	}
	return out
}

func newProjectileRangeHarness(t *testing.T, role string, actorID uint32, tankID uint32, ax, ay int16, enemyID uint32, ex, ey int16) (*WSConn, *game.RoomManager, *game.Room, *game.BattleState, *captureSender) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	broadcast.Register(actorID, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      role,
	}

	room := roomMgr.CreateRoom(role, 1, 1, 1, 0, actorID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, actorID, tankID)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, actorID, tankID)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, actorID, ax, ay)
	roomMgr.SetMemberPos(room.ID, enemyID, ex, ey)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2400, Bottom: 2000}
	bs.AddMember(actorID, 4000, 1, tankID, ax, ay)
	bs.AddMember(enemyID, 8000, 2, 10000019, ex, ey)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	if beh := roomMgr.GetMemberBehavior(room.ID, actorID, tankID); beh != nil {
		ctx := &game.ActorContext{
			RoomID:  room.ID,
			ActorID: actorID,
			TankID:  tankID,
			Camp:    1,
			PosX:    ax,
			PosY:    ay,
			Config:  game.GetTankConfig(tankID),
			Bounds:  bs.MapBounds,
		}
		beh.OnSpawn(ctx)
		if sr, ok := beh.(game.SpawnResultBehavior); ok {
			c.dispatchActionResult(room, actorID, tankID, 0, sr.OnSpawnResult(ctx))
		}
	}
	cap.drain()
	return c, roomMgr, room, bs, cap
}

func TestProjectileRangeAndExpiry_SpiderManRWebBasicMiss(t *testing.T) {
	origPace := game.GetGamePace()
	game.SetGamePace(game.GamePaceConfig{
		MoveSpeedScale:        0.85,
		BasicBulletSpeedScale: 0.85,
		SkillBulletSpeedScale: 0.8,
		DashSpeedScale:        0.8,
		FireRateScale:         0.8,
	})
	t.Cleanup(func() { game.SetGamePace(origPace) })

	const (
		spID    uint32 = 8001
		enemyID uint32 = 8002
	)
	// Enemy well outside Spider-Man R (480px) and web basic (480px) range.
	c, rm, room, bs, cap := newProjectileRangeHarness(t, "test-spider-r", spID, 10000008, 500, 500, enemyID, 1500, 500)

	// 1. Cast Spider-Man R (303401) forward slightly to (540, 500), then tick R bullet to completion.
	if !c.executeActorSkill(room, spID, 10000008, 10, 0, 540, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Spider-Man R cast to succeed")
	}
	var rBullet *game.BulletFlight
	for _, b := range bs.Bullets {
		if b.OwnerID == spID && b.Template == 303401 {
			rBullet = b
			break
		}
	}
	if rBullet != nil {
		positions := map[uint32]*game.MemberPos{
			spID:    {X: 500, Y: 500},
			enemyID: {X: 1500, Y: 500},
		}
		rTick := bs.TickAt(rBullet.StartTime+rBullet.LifeMS+50, positions)
		c.broadcastTickResult(room, bs, rm.GetMembers(room.ID), rTick)
	}
	// Let R BanActions (303112, 250ms) and Delayed web pool settle while keeping 303113 (3s).
	time.Sleep(280 * time.Millisecond)
	_ = bs.TickAt(time.Now().UnixMilli()+1000, map[uint32]*game.MemberPos{
		spID:    {X: 500, Y: 500},
		enemyID: {X: 1500, Y: 500},
	})
	rm.SetMemberPos(room.ID, spID, 500, 500)
	cap.drain()

	// 2. Cast R-empowered basic attack (303131) toward empty air far away (1500, 500).
	if !c.executeActorSkill(room, spID, 10000008, 0, 0, 1500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Spider-Man R-empowered basic attack to succeed (cds=%v buffs=%v bullets=%d)",
			bs.GetActiveCooldowns(spID, time.Now().UnixMilli()), bs.States[spID].ActiveBuffs, len(bs.Bullets))
	}

	// Wait for Spider-Man 100ms windup Delayed fire to spawn 303131.
	var webID uint32
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		for id, b := range bs.Bullets {
			if b.OwnerID == spID && b.Template == 303131 {
				webID = id
				break
			}
		}
		if webID != 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if webID == 0 {
		t.Fatalf("expected Spider-Man R-empowered bullet 303131 to spawn, got %+v", bs.Bullets)
	}

	b := bs.Bullets[webID]
	if b.DestX != 980 || b.DestY != 500 {
		t.Fatalf("expected 303131 server dest clipped to 480px (980,500), got (%.0f,%.0f)", b.DestX, b.DestY)
	}
	wantSpeed := int16(math.Round(686 * 0.85))
	if int16(b.Speed) != wantSpeed {
		t.Fatalf("expected 303131 scaled speed %d, got %.0f", wantSpeed, b.Speed)
	}

	fires := collectSyncFires(t, cap.drain())
	var wireWeb *decodedSyncFire
	for i := range fires {
		if fires[i].BulletID == webID {
			wireWeb = &fires[i]
			break
		}
	}
	if wireWeb == nil {
		t.Fatalf("expected 1564 NotifyFire frame for 303131 bullet %d, got fires=%+v", webID, fires)
	}
	if wireWeb.Template != 303131 || wireWeb.DestX != 980 || wireWeb.DestY != 500 || wireWeb.Speed != wantSpeed {
		t.Fatalf("unexpected 1564 wire NotifyFire for 303131: %+v", *wireWeb)
	}

	positions := map[uint32]*game.MemberPos{
		spID:    {X: 500, Y: 500},
		enemyID: {X: 1500, Y: 500},
	}
	members := rm.GetMembers(room.ID)

	// 3. Before end of flight: bullet still in flight and emits neither blow nor over.
	midTick := bs.TickAt(b.StartTime+b.LifeMS-50, positions)
	if _, alive := bs.Bullets[webID]; !alive {
		t.Fatalf("expected 303131 still flying before LifeMS=%d", b.LifeMS)
	}
	c.broadcastTickResult(room, bs, members, midTick)
	midBlown, midOver := collectSceneBlownAndExpired(t, cap.drain())
	if len(midBlown) != 0 || len(midOver) != 0 {
		t.Fatalf("expected no blow/over mid-flight, got blown=%v over=%v", midBlown, midOver)
	}

	// 4. After missing at 480px: bullet expires cleanly via m_overVec (empty m_blowUpVec).
	endTick := bs.TickAt(b.StartTime+b.LifeMS+50, positions)
	if _, alive := bs.Bullets[webID]; alive {
		t.Fatalf("expected 303131 to expire after LifeMS=%d", b.LifeMS)
	}
	c.broadcastTickResult(room, bs, members, endTick)
	endBlown, endOver := collectSceneBlownAndExpired(t, cap.drain())
	if len(endBlown) != 0 {
		t.Fatalf("expected miss 303131 NOT to emit m_blowUpVec, got %v", endBlown)
	}
	if len(endOver) != 1 || endOver[0] != webID {
		t.Fatalf("expected miss 303131 to emit m_overVec [%d], got %v", webID, endOver)
	}
}

func TestProjectileRangeAndExpiry_ExplicitLifeMSHonorsGamePace(t *testing.T) {
	origPace := game.GetGamePace()
	game.SetGamePace(game.GamePaceConfig{
		MoveSpeedScale:        0.85,
		BasicBulletSpeedScale: 0.85,
		SkillBulletSpeedScale: 0.8,
		DashSpeedScale:        0.8,
		FireRateScale:         0.8,
	})
	t.Cleanup(func() { game.SetGamePace(origPace) })

	t.Run("StrangeBasicAndRReachFullRangeUnderPace", func(t *testing.T) {
		const (
			dsID    uint32 = 8011
			enemyID uint32 = 8012
		)
		// Place enemy at 470px (970,500): before fix, LifeMS=700 at 583px/s died at 408px!
		c, rm, room, bs, _ := newProjectileRangeHarness(t, "test-ds-pace", dsID, 10000083, 500, 500, enemyID, 970, 500)

		if !c.executeActorSkill(room, dsID, 10000083, 0, 0, 1200, 500, time.Now().UnixMilli()) {
			t.Fatal("expected Strange basic attack to succeed")
		}
		var aa *game.BulletFlight
		for _, b := range bs.Bullets {
			if b.OwnerID == dsID && b.Template == 357100 {
				aa = b
			}
		}
		if aa == nil {
			t.Fatal("expected Strange basic bullet 357100")
		}
		if aa.LifeMS < 824 {
			t.Fatalf("expected pace-adjusted LifeMS >= 824ms for 480px @ 583px/s, got %d", aa.LifeMS)
		}
		hpBeforeAA := bs.States[enemyID].HP
		_ = bs.TickAt(aa.StartTime+808, map[uint32]*game.MemberPos{
			dsID:    {X: 500, Y: 500},
			enemyID: {X: 970, Y: 500},
		})
		if bs.States[enemyID].HP >= hpBeforeAA {
			t.Fatalf("expected Strange 480px basic attack to hit enemy at 470px under 0.85x pace (HP stayed %d)", hpBeforeAA)
		}

		// Move enemy to 580px (1080,500): before fix, Strange R LifeMS=700 at 686px/s died at 480px!
		rm.SetMemberPos(room.ID, enemyID, 1080, 500)
		if !c.executeActorSkill(room, dsID, 10000083, 10, 0, 1300, 500, time.Now().UnixMilli()) {
			t.Fatal("expected Strange R to succeed")
		}
		var rb *game.BulletFlight
		for _, b := range bs.Bullets {
			if b.OwnerID == dsID && b.Template == 357401 {
				rb = b
			}
		}
		if rb == nil {
			t.Fatal("expected Strange R bullet 357401")
		}
		if rb.LifeMS < 875 {
			t.Fatalf("expected pace-adjusted R LifeMS >= 875ms for 600px @ 686px/s, got %d", rb.LifeMS)
		}
		hpBeforeR := bs.States[enemyID].HP
		_ = bs.TickAt(rb.StartTime+855, map[uint32]*game.MemberPos{
			dsID:    {X: 500, Y: 500},
			enemyID: {X: 1080, Y: 500},
		})
		if bs.States[enemyID].HP >= hpBeforeR {
			t.Fatalf("expected Strange 600px R to hit enemy at 580px under 0.8x pace (HP stayed %d)", hpBeforeR)
		}
	})

	t.Run("CaoCaoELifeReachedAndKeepAlivePreserved", func(t *testing.T) {
		const (
			ccID    uint32 = 8021
			enemyID uint32 = 8022
		)
		c, _, room, bs, _ := newProjectileRangeHarness(t, "test-cc-pace", ccID, 10000091, 500, 500, enemyID, 1500, 500)

		if !c.executeActorSkill(room, ccID, 10000091, 1, 0, 1200, 500, time.Now().UnixMilli()) {
			t.Fatal("expected CaoCao E to succeed")
		}
		var eb *game.BulletFlight
		for _, b := range bs.Bullets {
			if b.OwnerID == ccID && b.Template == 366201 {
				eb = b
			}
		}
		if eb == nil {
			t.Fatal("expected CaoCao E bullet 366201")
		}
		// 480px / (800 * 0.8 = 640px/s) = 750ms; before fix, LifeMS=600 expired at 384px!
		if eb.LifeMS < 750 {
			t.Fatalf("expected CaoCao E LifeMS >= 750ms for 480px @ 640px/s, got %d", eb.LifeMS)
		}

		// KeepAliveFullLife with dist==0 must keep exact ev.LifeMS without extending.
		c.dispatchActionResult(room, ccID, 10000091, 0, game.ActionResult{
			Fires: []game.FireEvent{{
				Template:          366201,
				StartX:            500,
				StartY:            500,
				DestX:             500,
				DestY:             500,
				Speed:             1,
				LifeMS:            500,
				KeepAliveFullLife: true,
			}},
		})
		var ka *game.BulletFlight
		for _, b := range bs.Bullets {
			if b.ID != eb.ID && b.Template == 366201 {
				ka = b
			}
		}
		if ka == nil || ka.LifeMS != 500 {
			t.Fatalf("expected KeepAliveFullLife dist=0 bullet to preserve LifeMS=500, got %+v", ka)
		}
	})
}

func TestClientProjectileIndexAndEdgeFixInvariants(t *testing.T) {
	indexPath := filepath.Join("..", "..", "server", "public", "godot", "a", "e", "index.json")
	rawIdx, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read e/index.json: %v", err)
	}
	var doc struct {
		Skills        map[string]map[string]any `json:"skills"`
		NormalBullets []int                     `json:"normal_bullets"`
	}
	if err := json.Unmarshal(rawIdx, &doc); err != nil {
		t.Fatalf("invalid e/index.json: %v", err)
	}
	if _, ok := doc.Skills["303131"]["b"]; !ok {
		t.Fatalf("expected 303131 exhibit 'b' in e/index.json, got %+v", doc.Skills["303131"])
	}
	nbSet := make(map[int]bool, len(doc.NormalBullets))
	for _, id := range doc.NormalBullets {
		nbSet[id] = true
	}
	for _, id := range []int{385100, 985100} {
		if !nbSet[id] {
			t.Fatalf("expected %d in normal_bullets", id)
		}
	}

	fxPath := filepath.Join("..", "..", "client_godot", "battle", "battle_fx.gd")
	rawFX, err := os.ReadFile(fxPath)
	if err != nil {
		t.Fatalf("read battle_fx.gd: %v", err)
	}
	if strings.Contains(string(rawFX), "bullet.dest = edge(") {
		t.Fatalf("battle_fx.gd must not overwrite server bullet.dest with edge(...)")
	}
}
