# Hades (`10000092` — `HadesActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000092`
- **Python class**: `HadesActions` ([hades_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/hades_actions.py))
- **Slots**: `{0: 367100, 1: 367201, 2: 367301, 10: 367401}`
- **Chỉ số Go (`tank_stats.go:90`)**:
  - `HP: 3200`, `Armor: 209`, `Attack: 107`, `Pierce: 18`
  - `EnergyDef: 218`, `EnergyAtk: 229`, `EnergyPen: 30`
  - `FireRateMS: 1000`, `MoveSpeed: 175`, `MP: 100`, `Range: 336`

## 2. Chi tiết Hai dạng & Kỹ năng

### Đổi dạng — Chiêu R (`367401` ↔ `367501`, CD `6000ms`)
- Chuyển đổi giữa **Dạng Xạ (`melee=False`)** và **Dạng Cận chiến (`melee=True`)**, lưu/khôi phục cooldown riêng cho 2 dạng của chiêu E (`e_banks`).
- Cấp `367401..367404` (cận chiến) hoặc `367501, 367504` (xạ) cùng `367405..367407` (`3000ms`), cập nhật slot `0, 1, 10`.

### Dạng Xạ (`melee=False`)
- **Đánh thường (`367100`)**: `480px`, `700px/s`, `1.0 * EnergyAtk` (`energy`, `basic=True`). Trúng địch gắn `367102` (`-30%` công `3000ms`) và giảm `15%` hồi chiêu còn lại của R.
- **Chiêu E (`367201`, CD `6000ms`)**: Hình nón `480px`, `45°`, gây `1.32 * EnergyAtk` + `367202` (`-50%` tốc chạy `2000ms`) + 4 dấu ấn `367203..367206` (`5000ms`).

### Dạng Cận chiến (`melee=True`)
- **Đánh thường (`367110/130` hoặc cường hóa `367120/140`)**: Hình nón `168px`, `180°`, gây `1.0 * EnergyAtk` (`1.5 * EnergyAtk` nếu mục tiêu mang dấu ấn `367203..367206`), `Lifesteal: 30%` (`180%` khi có `367602`), gắn `367120` (`-10%` tốc chạy/tầng, `1500ms`).
- **Chiêu E (`367601`, CD `6000ms`)**: Vòng `192px`, gây `1.67 * EnergyAtk`. Nếu trúng địch: nhận `367602` (`5000ms`, cường hóa đánh thường cận chiến) + `367603` (`5000ms`).

### Chiêu Space (`367301`, CD `25000ms`, tầm `<=480px`, chọn địch)
- Gắn `367301, 367306, 367307` lên mục tiêu; windup `10ms` → ẩn thân `1000ms` (`367303`, miễn nhiễm sát thương & CC, tạo `367302`).
- Sau `1000ms`: dịch chuyển tới mục tiêu, gắn `367311`, nổ `264px` gây `2.23 * EnergyAtk` (`energy`), tạo Lãnh địa `367312` (`4000ms`).
- Mỗi `250ms` (`16` nhịp) trong `264px`: đẩy lùi các địch khác ra ngoài (`367308, 367309, 367313`), gắn `367321` nếu mục tiêu khóa thoát khỏi `264px`, và tự buff `367310`.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6385`, `6386`, `6387`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `hades`/`hadisi`/`6385..6387`.
