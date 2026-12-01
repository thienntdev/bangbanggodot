# Elsa (`10000106` — `ElsaActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000106`
- **Python class:** `ElsaActions` (`BangBang_Offline/server/elsa_actions.py`)
- **Nhóm skill:** `381xxx` (`SLOTS = {0: 381100, 1: 381201, 2: 381301, 10: 381401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `2520`
  - `Armor`: `147`
  - `Attack`: `107`
  - `Pierce`: `18`
  - `EnergyDef`: `152`
  - `EnergyAtk`: `264`
  - `EnergyPen`: `33`
  - `FireRateMS`: `1000`
  - `MoveSpeed`: `170`
  - `MP`: `100`
  - `Range`: `480`

---

## 2. Nội tại (`381101..381105`) — Dấu Ấn Băng & Giới Hạn Sát Thương
1. **Giới hạn sát thương nhận vào (`381102`):**
   - Mỗi đòn đánh nhận vào bị giới hạn tối đa `15% MaxHP` (`buff_data.go` type `48`, `0.15`).
2. **Dấu Ấn Băng (`381111..381116`, `2000ms`):**
   - Khi bị trúng kỹ năng của kẻ địch (`on_skill_damage`), Elsa đánh dấu kẻ tấn công (`381111..381116`, `2000ms`) và nhận `381121`, `381122` (`1500ms`).
   - Khi kỹ năng của Elsa (`E`, `Space`, `R`) trúng mục tiêu đã mang dấu ấn (`381114`), sát thương gây ra tăng `1.5x` (`+50%`), làm mới dấu ấn và có `25%` tỷ lệ đóng băng `381131` (`500ms`) + `381132` (`500ms`).

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `381100`)
- **Hồi chiêu:** `FireRateMS` (`1000ms`).
- **Hiệu ứng:** Bắn đạn năng lượng `1.0 * EnergyAtk`, tầm `480px`, `basic=True`.

### Chiêu E (`slot 1` — `381201`) — Bão Tuyết Đẩy Lùi
- **Hồi chiêu:** `6000ms`, tụ lực `200ms` (`ready=1`).
- **Hiệu ứng:**
  - Sau `200ms`, tung hình nón `60°` bán kính `360px`.
  - Gây `1.88 * EnergyAtk` sát thương năng lượng (`1.5x` nếu mục tiêu mang dấu ấn), đẩy lùi `+216px` (`480px/s`, `MoveType: 1`), gắn `381203`, `381204` (`2000ms`) và dấu ấn `381111..381116`.

### Chiêu Space (`slot 2` — `381301` / Hủy `381501`) — Bão Băng 5 Đợt
- **Hồi chiêu:** `25000ms`, tầm tối đa `600px`.
- **Hiệu ứng:**
  - Niệm tại vị trí chỉ định (`381301`), nhận `381303, 381305..381308`, đổi slot 2 sang `381501` (cho phép bấm hủy sau `>= 1000ms`).
  - Mỗi `750ms` (tổng `5` đợt: `750, 1500, 2250, 3000, 3750ms`), ở đợt 1 đổi vật thể sang `381302`, gây `1.77 * EnergyAtk` sát thương năng lượng bán kính `216px` (`1.5x` nếu có dấu ấn, `0.25x` lên công trình) + gắn dấu ấn.
  - Kết thúc sau đợt 5 hoặc khi người chơi hủy sớm.

### Chiêu R (`slot 10` — `381401`) — Vòng Băng Tích Trữ
- **Cơ chế tích trữ:** Tối đa `2` lần (`r_count = 2`), hồi 1 lần `8000ms`, hồi chiêu giữa 2 lần `4000ms`, tầm tối đa `600px`.
- **Hiệu ứng:**
  - Đặt vòng băng `381401`, sau `650ms` phát nổ (`381403`, `1000ms`) trong bán kính `168px`, gây `2.37 * EnergyAtk` sát thương năng lượng (`1.5x` nếu có dấu ấn), gắn dấu ấn và debuff `381412`, `381415`.

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Elsa (`10000106`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `elsa` hoặc `10000106` trong `server/public/godot/a/m/`.
