# 10000115 — Daredevil Go Implementation & Parity Audit

- **Tank ID**: `10000115`
- **Python Ref**: `BangBang_Offline/server/daredevil_actions.py` (`DaredevilActions`)
- **Go Behavior**: `server_game/game/daredevil.go` (`DaredevilBehavior`)
- **Parity Score**: **100%** (Gate A–D PASS, Gate D Reviewer `29b245de` APPROVED)

## Trace & Fixes Applied

1. **Nội tại mất máu (`391101..391105`) & Né đạn (`391102`)**:
   - `server_game/game/buff_system.go`: Bỏ qua giá trị tĩnh `+25%` của `391103..391105` trong `AttrBonusLocked` & `CalcMoveSpeedLocked`; cộng tuyến tính `1 - HP/MaxHP` cho `AttrAttackSpeed`, `AttrMoveSpeed` (`CalcMoveSpeedLocked`), và `Lifesteal` đòn đánh thường (`daredevil.go`).
   - `checkDaredevilProjectileDodgeLocked` (`buff_system.go`, `battle_tick.go:2919`): Né `25%` chỉ áp dụng cho đạn bay (không né AoE/DoT, CD `250ms`), gắn `391131` (`250ms`) + `391143` (`700ms`), hồi `5%` máu mất, và phát `TakeDamageEvent` 0 ST để `OnTakeDamage` hoàn `5%` thời gian nạp tích trữ E/Space/R và phát `391141`.

2. **Tiêu hao 15% máu & Sổ cái 1s (`391113`)**:
   - `castCostLocked`: Trừ `15%` máu hiện tại (`SetSelfHP: round(HP * 0.85)`), cường hóa `391111` (`1500ms`), chỉ mở `391113` (`1000ms`) khi chưa có sổ cái đang chạy (`now >= d.ledgerUntil`).
   - `battle_tick.go`, `battle_aoe.go`, `buff_system.go`: Toàn bộ hồi máu (`ApplyHealLocked`, `HealMaxHPPct`, `HealMissingHPPct`, HoT) tăng `1.25x` và dồn vào `LedgerHealing`; sát thương sau khiên (`Bullet`, `AoE`, DoT) giảm còn `0.75x` và dồn vào `LedgerDamage`; hết `1000ms` tất toán một lần vào HP trong `tickBuffs`, dọn sạch ở `ClearBuffsOnDeathLocked` & `ResetForRound`.

3. **Đánh thường (`391100`, `391111`, `391311`)**:
   - `391100` & `391311` tầm `336px` tốc `560px/s`, `391111` tầm `480px` tốc `800px/s`, dùng `Aimed(..., true)` (`fixed=true`), `+25%` ST lên mục tiêu có dấu ấn R `391413` (`MarkBuff`/`MarkBonusMult: 1.25`).
   - `391111` hit hồi `10%` máu mất (`HealSelfMissingPct: 0.10`) + làm chậm `391122` (`500ms`).
   - `CooldownEvent` slot `0` dùng `ExactCooldown: true`, `SlotSwapEvent` giữ `PreserveCooldown: true, KeepServerCooldown: true`, tự revert ở `OnTick` khi hết `391111`/`391307`.

4. **Chiêu E (`391201` / `391211`)**:
   - `2` tích trữ (nạp `8000ms*(1-CDR)`, CD `4000ms` `ExactCooldown: true`), giữ charge qua hồi sinh (`!d.chargesInit`), đồng bộ `HasCount/Count/NextChargeMS`.
   - Móc `391211`: `Speed: 1805`, `HitRadius: 48`, `DamageMult: 1.58`, `BlockEndsBullet: true`, `ThroughWalls: true`.
   - `OnBulletHit`: kiểm tra `ctx.Controlled` (được cấp từ `handler_battle.go:2288`), kéo xuyên tường tới mục tiêu (`Speed: 720, MoveType: 3`), gắn `391214` (`2000ms`), hủy kéo nếu dính CC trong `OnTakeDamage`.

5. **Chiêu Space (`391301` & `391311`)**:
   - `3` tích trữ (nạp `8000ms*(1-CDR)`, CD `5000ms` `ExactCooldown: true`), hỗ trợ `iUseInStun=1` trong `handler_battle.go:101` và giữ chuẩn bị `100ms` qua choáng (chỉ hủy khi `Silenced`/`Killed`/`SelfExiled`).
   - Sau `100ms`: nổ `192px` `ExactCenter` `2.06x` + choáng `391302` (`500ms`), xóa đạn địch trong bán kính `240px` (`EraseProjectiles`), gắn `391303..391308` (`2000ms`), đổi slot `0 -> 391311` (nếu chưa có `391111`), đạn chùm `391311` có `VolleyBudget.SharedHits`.

6. **Chiêu R (`391401` / `391411`)**:
   - `2` tích trữ (nạp `6000ms*(1-CDR)`, CD `3000ms` `ExactCooldown: true`).
   - Xóa đạn địch theo dải `480x120` (`HalfWidth: 60` trong `EraseProjectiles`), phóng sóng xuyên `391411` (`Speed: 1600`, `HitRadius: 96`, `DamageMult: 1.87`, `Piercing`, `ThroughWalls`) gắn `391412..391414` (`2000ms`).

## Verification
- `server_game/game/daredevil_test.go` & `server_game/handler/daredevil_dispatch_test.go`: PASS.
- `go build ./...; go test -count=1 ./...`: PASS (`game` 2.700s, `handler` 94.775s, `protocol` 0.406s).
- Gate D Reviewer (`29b245de`): `APPROVED`.
