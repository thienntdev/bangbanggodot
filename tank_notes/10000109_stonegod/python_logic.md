# Thạch Thần (`10000109` — `StoneGodActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000109`
- **Python class:** `StoneGodActions` (`BangBang_Offline/server/stonegod_actions.py`)
- **Nhóm skill:** `384xxx` (`SLOTS = {0: 384100, 1: 384201, 2: 384301, 10: 384401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `4383`
  - `Armor`: `312`
  - `Attack`: `227`
  - `Pierce`: `30`
  - `EnergyDef`: `240`
  - `EnergyAtk`: `107`
  - `EnergyPen`: `18`
  - `FireRateMS`: `900`
  - `MoveSpeed`: `160`
  - `MP`: `100`
  - `Range`: `336`

---

## 2. Nội tại (`384101`, `384103`, `384111`) — Giáp Đá Định Kỳ
- Mỗi `3000ms` tự động tạo lớp khiên `384111` giá trị `5% MaxHP`.

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `384100`)
- **Hồi chiêu:** `FireRateMS` (`900ms`).
- **Hiệu ứng:** Bắn đạn vật lý `1.0 * Attack`, tầm `336px`, tốc độ `600`, `basic=True`.

### Chiêu E (`slot 1` — `384201` / Trồi lên `384211`) — Độn Thổ
- **Pha 1 (`384201`):**
  - Tạo khiên `5% MaxHP`, gắn bộ buff độn thổ `384201..384210`, đổi slot 1 sang `384211`.
  - Mỗi `500ms` (trong `4000ms`) hồi `5%` máu đã mất. Sau `1000ms` nhận `384208, 384217, 384218`.
- **Pha 2 (`384211`):**
  - Có thể tái kích hoạt trong `1000ms..3000ms` (tầm `480px`) hoặc tự trồi lên ở `3500ms + 500ms`.
  - Tạo vật thể `384213`, sau `500ms` dịch chuyển tới đích (`MoveType: 5`), xóa buff độn thổ, trả slot 1 về `384201`, gây `1.62 * Attack` sát thương vật lý bán kính `168px` + hất tung `384222` (`1000ms`) -> `384223` (`2000ms`), hồi chiêu `8000ms`.

### Chiêu Space (`slot 2` — `384301`) — Xung Kích & Hợp Thể
- **Hồi chiêu:** `30000ms`.
- **Hiệu ứng:**
  - Tụ lực `300ms` (`ready=1`), sau đó lướt `480px` với tốc độ `960px/s` (`MoveType: 3`, buff `384302`).
  - Khi kết thúc: phát nổ `384341` bán kính `168px`, gây `2.24 * Attack` sát thương vật lý, gắn `384342` và tạo khiên `20% MaxHP` (`384343`).

### Chiêu R (`slot 10` — `384401` / `384421`) — Bão Đá & 5 Phiến Đá
- **Pha 1 (`384401`):**
  - Kích hoạt bão trong `5000ms`, mỗi `500ms` quét bán kính `192px`: gây `0.25 * Attack` (trong `120px`) hoặc `1.25 * Attack` (vành ngoài `120..192px`), gắn `384411`, `384412`.
  - Mỗi lần trúng tích 1 stack (`384414..384417`); đủ `5` stack mở khóa chiêu 2 (`384421`, reset CD `0`, nhận `384431` trong `5000ms`).
- **Pha 2 (`384421`):**
  - Tụ lực `150ms`, bắn `5` phiến đá xuyên tường & xuyên mục tiêu theo `5` hướng (`0°, ±72°, ±144°`) tầm `480px`, gây `2.08 * Attack` sát thương vật lý, kết thúc bão và hồi chiêu `6000ms`.

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Thạch Thần (`10000109`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `stonegod` / `thach` / `10000109` trong `server/public/godot/a/m/`.
