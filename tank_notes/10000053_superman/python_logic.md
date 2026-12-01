# Superman (`TankID = 10000053`, `SupermanActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/superman_actions.py` (`SupermanActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000053`)
  - `server_game/game/tank_skills.go` (`10000053`: `{328201, 328301, 328101, 328401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `328100` (Nhiệt Xạ Tuyến)
  - Slot `1` (Chiêu E): `328201` (Xung Kích Phi Hành)
  - Slot `2` (Chiêu Space): `328301` (Lực Lượng Đầu Ném)
  - **Lưu ý:** Trong bản gốc Python, Superman **không có chiêu R (`slot 10`)** (`self.cooldowns.pop(10)`).
  - Bị động: `328101` (Gang Thép Chi Khu)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `4436` |
| MP | `100` |
| Attack | `224` |
| Armor | `281` |
| Pierce | `29` |
| EnergyAtk | `107` |
| EnergyDef | `281` |
| EnergyPen | `18` |
| FireRateMS | `900` |
| MoveSpeed | `155` |
| Range | `336` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Gang Thép Chi Khu (`328101`)
- Buff nội tại khi spawn: `328131` (Gang Thép Chi Khu - kích hoạt quét bán kính `408px`).
- Mỗi `1000ms` (`superman_aura`), đếm số kẻ địch (không phải NPC) còn sống trong bán kính `408px`, tối đa `5` (`count = 0..5`), gắn bộ buff tương ứng:
  - `328101..328105`: tăng `Attack` lần lượt `+3% / +6% / +9% / +12% / +15%`.
  - `328111..328115`: tăng `Armor` lần lượt `+10% / +30% / +60% / +100% / +150%`.
  - `328121..328125`: tăng `EnergyDef` lần lượt `+10% / +30% / +60% / +100% / +150%`.

### Đánh thường: Nhiệt Xạ Tuyến (`328100`)
- Tầm bắn `336px`, thời gian sống đạn `600ms`.
- Gây `1.0 * Attack` sát thương vật lý (`school='physical'`, `basic=True`).

### Chiêu E: Xung Kích Phi Hành (`328201`)
- Hồi chiêu `6000ms`.
- Lao nhanh theo hướng chỉ định tối đa `480px` với tốc độ `600` (`MoveType = 3`), gắn buff `328212` (Xung Kích Phi Hành - đánh dấu va chạm trong lúc lướt).
- Mọi kẻ địch chạm phải trên đường lướt:
  - Chịu `1.32 * Attack` sát thương vật lý.
  - Bị choáng `500ms` bởi buff `328222` (Xung Kích Phi Hành) và bị đẩy lùi `72px` theo hướng lướt (tốc độ `480`, nếu không miễn khống chế).
  - Mỗi tướng địch trúng đòn (tối đa `4` lần) tăng mức giảm sát thương nhận vào trong `4000ms` bằng buff `328231..328234` (`15% / 30% / 45% / 60%`).

### Chiêu Space: Lực Lượng Đầu Ném (`328301`)
- Hồi chiêu `20000ms`.
- Chọn kẻ địch gần nhất trong bán kính `240px` quanh Superman và ném tới điểm chỉ định (`<= 528px`).
- Gây ngay `1.05 * Attack` sát thương vật lý lên mục tiêu bị ném, đặt vật thể cảnh báo `328311` (Vùng đáp Lực Lượng Đầu Ném) tại điểm đáp và gắn buff `328303` (`1100ms`).
- Nếu mục tiêu không miễn khống chế, bị ném bay tới điểm đáp trong `900ms` (`MoveType = 4`).
- **Sau `+1000ms` (`superman_landing`):**
  - Xóa cảnh báo `328311`, gắn buff `328304` (`500ms`) và `328307` (`450ms`).
  - Nổ bán kính `120px` quanh mục tiêu bị ném: gây `2.62 * Attack` sát thương vật lý và làm choáng `1000ms` (`328306` - Sức Mạnh Siêu Nhân).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5328.json`, `c/5328-0.webp`
- **Hiệu ứng Buff (`e/buff/`):** `buff_chaorenzhili`, `buff_chaorenzhili01`, `buff_chaorenzhili101`
- **Hiệu ứng Đạn (`e/bullet/`):** `chaoren`
- **Vật thể cảnh (`e/item/`):** `si_chaorenzhili01`, `si_chaorenzhili11`, `si_chaorenzhili101`, `si_chaorenzhili201`
- **Hiệu ứng Skill Use (`e/use/`):** `chaorendiuren`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/t/`):**
  - `i/b/buff_chaorenzhili`, `buff_chaorenzhili101`
  - `i/s/skill_chaorenzhili`, `i/s4/skill_chaorenzhili`
  - `l/it/`: `chaorencard`, `chaorenegg`, `chaoren_pf_lock10`, `chaoren_pf_lock13`, `ds_chaoren`, `gift_chaoren`, `upitem_chaoren_A`
  - `l/t/chaoren03_vn`
- **Âm thanh (`s/f/`):** `chaoren2.mp3`
