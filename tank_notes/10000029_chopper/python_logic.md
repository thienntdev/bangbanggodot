# Chopper (`10000029`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/chopper_actions.py` (164 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Năng lượng (`energy`)** toàn bộ bộ kỹ năng (Đánh thường, R).
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`304201`), Space (`304301`), R (`304401`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:27` đặt `MP: 100` mặc định, nhưng không có chiêu nào tiêu hao MP).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Chopper (`10000029`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:27`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:27`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000029` | `10000029` | Khớp | Tuần Lộc Chopper |
| `nExternal` | `133` | — | Khớp | Ngoại hình gốc |
| `HP` | `2450` | `2450` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `144` | `144` | Khớp | |
| `Attack` (Công vật lý) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `Pierce` (Xuyên giáp) | `18` | `18` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `156` | `156` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `225` | `225` | Khớp | Power gốc cho skill `energy` & hồi máu |
| `EnergyPen` (Xuyên năng lượng) | `30` | `30` | Khớp | |
| `FireRateMS` (Tốc đánh) | `950` | `950` | Khớp | `950ms` / phát |
| `MoveSpeed` (Tốc chạy) | `165` | `165` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `480` | `480` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:10` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `304100` | Miên Hoa Đường | `0` | `950ms` (`FireRateMS`) | Đạn `energy` tầm `480px`, life `850ms`, `1.0x energy` |
| Passive | `304101` | Thủ Hộ Chi Thuẫn | — | `15000ms` (hồi khiên) | Khiên `304111 (Khiên 25% MaxHP)`, vỡ khiên gắn `304121 (Chờ 15s)` |
| Slot 1 (E) | `304201` | Khôi Phục! Đồng Bạn | `0` | `6000ms` | Tầm `480px`, hồi `2.6 * EnergyAtk` cho đồng minh/bản thân + `304202 (+50% tốc chạy giảm dần 3s)` |
| Slot 2 (Space) | `304301` | Thủ Hộ! Đồng Bạn | `0` | `25000ms` (sau aura) | Aura `6000ms` (`12` nhịp x `500ms`), giảm `50%` dmg nhận vào (`304302`), `+50%` tốc chạy (`304303`), hồi `0.7 * EnergyAtk` + `304312 (-25% dmg 1s)` cho đồng minh trong `300px` |
| Slot 10 (R) | `304401` | Lộc Lộc Ba | `0` | `4000ms` (nạp `8000ms`/lần, tối đa `2` lần) | Sóng xuyên địch (dừng tường) tầm `600px` (`1250ms`), bề rộng va chạm `98 + 36`, `2.26x energy`, `304401 (Chậm 40% 2s)`, đẩy `240px` tốc `480` |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`chopper_actions.py`)

### 2.1. Nội tại (`304101` / `304111`) — Thủ Hộ Chi Thuẫn
- Khi spawn (`on_spawn`): cấp `304111 (Khiên hấp thụ 25% MaxHP)`.
- Khi khiên vỡ (`on_shield_break` với `template == 304111`): gắn `304121 (Chờ hồi khiên 15000ms)` và đặt timer `shield_return` sau `15000ms` để cấp lại `304111 (25% MaxHP)`.

### 2.2. Đánh thường (`304100`)
- Bắn đạn `304100`, tầm `480px`, tốc độ `~565` (`850ms` life, `skill_effect_data.go` là `850`), gây `1.0 * energy_atk` (`energy`).

### 2.3. Kỹ năng E (`304201`) — Khôi Phục! Đồng Bạn
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `6000ms`, tầm chọn đồng minh `480px`.
- Hồi `2.6 * energy_atk` máu cho mục tiêu đồng minh (hoặc bản thân) và gắn `304202 (+50% tốc chạy giảm dần 5% mỗi 500ms trong 3000ms)`.

### 2.4. Kỹ năng Space (`304301`) — Thủ Hộ! Đồng Bạn
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `6000ms` (khi bật) -> `25000ms` (sau khi kết thúc aura).
- Bật **Aura di động `6000ms`**, gắn các buff lên Chopper:
  - `304301 (Aura hồi máu đồng minh mỗi 500ms trong 6000ms)`
  - `304302 (Giảm 50% sát thương nhận vào trong 6000ms)`
  - `304303 (Tăng 50% tốc chạy trong 6000ms)`
  - `304304 (Khóa tái kích hoạt Space trong 6000ms)`
- **Mỗi `500ms` (`12` nhịp, `heal_aura`):** Toàn bộ đồng minh (gồm bản thân) trong bán kính `300px` quanh Chopper được hồi `0.7 * energy_atk` máu và gắn `304312 (Giảm 25% sát thương nhận vào trong 1000ms)`.

### 2.5. Kỹ năng R (`304401`) — Lộc Lộc Ba
- **Chi phí & Hồi chiêu:** `0 MP`, tích trữ tối đa `2` lần (`r_count = 2`), nạp 1 lần mỗi `8000ms`, CD giữa 2 lần dùng `4000ms`.
- Bắn sóng `304401` tầm `600px` trong `1250ms` (tốc độ `480`).
- **Va chạm:**
  - Xuyên qua nhiều mục tiêu địch (mỗi địch trúng tối đa 1 lần), nhưng **bị chặn bởi tường (`wall_contact`)** hoặc khiên chặn đạn.
  - Bán kính va chạm ngang `98 + 36 = 134px`.
  - Gắn `304401 (Làm chậm 40% trong 2000ms)`.
  - Đẩy địch (không miễn CC) `240px` theo hướng sóng với tốc độ `480` (`MoveType = 3`, cắt va chạm tường).
  - Gây `2.26 * energy_atk` (`energy`).
