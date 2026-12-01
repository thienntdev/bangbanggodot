# Tsubasa (`10000111` — `TsubasaActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000111`
- **Python class:** `TsubasaActions` (`BangBang_Offline/server/tsubasa_actions.py`)
- **Nhóm skill:** `386xxx` (`SLOTS = {0: 386100, 1: 386201, 2: 386301, 10: 386401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `2284`
  - `Armor`: `149`
  - `Attack`: `274`
  - `Pierce`: `30`
  - `EnergyDef`: `144`
  - `EnergyAtk`: `107`
  - `EnergyPen`: `18`
  - `FireRateMS`: `550`
  - `MoveSpeed`: `175`
  - `MP`: `150`
  - `Range`: `552`

---

## 2. Cơ chế Tài nguyên (`MP 0..150`) & Nội tại
1. **Tài nguyên (`MP`):**
   - Khởi tạo `MP = 150` (tối đa `150`).
   - Đánh thường (`0 MP`) trúng hồi `+5 MP`; `Space` (`-50 MP`) trúng hồi `+25 MP`; `E` tốn `50 MP`; `R` (`-25 MP`) bắt lại cầu `386411` hồi `+50 MP`.
2. **Phản đạn (`386111`) & Đạn nảy (`386110`):**
   - Khi có `386111` (từ E hoặc bắt cầu R), có thể chặn/phản 1 đạn bay tới thành đạn `386121`.

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `386100` / Nảy `386110`)
- **Hồi chiêu:** `FireRateMS` (`550ms`), `0 MP`.
- **Hiệu ứng:** Bắn đạn vật lý `1.5 * Attack`, tốc độ x1.5, tầm `552px`, `basic=True`.
- **Khi trúng:** Hồi `+5 MP` và nảy sang tối đa `3` mục tiêu khác trong `300px` (`386110`, sát thương `0.5 * 1.5 = 0.75 * Attack`).

### Chiêu E (`slot 1` — `386201`) — Lướt Phản Đòn
- **Cơ chế tích trữ:** Tối đa `2` lần (`e_count = 2`), hồi 1 lần `6000ms`, hồi chiêu giữa 2 lần `3000ms`, tiêu hao `50 MP`.
- **Hiệu ứng:**
  - Lướt `300px` với tốc độ `720px/s` (`MoveType: 3`), nhận buff phản đạn `386111` (`1500ms`), `386232` (`+50%` tốc đánh `2000ms`), `386202`, `386221`. Nếu chạm mục tiêu có thể bật nảy thêm `300px`.

### Chiêu Space (`slot 2` — `386301`) — Siêu Đạn Xuyên Thấu
- **Hồi chiêu:** `30000ms`, tiêu hao `50 MP`, tụ lực `500ms` (`ready=1`, buff `386311`, `386312`).
- **Hiệu ứng:**
  - Sau `500ms`, bắn đạn xuyên tường & xuyên mục tiêu (`through_walls=True`, `piercing=True`), gây `2.94 * Attack` sát thương vật lý + đẩy lùi `240px` (`720px/s`).
  - Mỗi mục tiêu trúng hồi `+25 MP`.

### Chiêu R (`slot 10` — `386401`) — Bắt Cầu Chiến Thuật
- **Hồi chiêu:** `8000ms`, tiêu hao `25 MP`.
- **Hiệu ứng:**
  - Bắn đạn xuyên tường `386401` gây `1.58 * Attack` sát thương vật lý, gắn `386402` (`1500ms`, `-75%` tốc chạy) và đẩy lùi `120px`.
  - Khi trúng mục tiêu: phóng cầu `386411` quay về Tsubasa; khi bắt được cầu `386411`, giảm `25%` hồi chiêu còn lại của R, tạo khiên `1.5 * Attack` (`386413`), hồi `+50 MP` và nhận `386111` (`1500ms`).

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Tsubasa (`10000111`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `tsubasa` hoặc `10000111` trong `server/public/godot/a/m/`.
