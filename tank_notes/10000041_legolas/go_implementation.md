# Legolas (`10000041`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2275` | `2275` | Khớp |
| `Armor` | `132` | `132` | Khớp |
| `Attack` | `266` | `266` | Khớp |
| `Pierce` | `27` | `27` | Khớp |
| `EnergyDef` | `108` | `108` | Khớp |
| `EnergyAtk` | `107` | `107` | Khớp |
| `EnergyPen` | `18` | `18` | Khớp |
| `FireRateMS` | `500` | `500` | Khớp |
| `MoveSpeed` | `175` | `175` | Khớp |
| `Range` | `552` | `552` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{315201, 315301, 0, 315401}` | `{315201, 315301, 0, 315401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `315100`: `MpCost=0`, `Range=580`, `FlyRange=580`, `LifeTime=700`, `1.5x physical`. Khớp.
  - `315201`: `CoolTime=6000`, `Range=600`, `LifeTime=600`, `2.01x physical`. Khớp.
  - `315301`: `CoolTime=25000`, `Range=600`, `LifeTime=700`, `4.37x physical`. Khớp.
  - `315401`: `CoolTime=10000`, `Range=600`, `Ready=200`, `Radius=144`; `315404`: `0.75x physical`. Khớp.
- `buff_data.go`: Đầy đủ `315101..315104`, `315112`, `315121`, `315203`, `315305`, `315405`, `315411`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/legolas.go`)

- **Struct `LegolasBehavior`:**
  - `castEpoch uint64`, `rReady bool`: kiểm soát gồng `200ms` của R và hủy `DelayedAction` khi chết/ngắt.
  - `eCount int`, `eNextChargeMS int64`: 3 tích trữ chiêu E (nạp `6000ms/charge`, CD `1000ms`).
  - `marks map[uint32]int`, `markExp map[uint32]int64`: theo dõi tầng Ma Pháp Ấn Ký (`315101..315103`) theo từng `targetID`.
  - `eHits map[uint32]int64`: theo dõi ấn ký `315203` (`5000ms`) để kích hoạt đẩy lùi ở lần trúng thứ 2 của E.
  - `rainActive bool`, `rainX, rainY int16`, `rainNextMS int64`, `rainEndMS int64`, `rainTicks int`: quản lý 4 nhịp mưa tên R (`750ms/nhịp`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state, đặt `eCount = 3`.
  - `OnUseSkill`:
    - `0` (`315100`): đạn `physical` `1.5x`, `Speed: 1243`, `BypassMPCost: true`.
    - `1` (`315201` E): trừ 1 tích trữ, bắn đạn xuyên `2.01x physical`, `Speed: 1000`, `Piercing: true`.
    - `2` (`315301` Space): bắn đạn `4.37x physical`, `Speed: 857`, đặt pháp trận `315304` (`2000ms`) trói chân `315305`.
    - `10` (`315401` R): gồng `200ms` (`Ready: 1`, `315411`), `DelayedAction` `200ms` đặt `315402` (`500ms`) → sau `500ms` đặt `315403` (`3000ms`) và kích hoạt 4 nhịp mưa tên `0.75x physical` + `315405`.
  - `OnBulletHit`:
    - `315100`: tăng tầng ấn ký (`315101..315103`) và gắn `315121 (+30% tốc chạy 1500ms)` lên Legolas.
    - `315201` (E): kích nổ ấn ký (tầng 1 `0.5x`, tầng 2 `1.0x`, tầng 3 `400ms` nổ `144px` `2.0x` với `Lifesteal: 0.5`), và kiểm tra `315203` lần 2 để đẩy lùi `72px`.
    - `315301` (Space): kích nổ ấn ký + đặt pháp trận trói chân `315304` (`2000ms`, `315305`).
  - `OnTick`: nạp tích trữ E (`6000ms/charge`, tối đa 3) và bắn 4 nhịp mưa tên R mỗi `750ms`.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `physical`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `315100` (`1.5x`, `Speed: 1243`, tích ấn ký + `315121`) | **Xấp xỉ** | Khớp `1.5x`, tích `315101..315103` và `315121`; `FireEvent` chưa có flag `ThroughWalls` riêng |
| Kích nổ Ấn Ký (`0.5x`, `1.0x`, tầng 3 nổ `144px` `2.0x` + `Lifesteal 0.5`) | **Xấp xỉ** | Tầng 1-2 kích nổ qua `AreaHitEvent` bán kính nhỏ `72px` quanh caster khi `OnBulletHit` (thay vì chọn riêng `targetID`), tầng 3 nổ đúng `144px` `2.0x` sau `400ms` |
| Chiêu E `315201` (3 tích trữ, `2.01x`, `Piercing`, lần 2 đẩy lùi) | **Xấp xỉ** | Khớp 3 tích trữ, `2.01x`, `Piercing: true` và logic `315203`; đẩy lùi lần 2 kích hoạt `AreaHitEvent` `PushTargets` |
| Chiêu Space `315301` (`4.37x` + pháp trận `315304` trói `315305`) | **Xấp xỉ** | Đặt pháp trận `315304` quanh vị trí va chạm (`AreaHitEvent` + `OnHitBuffs: 315305`) |
| Chiêu R `315401` (gồng `200ms`, `500ms` mở màn, 4 nhịp `0.75x` + `315405`) | **Khớp** | Đủ chuỗi `200ms` -> `500ms` -> 4 nhịp `750ms` `144px` `0.75x physical` + `315405` |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/4315.{json,webp}`, `c/5315.{json,webp}`, `c/6315.{json,webp}` | External `263`, `264`, `265` | Đã dùng | Khung xe & thân xe Legolas và skin |
| Đạn & Skill FX | `bullet_jinglingwanzi`, `_e@4`, `_k@4`, `skill_jinglingwangzi_*` | `315100`, `315201`, `315301` | Đã dùng | Đầy đủ FX tên thường, E, Space |
| Buff FX | `buff_jinglingwangzi_b01..b03`, `b11`, `e01`, `k01`, `r01` + `_pf02_`, `_mtt_` | `315101..315103`, `315112`, `315203`, `315305`, `315405` | Đã dùng | FX ấn ký và các skin |
| Âm thanh | `s/f/jinglingwangzi1.mp3` | Skill / Đánh thường | Đã dùng | Audio combat |
| Icon Skill / Buff | `i/b/*`, `i/s/*`, `i/s4/*` (gồm `_cupid_`, `_mtt_`, `_pf01_`, `_pf02_`) | `315201`, `315301`, `315401` | Đã dùng | Icon UI |
