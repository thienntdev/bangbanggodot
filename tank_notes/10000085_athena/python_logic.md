# Athena (`10000085` — `AthenaActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000085`
- **Python class**: `AthenaActions` ([athena_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/athena_actions.py))
- **Slots**: `{0: 359100, 1: 359201, 2: 359301, 10: 359401}`
- **Chỉ số Go (`tank_stats.go:83`)**:
  - `HP: 2625`, `Armor: 143`, `Attack: 107`, `Pierce: 18`
  - `EnergyDef: 162`, `EnergyAtk: 229`, `EnergyPen: 30`
  - `FireRateMS: 1000`, `MoveSpeed: 160`, `MP: 150`, `Range: 480`

## 2. Chi tiết Bị động & Kỹ năng

### Tài nguyên MP & Bị động (`359101`)
- Khởi đầu `150 MP`, mỗi `3000ms` hồi `+10 MP`.
- Khi tung E / Space / R (`_passive`):
  - Tìm đồng minh (gồm bản thân) có tỉ lệ HP thấp nhất trong `300px` → hồi `1.5 * EnergyAtk` + `359112` (`1000ms`).
  - Bản thân nhận `359113` (`2000ms`) hồi `0.3 * EnergyAtk` x5 nhịp mỗi `400ms` (`athena_hot`).

### Đánh thường (`359100`)
- Tầm `480px`, tốc độ `700px/s`, sát thương `1.0 * EnergyAtk` (`energy`, `basic=True`).

### Chiêu E (`359201`)
- **CD**: `8000ms`, tầm `<=480px`, chọn đồng minh (hoặc bản thân).
- **Windup `50ms`** (tự khóa di chuyển): giải khống chế (`CleanseCC`), cấp lá chắn `30% MaxHP` (`359201`, `2000ms`) và kích hoạt `_passive`.

### Chiêu Space (`359301`)
- **CD**: `25000ms`, tầm `<=480px`, chọn đồng minh (hoặc bản thân).
- Áp dụng `359301` (không chết / death floor trong `3000ms`) + `359302` (`3000ms`).
- Sau `3000ms`: hồi `30% MaxHP` cho mục tiêu, đồng thời kích hoạt `_passive` ngay khi tung chiêu.

### Chiêu R (`359401`)
- **Tích trữ**: Tối đa `3` cộng dồn, hồi `6000ms/cộng dồn`, CD giữa 2 lần tung `2000ms`, tốn `50 MP`, tầm `<=600px`.
- Đánh dấu địch `359401` (`1000ms`) + kích hoạt `_passive`.
- Sau `1000ms`: tạo `359701` (`500ms`), nổ `96px` gây `1.76 * EnergyAtk` (`energy`) + `15%` máu đã mất (`true`).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6364`, `6365`, `6366`.
- **Skill Icons (`i/s/`, `i/s4/`)**: `athena_sss_e_v1.webp`, `athena_sss_r_v1.webp`, `athena_sss_space_v1.webp`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `athena`/`6364..6366`.
