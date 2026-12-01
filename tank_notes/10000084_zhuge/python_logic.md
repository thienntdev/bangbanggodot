# Gia Cát Lượng (`10000084` — `ZhugeActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000084`
- **Python class**: `ZhugeActions` ([zhuge_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/zhuge_actions.py))
- **3 Bộ Thời tiết (`SLOTS[weather]`)**:
  - `0 (Gió)`: `{0: 358100, 1: 358501, 2: 358601, 10: 358401}`
  - `1 (Sét)`: `{0: 358100, 1: 358201, 2: 358301, 10: 358101}`
  - `2 (Sương)`: `{0: 358100, 1: 358801, 2: 358901, 10: 358701}`
- **Chỉ số Go (`tank_stats.go:82`)**:
  - `HP: 2500`, `Armor: 153`, `Attack: 107`, `Pierce: 18`
  - `EnergyDef: 185`, `EnergyAtk: 282`, `EnergyPen: 34`
  - `FireRateMS: 1000`, `MoveSpeed: 160`, `MP: 100`, `Range: 480`

## 2. Chi tiết Tài nguyên, Thời tiết & Kỹ năng

### Tài nguyên MP & Đổi Thời tiết (R - slot 10)
- Khởi đầu `100 MP`, hồi `+5 MP/giây`, hạ/hỗ trợ hạ địch hồi `+30 MP`.
- **Đánh thường (`358100`)**: `480px`, `700px/s`, `1.0 * EnergyAtk` (`energy`, `basic=True`).
- **Đổi Thời tiết (`358401 / 358101 / 358701`, CD `1000ms`)**: Chuyển `(weather + 1) % 3`, xóa buff thời tiết cũ, áp buff mới, reset CD slot `1` và `2` về `0`.

### Bộ 0 — Gió
- **E (`358501`, CD `6000ms`, `20 MP`)**: Bắn gió `600px`, `850px/s`, xuyên tường & xuyên mục tiêu, hất tung `358501` (`1000ms`), khi đáp gây `1.73 * EnergyAtk` + `358503` + `358505`.
- **Space (`358601`, CD `10000ms`, `50 MP`, `<=480px`)**: Đặt `358601` (`500ms`) → tạo bão `358602/358603` trong `3000ms`; mỗi `1000ms` (3 tick) gây `2.5 * EnergyAtk` (`196px`) + `358604` + `358607`; tick 3 kéo địch về tâm bão.

### Bộ 1 — Sét
- **E (`358201`, CD `2000ms`, `20 MP`, `<=600px`)**: Đặt `358201` (`300ms`) → nổ `120px` gây `1.81 * EnergyAtk` + `358204` + `358205`, tự buff `358203` nếu trúng.
- **Space (`358301`, CD `4000ms`, `50 MP`, `<=600px`)**: Đặt `358301` + cảnh báo `358305` (`1250ms`) → giáng sét `96px` gây `4.62 * EnergyAtk`, tạo vùng `358303` (`2000ms`) gây `0.9 * EnergyAtk` tại `1000ms` và `2000ms`.

### Bộ 2 — Sương
- **E (`358801`, CD `6000ms`, `20 MP`)**: Bật khiên phản đòn `358921` (`2000ms`). Chặn đòn kỹ năng từ địch → phản kích `1.17 * EnergyAtk` + câm lặng `358922` (`1000ms`) + `358923`; bản thân nhận lá chắn `30% MaxHP` (`358924`), `358925` (`+5% MaxHP/s` x2), `358926` (`+5 MP/s` x2), `+30 MP`.
- **Space (`358901`, CD `6000ms`, `50 MP`)**: Đặt `358901` tại chỗ (`1000ms`) → tàng hình `358902` (`3000ms`) + tăng tốc `358903` (`3000ms`) trong `300px`.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6361`, `6362`, `6363`.
- **Effects (`e/`)**: `buff_zhuge01..05` (`_pf02`), `bullet_zhuge01..02` (`_pf01`, `_pf02`), `face/zhuge03`, `zhuge_pf01..02`, `si_zhuge02/04/06/07/09`, `sceneItem_si_zhuge01/03/05`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `zhuge`/`6361..6363`.
