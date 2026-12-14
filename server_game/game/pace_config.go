package game

import (
	"encoding/json"
	"log"
	"math"
	"os"
	"sync/atomic"
)

// GamePaceConfig holds global float64 speed multipliers (1.0 = 100% default).
// Values > 1.0 make the game faster (e.g. 1.2); values < 1.0 make it slower (e.g. 0.8).
type GamePaceConfig struct {
	MoveSpeedScale        float64 `json:"move_speed_scale"`
	BasicBulletSpeedScale float64 `json:"basic_bullet_speed_scale"`
	SkillBulletSpeedScale float64 `json:"skill_bullet_speed_scale"`
	DashSpeedScale        float64 `json:"dash_speed_scale"`
	FireRateScale         float64 `json:"fire_rate_scale"`
}

// DefaultGamePaceConfig returns all multipliers at 1.0 (normal game speed).
func DefaultGamePaceConfig() GamePaceConfig {
	return GamePaceConfig{
		MoveSpeedScale:        1.0,
		BasicBulletSpeedScale: 1.0,
		SkillBulletSpeedScale: 1.0,
		DashSpeedScale:        1.0,
		FireRateScale:         1.0,
	}
}

func normalizePaceScale(v float64) float64 {
	if v <= 0 {
		return 1.0
	}
	return v
}

func (c GamePaceConfig) normalized() GamePaceConfig {
	c.MoveSpeedScale = normalizePaceScale(c.MoveSpeedScale)
	c.BasicBulletSpeedScale = normalizePaceScale(c.BasicBulletSpeedScale)
	c.SkillBulletSpeedScale = normalizePaceScale(c.SkillBulletSpeedScale)
	c.DashSpeedScale = normalizePaceScale(c.DashSpeedScale)
	c.FireRateScale = normalizePaceScale(c.FireRateScale)
	return c
}

var activeGamePace atomic.Value

func init() {
	activeGamePace.Store(DefaultGamePaceConfig())
	for _, candidate := range []string{"game_pace.json", "../game_pace.json"} {
		if _, err := os.Stat(candidate); err == nil {
			_ = LoadGamePace(candidate)
			break
		}
	}
}

// LoadGamePace reads GamePaceConfig from a JSON file and activates it.
func LoadGamePace(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cfg := DefaultGamePaceConfig()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	cfg = cfg.normalized()
	activeGamePace.Store(cfg)
	log.Printf("[pace] loaded %s: move=%.2f basicBullet=%.2f skillBullet=%.2f dash=%.2f fireRate=%.2f",
		path, cfg.MoveSpeedScale, cfg.BasicBulletSpeedScale, cfg.SkillBulletSpeedScale,
		cfg.DashSpeedScale, cfg.FireRateScale)
	return nil
}

// GetGamePace returns the currently active global GamePaceConfig.
func GetGamePace() GamePaceConfig {
	if v := activeGamePace.Load(); v != nil {
		return v.(GamePaceConfig)
	}
	return DefaultGamePaceConfig()
}

// SetGamePace updates the active global GamePaceConfig (primarily for tests/runtime tuning).
func SetGamePace(cfg GamePaceConfig) {
	activeGamePace.Store(cfg.normalized())
}

func scaleSpeedInt16(v int16, scale float64) int16 {
	if v <= 0 || scale == 1.0 || scale <= 0 {
		return v
	}
	scaled := int16(math.Round(float64(v) * scale))
	if scaled < 1 {
		return 1
	}
	return scaled
}

func scaleDurationUint32(ms uint32, scale float64) uint32 {
	if ms == 0 || scale == 1.0 || scale <= 0 {
		return ms
	}
	scaled := uint32(math.Round(float64(ms) / scale))
	if scaled < 1 {
		return 1
	}
	return scaled
}

// ScaleMoveSpeed scales tank movement speed by MoveSpeedScale.
func (c GamePaceConfig) ScaleMoveSpeed(v int16) int16 {
	return scaleSpeedInt16(v, c.MoveSpeedScale)
}

// ScaleBasicBulletSpeed scales normal attack bullet speed by BasicBulletSpeedScale.
func (c GamePaceConfig) ScaleBasicBulletSpeed(v int16) int16 {
	return scaleSpeedInt16(v, c.BasicBulletSpeedScale)
}

// ScaleSkillBulletSpeed scales skill projectile speed by SkillBulletSpeedScale.
func (c GamePaceConfig) ScaleSkillBulletSpeed(v int16) int16 {
	return scaleSpeedInt16(v, c.SkillBulletSpeedScale)
}

// ScaleDashSpeed scales MoveEvent dash/knockback speed by DashSpeedScale.
func (c GamePaceConfig) ScaleDashSpeed(v int16) int16 {
	return scaleSpeedInt16(v, c.DashSpeedScale)
}

// ScaleDashDuration scales unscaled dash duration (ms) to match ScaleDashSpeed.
func (c GamePaceConfig) ScaleDashDuration(ms int64) int64 {
	if ms <= 0 || c.DashSpeedScale == 1.0 || c.DashSpeedScale <= 0 {
		return ms
	}
	scaled := int64(math.Round(float64(ms) / c.DashSpeedScale))
	if scaled < 1 {
		return 1
	}
	return scaled
}

// ScaleFireRateMS scales normal attack interval (higher FireRateScale = faster attacks = shorter interval).
func (c GamePaceConfig) ScaleFireRateMS(ms uint32) uint32 {
	return scaleDurationUint32(ms, c.FireRateScale)
}
