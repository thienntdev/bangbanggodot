# 10000114 — Night Wing Go Implementation & Parity Audit

- **Tank ID**: `10000114`
- **Python Ref**: `BangBang_Offline/server/nightwing_actions.py` (`NightWingActions`)
- **Go Behavior**: `server_game/game/nightwing.go` (`NightWingBehavior`)
- **Parity Score**: **100%** (Gate A–D PASS, Gate D Reviewer `5278c68f` APPROVED)

## Trace & Fixes Applied

1. **Nội tại & MP (`390101..390104`, `390131`, `390111..390117`)**:
   - `server_game/handler/handler_battle.go:1247`: Tắt hồi MP mặc định (`+5 MP/s`) cho `10000114`, dùng `+10 MP / 3000ms` khi còn sống trong `OnTick`.
   - `OnSpawnResult`: cấp `100 MP`, buff `390101..390104`, swap slot `0 -> 390100`, đồng bộ `HasCount/Count/NextChargeMS` slot `10` (giữ nguyên charge R qua hồi sinh).
   - Né tránh 25% (`390103`, CD `500ms`, hiệu ứng `390131` `700ms`): triển khai trong `checkPreDamageBlockLocked` (`server_game/game/buff_system.go:1579`).
   - Dấu ấn 5 tầng (`390111..390114`, kiểm tra `ctx.HasBuffFrom`) -> vết thương `390115` + `390117` (`3000ms`):
     - Mỗi `100px` di chuyển chủ động (bỏ qua blink) gây `0.5 * Attack` ST chuẩn (`tickNightWingWounds` ở `battle_tick.go:3772`).
     - DoT mỗi 1s `390117` đi qua `CalculateDamage(School: "physical")` (`buff_system.go:1408`).
   - Hệ số cự ly gần `1 + max(0, 1 - dist/408)` (`ProximityScaleRef: 408` ở `actor_behavior.go`, `handler_battle.go`, `battle_tick.go:2826`).

2. **Đánh thường (`390100` & `390221`)**:
   - `390100`: `Speed: 583` (`408px / 0.7s`), `DamageMult: 0.5`, `ProximityScaleRef: 408`, CD slot `0`, `SlotOnCD` & `start == dest` guard.
   - `390221` (cường hóa từ E): `Speed: 1166` (`408px / 0.35s`), `DamageMult: 0.75`, cộng thêm `+25 MP` + `390222` (`1500ms`) + `390223` (`1500ms`), hoàn slot `0 -> 390100` khi bắn hoặc hết hạn 6s.

3. **Chiêu E (`390201`)**:
   - `15 MP`, CD `8000ms`, tàng hình `390201..390204` (`6000ms`), xóa tàng hình khi tung chiêu hoặc nhận `HPLoss > 0` trong `OnTakeDamage`.
   - Để lại dấu vết `390211` (`500ms`) -> `390212` (`750ms`) mỗi `750ms` (bắt đầu `+500ms`) khi di chuyển.

4. **Chiêu Space (`390301`)**:
   - `60 MP`, CD `25000ms`, kiểm tra mục tiêu sống, địch, `!Untargetable`, `<= 480px`.
   - `IsMoveLocked` trong `100ms` windup, hủy `SkillStopEvent` nếu dính CC (`live.Controlled`/`ctx.Controlled`) hoặc chết (`ctx.Killed`).
   - Dẫn kênh 12 phi tiêu `390311` mỗi `250ms` (`channelNextAt += 250`, mark `390305` `3150ms`), ưu tiên tọa độ `n.channelTarget` từ `ctx.Actors`, `Speed: 1440`, `DamageMult: 0.5` (`0.5x` nếu bị địch khác chặn), `ProximityScaleRef: 408`, mỗi hit hồi `0.25 * PhysAttack` (`HealSelfFlat`).

5. **Chiêu R (`390401` & phi tiêu quay về `390411`)**:
   - `2` tích trữ (hồi `8000ms * (1-CDRPct)`), `25 MP`, CD `4000ms`, đồng bộ `HasCount/Count/NextChargeMS`.
   - Windup `100ms` (`IsMoveLocked`, hủy `SkillStop` khi CC/chết), phóng 3 phi tiêu `390401` (`0°, ±30°`, `408px`, `Speed: 907`, `DamageMult: 0.15`, `Piercing`, `BlockEndsBullet`).
   - Khi `390401` hết tầm (`OnEnd`), phóng phi tiêu quay về `390411` (`ReturnToCaster: true`, `HomingInterceptable: true`, `Piercing`, `BlockEndsBullet`, `Speed: 1303`, `DamageMult: 0.3`). Hit R gắn `390413`, cộng dấu ấn + `+5 MP`, giảm `10%` CD còn lại của E (`Factor: 0.9`).

## Verification
- `server_game/game/nightwing_test.go` & `server_game/handler/nightwing_dispatch_test.go`: PASS.
- `go build ./...; go test -count=1 ./...`: PASS (`game` 2.569s, `handler` 94.571s, `protocol` 0.203s).
- Gate D Reviewer (`5278c68f`): `APPROVED`.
