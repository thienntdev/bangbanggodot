# Falcon (`10000104` — `FalconActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000104`
- **Python class:** `FalconActions` (`BangBang_Offline/server/falcon_actions.py`)
- **Nhóm skill:** `379xxx` (`SLOTS = {0: 379100, 1: 379201, 2: 379301, 10: 379401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `2520`
  - `Armor`: `146`
  - `Attack`: `107`
  - `Pierce`: `18`
  - `EnergyDef`: `129`
  - `EnergyAtk`: `210`
  - `EnergyPen`: `30`
  - `FireRateMS`: `500`
  - `MoveSpeed`: `170`
  - `MP`: `100`
  - `Range`: `552`

---

## 2. Cơ chế Đạn dược (MP) & Nội tại
1. **Đạn dược (`MP` / Nạp đạn):**
   - Khởi tạo `MP = 100`. Mỗi phát bắn thường (`slot 0`) tiêu tốn `10 MP`.
   - Khi `MP < 10`, không thể bắn thường và tự động kích hoạt nạp đạn (`falcon_reload`, buff `379114` trong `1000ms`), sau `1000ms` hồi đầy `100 MP` và xóa `379114`.
2. **Đảo Ngược Giáp (`379111`, `379121`, `379122` -> `379113`):**
   - Mỗi phát đánh thường trúng đích tăng 1 cộng dồn (`1 -> 2 -> 3 -> 4`).
   - Tại cộng dồn thứ `4`, reset về `0` và nhận buff `379113` (`2000ms`), giúp các phát đánh thường tiếp theo đảo ngược/xuyên giáp mục tiêu (`inverse_armor = True`).
3. **Thưởng theo máu đã mất (`attr_bonus`):**
   - Tăng tối đa `+50%` tốc đánh (attr `5`) và hút máu (attr `28`) tỷ lệ theo phần trăm máu đã mất `0.5 * (1 - hp / max_hp)`.

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `379100` / `379211`)
- **Hồi chiêu:** `FireRateMS` (`500ms`), tiêu hao `10 MP`.
- **Dạng thường (`379100`):** Bắn đạn năng lượng `1.0 * EnergyAtk`, tốc độ x1.5, tầm `552px`.
- **Dạng cường hóa (`379211`, từ chiêu E):** Tối đa `5` phát, có thêm `50%` hút máu và `25%` tỷ lệ gây `379212` (`500ms`) khi trúng đích. Khi hết `5` phát, xóa `379203`, `379204` và trả slot 0 về `379100`.

### Chiêu E (`slot 1` — `379201`) — Lướt Chiến Thuật & Thay Đạn
- **Hồi chiêu:** `6000ms`.
- **Hiệu ứng:**
  - Lướt tối đa `336px` với tốc độ `720px/s` (`MoveType: 4`), nhận buff `379202` (`450ms`) và `379207` (`300ms`).
  - Sau `450ms` (`falcon_dash`), nếu không bị ngắt: nạp đầy `100 MP`, xóa `379114`, nhận `5` phát đạn cường hóa (`379211`), áp dụng buff `379203`, `379204`, `379206` (`100ms`).

### Chiêu Space (`slot 2` — `379301`) — Đạn Xuyên Tường & 4 Dấu Ấn Nổ
- **Hồi chiêu:** `25000ms`.
- **Hiệu ứng:**
  - Bắn đạn năng lượng xuyên tường (`through_walls=True`), gây `1.57 * EnergyAtk`, tầm `720px`.
  - Khi trúng mục tiêu: gắn `379302` (`4000ms`, giảm tốc) và `379303` (`4000ms`), tạo dấu ấn tồn tại `4000ms` (tối đa `4` lần kích nổ).
  - Mỗi phát đánh thường trúng mục tiêu đang mang dấu ấn sẽ đặt mìn `379321 + index` tại vị trí mục tiêu; sau `400ms` phát nổ bán kính `192px`, gây sát thương năng lượng `EnergyAtk * (0.75 + 0.25 * index)` (`0.75x`, `1.00x`, `1.25x`, `1.50x`, giảm tối đa 50% theo khoảng cách) và cập nhật buff dấu ấn (`379311..379313`).

### Chiêu R (`slot 10` — `379401`) — Radar Trinh Sát
- **Hồi chiêu:** `8000ms`, tầm thi triển tối đa `600px`.
- **Hiệu ứng:**
  - Triệu hồi vật thể Radar (`379402`) tại điểm chỉ định trong `5000ms`.
  - Quét mỗi `250ms` trong bán kính `192px`: xóa bẫy ẩn và gắn `379411` (lộ diện, `3000ms`) + `379412` (`+25%` sát thương phải chịu, `3000ms`) lên kẻ địch trong vùng.

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file `6421+` riêng cho Falcon trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không có file `.mp3` mang tên `falcon` hoặc `10000104` trong `server/public/godot/a/m/`.
