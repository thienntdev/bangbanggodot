# Sát Thủ (`10000048`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2175` | `2175` | Khớp |
| `Armor` | `161` | `161` | Khớp |
| `Attack` | `273` | `273` | Khớp |
| `Pierce` | `49` | `49` | Khớp |
| `EnergyDef` | `161` | `161` | Khớp |
| `EnergyAtk` | `107` | `107` | Khớp |
| `EnergyPen` | `18` | `18` | Khớp |
| `FireRateMS` | `1000` | `1000` | Khớp |
| `MoveSpeed` | `170` | `170` | Khớp |
| `Range` | `408` | `408` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{322201, 322301, 322101, 322401}` | `{322201, 322301, 322101, 322401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `322100`: `MpCost=0`, `Range=408`, `LifeTime=700`, `1.0x physical`. Khớp.
  - `322201` (E): `CoolTime=10000`. Khớp.
  - `322301` (Space): `CoolTime=6000`, `Dash=240`; `322311`: `Range=300`; `322321`: `1.5x..1.8x`. Khớp.
  - `322401` (R): `CoolTime=8000`, `Range=480`, `LifeTime=500`, `Ready=100`, `1.25x physical`. Khớp.
- `buff_data.go`: Đầy đủ `322101..322103`, `322113`, `322201..322204`, `322211..322214`, `322302..322307`, `322322`, `322402..322409`, `322412`, `322422`, `322431`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/assassin.go`)

- **Struct `AssassinBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`: gắn `322102`, `322103` ở tick đầu tiên và hủy `DelayedAction` khi bị ngắt.
  - `stealthEndMS int64`, `ambushEndMS int64`: quản lý tàng hình E (`12000ms`) và buff rời tàng hình `322211..322214` (`3000..5000ms`, `ForceCrit: true`, `CritMultiplier: 1.5`).
  - `spaceCount int`, `spaceNextChargeMS int64`, `recastEndMS int64`: quản lý 3 tích trữ Space (`6000ms/charge`, CD `1000ms`) và cửa sổ Recast `322311` (`3000ms`).
  - `rMarks map[uint32]int64`, `rFirstProc map[uint32]bool`: theo dõi dấu ấn R (`3000ms`) trên từng mục tiêu để kích hoạt `+25%` sát thương, hồi máu `1.5 * Attack` + choáng `322431` (`1000ms`) ở đòn đánh thường/Space2 đầu tiên.
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state, đặt `spaceCount = 3`.
  - `OnUseSkill`:
    - `0` (`322100`): phá tàng hình E (cấp `322211..322214` + `DamageReducePct: 0.25`), bắn đạn `physical` `1.0x`, nếu đang có `ambushEndMS` bật `ForceCrit: true, CritMultiplier: 1.5`.
    - `1` (`322201` E): bật tàng hình `12000ms`, gắn `322201..322204`.
    - `2` (`322301` / `322311` Space):
      - Space1: trừ 1 tích trữ, `ClipTankMotion` lộn `240px` (`MoveType: 4`, `Speed: 720`), bật `recastEndMS = now + 3000`, `SlotSwap` slot 2 → `322311`, gắn `322302..322307`.
      - Space2 (`recast`): `BypassCooldown: true`, phá tàng hình E, lướt `300px` (`MoveType: 3`), đánh `AreaHitEvent` `rect` `300x72` (`1.8x physical`, `ForceCrit` nếu có `322212`, `OnHitBuffs: {322322, 322323}`), trả slot 2 về `322301`.
    - `10` (`322401` R): phá tàng hình E, gồng `100ms`, `DelayedAction` `100ms` bắn phi tiêu xuyên `1.25x physical` (`Speed: 960`, `Piercing: true`).
  - `OnBulletHit`:
    - `322100`: nếu mục tiêu có dấu ấn R còn hạn và chưa proc lần đầu → hồi máu (`HealSelfMaxPct` tương ứng `1.5 * Attack`) + gắn `322422` & choáng `322431` (`1000ms`).
    - `322401` (R): gắn `322402..322409` (`3000ms`) và đánh dấu `rMarks[targetID] = now + 3000`.
  - `OnKill`: reset CD E (`1`) và R (`10`), gắn `322113 (+200% tốc chạy 2000ms)`.
  - `OnTick`: gắn `322102, 322103` ở tick đầu tiên và nạp tích trữ Space (`6000ms/charge`, tối đa 3).

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc, hệ `physical`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `322100` & chí mạng `1.5x` sau E | **Khớp** | Đạn `physical`, `ForceCrit: true, CritMultiplier: 1.5` khi rời tàng hình E |
| Nội tại `322101` (Reset CD E & R + `322113` khi hạ gục) | **Xấp xỉ** | Khớp reset CD E/R và `322113` trong `OnKill`; chưa kiểm tra điều kiện cô lập `300px` vì `ActorContext` chưa có danh sách đồng minh |
| Chiêu E `322201` (Tàng hình `12s` + buff rời tàng hình `322211..322214`) | **Khớp** | Đủ bộ buff tàng hình `12s` và kích hoạt `322211..322214` + `DamageReducePct: 0.25` khi phá tàng hình |
| Chiêu Space `322301` -> Recast `322311` (`3` tích trữ, lộn `240px` -> đâm `1.8x`) | **Khớp** | Đủ 3 tích trữ, `SlotSwap` Recast `322311`, lướt `ClipTankMotion`, `1.8x physical` + `322322`/`322323` |
| Chiêu R `322401` (Gồng `100ms`, xuyên `1.25x`, dấu ấn `322402..322409`, proc choáng `322431`) | **Xấp xỉ** | Khớp gồng `100ms`, `Piercing: true`, `322402..322409`, proc hồi máu + `322431` ở đòn đánh thường; chưa nổ `20% missingHP` chuẩn sau `3000ms` |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/6322.{json,webp}` | Skin External `335` | Đã dùng | Khung & thân xe skin Sát Thủ |
| Đạn FX | `cike`, `bullet_cike02@4`, `cike_bullet_pf01`, `_pf02`, `_pf12@6` | `322100`, `322401` & skin | Đã dùng | FX phi đao & thủ nỗ |
| Buff FX | `buff_cike01..08` (+ `_pf01..03`) | `322201`, `322403`, `322412` | Đã dùng | FX tàng hình & dấu ấn R |
| Âm thanh | `s/f/anyingcike_e_01..03.mp3`, `anyingcike_r.mp3`, `anyingcike_r_02.mp3` | E, Space, R | Đã dùng | 5 file audio combat |
| UI / Kho | `i/b/*`, `l/it/*cike*`, `l/pvh/g32201..03.webp`, `l/t/cike*`, `e/face/cike*` | UI buff, kho, skin | Đã dùng | Assets UI client |
