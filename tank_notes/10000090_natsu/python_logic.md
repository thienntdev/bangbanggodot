# Natsu (`10000090` — `NatsuActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000090`
- **Python class**: `NatsuActions` ([natsu_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/natsu_actions.py))
- **Slots**: `{0: 365100, 1: 365201, 2: 365401, 10: 365301}`
- **Chỉ số Go (`tank_stats.go:88`)**:
  - `HP: 3225`, `Armor: 210`, `Attack: 107`, `Pierce: 18`
  - `EnergyDef: 231`, `EnergyAtk: 232`, `EnergyPen: 33`
  - `FireRateMS: 1000`, `MoveSpeed: 165`, `MP: 100`, `Range: 336`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`365101`)
- Tung E / Space / R tích `1` tầng (`(365102,103)`, `(365104,105)`, `(365106,107)`, tầng 3 thêm `365108`).
- Khi đã đủ `3` tầng mà tung kỹ năng kế tiếp: xóa tầng, giảm `6000ms` hồi chiêu của kỹ năng vừa tung và nhận `365109` + `365110` (`1500ms`).

### Đánh thường (`365100`)
- Tầm `336px`, tốc độ `600px/s`, sát thương `1.0 * EnergyAtk` (`energy`, `basic=True`).

### Chiêu E (`365201` / cường hóa `365501`)
- **CD**: `6000ms`, windup `100ms`.
- **Thường (`365201`)**: Chữ nhật dài `480px`, nửa rộng `48px`, gây `1.28 * EnergyAtk` (`energy`) + làm chậm `365202` (`2000ms`).
- **Cường hóa (`365501`, khi có `365405`)**: Hình nón `528px`, góc `45°`, gây `1.66 * EnergyAtk` (`Lifesteal: 30%`) + `365202` + câm lặng `365503` (`1000ms`).

### Chiêu Space (`365401`)
- **CD**: `25000ms`, duy trì `8000ms`.
- Bật `AURA_BUFFS` (`365402..365407`, đổi E → `365501`, R → `365601`).
- `16` nhịp mỗi `500ms` (`365801`): gây `0.5 * EnergyAtk` (`240px`) hoặc `0.75 * EnergyAtk` (`120px`), hồi `3%` máu đã mất mỗi nhịp.

### Chiêu R (`365301` / cường hóa `365601`)
- **CD**: `8000ms`, lướt tối đa `336px` (`600px/s`, `MoveType: 3`).
- **Thường (`365301`)**: Đáp nổ `192px` gây `1.76 * EnergyAtk` + `365303/365304/365305`.
- **Cường hóa (`365601`, khi có `365406`)**: Đáp nổ `240px` gây `2.29 * EnergyAtk` (`Lifesteal: 30%`) + `6%` máu đã mất (`true`) + `365604/365303`.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6379`, `6380`, `6381`.
- **Effects & Icons**: `buff_nazi01..07*`, `bullet_nazi01*`, `face/nazi*`, `use/skill_nazi01/03/04*`, `i/b/skill_natsu_ss_*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `natsu`/`nazi`/`6379..6381`.
