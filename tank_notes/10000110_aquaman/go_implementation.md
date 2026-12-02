# Aquaman (`10000110`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/aquaman.go`](../../server_game/game/aquaman.go)
> **Unit Test:** [`server_game/game/aquaman_test.go`](../../server_game/game/aquaman_test.go)
> **Bot AI Kit:** [`server_game/game/bot_tank_kits.go`](../../server_game/game/bot_tank_kits.go)
> **Đăng ký:** `RegisterTankBehavior(10000110, ...)`

---

## 1. Kiến trúc Triển khai Go (`AquamanBehavior`)

- **Loại sát thương (`School`):** `"physical"` trên toàn bộ đòn đánh và kỹ năng (`385100`, `385111`, `385211`, `385321`, `385401`, `385411`, `385421`).
- **Tài nguyên (`MP`):** Tối đa `100 MP`, tự hồi `+5 MP / 3000ms` trong `OnTick`, hồi `+5 MP` khi đạn thường/cường hóa trúng đích (`OnBulletHit`), hồi `+10 MP` (R1/R2) hoặc `+20 MP` (R3).
- **Di chuyển & Va chạm tường:**
  - E (`385201`) lướt cố định `480px` qua `Aimed(..., 480, true)` + `ClearTankLanding` (cho phép vượt tường mỏng nếu điểm đáp hợp lệ).
  - E2 (`385211` tại `+1000ms`) kéo địch bằng `PushTargets: true, PushMoveType: 5`, engine dùng `ClipTankMotion` nên không kéo địch xuyên tường.
  - R (`385401/385411/385421`) bước ngắn `36px` qua `ClearTankLanding`; R1/R2 đẩy lùi địch `36px` qua `PushTargets: true, PushMoveType: 1`.
- **SceneItem Xoáy nước (`385212`):**
  - Tạo bằng `ObjectEvent{Template: 385212, LifeMS: 1000, DestroyOnExpire: true}` để client phát đúng animation xóa vật thể `sceneItem_si_haiwang_e02` khi xoáy nước nổ.
- **Đạn cường hóa thứ 3 (`385111`):**
  - Dùng `Piercing: true, ThroughWalls: true` trên `FireEvent` — engine Go (`handler_battle.go` & `battle_tick.go`) cho phép đạn `Piercing` đi xuyên tường tĩnh và xuyên nhiều mục tiêu; `battle_tick.go` phát `BulletHits` cho cả tướng/bot (`bs.States`) lẫn Trụ/Nhà chính/Quái & Boss PvE/Xe bom (`npc.Type == 3, 4, 7`, loại trừ `Type 1, 6`).
- **Sóng Trầm Luân E (`385201`):**
  - Hấp thụ mọi đạn thường & skill bay của địch (`AbsorbWave` trong `battle_tick.go`) dọc theo đường lướt khi `385202` còn hiệu lực; ngắt lướt & hủy `dashGen` nếu dính CC (`ctx.Controlled` trong `OnTick`); kéo tức thì (`PushSpeed: 0, PushMoveType: 5`) khi xoáy nước nổ.
- **Khiên Space (`385315 - Khiên 100% MaxHP giảm dần`) & Tụ lực (`385301` -> `385321`):**
  - Bắt đầu tụ lực phát `MoveEvent` dừng di chuyển (`MoveType: 5`), gắn 5 buff `CHARGE`: `385311 (Miễn CC)`, `385312 (FX tụ lực)`, `385313 (Đổi nút Space sang 385321)`, `385314 (Khóa di chuyển/đánh)`, `385316 (Khóa thả sớm 750ms đầu)`, cấp khiên `MaxHPPct: 1.0`.
  - Bấm Space lần 2 sau `>= 750ms` kích hoạt thả sớm với `BypassCooldown: true, BypassMPCost: true`; quá `3000ms` tự động thả trong `OnTick`; gắn `SkipStructures: true` để không gây sát thương lên công trình; phát `Ready: 1 -> 0` + `SkillStops (1583)`.
  - Khiên suy giảm `-5% MaxHP` mỗi `250ms` trong `OnTick` tối đa `20` lần (`5000ms`).
