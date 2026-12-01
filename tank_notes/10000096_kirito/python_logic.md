# Kirito (`10000096` — `KiritoActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000096`
- **Python class**: `KiritoActions` ([kirito_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/kirito_actions.py))
- **Slots**: `{0: 371100, 1: 371201, 2: 371301, 10: 371401}`
- **Chỉ số Go (`tank_stats.go:94`)**:
  - `HP: 2651`, `Armor: 164`, `Attack: 258`, `Pierce: 34`
  - `EnergyDef: 137`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 1357`, `MoveSpeed: 175`, `MP: 100`, `Range: 336`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`371101`, `371102`)
- **Bất khuất (`371101`)**: Khi nhận sát thương chí tử (ICD `30000ms`), miễn chết `1500ms` (`371111`), nhận `371113` (`900ms`), reset CD E và R về `0`.
- **Cường hóa song kiếm (`371102`)**: Kỹ năng (E / Space / R) gây sát thương kích hoạt cường hóa (`371121..371124`, `3000ms`).

### Đánh thường (`371100` / `371131`)
- Thường (`371100`): `408px`, `700px/s`, `1.0 * Attack` (`physical`, `basic=True`).
- Khi có `371121`: bắn `371100` + `4` kiếm khí `371131` ở góc `-144°, -72°, +72°, +144°` (`480px`, `600px/s`, `0.75 * Attack`, `Lifesteal: 25%`, trúng địch cộng `371132` `+10%` hút máu/tầng), rồi tiêu hao `371121`.

### Chiêu E (`371201`)
- **CD**: `6000ms`, lướt `336px` (`1200px/s`, `MoveType: 3`), gây `1.0 * Attack` + kéo theo địch (`371221`). Nếu ép vào tường gây thêm `1.45 * Attack` + choáng `371232` (`1500ms`) + hồi `1.0 * Attack` HP + cường hóa.

### Chiêu Space (`371301`)
- **CD**: `25000ms`, ẩn thân `1500ms` (`371306, 371302`, miễn nhiễm sát thương & CC).
- Chém `15` nhát mỗi `100ms` trong `216px`: `0.4 * Attack` (`physical`) + `371312..371314`.
- Tại `1500ms` (`371321`): kết liễu dải `224x300px` gây `1.75 * Attack` (`physical`) + `20%` máu đã mất (`true`) + choáng `371305` (`1000ms`) + `371307`.

### Chiêu R (`371401`)
- **CD**: `8000ms`, tầm `<=360px`, windup `50ms` → ẩn thân `500ms` (`371401`, miễn nhiễm sát thương & CC) và dịch chuyển tới đích.
- Đáp xuống (`550ms`): nổ `144px` gây `1.27 * Attack` + `371405` (`1000ms`) + cường hóa.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6397`, `6398`, `6399`.
- **Effects (`e/`)**: `buff_kirito_sss_*`, `buff_tongren*`, `bullet_kirito_sss`, `bullet_tongren*`, `face/kirito_sss01_t`, `face/tongren*`, `si_kirito_sss_*`, `si_tongren*`, `sceneItem_si_kirito_sss_*`, `sceneItem_si_tongrenr2`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `kirito`/`tongren`/`6397..6399`.
