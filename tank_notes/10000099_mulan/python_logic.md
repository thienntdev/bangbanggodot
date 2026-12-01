# Hoa Mộc Lan (`10000099` — `MulanActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000099`
- **Python class**: `MulanActions` ([mulan_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/mulan_actions.py))
- **Slots**: `{0: 374100, 1: 374201, 2: 374301, 10: 374401}`
- **Chỉ số Go (`tank_stats.go:97`)**:
  - `HP: 3176`, `Armor: 218`, `Attack: 235`, `Pierce: 31`
  - `EnergyDef: 191`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 800`, `MoveSpeed: 165`, `MP: 100`, `Range: 336`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động — Ấn Song Kiếm (`374101`, `374102`)
- Mọi đòn đánh thường & kỹ năng trúng địch tích `1` ấn (`374111..374114`, `4000ms`).
- Đủ `4` ấn → kích hoạt `8% MaxHP` sát thương vật lý, câm lặng `374122` (`1000ms`), giảm `75%` tốc đánh & tốc chạy (`374123, 374124`, `2000ms`), bản thân nhận miễn nhiễm CC `374125` + giảm sát thương `374126` (`1250ms`).

### Đánh thường (`374100`)
- Tầm `336px`, tốc độ `600px/s`, sát thương `1.0 * Attack` (`physical`, `basic=True`, tích ấn).

### Chiêu E (`374201`)
- **CD**: `8000ms`, lướt `360px` (`240px/s`, `MoveType: 3`), kéo theo địch và chém `3` nhịp (`0ms, 650ms, 1300ms`, `144px`):
  - Nhát 1: `1.27 * Attack`; Nhát 2: `1.59 * Attack`; Nhát 3: `1.98 * Attack` + `3% MaxHP` chuẩn (`true`) + `374233` (`1500ms`).

### Chiêu Space (`374301` → `374321`)
- **CD**: `20000ms`, tụ lực tối đa `3000ms` (`CHARGE_BUFFS`: `374311..374315`, miễn nhiễm CC).
- Thả chiêu (`374321` hoặc hết `3000ms`): chém dải `120..480px` x `300px`, gây `2.23..4.46 * Attack` (`physical`) + đẩy lùi `120px` + `374213`.

### Chiêu R (`374401` → R2 `374411`)
- **R1 (`374401`, CD `6000ms`, `<=480px`)**: Đặt kiếm `500ms` → đáp tạo vùng `374402` (`4000ms`), nổ `144px` gây `1.34 * Attack` + `374404/374405` (`2000ms`), mở khóa R2 `374411` (`374406`). Mỗi `1000ms` gây `0.67 * Attack` và làm chậm `374422`.
- **R2 (`374411`, `<=600px`)**: Lướt `720px/s` tới địch + đâm thêm `168px`, gây `1.62 * Attack` + đẩy lùi `360px` + `374434/374435`.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6406`, `6407`, `6408`.
- **Effects (`e/`)**: `buff_huamulan*`, `buff_huamulan_sss_*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `mulan`/`huamulan`/`6406..6408`.
