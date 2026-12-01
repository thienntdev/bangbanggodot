# Sniper (`10000101` — `SniperActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000101`
- **Python class**: `SniperActions` ([sniper_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/sniper_actions.py))
- **Slots**: `{0: 376100, 1: 376201, 2: 376301, 10: 376401}`
- **Chỉ số Go (`tank_stats.go:99`)**:
  - `HP: 2389`, `Armor: 152`, `Attack: 300`, `Pierce: 60`
  - `EnergyDef: 123`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 800`, `MoveSpeed: 185`, `MP: 100`, `Range: 480`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`376101..376107`)
- **Ngắm bắn (`376142`, `376141`)**: Đứng yên `1500ms` bật `376142` (đổi đánh thường → `376151`), từ `2000ms` mỗi `500ms` tích 1 tầng `376141` (`+10%` xuyên giáp/tầng, tối đa `10` tầng). Di chuyển sẽ reset ngắm.
- **Ngụy trang (`376111`, `376112`)**: Ngoài giao tranh `2000ms` tự động tàng hình + `+25%` tốc chạy; tấn công/nhận sát thương lộ diện `376121` (`2000ms`).
- **Dấu ấn (`376410`)**: Kỹ năng (E/Space/R) trúng địch gắn `376410` (`3000ms`); kích hoạt lại gây thêm `1.0 * Attack` chuẩn (`true`) + `376412`.

### Đánh thường (`376100` / Ngắm `376151`)
- Thường (`376100`): `480px`, `600px/s`, `1.0 * Attack` (`physical`, `basic=True`).
- Ngắm (`376151`): `960px`, `600px/s`, `2.0 * Attack`, gắn `376321` và giảm `15%` CD còn lại của Space.

### Chiêu E (`376201`)
- **CD**: `6000ms`, đạn xuyên tường `480px` (`400px/s`), gây `1.75 * Attack` + đẩy lùi `240px` (`720px/s`, đập tường choáng `376210` `1000ms`) + dấu ấn `376410`. Nếu không ngắm sẽ nhận `376203` (`+100%` tốc chạy `2000ms`).

### Chiêu Space (`376301` → `376310, 376320, 376330`)
- **CD**: `15000ms` sau khi kết thúc, đổi slot 0 qua 3 phát đặc biệt (`CD 1250ms` giữa các phát):
  1. `376310` (`50ms`): Đạn xuyên tường `960px`, `2.5 * Attack` + `376311/312/421` + dấu ấn.
  2. `376320` (`50ms`): Đạn xuyên tường `960px`, nổ `120px` `3.0 * Attack` + `376321/421` + dấu ấn.
  3. `376330` (`100ms`, hạn `3000ms`): Tia chữ nhật `960x48px` gây `3.5 * Attack` + `376312/421` + dấu ấn.

### Chiêu R (`376401`)
- **CD**: `8000ms`, windup `100ms`. Đặt mìn `376401` (`15000ms`), địch chạm vào (`96px`) chịu `376404` (`-75%` `2000ms`) và sau `1000ms` nổ `120px` gây `2.05 * Attack` + dấu ấn `376410`.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6412`, `6413`, `6414`.
- **Effects (`e/`)**: `sniper_fly*`, `buff_jujishou*`, `bullet_jujishou*`, `face/jujishou*`, `si_jujishour*`, `sceneItem_si_jujishour*`, `skill_jujishou*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `sniper`/`juji`/`6412..6414`.
