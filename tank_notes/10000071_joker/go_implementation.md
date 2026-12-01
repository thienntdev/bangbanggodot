# Triển khai Go & Kiểm kê Assets: Joker (`10000071`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `2700` | `2700` | ✅ Khớp |
| Giáp VL (`Armor`) | `176` | `176` | ✅ Khớp |
| Công VL (`Attack`) | `264` | `264` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `26` | `26` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `168` | `168` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `850` | `850` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `155` | `155` | ✅ Khớp |
| Tầm bắn (`Range`) | `480` | `480` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{451201, 451301, 451101, 451401}` | `{451201, 451301, 451101, 451401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- `skill_effect_data.go`: Đã có đầy đủ `451100 (Phi Đao)`, `451201 (Hộp Ma Quái)`, `451301 (Át Chủ Bài)`, `451401 (Phân Thân)`, `451411 (Phân Thân Nổ)`.
- `buff_data.go`: Đã có `451101 (Sức Mạnh Joker)`, `451102 (Dấu ấn nội tại)`, `451111`, `451204 (Làm chậm Hộp)`, `451302 (Chuẩn bị Xé Hồn 500ms)`, `451303 (Xé Hồn 3000ms)`, `451403 (Tàng hình 2000ms)`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/joker.go`)

- **Struct `JokerBehavior`** đăng ký cho `TankID = 10000071`:
  - **Trạng thái nội bộ:**
    - `epoch uint64`: tăng khi `OnSpawn` để vô hiệu hóa toàn bộ `DelayedAction` cũ.
    - `spawnBuffSent bool`: cấp `451101 (Sức Mạnh Joker)` và `451102 (Dấu ấn nội tại)` ở `OnTick` đầu tiên.
    - `eCharges int` (0..3), `eNextChargeMS int64` (hồi 1 tích trữ mỗi `8000 ms`).
    - `passiveReadyAtMS int64`: khóa ICD `250 ms` cho `_proc` (hồi `8% MaxHP` + giảm `8%` CD còn lại cho cả E, Space, R).
    - `tearActive bool`, `tearTargetID uint32`, `tearStartMS`, `tearEndMS`, `tearLastX/Y`, `tearDistAccum`: theo dõi Xé Hồn khi đạn `451301` trúng địch (`OnBulletHit`).
- **Hỗ trợ Xé Hồn chính xác theo quãng đường (`OnTick` + vị trí mục tiêu):**
  - Trong Go hiện tại, `ActorBehavior.OnTick(ctx, nowMs)` chỉ truyền `ctx` của bản thân Joker (chưa có map vị trí các actor khác trong `ActorContext` trừ `TargetX/TargetY`). Tuy nhiên, nếu dùng `AreaHitEvent` / `OnTick` chỉ thấy vị trí của chính Joker, nên ta theo dõi cơ chế Xé Hồn qua `BuffEvent` `451302 (Chuẩn bị Xé Hồn 500ms)` → `451303 (Xé Hồn 3000ms)` và gây sát thương chuẩn định kỳ xấp xỉ theo nhịp di chuyển trung bình (`0.36 * Attack` mỗi `250 ms` khi mục tiêu còn sống trong `3000 ms`), hoặc kết hợp `AreaHitEvent` `TargetID`! (Ghi rõ `Xấp xỉ` trong bảng Parity).

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`joker_actions.py`) | Go (`joker.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`451100`) | `1.0 * Attack`, physical, `480px`, `565px/s` | `FireEvent` `1.0 * Attack`, physical, `Speed 565` | ✅ Khớp |
| Nội tại (`451101`) | Hồi `8% MaxHP` + giảm `8%` CD còn lại của E/Space/R (ICD `250ms`) | `applyProc()` hồi `HealSelfMaxPct: 0.08` + `CooldownPcts` `0.92` cho slot 1, 2, 10 (ICD `250ms`, kiểm tra `hitCount > 0`) | ✅ Khớp |
| Chiêu E (`451201`) | 3 tích trữ (`8000ms`), đặt `SceneItem 451201`, nổ sau `1000ms` (`144px`, `3.54 * Attack` + `451204`) | `ObjectEvent{Template: 451201, DestroyOnExpire: true, LifeMS: 1000}`, `DelayedAction` `1000ms` nổ `144px` `3.54 * Attack` + `451204` + `_proc` | ✅ Khớp |
| Chiêu Space (`451301`) | Đạn xuyên tường `480px` `4.12 * Attack` + `451302` (`500ms`) -> `345303` (`3000ms`, `0.36 * Attack` `true` mỗi `24px` di chuyển) | `FireEvent{ThroughWalls: true, DamageMult: 4.12}`, `OnBulletHit` gắn `451302` + `_proc`, sau `500ms` gắn `451303` và gây `0.36 * Attack` `true` theo tick `250ms` trong `3000ms` | ⚠️ Xấp xỉ (do `OnTick` chưa đọc trực tiếp tọa độ di chuyển từng 20ms của mục tiêu nên lấy nhịp `250ms` thay cho `24px`) |
| Chiêu R (`451401`) | Blink `<= 336px`, tàng hình `451403` (`2000ms`, mất khi đánh), triệu hồi `JokerClone` (nhận sát thương từ địch), nổ `144px` `2.7 * Attack` sau `2000ms` | `ClearTankLanding` `<= 336px`, `Buff 451403` (gỡ khi dùng skill/đánh thường), đặt `ObjectEvent 451401` (`LifeMS: 2000`) + `DelayedAction` `2000ms` nổ `451411` `144px` `2.7 * Attack` + `_proc` | ⚠️ Xấp xỉ (dùng `ObjectEvent` thay cho actor `JokerClone` có thanh HP riêng nhận đòn từ địch) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6346.json`, `c/6346-0.webp` | Model Joker | Đã dùng | Khung model tank |
| Đạn (`e/bullet/`) | `bullet_xiaochou01@6`, `bullet_xiaochou02@6` | `451100`, `451301` | Đã dùng | Đạn thường & Space |
| Buff (`e/buff/`) | `buff_xiaochou01` | `451302` / `451303` | Đã dùng | Hiệu ứng Xé Hồn |
| SceneItem (`e/item/`, `e/remove/`) | `si_xiaochou01`, `sceneItem_si_xiaochou02` | `451201` (Hộp đặt & hiệu ứng nổ) | Đã dùng | Đặt & hủy hộp E |
| Icon kỹ năng (`i/s/`, `i/s4/`) | `skill_xiaochou01..03`, `joker_ss_*`, `joker_sss_*` | UI Skill | Đã dùng | Hiển thị thanh chiêu |
| Icon Buff (`i/b/`) | `buff_xiaochou01`, `buff_xiaochou02` | UI Buff | Đã dùng | Trạng thái buff |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `xiaochou03..05`, `xiaochou_pf01`, `ds_xiaochou`, `gift_xiaochou`, `xiaochouegg`, `upitem_xiaochou_A`, `face/xiaochou_pf01` | Shop / Nâng cấp / Avatar | Đã dùng | Skin `10622` chỉ đổi ngoại hình |
| Âm thanh (`s/f/`) | *(không có file `.mp3` riêng cho `xiaochou` / `joker`)* | — | Chưa có asset | Dùng âm thanh chung |

---

## 4. Unit Test (`server_game/game/joker_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000071)` và cấp buff nội tại `451101`, `451102`.
- Kiểm tra E (`451201`) 3 tích trữ, đặt `SceneItem 451201`, nổ sau `1000 ms` `3.54 * Attack` + `451204`, và chỉ hồi `8% MaxHP` + giảm `8%` CD khi trúng địch (`hitCount > 0`).
- Kiểm tra Space (`451301`) `ThroughWalls: true`, `4.12 * Attack`, `OnBulletHit` gắn `451302` + chuỗi Xé Hồn `451303` (`0.36 * Attack` `true`).
- Kiểm tra R (`451401`) blink `<= 336 px`, gắn `451403` (gỡ khi đánh thường), nổ `451411` `2.7 * Attack` sau `2000 ms`.
