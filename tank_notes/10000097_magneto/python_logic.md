# Magneto (`10000097` — `MagnetoActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000097`
- **Python class**: `MagnetoActions` ([magneto_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/magneto_actions.py))
- **Slots**: `{0: 372100, 1: 372201, 2: 372301, 10: 372401}`
- **Chỉ số Go (`tank_stats.go:95`)**:
  - `HP: 2809`, `Armor: 171`, `Attack: 107`, `Pierce: 18`
  - `EnergyDef: 137`, `EnergyAtk: 270`, `EnergyPen: 30`
  - `FireRateMS: 1000`, `MoveSpeed: 160`, `MP: 100`, `Range: 480`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`372101`)
- Mỗi khi kỹ năng (E / Space / R) gây sát thương trúng địch (`_skill_hit`), bản thân nhận `372102` (`+50%` tốc chạy `2000ms`) + `372103` (`2000ms`).

### Đánh thường (`372100`)
- Tầm `480px`, tốc độ `700px/s`, sát thương `1.0 * EnergyAtk` (`energy`, `basic=True`).

### Chiêu E (`372201`)
- **CD**: `8000ms`, tầm `<=600px`. Đặt `372201` (`700ms`) tại đích.
- Tại `700ms` (`magneto_e_lift`): hất tung địch trong `108px` (`372202, 372204`, `1500ms`).
- Tại `2200ms` (`magneto_e_land`): đáp xuống gây `1.9 * EnergyAtk` (`energy`) trong `108px` + `372206`, `372209`, hất tung `372207` (`1000ms`) lên mục tiêu lân cận + kích hoạt bị động.

### Chiêu Space (`372301`)
- **CD**: `30000ms`. Bật `372301, 372302` (`6000ms`).
- `8` nhịp mỗi `750ms` (`magneto_storm`): đánh toàn bản đồ gây `0.25 * EnergyAtk` (`energy`) + `372306..372308`, mục tiêu trong `360px` chịu `1.5 * EnergyAtk` + `372316..372318` + kích hoạt bị động.

### Chiêu R (`372401`)
- **CD**: `6000ms`, tầm `<=600px`, windup `300ms` (khóa di chuyển).
- Sau `300ms` tạo `372403` (`100ms`), `372401` (`700ms`), `372402` (`1300ms`).
- Đợt 1 (`1000ms`): nổ `144px` gây `1.24 * EnergyAtk` (`energy`).
- Đợt 2 (`1600ms`): nổ `144px` gây `1.83 * EnergyAtk` (`energy`), nếu mục tiêu đã trúng đợt 1 thì chịu thêm `10% MaxHP` (`true`).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6400`, `6401`, `6402`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `magneto`/`wanli`/`ciwang`/`6400..6402`.
