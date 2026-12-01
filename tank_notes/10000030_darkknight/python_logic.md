# Dark Knight / Batman (`10000030`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/darkknight_actions.py` (185 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Vật lý (`physical`)** toàn bộ (Đánh thường, Độc nội tại, Space DoT, Phi tiêu R).
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`305201`), Space (`305301`), R (`305401`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:28` đặt `MP: 100` mặc định, nhưng không có chiêu nào tiêu hao MP).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Dark Knight (`10000030`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:28`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:28`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000030` | `10000030` | Khớp | Kỵ Sĩ Bóng Đêm (Dark Knight / Batman) |
| `nExternal` | `153` | — | Khớp | Ngoại hình gốc |
| `HP` | `2225` | `2225` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `158` | `158` | Khớp | |
| `Attack` (Công vật lý) | `254` | `254` | Khớp | Power gốc cho mọi chiêu `physical` |
| `Pierce` (Xuyên giáp) | `32` | `32` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `131` | `131` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `EnergyPen` (Xuyên năng lượng) | `18` | `18` | Khớp | |
| `FireRateMS` (Tốc đánh) | `500` | `500` | Khớp | `500ms` / phát |
| `MoveSpeed` (Tốc chạy) | `170` | `170` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `552` | `552` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:11` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `305100` | Biên Bức Phi Tiêu | `0` | `500ms` (`FireRateMS`) | Đạn tầm `580px`, tốc x1.5 (`1050`), `1.5x physical`, gây tích độc nội tại (`305100..305102`) |
| Passive | `305101` | Trừng Phạt | — | — | Tích tối đa `3` tầng độc (`305100`/`305101`/`305102`) gây `1%/2%/3% MaxHP`/1s trong `3s` + `305112 (Giảm 30% hồi máu 3s)` |
| Slot 1 (E) | `305201` | Hắc Ám Kỵ Sĩ | `0` | `8000ms` (sau khi hết tàng hình) | Tàng hình `5000ms` (`305202`), `+25%` xuyên giáp & `+50%` crit (`305201`), `+25%` tốc chạy (`305203`). Cảnh báo địch trong `480px` mỗi `1s` (`305221`). Mất tàng hình khi tấn công/trúng đòn |
| Slot 2 (Space) | `305301` | Độc Phiêu Phong Bạo | `0` | `25000ms` | Nón `90°` tầm `240px`: gắn `305301 (Độc 0.9x/s trong 5s)`, `305313 (Chậm 50% giảm dần 5s)`, `305314 (Giảm 50% hồi máu 5s)`, tích `1` tầng độc. Nhảy lùi `192px` tốc `960` |
| Slot 10 (R) | `305401` / `305411` | Hắc Ám Chi Danh | `0` | `6000ms` | Kênh `1000ms` bắn `5` phi tiêu `305411` (tại `50, 250, 450, 650, 850ms`) xuyên tường & xuyên địch, `1.0x` (giảm 50% mỗi mục tiêu xuyên qua), gây tích độc |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`darkknight_actions.py`)

### 2.1. Nội tại (`305101` — Độc 3 tầng & Giảm hồi máu)
- Khi phi tiêu `305100`, `305411` hoặc Space `305301` trúng địch:
  - Gắn tầng độc `305100 (1 tầng: 1% MaxHP/s)` -> `305101 (2 tầng: 2% MaxHP/s)` -> `305102 (3 tầng: 3% MaxHP/s)` trong `3000ms`.
  - Gắn `305112 (Giảm 30% hồi máu nhận vào trong 3000ms)`.
  - Mỗi `1000ms` (`dark_poison`) gây sát thương `physical` bằng `1%/2%/3% MaxHP` của mục tiêu.

### 2.2. Đánh thường (`305100`)
- Bắn phi tiêu `305100` tầm `580px`, tốc `1050`, gây `1.5 * attack` (`physical`) và kích hoạt nội tại độc.

### 2.3. Kỹ năng E (`305201`) — Hắc Ám Kỵ Sĩ (Tàng Hình)
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `8000ms` (**chỉ bắt đầu đếm khi hết hoặc bị phá tàng hình**).
- Gắn bộ buff tàng hình `5000ms`:
  - `305201 (+50% chí mạng & +25% xuyên giáp)`
  - `305202 (Tàng hình - không thể chọn làm mục tiêu)`
  - `305203 (+25% tốc chạy 5000ms)`
  - `305204 (Buff hỗ trợ tàng hình 5000ms)`
  - `305205 (Cảnh báo địch trong 480px mỗi 1000ms: gắn 305221)`
- **Phá tàng hình:** Dùng bất kỳ chiêu nào khác (Slot 0, 2, 10) hoặc nhận sát thương mất máu -> gỡ ngay `305201..305205` và bắt đầu CD `8000ms` cho Slot 1. (Đòn tấn công phá tàng hình vẫn được hưởng snapshot `+25%` xuyên giáp).

### 2.4. Kỹ năng Space (`305301`) — Độc Phiêu Phong Bạo
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `25000ms`.
- Quét nón `90°` tầm `240px` phía trước (bỏ qua trụ `20006/20017`):
  - Gắn `305301 (Độc Space: gây 0.9x physical mỗi 1s trong 5s)`.
  - Gắn `305313 (Làm chậm 50% giảm dần trong 5000ms)` và `305314 (Giảm 50% hồi máu trong 5000ms)`.
  - Tích thêm `1` tầng độc nội tại (`305100..305102`).
- Đồng thời nhảy lùi `192px` ngược hướng nón với tốc độ `960` (`MoveType = 4`).

### 2.5. Kỹ năng R (`305401` -> `305411`) — Hắc Ám Chi Danh
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `6000ms`.
- Kênh `1000ms` tại chỗ: gắn `305401 (Trạng thái kênh R 1s)`, `305402 (Khóa chiêu khác 1s)`, `305403 (Miễn nhiễm CC 250ms đầu)`, `305404 (+50% tốc chạy? / FX 1s)`.
- Bắn `5` phi tiêu `305411` tại các mốc `50, 250, 450, 650, 850ms`:
  - `through_walls = True`, `pierce = True` (xuyên tường và xuyên nhiều địch).
  - Sát thương `1.0 * attack` (`physical`), giảm `50%` cho mỗi mục tiêu xuyên qua phía sau; trúng địch tích độc nội tại.
- Nếu bị CC cứng (`30, 35, 66`) sau `250ms` đầu hoặc chết -> ngắt kênh R (`1583`), gỡ `305401..305404`.
