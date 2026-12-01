# Cửu Vĩ Hồ (`10000086` — `FoxActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000086`
- **Python class**: `FoxActions` ([fox_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/fox_actions.py))
- **Slots**: `{0: 360100, 1: 360401, 2: 360701, 10: 360201}`
- **Chỉ số Go (`tank_stats.go:84`)**:
  - `HP: 3225`, `Armor: 149`, `Attack: 107`, `Pierce: 18`
  - `EnergyDef: 179`, `EnergyAtk: 306`, `EnergyPen: 53`
  - `FireRateMS: 1000`, `MoveSpeed: 160`, `MP: 100`, `Range: 480`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động — Hồ Hỏa (`360101`)
- Mỗi lần E / Space / R trúng địch tích `1` tầng Hồ Hỏa (`360102..360106`, tối đa `5` tầng, hạn `10000ms`).
- Khi đạt `5` tầng: triệu hồi 5 ngọn Hồ Hỏa (`10000ms`), mỗi `400ms` tự phóng đạn homing `360601` (`480px`, `750px/s`, `ThroughWalls: true`) vào địch gần nhất.
- Sát thương mỗi viên: `EnergyAtk * 0.8^count` (giảm 20% theo mỗi lần trúng cùng mục tiêu), hồi `0.5 * EnergyAtk` HP cho bản thân.

### Đánh thường (`360100`)
- Tầm `480px`, tốc độ `700px/s`, sát thương `1.0 * EnergyAtk` (`energy`, `basic=True`).

### Chiêu E (`360401`)
- **Tích trữ**: Tối đa `3` cộng dồn, hồi `6000ms/cộng dồn`, CD giữa 2 lần tung `1500ms`.
- Bắn 3 tia góc `-15°, 0°, +15°` tầm `600px`, tốc độ `750px/s`, xuyên tường & xuyên mục tiêu (`1.65 * EnergyAtk`, `energy`).
- Sát thương giảm dần `0.75^(hits + targetCount)`. Mỗi mục tiêu trúng giảm `300ms` hồi tích trữ E và cộng `1` tầng Hồ Hỏa.

### Chiêu Space (`360701`)
- **Tích trữ**: Tối đa `3` cộng dồn, hồi `6000ms/cộng dồn`, CD giữa 2 lần tung `1500ms`.
- Tạo dấu `360303` (`800ms`) và gây `1.0 * EnergyAtk` (`168px`) tại vị trí đầu + `360302` (`1000ms`) + `1` tầng Hồ Hỏa (nếu mục tiêu đã có `360302` thì gắn thêm `360311` `1500ms`).
- Sau `50ms` windup: dịch chuyển tối đa `336px` đến đích và kích hoạt lần nổ thứ 2 tương tự tại điểm đáp.

### Chiêu R (`360201`)
- **CD**: `8000ms`, tầm `<=480px`, đạn homing `360201` (`600px/s`, `ThroughWalls: true`) gây `1.56 * EnergyAtk` (`energy`).
- Trúng đích: gắn `360202` (`-60%` tốc độ `3000ms`) + `360203` (`-30%` giáp/kháng `3000ms`) + cộng `1` tầng Hồ Hỏa.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6367`, `6368`, `6369`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `fox`/`jiuwei`/`huli`/`6367..6369`.
