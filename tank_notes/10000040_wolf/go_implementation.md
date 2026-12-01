# Người Sói (`10000040`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `4275` | `4275` | Khớp |
| `Armor` | `320` | `320` | Khớp |
| `Attack` | `204` | `204` | Khớp |
| `Pierce` | `26` | `26` | Khớp |
| `EnergyDef` | `269` | `269` | Khớp |
| `EnergyAtk` | `107` | `107` | Khớp |
| `EnergyPen` | `18` | `18` | Khớp |
| `FireRateMS` | `950` | `950` | Khớp |
| `MoveSpeed` | `160` | `160` | Khớp |
| `Range` | `336` | `336` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{314201, 314301, 314101, 314401}` | `{314201, 314301, 314101, 314401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `314100`: `MpCost=0`, `Range=336`, `FlyRange=336`, `LifeTime=600`, `HarmType=1 (physical)`. Khớp.
  - `314201`: `CoolTime=6000`, `Range=360`, `Dash=360`; `314211`: `1.67x physical`. Khớp.
  - `314301`: `CoolTime=30000`, `Radius=192`, `2.68x physical`. Khớp.
  - `314401`: `CoolTime=8000`, `Radius=168`, `1.0x physical`. Khớp.
- `buff_data.go`: Đầy đủ `314101..314104`, `314112`, `314121`, `314122`, `314202`, `314212`, `314213`, `314303..314305`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/wolf.go`)

- **Struct `WolfBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`: gắn 4 buff nội tại `314101..314104` ở tick đầu tiên và quản lý `DelayedAction`.
  - `rCount int`, `rNextChargeMS int64`: quản lý 2 tích trữ R (nạp `8000ms`, dùng cách nhau `4000ms`).
  - `counterReadyMS int64`: cooldown `250ms` cho nội tại phản đòn R (25% khi bị đánh thường).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset state, đặt `rCount = 2`.
  - `OnUseSkill`:
    - `0` (`314100`): đạn `physical` `1.0x`, `Speed: 560`, `Lifesteal: 0.25`, `BypassMPCost: true`.
    - `1` (`314201` E): `ClipTankMotion` lướt `360px` (`Speed: 720`, `MoveType: 3`), gắn `314202` (`1000ms`), đánh `AreaHitEvent` `rect` (`Radius: 360`, `HalfWidth: 36`, `1.67x physical`, `Lifesteal: 0.25`, `OnHitBuffs: {314212, 314213}`), `OnAreaHit`: nếu `hitCount > 0` gắn `314112 (+50% tốc chạy 1500ms)`.
    - `2` (`314301` Space): đánh `AreaHitEvent` `192px` (`2.68x physical`, `Lifesteal: 0.25`, `OnHitBuffs: {314303, 314304, 314305}`, `PushTargets: true` kéo nhẹ về `ctx.PosX, ctx.PosY`), `OnAreaHit`: nếu `hitCount > 0` gắn `314112`.
    - `10` (`314401` R): trừ 1 tích trữ (`rCount`), đánh `AreaHitEvent` `168px` (`1.0x physical`, `Lifesteal: 0.25`), `OnAreaHit`: nếu `hitCount > 0` gắn `314112`.
  - `OnTakeDamage`: nếu `!isSkill` và `now >= counterReadyMS` → đặt `counterReadyMS = now + 250`, với `25%` xác suất gắn `314121` & `314122` và lên lịch `DelayedAction` `50ms` nổ R `168px` `1.0x physical`.
  - `OnTick`: gắn `314101..314104` ở tick đầu tiên và nạp tích trữ R (`8000ms/charge`, tối đa 2).

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `physical`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `314100` (`1.0x`, hút máu `25%`) | **Khớp** | Đạn vật lý `Lifesteal: 0.25`, `Speed: 560` |
| Nội tại `314101` (4 buff, `+50%` tốc chạy `314112`, phản đòn `25%`) | **Xấp xỉ** | Khớp `314101..314104`, `314112`, phản đòn `25%` sau `50ms`; hút máu kỹ năng cố định `25%` và chưa cộng thêm `5%` máu mất bản thân / `5%` HP mục tiêu do `AreaHitEvent` chưa có biến `ownMissingHP`/`targetHP` |
| Chiêu E `314201` (lướt `360px` `ClipTankMotion`, `1.67x` + slow `75%`) | **Xấp xỉ** | Khớp lướt chặn tường, sát thương `1.67x physical`, `314212`/`314213` và `314112`; dùng `AreaHitEvent` hình chữ nhật `360x72` thay vì dừng lướt ngay tại mục tiêu đầu tiên |
| Chiêu Space `314301` (`2.68x` + khiêu khích `314303..314305`) | **Xấp xỉ** | Khớp `192px`, `2.68x physical`, `314303..314305` và kéo mục tiêu về phía Người Sói (`PushTargets`); chưa ép mục tiêu tự động bắn đòn đánh thường vào Người Sói |
| Chiêu R `314401` (2 tích trữ, `168px` `1.0x`) | **Xấp xỉ** | Khớp 2 tích trữ (`8000ms` nạp, `4000ms` CD), `168px` `1.0x physical` và `314112` khi trúng; chưa cộng `5%` máu đã mất bản thân |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/4314.{json,webp}`, `c/5314.{json,webp}`, `c/6314.{json,webp}` | External `243`, `244`, `245` | Đã dùng | Khung xe & thân xe Người Sói và skin |
| Icon Skill | `i/{s,s4}/werewolf_e_v1.webp`, `werewolf_r_v1.webp` | Skill `314201`, `314401` | Đã dùng | Icon chiêu E & R |
| UI / Minimap | `l/pvh/g31401..03.webp`, `m/{303,5303}/npc-4314*.webp` | UI trận, minimap | Đã dùng | Assets hiển thị UI/map |

- **Skin catalog (`skin_catalog.go`):** Đã có `10400` ánh xạ đầy đủ bộ skill/buff `314xxx -> 914xxx`.
