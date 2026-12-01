# Daredevil (`10000115` — `DaredevilActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000115`
- **Python class:** `DaredevilActions` (`BangBang_Offline/server/daredevil_actions.py`)
- **Nhóm skill:** `391xxx` (`SLOTS = {0: 391100, 1: 391201, 2: 391301, 10: 391401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `3071`
  - `Armor`: `207`
  - `Attack`: `240`
  - `Pierce`: `40`
  - `EnergyDef`: `192`
  - `EnergyAtk`: `107`
  - `EnergyPen`: `18`
  - `FireRateMS`: `1000`
  - `MoveSpeed`: `170`
  - `MP`: `100`
  - `Range`: `336`

---

## 2. Nội tại (`391101..391105`) — Sổ Nợ, Tiêu Hao HP & Né Đạn
1. **Tiêu hao HP & Sổ Nợ (`391113`, `391111`):**
   - Mỗi lần tung `E`, `Space`, hoặc `R`: tiêu hao `15%` HP hiện tại, cường hóa phát đánh thường tiếp theo (`391111`, `1500ms`) và bật Sổ Nợ `391113` (`1000ms`: trì hoãn `75%` sát thương sau khiên và tăng `25%` hồi máu, quyết toán sau `1000ms`).
2. **Thưởng theo máu đã mất & Né đạn (`391131`):**
   - Tăng tốc chạy, tốc đánh và hút máu tỷ lệ với phần trăm máu đã mất (`1 - hp/max_hp`).
   - `25%` xác suất né đạn (CD `250ms`), hồi `5%` máu đã mất và giảm `5%` thời gian nạp charge.

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `391100` / Cường hóa `391111` / Tỏa `391311`)
- **Hồi chiêu:** `FireRateMS` (`1000ms`).
- **Dạng thường (`391100`):** Bắn đạn vật lý `1.0 * Attack`, tầm `336px`, `basic=True`.
- **Dạng cường hóa (`391111`, sau khi dùng skill):** Tầm `480px`, `1.5 * Attack`, gắn `391122` (`500ms`) và hồi `10%` máu đã mất khi trúng địch.
- **Dạng tỏa 3 tia (`391311`, từ Space `2000ms`):** Bắn `3` tia (`0°, ±15°`) tầm `336px`, tăng `+25%` hút máu.

### Chiêu E (`slot 1` — `391201` / Móc `391211`) — Móc Xích Lao Tới
- **Cơ chế tích trữ:** Tối đa `2` lần (`e_count = 2`), hồi 1 lần `8000ms`, hồi chiêu giữa 2 lần `4000ms`.
- **Hiệu ứng:**
  - Bắn móc xuyên tường `391211` tầm `480px` gây `1.58 * Attack` sát thương vật lý.
  - Khi trúng mục tiêu: gắn `391212` (`1000ms`) và kéo Daredevil lao tới mục tiêu (`720px/s`, `MoveType: 3`, `391214`).

### Chiêu Space (`slot 2` — `391301`) — Bùng Nổ Xóa Đạn
- **Cơ chế tích trữ:** Tối đa `3` lần (`space_count = 3`), hồi 1 lần `8000ms`, hồi chiêu giữa 2 lần `5000ms`.
- **Hiệu ứng:**
  - Tụ lực `100ms` (`ready=1`), sau `100ms` nổ bán kính `192px` gây `2.06 * Attack` sát thương vật lý + choáng `391302` (`500ms`), xóa đạn địch trong `240px`.
  - Nhận `391303, 391305..391308` (`2000ms`), chuyển đánh thường sang 3 tia `391311`.

### Chiêu R (`slot 10` — `391401`) — Trảm Xuyên Tường
- **Cơ chế tích trữ:** Tối đa `2` lần (`r_count = 2`), hồi 1 lần `6000ms`, hồi chiêu giữa 2 lần `3000ms`.
- **Hiệu ứng:**
  - Xóa đạn địch trên dải `480x120px` và bắn đạn xuyên tường & xuyên mục tiêu `391411` tầm `480px`, gây `1.87 * Attack` sát thương vật lý + gắn `391412, 391413, 391414` (tăng `25%` sát thương đánh thường lên mục tiêu có `391413`).

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Daredevil (`10000115`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `daredevil` hoặc `10000115` trong `server/public/godot/a/m/`.
