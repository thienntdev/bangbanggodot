# Kurumi (`10000095` — `KurumiActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000095`
- **Python class**: `KurumiActions` ([kurumi_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/kurumi_actions.py))
- **Slots**: `{0: 370100, 1: 370201, 2: 370301, 10: 370401}`
- **Chỉ số Go (`tank_stats.go:93`)**:
  - `HP: 2310`, `Armor: 164`, `Attack: 263`, `Pierce: 34`
  - `EnergyDef: 137`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 500`, `MoveSpeed: 170`, `MP: 100`, `Range: 552`

## 2. Chi tiết Bị động & Kỹ năng

### Đánh thường (`370100` / Tia `370210` / Cường hóa `370220`)
- **Thường (`370100`)**: `550px`, `1050px/s` (`700 * 1.5`), `1.5 * Attack` (`physical`, `basic=True`). Trúng địch giảm `500ms` CD chiêu E.
- **Tia `370210`** (sau E1/E2, hạn `3000ms`): Chữ nhật dài `600px`, nửa rộng `48px`, gây `2.25 * Attack` (`basic=True`), giảm `500ms` CD E/mỗi địch trúng, tăng `combo_count` (`1..2`, `370205/370206`).
- **Tia cường hóa `370220`** (sau E3 khi `combo_count >= 2`): Chữ nhật `600px` x `48px`, gây `4.5 * Attack` (`ForceCrit: true`), làm chậm `370221` (`-60%` `2000ms`), hồi `2.09 * Attack` HP nếu trúng.

### Chiêu E (`370201`)
- **CD**: `6000ms`, lướt `300px` (`960px/s`, `MoveType: 4`).
- Cấp `370202` (`+60%` tốc chạy `2000ms`), `370231` (`7000ms`) và đổi đòn đánh thường sang `370210` (`370203`) hoặc `370220` (`370207` nếu đủ 2 combo).

### Chiêu Space (`370301`)
- **CD**: `30000ms`, tầm `<=600px`, windup `50ms`.
- Bắn đạn xuyên tường `370301` (`700px/s`), tạo vùng `370301` + `370307` tồn tại `3000ms` (`192px`), gắn câm lặng `370306` (`500ms`) lúc mở vùng và mỗi `150ms` gắn `370302, 370303, 370304, 370308`.

### Chiêu R (`370401`)
- **CD**: `8000ms`, tầm `<=336px`.
- Đặt `370401/370403`, sau `500ms` triệu hồi phân thân `370402` (`8000ms`, `50%` công). Khi phân thân kết thúc (`8000ms`), nổ `144px` (`370411`) gây `2.07 * 0.5 * Attack` (`1.035 * Attack`).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6394`, `6395`, `6396`.
- **Effects (`e/`)**: `buff_kuangsane*`, `buff_kuangsank*`, `kurumi_caster_summon_*`, `bullet_kuangsan*`, `face/kuangsan*`, `kurumi_clone_end_*`, `si_kuangsan*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `kurumi`/`kuangsan`/`6394..6396`.
