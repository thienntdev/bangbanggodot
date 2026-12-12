# Hulk (`10000034`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/hulk.go`](../../server_game/game/hulk.go)
> **Unit Test:** [`server_game/game/hulk_test.go`](../../server_game/game/hulk_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000034, ...)`

---

## 1. Kiến trúc Triển khai Go (`HulkBehavior`)

- **Loại sát thương (`School`):** `"physical"` toàn bộ.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ chiêu).
- **Nội tại (`308101`):** `OnTick` hồi `HealSelfMaxPct: 0.06` mỗi `3000ms`.
- **E (`308501`):** Cảnh báo `SceneItem 308521`, gồng `100ms` -> nhảy `500ms` (`ClearTankLanding`, `MoveType: 4`, check `castEpoch` cả 2 tầng `DelayedAction`) -> hạ cánh `SceneItem 308522 (416ms, DestroyOnExpire: true)`, nổ `168px` (`1.55x physical`) + `308512 (Choáng 500ms)`.
- **Space (`308601`):** Bật nộ `8000ms` (`308601..308604`), `OnTick` hồi `3% MaxHP` mỗi `1s` (8 nhịp); trong lúc bật nộ, `OnBulletHit` của `308100` hồi `HealSelfMissingPct: 0.03` (`3%` máu đã mất), giảm `10%` CD còn lại của E & R (`CooldownPcts: 0.9`), và cộng stack `308631 (+5% Công VL)` + `308641 (+5% Tốc đánh)`.
- **R (`308401`):** Nổ `192px` (`1.63x physical`) + `308402 (Chậm 25% 2s)` + `308403 (Giảm 25% Công VL 2s)`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`hulk_actions.py`) | Go (`hulk.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `physical`, không dùng MP (`0 MP`) | `School: "physical"`, `BypassMPCost: true` | Khớp |
| Nội tại (`308101`) | Hồi `6% MaxHP / 3000ms` | `HealSelfMaxPct: 0.06` mỗi `3000ms` trong `OnTick` | Khớp |
| E (`308501`) | `408px`, `100ms` gồng -> nhảy `500ms` -> nổ `168px` (`1.55x`) + `308512 (Choáng 500ms)` + `308522 (416ms)` | Đủ `ClearTankLanding`, 2 tầng `DelayedAction` check `castEpoch`, `SceneItem 308521/308522`, nổ `168px` `1.55x` + `308512` | Khớp |
| Space (`308601`) | Nộ `8s`, `8` nhịp hồi `3% MaxHP` (`308604`), kháng CC `50%` (`308603`), khi **chịu** sát thương đánh thường hồi `3%` máu mất + giảm `10%` CD E/R + `308631`/`308641` cộng dồn tối đa 20 tầng | `OnSpawnResult` cấp `308101`/`308102` (`AttrHealMod` theo máu mất trong `buff_system.go`), `308604` tick 1 lần qua `TickBuffs` (không double-heal trong `OnTick`), `308603` giảm 50% thời gian CC trong `applyBuffModifiersLocked`, `OnTakeDamage(!isSkill)` hồi `3%` máu mất + giảm `10%` CD E/R + `Stacks: 0` cho `308631`/`308641` | Khớp (100%) |
| R (`308401`) | Nổ `192px` (`1.63x`) + `308402` + `308403` | Nổ `192px` (`1.63x`) + `308402` + `308403` | Khớp |

> **Parity Score (Gate A–D PASS):** **100%** — Đã xác minh qua `hulk_test.go`, `handler/hulk_dispatch_test.go` và Gate D Reviewer (`4c9e905a`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/lvjuren03..05.webp`, `e/face/lvjuren03`, `300_lvjuren03` | Ngoại hình & avatar gốc `10000034` (`nExternal=193`) | **Đã dùng** | Tank gốc |
| **Skin SSS** | `l/t/lvjuren03_sss_garage_v1.webp`, `e/face/lvjuren03_sss_garage_v1`, `e/use/hulk_sss_r_cast_v1`, `i/s/skill_lvjuren_sss_*` | Ngoại hình & FX skin SSS | **Chỉ ngoại hình / Chưa mở** | |
| **Use FX** | `e/use/hulk_r_cast_v1` | Hiệu ứng tung chiêu R `308401` | **Đã dùng** | |
| **UI Buff Icons** | `i/b/buff_lvjuren1..3`, `buff_lvjuren_pf1..3` | Icon HUD buff nội tại/chiêu | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/ds_lvjuren.webp`, `lvjurencard.webp`, `lvjurenegg.webp`, `lvjuren_pf_lock10/12.webp`, `upitem_lvjuren_S.webp` | Mảnh, Thẻ, Trứng, Skin, Nguyên liệu S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/lvjuren_attack.mp3` | Âm thanh đánh thường Hulk | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo skill |
