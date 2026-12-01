# Lạc Long Quân (`10000094` — `LacLongQuanActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000094`
- **Python class**: `LacLongQuanActions` ([laclongquan_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/laclongquan_actions.py))
- **Slots**: `{0: 387100, 1: 387201, 2: 387301, 10: 387401}`
- **Chỉ số Go (`tank_stats.go:92`)**:
  - `HP: 3439`, `Armor: 219`, `Attack: 236`, `Pierce: 31`
  - `EnergyDef: 195`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 850`, `MoveSpeed: 170`, `MP: 100`, `Range: 336`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động — Khiên Rồng (`387101`)
- Khi spawn nhận lá chắn `387101` = `15% MaxHP`.
- Khi khiên vỡ: vào CD `15000ms` (`387102`), nổ `192px` gây `2.31 * Attack` (`physical`) + làm chậm `387105` (`-50%` tốc chạy `2000ms`), và tái tạo lá chắn sau `15000ms`.

### Đánh thường (`387100` / Thủy Thần `387311`)
- Thường (`387100`): `336px`, `600px/s`, `1.0 * Attack` (`physical`, `basic=True`).
- Thủy Thần (`387311`, khi Space đang bật): `480px`, `500px/s`, `1.5 * Attack`, nổ `144px` + `387312` (`2000ms`), hồi `5%` máu đã mất, cộng dồn `387313/387314` (tối đa `5` tầng, `5000ms`). Đạt `4` tầng mở khóa Space 2 cường hóa (`387331`).

### Chiêu E (`387201` → E2 `387231`)
- **E1 (`387201`, CD `8000ms`)**: Lướt `192px` (`480px/s`, `MoveType: 1`), đẩy địch trên đường, cuối đường nổ `168px` gây `1.23 * Attack` + mở cửa sổ `2000ms` cho E2 (`387202`).
- **E2 (`387231`, gap `500ms`)**: Lướt `240px` (`600px/s`, `MoveType: 1`), đẩy địch, cuối đường nổ `168px` gây `1.57 * Attack` + hất tung `387210` (`1000ms`).

### Chiêu Space (`387301` → `387321` / `387331`)
- **Space 1 (`387301`, CD `30000ms` sau form)**: Bật Thủy Thần `8000ms` (`387301..387304`), đổi slot `0 → 387311` và `2 → 387321`.
- **Space 2 (`387321` / `387331`, `<=600px`)**: Đặt sóng tại đích → sau `1000ms` nổ `192px` gây `2.16 * Attack` (thường, `387327`) hoặc `3.68 * Attack` (cường hóa `>=4` tầng, `387337`), và nếu cường hóa sau `2000ms` nổ đợt 2 `2.16 * Attack` + hất tung `387339` (`1000ms`).

### Chiêu R (`387401`)
- **CD**: `6000ms`, tầm `<=192px`. Tạo `387401` tại đích, nổ `168px` gây `2.04 * Attack` (`physical`) + `387402` + `387404` (`2000ms`), bản thân nhận lá chắn `387405` = `15% MaxHP` (`2000ms`).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6391`, `6392`, `6393`.
- **Skill Icons (`i/s/`, `i/s4/`)**: `llq_ss_e2_full50_v3.webp`, `llq_ss_space2_full50_v3.webp`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `laclong`/`llq`/`6391..6393`.
