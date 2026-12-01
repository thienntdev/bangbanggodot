# Iron Man (`10000001`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/ironman_actions.py` (228 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Vật lý (`physical`)** toàn bộ bộ kỹ năng (Đánh thường, Khiên nổ, E, Space, R).
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`363201`), Space (`363301`), R (`363401`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:22` đang để `MP: 100` mặc định, nhưng các chiêu không tiêu hao MP).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Iron Man (`10000001`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:22`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:22`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000001` | `10000001` | Khớp | Người Sắt (Iron Man) |
| `nExternal` | `123` | — | Khớp | Ngoại hình gốc |
| `HP` | `2325` | `2325` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `150` | `150` | Khớp | |
| `Attack` (Công vật lý) | `238` | `238` | Khớp | Power gốc cho mọi chiêu `physical` |
| `Pierce` (Xuyên giáp) | `30` | `30` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `150` | `150` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `EnergyPen` (Xuyên năng lượng) | `18` | `18` | Khớp | |
| `FireRateMS` (Tốc đánh) | `900` | `900` | Khớp | `900ms` / phát |
| `MoveSpeed` (Tốc chạy) | `170` | `170` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `480` | `480` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:5` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `363100` | Tên Lửa Thép | `0` | `900ms` (`FireRateMS`) | Đạn tầm `480px`, life `700ms`, `1.0x physical` |
| Passive | `363101` | Khiên Năng Lượng | — | `15000ms` (hồi khiên) | Khiên `363102 (Khiên 30% MaxHP)`, vỡ khiên nổ `300px` (`2.36x physical`) |
| Slot 1 (E) | `363201` | Phi Đạn Không Kích | `0` | `8000ms` | Gồng `100ms`, tầm `600px`, mưa tên lửa `3000ms` (`6` đợt x `500ms`), bán kính `144px` (`0.75x`), gắn `363206 (Đánh dấu giảm hồi máu 50%)`; có `363402` -> thêm `363203 (Choáng 1000ms)` |
| Slot 2 (Space) | `363301` / `363601` | Tia Hủy Diệt | `0` | `20000ms` | Gồng `50ms`, làm mới khiên `363102 (30% MaxHP)`, đứng yên chiếu tia `363501` dài `600px` rộng `48px` trong `4000ms` (`20` nhịp x `200ms`, `1.25x physical` + `25%` hút máu). Sau `1000ms` bấm `363601` để hủy sớm |
| Slot 10 (R) | `363401` | Năng Lượng Hạt Nhân | `0` | `6000ms` | Gồng `100ms`, đạn tầm `600px` tốc `800`, `2.67x physical`, gắn `363402 (Đánh dấu combo 1000ms)` + `363403 (Làm chậm 75% 2500ms)`; có `363206` -> thêm `363203 (Choáng 1000ms)` |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`ironman_actions.py`)

### 2.1. Nội tại (`363101` / `363102`) — Khiên Năng Lượng Phản Kích
- **Khi Spawn (`on_spawn`):** Tăng `shield_epoch` và cấp `363102 (Khiên hấp thụ 30% MaxHP)`.
- **Khi Khiên vỡ (`on_shield_break` với `template == 363102`):**
  - Tăng `shield_epoch`.
  - Gắn `363104 (Hiệu ứng nổ khiên 500ms)`.
  - Nếu còn sống: gắn `363103 (Chờ hồi khiên 15000ms)` và đặt timer `shield_return` sau `15000ms` (nếu hết 15s còn sống và `shield_epoch` không đổi -> hồi lại khiên `363102 (30% MaxHP)`).
  - **Sát thương nổ khiên:** Gây `2.36 * attack` (`physical`) cho toàn bộ địch trong bán kính `300px`.

### 2.2. Đánh thường (`363100`)
- Bắn đạn thường `363100`, tầm `480px`, life `700ms`, tốc `~686` (`700` trong `skill_effect_data.go`), gây `1.0 * attack` (`physical`).

### 2.3. Kỹ năng E (`363201`) — Phi Đạn Không Kích
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `8000ms`, tầm chọn `600px`, `iReadyTime = 100ms`.
- **Cơ chế:**
  - Sau `100ms` gồng (`prepared`): tạo `SceneItem` `363201 (Vùng cảnh báo không kích)` tại điểm đích.
  - Sau `50ms` (`area_start`): thay bằng `SceneItem` `363204 (Vùng mưa tên lửa 3000ms)`.
  - Mỗi `500ms` trong `3000ms` (`area_tick`, `6` lần): gây `0.75 * attack` (`physical`) trong bán kính `144px`.
  - **Combo & Debuff:**
    - Nếu mục tiêu đang có `363402 (Đánh dấu từ R 1000ms)` -> gắn `363203 (Choáng 1000ms)`.
    - Gắn `363206 (Đánh dấu E: giảm 50% hiệu quả hồi máu 1000ms)` lên mục tiêu trúng chiêu.
  - Sau `3000ms` (`area_end`): xóa `SceneItem` `363204`.

### 2.4. Kỹ năng Space (`363301` -> `363601`) — Tia Hủy Diệt
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `20000ms`, `iReadyTime = 50ms`.
- **Bị động kèm theo:** Khi bắt đầu chiếu tia (`prepared`), gỡ `363103 (Chờ hồi khiên)` và **làm mới ngay `363102 (Khiên 30% MaxHP)`**.
- **Cơ chế Channel (`4000ms`):**
  - Gắn `CHANNEL_BUFFS`:
    - `363301 (Trạng thái kênh tia hủy diệt 4000ms)`
    - `363302 (Miễn nhiễm khống chế CC-immune 4000ms)`
    - `363303 (Khóa các hành động/chiêu khác 4000ms)`
    - `363304 (Trói đứng tại chỗ 4000ms)`
    - `363308 (Hiệu ứng hình ảnh tia hủy diệt 4000ms)`
    - `363309 (Tăng 50% giáp/kháng trong 4000ms)`
  - Chiếu tia `363501` mỗi `200ms` (`20` nhịp): hình chữ nhật dài `600px`, nửa bề rộng `24px` (+ bán kính va chạm tank), gây `1.25 * attack` (`physical`) và **hút máu `25%` (`lifesteal = 0.25`)**.
  - Sau `1000ms` (`enable_cancel`): đổi Slot 2 sang `363601 (Hủy Tia Hủy Diệt)` để người chơi có thể bấm hủy sớm.
  - Khi hủy sớm hoặc hết `4000ms` (`interrupt`): gỡ toàn bộ `CHANNEL_BUFFS` + `363601 (Nút hủy Space)`, trả Slot 2 về `363301`.

### 2.5. Kỹ năng R (`363401`) — Năng Lượng Hạt Nhân
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `6000ms`, `iReadyTime = 100ms`.
- **Cơ chế:**
  - Sau `100ms` gồng (`prepared`): bắn đạn `363401` tầm `600px`, tốc độ `800`, gây `2.67 * attack` (`physical`).
  - Khi trúng địch (`on_bullet_hit`):
    - Nếu mục tiêu đang có `363206 (Đánh dấu từ E)` -> gắn `363203 (Choáng 1000ms)`.
    - Gắn `363402 (Đánh dấu combo từ R 1000ms)` và `363403 (Làm chậm 75% giảm dần trong 2500ms)`.
