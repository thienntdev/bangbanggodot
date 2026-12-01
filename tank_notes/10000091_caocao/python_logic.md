# Tào Tháo (`10000091` — `CaoCaoActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000091`
- **Python class**: `CaoCaoActions` ([caocao_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/caocao_actions.py))
- **Slots**: `{0: 366100, 1: 366201, 2: 366301, 10: 366401}`
- **Chỉ số Go (`tank_stats.go:89`)**:
  - `HP: 4050`, `Armor: 318`, `Attack: 213`, `Pierce: 30`
  - `EnergyDef: 258`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 950`, `MoveSpeed: 165`, `MP: 100`, `Range: 336`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`366101`, `366102`)
- **Hồi máu khi chịu đòn (`366101`)**: Tích lũy sát thương nhận vào; khi đạt `30% MaxHP` (ICD `15000ms`), kích hoạt `366103` (`3000ms`) & `366104` (`15000ms`). Trong `3000ms` có `366103`, mỗi lần chịu sát thương kỹ năng hồi `3% MaxHP`.
- **Hào quang khi hạ địch (`366102`)**: Hạ gục tank địch tự kích hoạt hào quang `366401..366404` (`5000ms`).

### Đánh thường (`366100`)
- Tầm `336px`, tốc độ `600px/s`, sát thương `1.0 * Attack` (`physical`, `basic=True`).

### Chiêu E (`366201`)
- **CD**: `6000ms`, tầm cố định `480px`, tốc độ `600px/s`, xuyên tường (`ThroughWalls: true`).
- Tại điểm cuối (`800ms`): nổ `144px` gây `1.83 * Attack` (`physical`) + làm chậm `366202` (`-50%` tốc chạy `2000ms`) + kéo về tâm `72px` (`300px/s`, `MoveType: 1`).

### Chiêu Space (`366301`)
- **CD**: `30000ms`, tầm `<=264px`, chọn tank địch.
- Kích hoạt hào quang `366401..366404` (`5000ms`), lướt `960px/s` (`MoveType: 3`) tới địch (`366302`).
- Khi chạm địch: khống chế giữ chân `3000ms` (bản thân `366806..366811`, địch `366801..366805`), chuyển `50%` sát thương nhận vào sang mục tiêu, và gây `12` nhịp mỗi `250ms` sát thương `0.2 * Attack` (`physical`, periodic). Kết thúc gắn `366901` (`1000ms`).

### Chiêu R (`366401`)
- **CD**: `10000ms`, bật hào quang `366401..366404` (`5000ms`, `+50%` tốc chạy).
- Mỗi `500ms` (`10` nhịp) gây `0.5 * Attack` (`physical`) trong `240px` quanh bản thân và hồi `2% MaxHP` nếu trúng tank địch.

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6382`, `6383`, `6384`.
- **Effects & Icons**: `blow_caocao01*`, `buff_caocao02..07*`, `bullet_caocao01..02*`, `face/caocao*`, `skill_caocao01..03*`, `skill_caocao_ss_01..03_v1`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `caocao`/`taothao`/`6382..6384`.
