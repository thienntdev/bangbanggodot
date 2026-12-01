# Doctor Strange (`10000083` — `StrangeActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000083`
- **Python class**: `StrangeActions` ([strange_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/strange_actions.py))
- **Slots**: `{0: 357100, 1: 357201, 2: 357301, 10: 357401}`
- **Chỉ số Go (`tank_stats.go:81`)**:
  - `HP: 2950`, `Armor: 152`, `Attack: 132`, `Pierce: 18`
  - `EnergyDef: 179`, `EnergyAtk: 254`, `EnergyPen: 30`
  - `FireRateMS: 1000`, `MoveSpeed: 160`, `MP: 100`, `Range: 480`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`357101`, `357102`, `357103`)
- Khi spawn nhận `357101`, `357102`, `357103`.
- **Miễn nhiễm câm lặng & bất lợi CC**: `reject_buff` chặn buff địch có `nEffectType in (35, 66)`. Buff `357103` tăng `+25%` thời lượng CC nhận vào từ địch.
- **Lá chắn Ma thuật (`357101` → `357111`)**: Mỗi lần gây sát thương kỹ năng (`_skill_hit`), cấp lá chắn `357111` = `10% * MaxHP` (`2000ms`), lưu `shield_power = EnergyAtk`. Khi `357111` hết hạn/vỡ/bị thay thế, phát nổ gây `0.25 * shield_power` sát thương chuẩn (`true`) trong `144px`, cộng dồn `357132` (`-25%` tốc độ/tầng, tối đa 3 tầng, `1500ms`) và tự buff `357133` (`500ms`).
- **Soi tàng hình (`357102` → `357121`)**: Tung E/E2/Space/R kích hoạt `357121` (`2000ms`), mỗi `250ms` áp dụng `357141` (`300ms`) lên kẻ địch trong `360px`.

### Đánh thường (`357100` / cường hóa `357411`)
- Tầm `480px`, tốc độ `700px/s`, sát thương `1.0 * EnergyAtk` (`energy`, `basic=True`).
- Khi có `357406` (`3000ms` từ R trúng đích): bắn `357411` (`_empowered_hit`), xóa `357406`. Nếu mục tiêu còn dấu ấn `357404`, gây `2.0x` sát thương (`2.0 * EnergyAtk`), xóa `357404` và hồi `1.5 * EnergyAtk` HP.

### Chiêu E (`357201` → E2 `357211`)
- **CD**: `8000ms`, windup `50ms` (tự khóa di chuyển).
- **E1 (`357201`)**: Triệu hồi phân thân `StrangeShadow` (`357201`, `5000ms`) tại vị trí cũ, dịch chuyển tối đa `600px` tới đích, gây `1.63 * EnergyAtk` (`144px`, `energy`) + lá chắn `357111`, áp dụng `357204` (`96px`, `1000ms`), tự buff `357205..357208`, bật soi tàng hình `357121`.
- **Xung năng lượng (`357221`)**: Tại `750, 1500, 2250, 3000ms` gây `0.5 * EnergyAtk` quanh bản thân (`144px`), nhân đôi (`1.0 * EnergyAtk`) nếu địch có `357312`.
- **E2 (`357211`)**: Sau `1000ms` khi phân thân còn sống, bấm E lần 2 dịch chuyển về vị trí phân thân, tiêu hủy phân thân, xóa `357205`, bật `357121`.

### Chiêu Space (`357301`)
- **CD**: `20000ms`, tầm `<= 600px`. Đặt ấn `357301` tại đích + bật `357121`.
- Sau `1000ms`: xóa `357301`, gây `2.03 * EnergyAtk` (`144px`) + lá chắn, áp dụng `357303` (`1000ms`) và `357304` (`-50%` tốc độ `2000ms`), tạo vùng `357305` (`4000ms`) + `357306`.
- Trong `4000ms` (mỗi `100ms`): địch trong `144px` nhận `357312` (`3000ms`). Lần đầu bản thân (không bị `357402`) vào vùng `144px`: nhận `357311`, gây `1.67 * EnergyAtk` (`144px`) + lá chắn, câm lặng địch `357322` (`2000ms`) và tự buff `357323` (`500ms`).

### Chiêu R (`357401`)
- **CD**: `6000ms`, tầm `600px`, tốc độ `700px/s`, xuyên tường (`ThroughWalls`), bật `357121`.
- Gây `1.44 * EnergyAtk` (`energy`) + lá chắn. Trúng đích: lưu đày `357402` (`1000ms`, object `357405`), bản thân nhận `357406` (`3000ms`). Hết lưu đày áp dụng `357403` (`-50%` tốc độ `2000ms`) + dấu ấn `357404` (`3000ms` từ lúc trúng).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6358` (`6358.json`, `6358-0.webp`), `6359` (`6359.json`, `6359-0.webp`), `6360` (`6360.json`, `6360-0.webp`).
- **Skill Icons (`i/s/`, `i/s4/`)**: `doctor_strange_ss_e_v1.webp`, `doctor_strange_ss_r_v1.webp`, `doctor_strange_ss_space_v1.webp`, `doctor_strange_sss_e_v2.webp`, `doctor_strange_sss_r_v2.webp`, `doctor_strange_sss_space_v2.webp`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `strange`/`doctor`/`6358..6360`.