- **Dọn dẹp khi chết (`OnTakeDamage` với `Killed == true`):**
  - Tăng `dashGen` để hủy timer E1->E2 còn treo, tắt trạng thái tụ lực & khiên, gỡ buff `CHARGE` và buff R combo, phát `SkillStops (1583)` cho `385301` nếu chết giữa lúc tụ lực, trả lại Slot 2 (`385301`) và Slot 10 (`385401`).

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`aquaman_actions.py`) | Go (`aquaman.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School | `physical` toàn bộ | `School: "physical"` toàn bộ | Khớp |
| MP tối đa & Hồi thụ động | `100 MP`, `+5 MP / 3000ms` | `100 MP`, `+5 MP / 3000ms` trong `OnTick` | Khớp |
| Đánh thường (`385100`) | `1.0x`, trúng `+5 MP`, đếm `shots` | `DamageMult: 1.0`, `MPGain: 5`, đếm `shots` | Khớp |
| Đánh thứ 3 (`385111`) | Xuyên tường + xuyên địch, `1.5x`, range `480`, `385112 (Trói chân 250ms)`, hồi `3% MaxHP`, `+5 MP` | `Piercing: true`, `1.5x`, range `480`, `385112 (Trói chân 250ms)`, `HealSelfMaxPct: 0.03`, `MPGain: 5` | Khớp |
| E1 Lướt (`385201`) | `20 MP`, CD `8s`, lướt `480px` tốc `960`, đáp nổ `168px` (`1.35x`) + xoáy `385212 (Vật thể xoáy nước)` | `20 MP`, CD `8s`, `ClearTankLanding`, nổ `168px` (`1.35x`) + `ObjectEvent 385212 (DestroyOnExpire: true)` | Khớp |
| E2 Xoáy (`+1000ms`) | Nổ `168px` (`1.87x`), kéo về tâm (`MoveType=5`), `385223 (Choáng 1000ms)` | Nổ `168px` (`1.87x`), `PushTargets` về tâm (`PushMoveType: 5`), buff `385223 (Choáng 1000ms)` | Khớp |
| Space (`385301`/`385321`) | `60 MP`, CD `15s`, `385315 (Khiên 100% giảm 5%/250ms trong 5s)`, tụ `0.75s..3s`, nổ `1.145*(1+r)`, bán kính `120+240*r`, `385302 (Choáng 1500ms)` / `385303 (FX nổ Space)` | Đủ cơ chế `750ms` thả sớm (`BypassCooldown/MP`), `3000ms` tự nổ, khiên giảm `5%/250ms`, bán kính & sát thương theo `ratio` | Khớp |
| R (`385401->385411->385421`) | `30 MP` đầu, `3` pha trong `3s` (delay `500ms`), bước `36px`, nón `180°` (`168`/`192px`), `1.01*1.25^p`, hồi `5%/10%` máu mất, `+10/+20 MP`, `-10%` CD E & Space, đẩy lùi `36px` (p0/p1) / `385423 (Choáng 500ms)` (p2), CD cuối `8s` | Đủ 3 pha trong `3000ms`, `500ms` delay, `HealMissingPct`, `MPGain`, `CooldownPcts: 0.9`, đẩy lùi / `385423 (Choáng 500ms)`, CD cuối `8s` | Khớp |
| Bot AI Kit | `bot_ai05` | `bot_tank_kits.go` (`case 10000110`) | Đã thêm |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

### 3.1. Skin & Catalog Mapping
- `skin_catalog.go:327-328`:
  - `3108411 -> 884` (`haiwang02`)
  - `3108412 -> 885` (`haiwang03`)
- Skin SSS `haiwang_sss01_t` (`10913` trong `garage.json`) có sẵn bộ assets riêng trong `a/` (chủ yếu ngoại hình & FX/icon tương ứng); chưa cần map thêm nếu server chưa mở khóa skin SSS này trong shop.

### 3.2. Bảng Kiểm kê Chi tiết Assets & Âm thanh

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/haiwang01.webp` | Ngoại hình mặc định `10000110` | **Đã dùng** | Tank gốc |
| **Model Tank (Skin)** | `l/t/haiwang02.webp`, `l/t/haiwang03.webp` | Ngoại hình skin `884`, `885` | **Đã dùng** | Map qua `skin_catalog.go` (`3108411`, `3108412`) |
| **Model Tank (Skin SSS)** | `l/t/haiwang_sss01_t.webp`, `e/face/haiwang_sss01_t` | Ngoại hình & mặt skin `haiwang_sss01_t` (`10913`) | **Chỉ ngoại hình / Chưa mở bán** | Bộ skin SSS riêng |
| **Face Icon** | `e/face/haiwang03` | Avatar/mặt `haiwang03` | **Đã dùng** | Theo skin `885` |
| **Bullet FX (Gốc)** | `e/bullet/bullet_haiwang_p01@6`, `bullet_haiwang_p02@6` | Đạn đánh thường `385100` & đạn thứ 3 `385111` | **Đã dùng** | `aquaman.go` bắn `385100` & `385111` |
| **Skill Use FX (Gốc)** | `e/use/skill_haiwang_k01`, `k02`, `r01`, `r02`, `r03` | Hiệu ứng tung chiêu Space (`k01`/`k02`) & R1/R2/R3 (`r01..r03`) | **Đã dùng** | `aquaman.go` phát `SkillEvent` `385301/385321` & `385401/385411/385421` |
| **SceneItem FX (Gốc)** | `e/item/si_haiwang_e01`, `e/remove/sceneItem_si_haiwang_e02` | Xoáy nước E1 (`385212`) & hiệu ứng nổ xóa xoáy (`DestroyOnExpire`) | **Đã dùng** | `ObjectEvent{Template: 385212, DestroyOnExpire: true}` |
| **Buff FX (Gốc)** | `e/buff/buff_haiwang_b`, `e01`, `k01`, `k02`, `k03` | Buff đòn thứ 3, E, tụ lực & khiên Space | **Đã dùng** | `aquaman.go` gắn/gỡ: `385121 (Đổi đạn 3)`, `385202 (Đang lướt E)`, `385213 (FX xoáy E)`, `385311..316 (Bộ buff tụ lực Space)`, `385315 (Khiên 100% MaxHP giảm dần)` |
| **UI Skill/Buff Icons (Gốc)** | `i/b/buff_haiwang_{e,k,r}.webp`, `i/s/skill_haiwang_{e,k,r}.webp`, `i/s4/skill_haiwang_{e,k,r}.webp` | Icon HUD buff & kỹ năng E/Space/R | **Đã dùng** | Client hiển thị theo template skill/buff |
| **SSS FX & Icons** | `e/buff/buff_haiwang_sss_{b,e01,k02,k03,shield}`, `e/bullet/bullet_haiwang_sss_{p01,p02}@6`, `e/use/skill_haiwang_sss_{k01,k02,r01..r03}`, `i/{b,s,s4}/..._sss_...` | Bộ hiệu ứng & icon của skin `haiwang_sss` | **Skin ngoại hình** | Tự động dùng nếu kích hoạt skin SSS |
| **Shop / Bag Icons** | `l/it/ds_haiwang.webp`, `haiwangegg.webp`, `haiwang_pf_lock01.webp`, `haiwang_syk.webp`, `upitem_haiwang_S.webp` | Mảnh, Trứng, Thẻ tank, Thẻ trải nghiệm, Đinh ba nâng cấp | **Đã dùng (Bag/Shop)** | Khớp dữ liệu `bag.json` (`2000090`, `2003528`, `3001012`, ...) |
| **Âm thanh (`a/s/`)** | *(0 file mang tên `haiwang` / `aqua`)* | Âm thanh riêng của Aquaman | **Không có file riêng** | Dùng âm thanh chung từ client/skill template mặc định |
