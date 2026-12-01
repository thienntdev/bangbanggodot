# Gilgamesh (`10000088` — `GilgameshActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000088`
- **Python class**: `GilgameshActions` ([gilgamesh_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/gilgamesh_actions.py))
- **Slots**: `{0: 362100, 1: 362201, 2: 362301, 10: 362401}`
- **Chỉ số Go (`tank_stats.go:86`)**:
  - `HP: 2525`, `Armor: 158`, `Attack: 107`, `Pierce: 18`
  - `EnergyDef: 185`, `EnergyAtk: 236`, `EnergyPen: 28`
  - `FireRateMS: 1000`, `MoveSpeed: 160`, `MP: 100`, `Range: 480`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`362101`, `362102`)
- Các đòn E (`362201`) và Space (`362501`) trúng cùng mục tiêu tích dấu ấn `362103` trong cửa sổ `2000ms`.
- Đạt `7` lần trúng trong `2000ms`: xóa `362103`, kích hoạt trói/đốt `362107` (`1500ms`) và tạo hiệu ứng `362403` (`500ms`).

### Đánh thường (`362100`)
- Tầm `480px`, tốc độ `700px/s`, sát thương `1.0 * EnergyAtk` (`energy`, `basic=True`).

### Chiêu E (`362201`)
- **CD**: `8000ms`, tầm `<=600px`.
- Tạo vùng `362201` (`3000ms`), gây `10` nhịp mỗi `300ms` trong bán kính `144px`: `0.6 * EnergyAtk` (`energy`, periodic) + làm chậm `362203` (`500ms`) + tích dấu ấn bị động.

### Chiêu Space (`362301`)
- **CD**: `25000ms`.
- Kích hoạt `SPACE_BUFFS` (`362302` +40% tốc chạy `4300ms`, `362303`, `362304`, `362305` miễn nhiễm CC `300ms`).
- Từ `400ms` trở đi, mỗi `100ms` phóng `1` vũ khí `362501` (tổng `40` vũ khí): lệch ngang `-48..+48px`, tầm `840px`, `700px/s`, xuyên tường (`ThroughWalls: true`), gây `0.72 * EnergyAtk` (`energy`) + tích dấu ấn bị động.

### Chiêu R (`362401`)
- **CD**: `8000ms`.
- Bản thân nhận `362401` (`+15%` công `4000ms`), `362403` (`+40%` tốc chạy `4000ms`) và lá chắn `20% MaxHP` (`362402`, `4000ms`).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6373`, `6374`, `6375`.
- **Effects (`e/`)**: `buff_jinshanshan01..03*`, `bullet_jinshanshan01..02*`, `face/gilgamesh_ss_portrait_v4`, `jinshanshan*`, `si_jinshanshan01*`, `skill_jinshanshan01..02*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `gilgamesh`/`jinshan`/`6373..6375`.
