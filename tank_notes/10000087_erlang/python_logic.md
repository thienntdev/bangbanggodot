# Dương Tiễn (`10000087` — `ErlangActions`) — Logic Python & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000087`
- **Python class**: `ErlangActions` ([erlang_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/erlang_actions.py))
- **Slots**: `{0: 361100, 1: 361201, 2: 361301, 10: 361401}`
- **Chỉ số Go (`tank_stats.go:85`)**:
  - `HP: 3300`, `Armor: 230`, `Attack: 214`, `Pierce: 33`
  - `EnergyDef: 200`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 850`, `MoveSpeed: 160`, `MP: 100`, `Range: 336`

## 2. Chi tiết Bị động & Kỹ năng

### Bị động (`361101`, `361102`)
- Mọi đòn đánh/kỹ năng trúng địch (`_hit`): gắn `361111` (`-30%` giáp) + `361112` (`-30%` kháng phép) `2000ms` lên địch; bản thân nhận `361113` (`+30%` tốc chạy) + `361114` (`+30%` giáp) `2000ms`.
- Nếu mục tiêu mang dấu ấn `361403` từ R: gây thêm `0.45 * Attack` vật lý, gắn `361901` (`1000ms`), hồi `1.5% MaxHP`, và giảm `10%` hồi chiêu còn lại của E.

### Đánh thường (`361100`)
- Tầm `336px`, tốc độ `600px/s`, sát thương `1.0 * Attack` (`physical`, `basic=True`).

### Chiêu E (`361201` → E2 `361801`)
- **E1 (`361201`, CD `8000ms`)**: Phóng Hao Thiên Khuyển `361501` (`720px`, `1000px/s`, `1.12 * Attack`, xuyên tường & xuyên mục tiêu) + nhận `361201` (`2000ms`, đổi slot 1 sang `361801`).
- **E2 (`361801`)**: Trong lúc khuyển đang bay (`<=720ms`), windup `50ms` → dịch chuyển tới vị trí khuyển, nổ `192px` gây `2.29 * Attack` + tự buff `361803` (`375ms`).

### Chiêu Space (`361301` → `361601` → `361701`)
- **CD**: `15000ms` (từ pha 1), 3 pha trong `5000ms`, khoảng trễ giữa các pha `500ms`.
- **Pha 1 (`361301`) & Pha 2 (`361601`)**: Windup `100ms` → chém hình nón `192px`, `180°` gây `2.0 * Attack` + hồi `15%` máu đã mất + làm chậm `361305` (`1500ms`).
- **Pha 3 (`361701`)**: Bắn 3 kiếm khí `-15°/0°/+15°` tầm `600px`, `750px/s`, xuyên tường & xuyên mục tiêu (`2.0 * Attack`, giảm 25% mỗi lần trúng thêm + hồi `15%` máu đã mất).

### Chiêu R (`361401`)
- **CD**: `6000ms`, vòng `192px` quanh bản thân: gây `1.36 * Attack`, hất tung `361402` (`1000ms`) + dấu ấn `361403` (`5000ms`), tự buff `361404`/`361405` (`5000ms`). Sau `1000ms` gắn làm chậm `361406` (`2000ms`).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis / Skin (`c/`)**: `6370`, `6371`, `6372`.
- **Effects (`e/`)**: `buff_yangjian03*`, `buff_yangjian_e02*`, `bullet_yangjian02..04*`, `face/yangjian*`, `use/skill_yangjian01..03*`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng mang tên `yangjian`/`erlang`/`6370..6372`.
