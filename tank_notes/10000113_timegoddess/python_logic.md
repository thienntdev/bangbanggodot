# Nữ Thần Thời Gian (`10000113` — `TimeGoddessActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000113`
- **Python class:** `TimeGoddessActions` (`BangBang_Offline/server/timegoddess_actions.py`)
- **Nhóm skill:** `389xxx` (`SLOTS = {0: 389100, 1: 389201, 2: 389301, 10: 389401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `2599`
  - `Armor`: `158`
  - `Attack`: `107`
  - `Pierce`: `18`
  - `EnergyDef`: `147`
  - `EnergyAtk`: `243`
  - `EnergyPen`: `30`
  - `FireRateMS`: `1000`
  - `MoveSpeed`: `165`
  - `MP`: `100`
  - `Range`: `480`

---

## 2. Cơ chế Tài nguyên (`MP 0..100`) & Nạp Đạn
1. **Hồi năng lượng ngoài giao tranh (`389131`):**
   - Khởi tạo `MP = 100`. Sau `4000ms` không giao tranh (`time_combat_until`), hồi `+10 MP` mỗi `500ms`.
2. **Nạp đạn khi cạn (`389121`):**
   - Mỗi phát bắn thường (`slot 0`) tốn `20 MP`. Khi `MP == 0`, tự gắn `389121` (`1000ms`) và sau `1000ms` hồi đầy `100 MP`.

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `389100`)
- **Hồi chiêu:** `FireRateMS` (`1000ms`), tiêu hao `20 MP`.
- **Hiệu ứng:** Bắn đạn năng lượng xuyên tường tầm `720px`, tốc độ `500`.
- **Khi trúng mục tiêu:** Phát nổ bán kính `144px`, gây `(0.5 + min(720, dist)/1440) * EnergyAtk` sát thương năng lượng lên kẻ địch (bỏ qua giảm sát thương ở tầm tối đa `>= 720px`) và hồi `1.0 * EnergyAtk` máu cho đồng minh trong `144px`.

### Chiêu E (`slot 1` — `389201`) — Mũi Tên Ngủ Say
- **Hồi chiêu:** `8000ms`.
- **Hiệu ứng:**
  - Bắn đạn năng lượng xuyên tường tầm `720px`, tốc độ `900`, gây `1.75 * EnergyAtk` sát thương năng lượng.
  - Khi trúng mục tiêu: gắn hiệu ứng ngủ/khống chế `389202` (`4000ms`) và `389203` (`4000ms`).

### Chiêu Space (`slot 2` — `389301`) — Quay Ngược Thời Gian
- **Hồi chiêu:** `30000ms`, tầm tối đa `480px`.
- **Hiệu ứng:**
  - Bản thân nhận `389304` (`4000ms`), đồng minh trong `300px` nhận `389301`, `389305` (`2000ms`) và hồi `100 MP`.
  - Sau `2000ms`, quay ngược máu mục tiêu về mốc HP đã lưu trước đó và gắn `389302` (`850ms`).

### Chiêu R (`slot 10` — `389401`) — Thủ Hộ Thời Gian
- **Hồi chiêu:** `8000ms`, tầm tối đa `480px`.
- **Hiệu ứng:**
  - Triệu hồi **Thủ Hộ Thời Gian** (`389401`, `50% MaxHP`, nhận `389402`, `389403` tự mất `8% MaxHP/s`) tại vị trí chỉ định.
  - Mỗi `1000ms` hồi `0.75 * EnergyAtk` máu cho đồng minh trong bán kính `300px`.

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Nữ Thần Thời Gian (`10000113`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `timegoddess` / `time` / `10000113` trong `server/public/godot/a/m/`.
