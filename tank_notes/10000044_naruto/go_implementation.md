# Naruto (`10000044`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2575` | `2575` | Khớp |
| `Armor` | `165` | `165` | Khớp |
| `Attack` | `239` | `239` | Khớp |
| `Pierce` | `47` | `47` | Khớp |
| `EnergyDef` | `135` | `135` | Khớp |
| `EnergyAtk` | `107` | `107` | Khớp |
| `EnergyPen` | `18` | `18` | Khớp |
| `FireRateMS` | `850` | `850` | Khớp |
| `MoveSpeed` | `160` | `160` | Khớp |
| `Range` | `480` | `480` | Khớp |
| `MP` | `100` (`+10/3s`, `E=25`, `Sp=50`, `R=25`) | `100` | Khớp |
| `Slots {E, Space, Passive, R}` | `{318201, 318301, 318101, 318401}` | `{318201, 318301, 318101, 318401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `318100`: `MpCost=0`, `Range=408`, `LifeTime=700`, `1.0x physical`. Khớp.
  - `318201`: `CoolTime=5000`, `MpCost=25`; `318211`: `Range=480`, `LifeTime=500`, `0.75x`. Khớp.
  - `318301`: `CoolTime=25000`, `MpCost=50`, `Range=528`, `LifeTime=500`, `Ready=500`, `Radius=144`, `3.5x`. Khớp.
  - `318401`: `CoolTime=8000`, `MpCost=25`, `Range=480`; `318411`: `1.96x`, `Radius=144`. Khớp.
- `buff_data.go`: Đầy đủ `318101..318103`, `318111..318117`, `318201`, `318202`, `318212..318214`, `318216`, `318302`, `318303`, `318311`, `318313`, `318402`, `318413..318416`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/naruto.go`)

- **Struct `NarutoBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`, `mpNextMS int64`: gắn `318101..318103`, hồi `+10 MP` mỗi `3000ms`, quản lý hủy gồng Space.
  - `eShots int`, `eEndMS int64`, `eHits map[uint32]int`, `eHitExp map[uint32]int64`: quản lý 4 phát `318211` và cộng dồn `318212..318214 -> 318216` trên từng mục tiêu.
  - `nineTailsEndMS int64`: trạng thái Cửu Vĩ (`5000ms` khi hạ gục: `1.5x` đánh thường + `50%` hút máu).
  - `spaceReady bool`, `vortexActive bool`, `vortexX, vortexY int16`, `vortexNextMS int64`, `vortexTicks int`: quản lý gồng `500ms` và xoáy `318304` 8 nhịp (`500ms/nhịp`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state.
  - `OnUseSkill`:
    - `0` (`318100` hoặc `318211`): bắn đạn `physical`, kiểm tra `eShots > 0` để bắn `318211` (`Piercing: true`, `Speed: 960`) và trả `SlotSwap` về `318100` khi hết 4 phát; kiểm tra `nineTailsEndMS` để nhân `1.5x` & `Lifesteal: 0.5`.
    - `1` (`318201` E, tốn `25 MP`): bật `eShots = 4`, `DamageReducePct: 0.5` (`2500ms`), gắn `318201`/`318202`, `SlotSwap` slot 0 → `318211`.
    - `2` (`318301` Space, tốn `50 MP`): gồng `500ms` (`Ready: 1`), `DelayedAction` `500ms` bắn `318301` (`Speed: 1056`) và khi nổ kích hoạt `144px` `3.5x physical` + `318302`/`318303` + đặt xoáy `318304` 8 nhịp `0.5x`.
    - `10` (`318401` R, tốn `25 MP`): `ClipTankMotion` lướt `480px` (`Speed: 960`, `MoveType: 3`), gắn `318402`/`318416`, `AreaHitEvent` `rect` `480x72` (`1.96x physical` + `318413` trói 1s + kéo `PushTargets`), `OnAreaHit` nếu `hitCount > 0` hồi `+25 MP` (`MPGain: 25`) + `318414`/`318415`.
  - `OnBulletHit`:
    - `318100` / `318211`: hồi `+5 MP` (`MPGain: 5`), giảm `5%` hồi chiêu E/Space/R (`CooldownPcts: 0.95`), nếu `318211` tích `318212..318214` -> `318216`.
    - `318301`: kích nổ xoáy `144px` `3.5x` + `318302`/`318303` + khởi động `vortexActive`.
  - `OnKill`: `+50 MP` (`MPGain: 50`) và gắn `318111..318117` (`5000ms`).
  - `OnTick`: gắn `318101..318103`, hồi `+10 MP` mỗi `3000ms`, và 8 nhịp xoáy `318304` mỗi `500ms`.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc, hệ `physical`, MP `100` (`+10/3s`, `25/50/25`) | **Khớp** | Đầy đủ chỉ số Lv.1, để engine kiểm tra/trừ MP đúng `25/50/25` |
| Đánh thường `318100` (`+5 MP`, `-5%` CD E/Space/R) | **Khớp** | `MPGain: 5`, `CooldownPcts: 0.95` cho slot `1, 2, 10` |
| Nội tại Cửu Vĩ khi hạ gục (`+50 MP`, `318111..318117`, `1.5x` + `50%` hút máu) | **Khớp** | Đủ `MPGain: 50`, 6 buff Cửu Vĩ `5000ms` và buff đánh thường |
| Chiêu E `318201` (4 phát `318211`, DR `50%` `2.5s`, tích `318212..318216`) | **Xấp xỉ** | Khớp 4 phát `Piercing`, DR `50%`, `SlotSwap`, và 4 lần tích `318212..318216`; đòn `318211` dùng hệ số `1.0x` cố định và lần 4 chưa cộng thêm `10% MaxHP` chuẩn của mục tiêu |
| Chiêu Space `318301` (gồng `500ms`, nổ `3.5x`, xoáy 8 nhịp `0.5x`) | **Khớp** | Đủ gồng `500ms`, nổ `144px` `3.5x`, `318302`/`318303`, xoáy `318304` 8 nhịp `500ms` (`0.5x` + `318311` + `318313`) |
| Chiêu R `318401` (lướt `480px`, `1.96x`, `+25 MP`, `318414`/`318415`) | **Xấp xỉ** | Khớp lướt `ClipTankMotion`, `1.96x`, `318413`, `MPGain: 25` và `318414`/`318415` khi trúng; chưa thực hiện bước lùi `240px` (`MoveType: 4`) sau va chạm |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/5318.{json,webp}`, `c/6318.{json,webp}` | External `294`, `295` | Đã dùng | Khung & thân xe skin Naruto |
| Map / Minimap | `m/{30102,31102}/npc-4318*.webp` | Minimap | Đã dùng | Icon hiển thị trên map |
