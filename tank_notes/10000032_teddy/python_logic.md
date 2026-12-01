# Teddy Bear (`10000032`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/teddy_actions.py` (90 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Năng lượng (`energy`)** toàn bộ bộ kỹ năng (Đánh thường, Space).
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`306201`), Space (`306301`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:30` đặt `MP: 100` mặc định, nhưng không có chiêu nào tiêu hao MP).*
> **Lưu ý đặc biệt:** Teddy Bear **không có chiêu R** (`SLOTS = {0:306100, 1:306201, 2:306301}`).

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Teddy Bear (`10000032`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:30`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:30`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000032` | `10000032` | Khớp | Gấu Teddy |
| `nExternal` | `163` | — | Khớp | Ngoại hình gốc `taidixiong` |
| `HP` | `4250` | `4250` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `251` | `251` | Khớp | |
| `Attack` (Công vật lý) | `87` | `87` | Khớp | Không dùng tính sát thương skill |
| `Pierce` (Xuyên giáp) | `30` | `30` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `333` | `333` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `190` | `190` | Khớp | Power gốc cho mọi chiêu `energy` |
| `EnergyPen` (Xuyên năng lượng) | `31` | `31` | Khớp | |
| `FireRateMS` (Tốc đánh) | `950` | `950` | Khớp | `950ms` / phát |
| `MoveSpeed` (Tốc chạy) | `155` | `155` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `336` | `336` | Khớp | Skill `306100` có `FlyRange=408` |

### Bảng Kỹ năng (`tank_skills.go:13` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `306100` | Thái Địch Pháo Đạn | `0` | `950ms` (`FireRateMS`) | Đạn `energy` tầm `408px`, life `850ms`, `1.0x energy`, trúng đích gắn `306101..306103` |
| Passive | `306101` | Khả Ái Tiểu Hùng | — | — | Đánh thường trúng địch giảm `20%` Giáp VL (`306101`), `20%` Kháng NL (`306102`), `20%` Tốc chạy (`306103`) trong `4s` |
| Slot 1 (E) | `306201` | Ăn Chuối | `0` | `8000ms` | Dùng được cả khi bị CC (`iUseInStun=1`). Giải toàn bộ debuff (`iAspect=-1`), hồi `20% MaxHP` cho bản thân + tối đa `2` đồng minh gần nhất |
| Slot 2 (Space) | `306301` | Ngoạn Cụ Bạo Động | `0` | `25000ms` | Tầm `528px`, bay `1000ms` tới điểm chọn (bỏ qua tường): nổ `216px` (`3.79x energy`), vòng trong `144px` gắn `306311 (-40% Giáp VL)`, `306321 (-40% Kháng NL)`, `306331 (Khóa chiêu/Im lặng)`, `306341 (FX)` trong `3s` |
| Slot 10 (R) | `0` | *(Không có R)* | — | — | Teddy không có kỹ năng R |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`teddy_actions.py`)

### 2.1. Nội tại (`306101`) & Đánh thường (`306100`)
- Bắn đạn `306100` tầm `408px` (`336px` theo `TankUp`), tốc `850`, `1.0 * energy_atk` (`energy`).
- Khi trúng địch (`on_bullet_hit`): gắn 3 debuff thời hạn `4000ms`:
  - `306101 (Giảm 20% Giáp vật lý 4000ms)`
  - `306102 (Giảm 20% Kháng năng lượng 4000ms)`
  - `306103 (Giảm 20% Tốc chạy 4000ms)`

### 2.2. Kỹ năng E (`306201`) — Ăn Chuối
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `8000ms`.
- **Đặc biệt (`iUseInStun = 1`):** Kích hoạt được ngay cả khi đang bị CC cứng.
- Giải toàn bộ debuff trên bản thân (`iAspect == -1`), hồi `20% MaxHP` cho bản thân và tối đa `2` đồng minh còn sống gần nhất.

### 2.3. Kỹ năng Space (`306301`) — Ngoạn Cụ Bạo Động
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `25000ms`, tầm chọn tối đa `528px`.
- Phóng đạn `306301` bay tới đúng tọa độ `dest` trong `1000ms` (không bị tường chặn, chỉ bị chặn nếu trúng khiên phản đạn `projectile_blocked`).
- Khi tới `dest` (`+1000ms`):
  - **Vòng ngoài (`radius <= 216px`):** Gây `3.79 * energy_atk` (`energy`).
  - **Vòng trong (`radius <= 144px`):** Gắn thêm 4 debuff `3000ms`:
    - `306311 (Giảm 40% Giáp vật lý 3000ms)`
    - `306321 (Giảm 40% Kháng năng lượng 3000ms)`
    - `306331 (Câm lặng / Khóa hành động 3000ms)`
    - `306341 (Hiệu ứng nổ Space 3000ms)`
