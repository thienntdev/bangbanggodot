# Chu Du (`10000112` — `ChuDuActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000112`
- **Python class:** `ChuDuActions` (`BangBang_Offline/server/chudu_actions.py`)
- **Nhóm skill:** `388xxx` (`SLOTS = {0: 388100, 1: 388201, 2: 388301, 10: 388401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `2678`
  - `Armor`: `167`
  - `Attack`: `107`
  - `Pierce`: `18`
  - `EnergyDef`: `177`
  - `EnergyAtk`: `289`
  - `EnergyPen`: `34`
  - `FireRateMS`: `1000`
  - `MoveSpeed`: `170`
  - `MP`: `100`
  - `Range`: `480`

---

## 2. Nội tại (`388101..388104`, `388141`) — Hồi Năng Lượng & Hỏa Thiêu Lây Lan
1. **Hồi năng lượng (`MP 0..100`):**
   - Khởi tạo `100 MP`, tự hồi `+10 MP` mỗi `3000ms`.
2. **Hỏa Thiêu Lây Lan (`388111..388119`, `2000ms`):**
   - Kẻ địch trúng kỹ năng bị gắn Thiêu Đốt (`2.5%` máu đã mất/s) và có thể lây sang kẻ địch khác trong `120px`.
   - Khi mục tiêu đang cháy bị hạ gục: hồi `+15 MP`, nhận `388121` (`+5%` sát thương, tối đa 5 stack), giảm hồi chiêu `Space` (`1500ms`), `R` (`300ms`), `E` charge (`400ms`).

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `388100`)
- **Hồi chiêu:** `FireRateMS` (`1000ms`).
- **Hiệu ứng:** Bắn đạn năng lượng `1.0 * EnergyAtk`, tầm `480px`, `basic=True`.

### Chiêu E (`slot 1` — `388201`) — Hỏa Cầu 3 Tích Trữ
- **Cơ chế tích trữ:** Tối đa `3` lần (`e_count = 3`), hồi 1 lần `8000ms`, hồi chiêu giữa 2 lần `2000ms`.
- **Hiệu ứng:**
  - Ném cầu lửa xuyên tường tầm tối đa `480px`, nổ bán kính `168px` gây `1.47 * EnergyAtk` sát thương năng lượng + `388203` + Thiêu Đốt. Nếu trúng địch hồi `+5 MP` x 5 lần (`388202`).
  - Để lại Quả Cầu Lửa (`388206`, `8000ms`): khi nổ (`388211`, hoặc bị Space/R kích nổ) gây `1.26 * EnergyAtk` bán kính `168px` + `388212`, và tạo vùng lửa `388213` (`3000ms`, `0.3 * EnergyAtk` mỗi `1000ms`).

### Chiêu Space (`slot 2` — `388301`) — Thiên Hỏa Toàn Bản Đồ
- **Hồi chiêu:** `30000ms`, tụ lực `100ms` (`ready=1`).
- **Hiệu ứng:**
  - Sau `100ms` gắn `388301` lên toàn bộ kẻ địch nhìn thấy, cảnh báo `388311` (`1000ms`), sau đó giáng cột lửa bán kính `120px` gây `3.23 * EnergyAtk` sát thương năng lượng + `388322` + kích nổ ngay Quả Cầu Lửa trong `120px`.

### Chiêu R (`slot 10` — `388401` / Hủy `388431`) — Hỏa Long Phun Lửa
- **Hồi chiêu:** `6000ms`, yêu cầu `>= 10 MP`, tụ lực `300ms` (`ready=1`).
- **Hiệu ứng:**
  - Kênh liên tục (miễn khống chế, đổi slot 10 sang `388431`): mỗi `300ms` phun hình nón `15°` dài `456px` gây `0.375 * EnergyAtk` (hút máu `25%`, gắn `388411` + Thiêu Đốt).
  - Mỗi `400ms` tiêu hao `10 MP`; hết MP hoặc bấm lại R sẽ kết thúc kênh (`388435`).

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Chu Du (`10000112`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `chudu` / `chu` / `10000112` trong `server/public/godot/a/m/`.
