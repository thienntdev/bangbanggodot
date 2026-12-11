package game

import "testing"

func TestGamePaceConfigScaling(t *testing.T) {
	def := DefaultGamePaceConfig()
	if def.ScaleMoveSpeed(170) != 170 || def.ScaleFireRateMS(1000) != 1000 {
		t.Fatalf("default 1.0 pace should be identity")
	}

	slow := (GamePaceConfig{
		MoveSpeedScale:        0.8,
		BasicBulletSpeedScale: 0.8,
		SkillBulletSpeedScale: 0.75,
		DashSpeedScale:        0.8,
		FireRateScale:         0.8,
	}).normalized()
	if slow.ScaleMoveSpeed(200) != 160 {
		t.Fatalf("expected 0.8x move speed 200 -> 160, got %d", slow.ScaleMoveSpeed(200))
	}
	if slow.ScaleBasicBulletSpeed(600) != 480 {
		t.Fatalf("expected 0.8x basic bullet speed 600 -> 480, got %d", slow.ScaleBasicBulletSpeed(600))
	}
	if slow.ScaleSkillBulletSpeed(800) != 600 {
		t.Fatalf("expected 0.75x skill bullet speed 800 -> 600, got %d", slow.ScaleSkillBulletSpeed(800))
	}
	if slow.ScaleFireRateMS(1000) != 1250 {
		t.Fatalf("expected 0.8x fire rate 1000ms -> 1250ms, got %d", slow.ScaleFireRateMS(1000))
	}

	fast := (GamePaceConfig{
		MoveSpeedScale:        1.25,
		BasicBulletSpeedScale: 1.2,
		FireRateScale:         1.25,
	}).normalized()
	if fast.ScaleMoveSpeed(200) != 250 {
		t.Fatalf("expected 1.25x move speed 200 -> 250, got %d", fast.ScaleMoveSpeed(200))
	}
	if fast.ScaleFireRateMS(1000) != 800 {
		t.Fatalf("expected 1.25x fire rate 1000ms -> 800ms, got %d", fast.ScaleFireRateMS(1000))
	}
}
