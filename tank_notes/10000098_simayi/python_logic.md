# Tư Mã Ý (`10000098` — `SimayiActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000098`
- **Python class**: `SimayiActions` ([simayi_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/simayi_actions.py))
- **Slots**: `{0: 373100, 1: 373201, 2: 373301, 10: 373401}`
- **Chỉ số Go (`tank_stats.go:96`)**:
  - `HP: 2756`, `Armor: 168`, `Attack: 107`, `Pierce: 18`
  - `EnergyDef: 183`, `EnergyAtk: 293`, `EnergyPen: 34`
  - `FireRateMS: 1000`, `MoveSpeed: 160`, `MP: 100`, `Range: 480`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động — Cầu Linh (`373101`, `373111`)
- Mỗi `5000ms` tích `1` cầu (`orb_count = 0..3`, buff `373102..373104`), đổi slot Space sang `373320/373330/373340`.
- Hạ gục tank địch (`on_target_death`) hồi đầy `3` cầu và reset CD Space về `0`.

### Đánh thường (`373100`)
- Tầm `480px`, tốc độ `700px/s`, sát thương `1.0 * EnergyAtk` (`energy`, `basic=True`).

### Chiêu E (`373201`)
- **Tích trữ**: Tối đa `3` cộng dồn, hồi `6000ms/cộng dồn`, CD giữa 2 lần `2000ms`, tầm `<=600px`.
- Đặt `373201/373202`, sau `300ms` nổ `108px` gây `1.83 * EnergyAtk` (`energy`) và tạo 1 Hắc Cầu `373201` tồn tại `8000ms` (hết hạn nổ `96px` gây `1.83 * EnergyAtk`).

### Chiêu Space (`373301` / `373320..373340`)
- **CD**: `20000ms`, tầm `<=720px`, chọn địch.
- Phóng toàn bộ cầu tích trữ quanh người (`0..3` viên, cách nhau `500ms`) + toàn bộ Hắc Cầu trên sân (`373310`, `1500px/s`, `ThroughWalls: true`) tới mục tiêu.
- Mỗi viên trúng địch gây `(1 + 0.5 * count) * EnergyAtk` (`energy`, `373311..373314`) và hồi `0.5 * EnergyAtk` HP cho bản thân.

### Chiêu R (`373401`)
- **Tích trữ**: Tối đa `2` cộng dồn, hồi `8000ms/cộng dồn`, CD giữa 2 lần `2000ms`.
- Hình nón `384px`, góc `45°`: gây `1.83 * EnergyAtk` (`energy`) + đẩy lùi `168px` (`504px/s`) + làm chậm `373404` (`2000ms`).
- Đẩy các Hắc Cầu trong vùng nón đi `480px`: chạm địch gây `2.04 * EnergyAtk` + `373421` (`1000ms`) + giảm `10%` CD còn lại của E/Space/R + sinh Hắc Cầu mới.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6403`, `6404`, `6405`.
- **Effects (`e/`)**: `blow_simak*`, `buff_simab1..3*`, `buff_simae*`, `buff_simak2..4*`, `bullet_sima*`, `skill_simak1*`, `face/sima*`, `si_simae*`, `buff_simak.rope*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `sima`/`tumay`/`6403..6405`.
