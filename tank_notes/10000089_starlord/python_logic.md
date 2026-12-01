# Star Lord (`10000089` — `StarLordActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000089`
- **Python class**: `StarLordActions` ([starlord_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/starlord_actions.py))
- **Slots**: `{0: 364100, 1: 364201, 2: 364301, 10: 364401}`
- **Chỉ số Go (`tank_stats.go:87`)**:
  - `HP: 2275`, `Armor: 126`, `Attack: 127`, `Pierce: 18`
  - `EnergyDef: 134`, `EnergyAtk: 238`, `EnergyPen: 30`
  - `FireRateMS: 500`, `MoveSpeed: 165`, `MP: 100`, `Range: 552`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động — Thiêu đốt (`364101`)
- Mọi đòn đánh thường & kỹ năng trúng địch (`_hit`) kích hoạt thiêu đốt (`_burn`): tối đa `4` tầng (`364102, 364105, 364106, 364107`), cộng tối đa mỗi `500ms`, kèm `364103` (`-10%` tốc chạy/tầng, `2000ms`).
- Mỗi tầng gây `0.1 * EnergyAtk * stacks` (`energy`, periodic) ngay lập tức và sau `1000ms`.

### Đánh thường (`364100`)
- Tầm `580px`, tốc độ `1050px/s` (`700 * 1.5`), sát thương `1.5 * EnergyAtk` (`energy`, `basic=True`).
- Trúng đích cấp `364109` (`+5%` tốc đánh/tầng, tối đa 5 tầng `2000ms`) + thiêu đốt.

### Chiêu E (`364201`)
- **CD**: `6000ms`, tầm `600px`, tốc độ `550px/s`.
- Trúng địch nổ bán kính `144px` gây `1.93 * EnergyAtk` (`energy`) + thiêu đốt. Mỗi mục tiêu trúng giảm `1000ms` hồi chiêu cho E, Space, R (`1, 2, 10`).

### Chiêu Space (`364301`)
- **CD**: `30000ms`. Bật `SPACE_BUFFS` (`364301..364305`, `3000ms`) + `364308` (`4000ms`).
- Trong `3000ms`, mỗi `250ms` (`12` nhịp, `364501`) quét `288px` quanh bản thân gây `1.0 * EnergyAtk` + thiêu đốt. Hạ địch khi sweep hồi `10% MaxHP` + `364307`.

### Chiêu R (`364401`)
- **CD**: `8000ms`, nhảy tối đa `408px`.
- Windup `50ms` (`364403`) → miễn nhiễm sát thương & CC trong `500ms` (`364409`), nhảy tới đích (`MoveType: 4`).
- Lúc cất cánh: nổ `144px` gây `1.39 * EnergyAtk` + đẩy lùi `144px` (`720px/s`) + thiêu đốt.
- Lúc đáp xuống (`500ms`): nổ `144px` gây `1.68 * EnergyAtk` + thiêu đốt.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6376`, `6377`, `6378`.
- **Effects (`e/`)**: `blow_xingjue01*`, `buff_xingjue01..07*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `xingjue`/`starlord`/`6376..6378`.
