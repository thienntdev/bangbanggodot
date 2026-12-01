# Black Panther (`10000100` — `PantherActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000100`
- **Python class**: `PantherActions` ([panther_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/panther_actions.py))
- **Slots**: `{0: 375100, 1: 375201, 2: 375301, 10: 375401}`
- **Chỉ số Go (`tank_stats.go:98`)**:
  - `HP: 3124`, `Armor: 209`, `Attack: 251`, `Pierce: 45`
  - `EnergyDef: 189`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 800`, `MoveSpeed: 160`, `MP: 100`, `Range: 336`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`375101`, `375102`)
- Tăng `+30%` tốc chạy (`375101`) và miễn nhiễm làm chậm (`375102`).

### Đánh thường (`375100`)
- Tầm `336px`, tốc độ `600px/s`, sát thương `1.0 * Attack` (`physical`, `basic=True`).

### Chiêu E (`375201`)
- **CD**: `8000ms`.
- **Pha 1**: Lướt `408px` (`840px/s`, `MoveType: 3`), chạm địch đầu tiên gây `1.25 * Attack` (`375210`), dừng `200ms` (`375211`).
- **Pha 2**: Lướt tiếp `240px` (`792px/s`, `375220`), kéo theo địch trúng (`MoveType: 1`, `792px/s`) và gây `1.65 * Attack`.

### Chiêu Space (`375301`)
- **CD**: `25000ms`, tầm `<=240px`, chọn địch.
- Ẩn thân miễn nhiễm sát thương & CC `4400ms` (`375302, 375305, 375306`).
- Chém `6` nhát tại `600, 1100, 1600, 2100, 2600, 3100ms` (`72px`): `2.22 * Attack` (`physical`) + giảm `50%` giáp (`375309`, `1000ms`).
- Kết liễu tại `4400ms`: nổ `144px` gây `3.5 * Attack` + `15%` máu đã mất + đẩy lùi `144px` (`720px/s`) + `375309`.

### Chiêu R (`375401`)
- **CD**: `6000ms`, tầm `<=408px`, chọn địch.
- Đạn homing `375401` (`400px/s`, `ThroughWalls: true`) trúng địch: dịch chuyển tới mục tiêu, gây `1.45 * Attack` + câm lặng `375430` (`500ms`), rồi bật ngược `336px` (`MoveType: 4`, `700ms`).
- Sau `800ms`: bắn `5` quả bom hình quạt (`-45°..+45°`, `375420`, `336px`, `600px/s`), mỗi quả nổ `96px` gây `1.94 * Attack` + làm chậm `375421` (`-50%`, `2000ms`).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6409`, `6410`, `6411`.
- **Effects & Icons**: `blow_heibaor*`, `buff_heibao*`, `bullet_heibao*`, `face/heibao*`, `si_heibao*`, `sceneItem_si_heibao*`, `skill_heibao*`, `i/b/buff_heibao*`, `i/s/skill_heibao*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `panther`/`heibao`/`6409..6411`.
