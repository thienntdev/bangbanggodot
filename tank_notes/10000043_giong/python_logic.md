# Thánh Gióng (`10000043`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000043`
- **Tên:** Thánh Gióng (`Thánh Dũng` / `GiongActions`)
- **Vai trò:** Xạ thủ / Khống chế / Kết liễu (`射手 控制 补刀`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ đòn đánh và kỹ năng; riêng chiêu Space (`317301`) gây thêm `20%` máu đã mất của mục tiêu dưới dạng **Sát thương chuẩn (`true`)**.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `317100`, `317201`, `317301`, `317401`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2425` | |
| Công Vật Lý (`iAttack`) | `261` | Chỉ số scale chính |
| Xuyên Vật Lý (`iCentesis`) | `32` | |
| Giáp Vật Lý (`iArmor`) | `147` | |
| Công Năng Lượng (`iEgAtk`) | `107` | |
| Xuyên Năng Lượng (`iEgCtsis`) | `18` | |
| Giáp Năng Lượng (`iEgArmor`) | `140` | |
| Tốc chạy (`iSpeed`) | `155` | |
| Tốc bắn (`iFireInterv`) | `500 ms` | |
| Tầm bắn (`nFireRange`) | `552 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `317100` (Trúc Tử) / `317102` (Bạo Trúc) | Đạn `1.5x`, phát thứ 3 nổ `144px` tối đa `2.5x` |
| `1` (E) | `317201` (Trúc Tử Trận Pháp) | Bắn xuyên mọi địch, gây `2.15x` + choáng `1s` |
| `2` (Space) | `317301` (Bạo Liệt Cự Trúc) | Gồng `1s` bắn tên homing nổ `168px` (`3x` mục tiêu chính / `2x` xung quanh + `20%` máu mất chuẩn) |
| `3` (Bị động) | `317101` (Bạo Trúc) | Phát thứ 3 nổ AOE `144px` |
| `10` (R) | `317401` (Thánh Dũng Lực Lượng) | Giải CC + `+50%` tốc chạy + cường hóa 3 phát đánh thường + bắn ngay 1 phát nổ `2.5x` |

---

## 2. Bị động / Nội tại chính: Bạo Trúc (`317101` / `317102`)

- **Khởi tạo (`on_spawn`):** Gắn `317101` (Bạo Trúc).
- **Cơ chế:**
  - Mỗi lần bấm đánh thường (`slot 0`), tăng `shot_count = (shot_count + 1) % 3` (tính cả khi bắn trượt; chiêu R không làm thay đổi `shot_count`).
  - Phát 1 & 2 dùng đạn `317100` (`1.5 * Attack`, `physical`, tốc độ `x1.5`, dừng khi chạm tường hoặc địch).
  - Phát 3 (`shot_count == 0`) dùng đạn `317102` (Bạo Trúc): khi trúng địch nổ bán kính `144 px`, gây sát thương theo khoảng cách `ratio = 2.5 - 1.25 * (distance / 144)` (`2.5x` tại tâm đến `1.25x` tại rìa `144 px`, `physical`, `basic=True`) và gắn `317103` (`500ms`) lên mục tiêu chính.

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `317100` / `317102`
- **Thông số:** `CoolTime = FireRateMS (500ms)`, `MpCost = 0`, `FlyRange = 580 px` (`317100`) / `552 px` (`317102`), `LifeTime = 700 ms`, `speed_multiplier = 1.5` (`Speed ≈ 1243 px/s`).
- **Cơ chế:** Nếu đang có cường hóa từ R (`enhanced_count > 0` và còn `317402`), tầm bắn tăng thêm `+25%` (`range_multiplier = 1.25`) và trừ 1 `enhanced_count`; khi hết 3 phát cường hóa thì gỡ `317402` và `317403`.

### Chiêu E — `317201` (Trúc Tử Trận Pháp)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, `FlyRange = 480 px`, `LifeTime = 1000 ms` (`Speed = 480 px/s`), `through_walls = True`, **xuyên mọi địch trên đường bay**, bán kính va chạm rộng (`72 px`).
- **Cơ chế:** Gây `2.15 * Attack` (`physical`) và gắn `317211` (Choáng `1000 ms`) lên mọi địch trúng phải.

### Chiêu Space — `317301` (Bạo Liệt Cự Trúc)
- **Thông số:** `CoolTime = 25000 ms`, `MpCost = 0`, `Range = 960 px` (chọn mục tiêu địch nhìn thấy, không untargetable), `Ready = 1000 ms`, `LifeTime = 3000 ms` (`Speed = 320 px/s`), `through_walls = True`.
- **Cơ chế:**
  - Gồng `1000 ms` (`ready = 1`), gắn `317311` (Đánh dấu Bạo Liệt Cự Trúc - tăng 50% sát thương nhận trong XML, `8000ms`) lên mục tiêu. Nếu bị ngắt hoặc mục tiêu chết trong lúc gồng → gửi `1583` (`SkillStops`), đặt CD `6000 ms`.
  - Hết `1000 ms`: bắn tên homing `317301` đuổi theo mục tiêu. Khi chạm địch (mục tiêu chính hoặc địch chắn đường):
    - Nổ bán kính `168 px`: mục tiêu bị khóa chịu `3.0 * Attack` (`physical`), các địch khác trong `168 px` chịu `2.0 * Attack` (`physical`), tất cả chịu thêm `20% * (MaxHP - HP)` sát thương chuẩn (`true`) và gắn `317304` (`500ms`).

### Chiêu R — `317401` (Thánh Dũng Lực Lượng)
- **Thông số:** `CoolTime = 6000 ms`, `MpCost = 0`, `Ready = 50 ms`, `FlyRange = 552 px`, `LifeTime = 700 ms`, `speed_multiplier = 1.5`, `through_walls = True`.
- **Cơ chế:**
  - **Giải khống chế (`cleanse`)** ngay khi kích hoạt.
  - Gắn `317401` (+50% tốc chạy `2000ms`), `317402` (+25% tầm đánh thường `4000ms`), `317403` (+25% tốc đánh thường `4000ms`), đặt `enhanced_count = 3`.
  - Gồng `50 ms`, sau đó bắn 1 phát đạn `317401` (`basic = True`, xuyên tường) kích hoạt nổ `_bamboo` (`144 px`, `2.5x..1.25x` `physical`) khi trúng địch.
