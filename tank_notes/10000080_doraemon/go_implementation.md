# Triển khai Go & Kiểm kê Assets: Doraemon (`10000080`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `2500` | `2500` | ✅ Khớp |
| Giáp VL (`Armor`) | `126` | `126` | ✅ Khớp |
| Công VL (`Attack`) | `107` | `107` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `18` | `18` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `146` | `146` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `241` | `241` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `27` | `27` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `950` | `950` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `160` | `160` | ✅ Khớp |
| Tầm bắn (`Range`) | `480` | `480` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{354201, 354301, 354101, 354401}` | `{354201, 354301, 354101, 354401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- Đầy đủ Skill ID (`354100..354401`) và Buff ID (`354101..354404`).

---

## 2. Kiến trúc triển khai Go (`server_game/game/doraemon.go`)

- **Struct `DoraemonBehavior`** đăng ký cho `TankID = 10000080`:
  - `epoch uint64`, `spawnBuffSent bool`, `passiveReadyAtMS int64`, `flightUntilMS int64`, `readyUntilMS int64`, `eMarks map[uint32]int64`, `spaceMarks map[uint32]int64`.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`doraemon_actions.py`) | Go (`doraemon.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`354100`) | `1.0 * EnergyAtk`, `energy`, `480px`, `686px/s` | `FireEvent` `1.0 * EnergyAtk`, `energy`, `Speed 686` | ✅ Khớp |
| Nội tại (`354101`) | `354111` (+25% tốc `2s`) khi nhận đòn; `HP < 30%` bay `4s` (`354121..354126`, ICD `30s`) | `OnTakeDamage` gắn `354111`, khi ICD sẵn sàng kích hoạt `354121..354126` (`4s`) và dùng chiêu hủy bay (`354131`) | ⚠️ Xấp xỉ (`OnTakeDamage` chưa đọc trực tiếp `state.HP < 0.3 * MaxHP`) |
| Chiêu E (`354201`) | Đặt bẫy (`500ms` mở), `84px` (`3s`, 6 đợt `0.5 * EnergyAtk` + `354203/354204/354208` lên địch; giải CC + hồi máu/MP đồng minh) | `DelayedAction` `500ms` -> `Object 354203` (`3s`) + 6 đợt `AreaHitEvent` `84px` `0.5 * EnergyAtk` + `354203/354204/354208` + giải CC/hồi máu bản thân khi đứng trong bẫy | ⚠️ Xấp xỉ (chưa hồi đồng minh ngoài bản thân trong `AreaHitEvent`) |
| Chiêu Space (`354301`) & Phản ứng E+Space | Gồng `50ms`, cầu xuyên tường `168px` `3.35 * EnergyAtk`, kéo vào tâm, gắn `354303`; nếu có `354208` -> `10% MaxHP` chuẩn + trói `354304` | `DelayedAction` `50ms` -> `FireEvent 354301` `ThroughWalls: true`, `OnBulletHit` nổ `168px` `3.35 * EnergyAtk` + `PushTargets` vào tâm + `354303` + phản ứng `10%` + `354304` | ✅ Khớp (kích hoạt phản ứng qua `MarkBuff: 354208` hoặc theo dõi cặp dấu ấn) |
| Chiêu R (`354401`) | Đặt cổng `354401` (`4s`), đồng minh/bản thân vào cổng -> ẩn `1s` dịch chuyển về Doraemon + hồi `2.13 * EnergyAtk` | Đặt `ObjectEvent 354401` (`4s`, `DestroyOnExpire: true`) tại đích | ⚠️ Xấp xỉ (`OnTick` chưa quét va chạm đồng minh bước vào `SceneItem` cổng) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6355.json`, `c/6355-0.webp` | Model Doraemon | Đã dùng | Khung model tank |
| Đạn & Nổ (`e/bullet/`, `e/blow/`) | `bullet_lanpangzi01..03`, `lanpangzi*bullet_blow` (+ `_pf01`, `_pf02`) | `354100`, `354301`, `354401` | Đã dùng | Đầy đủ bản gốc & skin |
| Buff (`e/buff/`) | `buff_lanpangzi01`, `buff_lanpangzi_b` | `354304`, `354121` | Đã dùng | Trói chân & Chong chóng tre |
| SceneItem (`e/item/`, `e/remove/`) | `si_lanpangzi01`, `021`, `022`, `sceneItem_si_lanpangzi02` | `354401`, `354201..354203`, `354305` | Đã dùng | Cổng, bẫy & cảnh báo |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_lanpangzi01..03`, `buff_lanpangzi01..03` | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `lanpangzi03..05`, `lanpangzi_pf01/02`, `lanpangziegg`, `upitem_lanpangzi_S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`) | *(không có file `.mp3` riêng cho `lanpangzi` / `doraemon`)* | — | Chưa có asset | Dùng âm thanh chung |

---

## 4. Unit Test (`server_game/game/doraemon_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000080)` và cấp `354101`.
- Kiểm tra E (`354201`) mở bẫy sau `500ms` -> 6 đợt `0.5 * EnergyAtk` + `354203`, `354204`, `354208`.
- Kiểm tra Space (`354301`) cầu xuyên tường -> nổ `168px` `3.35 * EnergyAtk` + kéo về tâm + `354303`.
- Kiểm tra R (`354401`) đặt `ObjectEvent 354401` (`4000ms`).
- Kiểm tra nội tại `OnTakeDamage` gắn `354111` + kích hoạt Chong Chóng Tre `354121..354126`.
