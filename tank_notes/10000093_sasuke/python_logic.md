# Sasuke (`10000093` — `SasukeActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000093`
- **Python class**: `SasukeActions` ([sasuke_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/sasuke_actions.py))
- **Slots**: `{0: 368100, 1: 368201, 2: 368301, 10: 368401}`
- **Chỉ số Go (`tank_stats.go:91`)**:
  - `HP: 2599`, `Armor: 149`, `Attack: 107`, `Pierce: 30`
  - `EnergyDef: 159`, `EnergyAtk: 288`, `EnergyPen: 52`
  - `FireRateMS: 950`, `MoveSpeed: 170`, `MP: 100`, `Range: 408`

## 2. Chi tiết Bị động & Kỹ năng

### Tài nguyên MP & Bị động — Amaterasu (`368101`)
- Khởi đầu `100 MP`, mỗi `1000ms` hồi `+2 MP`.
- Amaterasu (`368102/368103` thường hoặc `368311/368312` khi Susanoo): gây `0.75 * EnergyAtk` (`energy`, periodic) ngay lúc trúng và mỗi `1000ms` (tối đa `4000ms`), đồng thời lan trong `144px` mỗi `900ms` (chuỗi tối đa `12000ms`).

### Đánh thường (`368100` / Susanoo `368310`)
- Thường (`368100`): `408px`, `700px/s`, `1.0 * EnergyAtk` (`energy`, `basic=True`).
- Susanoo (`368310`): `408px`, `600px/s`, trúng địch kích hoạt Amaterasu.

### Chiêu E (`368201`)
- **CD**: `6000ms`, windup `100ms`, lướt `432px` (`960px/s`, `MoveType: 3`).
- Chạm địch gây `2.06 * EnergyAtk` + Amaterasu + `368203` (`500ms`) + hồi `1.0 * EnergyAtk` HP + `+20 MP` (gây choáng `368204` `1000ms` nếu địch mang `368305`).

### Chiêu Space (`368301` → `368320`)
- **Space 1 (`368301`, CD `20000ms`, `100 MP`)**: Kích hoạt Susanoo `8000ms` (`368301, 368302, 368304`), nổ `192px` gây `2.46 * EnergyAtk` + Amaterasu + `368305` (`3000ms`) + `368306` (`-50%` tốc chạy `3000ms`), đổi slot `0 → 368310` và `2 → 368320`.
- **Space 2 (`368320`, `<=600px`)**: Windup `50ms`, đặt `368320/368323` → sau `800ms` nổ `192px` gây `3.87 * EnergyAtk` + Amaterasu.

### Chiêu R (`368401` → `368410`)
- **R1 (`368401`, CD `8000ms`)**: Bật thế thân `368401` + `368406` (`4000ms`). Chặn 1 đòn đánh thường → tàng hình `368403` (`3000ms`), giảm `75%` CD E, gắn `368405` lên kẻ đánh, mở khóa R2 `368410` (`368404`, `3000ms`). Hết tàng hình nhận `3` tầng khiên `368414` (`3000ms`).
- **R2 (`368410`, `<=720px`)**: Windup `50ms` → dịch chuyển ra sau kẻ địch, gây `2.0 * EnergyAtk` + Amaterasu + `368412` (`1000ms`) + `368413` (`+50%` tốc chạy `3000ms`) + `+30 MP`.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6388`, `6389`, `6390`.
- **Effects (`e/`)**: `skill_zuozhu03*`, `buff_zuozhu*`, `bullet_zuozhu01..02*`, `face/zuozhu*`, `si_zuozhu01*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `sasuke`/`zuozhu`/`6388..6390`.
