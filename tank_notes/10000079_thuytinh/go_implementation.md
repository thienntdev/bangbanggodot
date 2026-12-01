# Triển khai Go & Kiểm kê Assets: Thủy Tinh (`10000079`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `2639` | `2639` | ✅ Khớp |
| Giáp VL (`Armor`) | `156` | `156` | ✅ Khớp |
| Công VL (`Attack`) | `107` | `107` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `18` | `18` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `158` | `158` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `249` | `249` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `30` | `30` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `800` | `800` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `160` | `160` | ✅ Khớp |
| Tầm bắn (`Range`) | `480` | `480` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{353201, 353301, 353111, 353101}` | `{353201, 353301, 353111, 353101}` | ✅ Khớp |

### 1.2. Dữ liệu Skill, Buff & Skin (`skill_effect_data.go`, `buff_data.go`, `skin_catalog.go`)
- Đầy đủ Skill ID (`353100..353601`), Buff ID (`353111..353601`), và skin `10651` (`353xxx -> 477xxx`).

---

## 2. Kiến trúc triển khai Go (`server_game/game/thuytinh.go`)

- **Struct `ThuyTinhBehavior`** đăng ký cho `TankID = 10000079`:
  - `epoch uint64`, `spawnBuffSent bool`, `iceActive bool`, `iceReadyAtMS int64`, `wallActive bool`, `wallUntilMS int64`, `marks map[uint32]ttMark`, `frozenTargets map[uint32]int64`, `freezeConsumed map[uint32]bool`.
- **Mở rộng nhỏ ở `buff_system.go` (`checkDeathRescueLocked`):**
  - Hỗ trợ cứu nguy `353111 (Băng Phong Chi Tâm)` khi không có `353124 (ICD 15s)` -> giữ `HP = 1` và báo `ctx.Rescued = true` vào `ThuyTinhBehavior.OnTakeDamage` để đóng băng bản thân `2000 ms` + hồi `4 * 3.75% MaxHP`.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`thuytinh_actions.py`) | Go (`thuytinh.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`353100`) | `1.0 * EnergyAtk`, `energy`, `480px`, +1 tầng dấu ấn | `FireEvent` `1.0 * EnergyAtk`, `energy`, `Speed 686`, `OnBulletHit` +1 tầng dấu ấn | ✅ Khớp |
| Nội tại (`353111`) cứu nguy | `HP=0` (ICD `15s`) -> giữ `1 HP`, bất tử/trói `2s`, hồi `4 x 3.75% MaxHP` | `checkDeathRescueLocked` cứu `HP=1`, `OnTakeDamage` đóng băng `2s` (`ImmuneMS: 2000`, `353121..353125`) + `4` đợt `3.75% MaxHP` | ✅ Khớp |
| Dấu ấn & Đóng băng (`353205`) | 4 tầng `353200..353204` -> tầng 5 đóng băng `2s` (`353205`) + miễn đóng băng `4s` (`353403`) | `addMarksLocked` gắn `353200..353204` & `353205` + `353403` | ✅ Khớp |
| Chiêu E (`353201`↔`353501`) | Dải `216x72` `2.21 * EnergyAtk` + 2 dấu ấn, dựng tường nước `648px` (`4s`) + swap `353501` để hủy sớm | `AreaHitEvent` `"rect"` `2.21 * EnergyAtk` + `ObjectEvent 353205` (`DestroyOnExpire: true`) + `SlotSwap` `353501` | ⚠️ Xấp xỉ (tạo `SceneItem 353205` hiển thị tường nước thay vì sinh 9 block NPC vật lý chặn đường) |
| Chiêu Space (`353301`) | Gồng `50ms`, xoáy `288px` (`4s`, 8 đợt `0.81 * EnergyAtk` + dấu ấn + `353304` + hồi `0.5 * EnergyAtk` cho bản thân) | `DelayedAction` `50ms` -> `ObjectEvent 353301` (`4s`) + 8 đợt `AreaHitEvent` `288px` `0.81x` + `353304` + hồi `0.5 * EnergyAtk` | ✅ Khớp |
| Chiêu R (`353101`) | Nổ `192px` `1.75 * EnergyAtk` + 1 dấu ấn; nếu mục tiêu đang đóng băng (`353205`) gây thêm `2.25x + 15% missing HP` & reset CD R | `AreaHitEvent` `192px` `1.75x` + kích nổ `2.25x + 15% missing HP` cho mục tiêu đang đóng băng & reset CD R (`CooldownMS: 0`) | ✅ Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6354.json`, `c/6354-0.webp` | Model Thủy Tinh | Đã dùng | Khung model tank |
| Đạn (`e/bullet/`) | `bullet_haiyao01@4`, `02@6`, `03@4` (+ `_pf01`, `_pf02`) | `353100`, `353301`, `353601` | Đã dùng | Bản gốc & skin `10651` |
| Buff (`e/buff/`) | `buff_haiyao01..06` | Dấu ấn 1–5 & hiệu ứng R | Đã dùng | Đầy đủ hiệu ứng |
| SceneItem (`e/item/`) | `si_haiyao01`, `si_haiyao02` (+ `_pf01`, `_pf02`) | `353205` (Tường nước), `353301` (Xoáy nước) | Đã dùng | Vật thể E & Space |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_haiyao01..03`, `buff_haiyao00..06` | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `haiyao03..05`, `haiyao_pf01/02`, `ds_haiyao`, `haiyaoegg`, `upitem_haiyao_S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`, `s/d/`) | `haiyao_e_01_user_v1.mp3`, `e_02`, `e_03`, `k_01`, `p_user_v1`, `thuy_tinh_haiyao_r_v1.mp3` | E / Đánh thường / Bị động / R | Đã dùng | Audio combat Thủy Tinh |

---

## 4. Unit Test (`server_game/game/thuytinh_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000079)` và cấp `353111`.
- Kiểm tra đánh thường `353100` cộng 5 tầng dấu ấn -> đóng băng `353205` (`2s`) + miễn nhiễm `353403`.
- Kiểm tra nội tại `353111` cứu nguy `checkDeathRescueLocked` giữ `HP = 1` + `OnTakeDamage` đóng băng bản thân `2s` + hồi `4 x 3.75% MaxHP`.
- Kiểm tra E (`353201` ↔ `353501`), Space (`353301` 8 đợt `0.81x`), R (`353101` kích nổ mục tiêu đóng băng + reset CD R).
