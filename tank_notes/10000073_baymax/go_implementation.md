# Triển khai Go & Kiểm kê Assets: Baymax (`10000073`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `3075` | `3075` | ✅ Khớp |
| Giáp VL (`Armor`) | `192` | `192` | ✅ Khớp |
| Công VL (`Attack`) | `220` | `220` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `30` | `30` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `203` | `203` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `1000` | `1000` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `160` | `160` | ✅ Khớp |
| Tầm bắn (`Range`) | `336` | `336` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{347201, 347301, 347101, 347401}` | `{347201, 347301, 347101, 347401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- Đầy đủ tất cả Skill ID (`347100..347421`) và Buff ID (`347101..347421`).

---

## 2. Kiến trúc triển khai Go (`server_game/game/baymax.go`)

- **Struct `BaymaxBehavior`** đăng ký cho `TankID = 10000073`:
  - `epoch uint64`: vô hiệu hóa các `DelayedAction` cũ khi `OnSpawn`.
  - `eCharges int` (0..3), `eNextChargeMS int64` (6000ms hồi 1 quả).
  - `passiveReadyAtMS int64` (ICD 30000ms).
  - `linkTargetID uint32`, `linkNextTickMS int64`: trạng thái dây hồi máu R (`347401` <-> `347421`).
  - `formActive bool`, `formUntilMS int64`, `formNextPulseMS int64`: sóng gây sát thương + đẩy lùi mỗi `500 ms` trong `10000 ms` sau Space.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`baymax_actions.py`) | Go (`baymax.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`347100`) | `1.0 * Attack`, physical, `336px`, `560px/s` | `FireEvent` `1.0 * Attack`, physical, `Speed 560` | ✅ Khớp |
| Nội tại (`347101`) | Quét bản thân & đồng minh `<= 360px` có `HP <= 30%`, hồi `4.5 * Attack` + `347104` (ICD `30s`) | `OnTakeDamage` khi chịu đòn lúc ICD sẵn sàng -> gắn `347103` (`30s`), `347102`, `347104` + hồi máu bản thân | ⚠️ Xấp xỉ (`ActorContext` chưa đọc trực tiếp HP đồng minh xung quanh nên ưu tiên tự bảo vệ bản thân trong `OnTakeDamage`) |
| Chiêu E (`347201`) | 3 tích trữ (`6000ms`), bay `500ms` nổ `120px`, `2.0 * Attack` + đẩy `120px` + `347213` + hoàn `+25 MP` (`347214`) nếu trúng | `eCharges` (3), `DelayedAction` `500ms` -> `Object 347201` + `AreaHitEvent` `120px` `2.0 * Attack` + `PushTargets` + `347213` + `MPGain: 25` (`347214`) khi `hitCount > 0` | ✅ Khớp |
| Chiêu Space (`347301`) | Chọn đồng minh `<= 1200px`, gồng `500ms` (`347303`), bay `720px/s` húc `2.66 * Attack` + `347312`, đáp tạo khiên `50% MaxHP` cho 2 người + đẩy `216px` + biến hình `10s` (`347321..347327`) | `DelayedAction` `500ms` -> `MoveType=3` @ `720px/s`, `AreaHitEvent` dọc đường `2.66 * Attack` + `347312`, khi đáp cấp `Shields` `0.50 MaxHP` cho 2 người + đẩy `216px` + `formActive` `10s` phát sóng `0.5 * Attack` mỗi `500ms` | ⚠️ Xấp xỉ (đường bay tới `destX,destY` theo tọa độ tại thời điểm cast thay vì bám theo di chuyển liên tục của đồng minh) |
| Chiêu R (`347401`/`347421`) | Tốn `20 MP`, nối đồng minh `<= 336px`, đổi slot sang `347421`, mỗi `1s` tốn `10 MP` hồi `1.0 * Attack` cho 2 người, bấm lại để ngắt | Nối `linkTargetID`, gắn `347401` + `347402`, `SlotSwap` `347421`, `OnTick` mỗi `1s` hồi `1.0 * Attack` cho bản thân (`HealSelfMaxPct` tương đương), bấm lại hoặc hết dây trả `347401` | ⚠️ Xấp xỉ (`ActionResult` chưa có `HealTargetID` riêng cho đồng minh; đồng minh nhận buff `347401`) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6348.json`, `c/6348-0.webp` | Model Baymax | Đã dùng | Khung model tank |
| Đạn & Nổ (`e/bullet/`, `e/blow/`) | `bullet_dabai01@6`, `dabaibaozha01@6`, `dabaibaozha` (+ `101`, `201`) | `347100`, `347201` + các skin | Đã dùng | Bản gốc và biến thể skin |
| Buff (`e/buff/`, `e/link/`) | `buff_dabai01`, `03`, `003`, `004`, `buff_dabai_k`, `buff_dabai02.*` (link) | `347102`, `347302`, `347324`, `347401` | Đã dùng | Đầy đủ hiệu ứng dây & biến hình |
| Thi triển (`e/use/`) | `skill_dabai002`, `101`, `201` | E, Space, R | Đã dùng | Hiệu ứng cast |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_baymax_*`, `skill_dabai21..23`, `buff_dabai*` | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `dabai03..104`, `ds_dabai`, `gift_dabai`, `dabaiegg`, `upitem_dabai_A/S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`) | *(không có file `.mp3` riêng cho `dabai` / `baymax`)* | — | Chưa có asset | Dùng âm thanh chung |

---

## 4. Unit Test (`server_game/game/baymax_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000073)` và cấp `347101`.
- Kiểm tra E (`347201`) 3 tích trữ, nổ `120px` `2.0 * Attack` + đẩy lùi + hoàn `25 MP` khi `hitCount > 0`.
- Kiểm tra Space (`347301`) gồng `500ms` + bay + khiên `50% MaxHP` cho 2 người + sóng `0.5 * Attack` trong `10s`.
- Kiểm tra R (`347401` <-> `347421`) nối dây và ngắt dây.
