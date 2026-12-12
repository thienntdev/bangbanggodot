# 10000113 — Nữ Thần Thời Gian (Time Goddess) Go Implementation & Parity Audit

- **Tank ID**: `10000113`
- **Python Ref**: `BangBang_Offline/server/timegoddess_actions.py` (`TimeGoddessActions`)
- **Go Behavior**: `server_game/game/timegoddess.go` (`TimeGoddessBehavior`)
- **Parity Score**: **100%** (Gate A–D PASS, Gate D Reviewer `730f1fa1` APPROVED)

## Trace & Fixes Applied

1. **Nội tại & Hồi MP (`time_energy`, `389101..389105`, `389121`)**:
   - `server_game/handler/handler_battle.go:1246`: Tắt hồi MP mặc định (`+5 MP/s`) cho `10000113` (`mpRecover = 0, mpInterv = 0`).
   - `OnSpawnResult`: cấp `MPGain: maxMP` (100) và gỡ `389121` khi hồi sinh.
   - `OnTick`: ngoài giao tranh (`nowMs >= t.combatUntil`, khóa 4000ms khi tung chiêu hợp lệ hoặc nhận sát thương `> 0`) hồi `+10 MP / 500ms`. Khi bắn hết MP (`t.mp == 0`) kích hoạt nạp đạn `389121` (`1000ms`), hết `1000ms` hồi đầy MP và gỡ `389121`.
   - Sửa bug engine `executeActorSkill` (`server_game/handler/handler_battle.go:237`) gọi trùng `MPGain`/`TargetMPs` trước `dispatchActionResult`.

2. **Đánh thường (`389100`)**:
   - `Speed: 1440` (`720px / 500ms`), `ThroughWalls: true`, `Basic: true`, `SkipDirectDamage: true`, `ExplodeOnExpire: true`, `MPGain: -20`, `CooldownEvent` Slot `0` (`ctx.FireIntervalMS` fallback `1000`).
   - `OnBulletHit` -> `basicImpactArea`: nổ vòng tròn `Radius: 144, ExactCenter: true`, gây ST năng lượng `0.5 + min(720, dist)/1440` (`IgnoreArmor: dist >= 720`, `BlockedByDynamicWater: true`) và hồi máu đồng minh `AllyHealMult: 1.0`.

3. **Chiêu E (`389201`)**:
   - `Speed: 800` (`720px / 900ms`), `DamageMult: 1.75` năng lượng, `ThroughWalls: true`, CD `8000ms`.
   - `OnBulletHit`: gắn `389202` (ngủ `4000ms`) + `389203` (`4000ms`).
   - Engine `wakeSleepOnTakeDamagesLocked` (`buff_system.go`, `battle_aoe.go`, `battle_tick.go`): khi mục tiêu đang ngủ `389202` chịu sát thương `> 0` (không phải cùng tick vừa gắn ngủ), tự động thức tỉnh (gỡ `389202` & `389203`).

4. **Chiêu Space (`389301`)**:
   - Tầm `480px`, gắn `389304` (`+150%` tốc đánh `4000ms`) cho bản thân, CD `30000ms`.
   - Quét tất cả đồng minh còn sống trong bán kính `<= 300px` quanh tâm `(rx, ry)`: gắn `389301` + `389305` (`-25%` ST kỹ năng, `DurationMS: 2200` để không race với timer `2000ms`), cấp `+100 MP` (bỏ qua `10000104` Falcon & `10000060` Minion), lưu snapshot HP.
   - Sau `2000ms` (`DelayedAction.RunEx`): với đồng minh còn sống và còn giữ `389301`, gỡ `389301`/`389305`, gắn `389302` (`850ms`) và tua lại HP qua `SetSelfHP` / `TargetSetHPs` (`actor_behavior.go`, `handler_battle.go`).

5. **Chiêu R (`389401` — Time Guardian)**:
   - Tầm `480px`, CD `8000ms`, triệu hồi NPC `389401` (`RegisterNPC: true`, `50%` MaxHP, `12000ms`, `DestroyOnExpire: true`), giữ Guardian hoạt động kể cả khi chủ nhân hồi sinh cho tới khi NPC bị phá hủy/hết hạn.
   - `OnTick` mỗi `1000ms` hồi máu đồng minh `<= 300px` quanh Guardian bằng `AreaHitEvent{Radius: 300, ExactCenter: true, NoDamage: true, AllyHealMult: 0.75}`.

## Verification
- `server_game/game/timegoddess_test.go` & `server_game/handler/timegoddess_dispatch_test.go`: PASS.
- `go build ./...; go test -count=1 ./...`: PASS (`game` 2.947s, `handler` 93.736s, `protocol` 0.590s).
- Gate D Reviewer (`730f1fa1`): `APPROVED`.
