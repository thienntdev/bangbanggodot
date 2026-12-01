# Kakashi (`TankID = 10000055`, `KakashiActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/kakashi_actions.py` (`KakashiActions`, `KakashiWood`) & `kakashi_borrowing.py` (`BorrowedKits`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000055`)
  - `server_game/game/tank_skills.go` (`10000055`: `{330201, 330301, 330101, 330401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `330100` (Thập Tự Phi Tiêu) — khi có buff `330111` (Thần Uy) đổi thành `330141` (Lôi Độn)
  - Slot `1` (Chiêu E): `330201` (Bí Nhẫn Đồng Thuật)
  - Slot `2` (Chiêu Space): `330301` (Thần Uy Không Gian) — khi đang mở đổi thành `330311`
  - Slot `10` (Chiêu R): `330401` (Lôi Thiết Chi Nhẫn)
  - Bị động: `330101` (Thế Thân Thuật)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2225` |
| MP (Chakra) | `150` |
| Attack | `252` |
| Armor | `147` |
| Pierce | `49` |
| EnergyAtk | `252` |
| EnergyDef | `165` |
| EnergyPen | `49` |
| FireRateMS | `1000` |
| MoveSpeed | `170` |
| Range | `408` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Thế Thân Thuật (`330101`) & Hệ thống Chakra
- **Chakra:** Tối đa `150`, tự hồi `5` điểm mỗi `1000ms` (`kakashi_regen`).
- Buff nội tại khi spawn: `330101` (cường hóa đánh thường sau chiêu), `330102` (tích ấn khi kỹ năng trúng địch), `330103` (Thế Thân khi nhận sát thương chí tử).
- **Tích ấn Thần Uy (`330122`):** Kỹ năng trúng tướng địch hồi `10` Chakra và tăng `10%` sát thương trong `5000ms`, cộng dồn tối đa `5` tầng (`+50%`).
- **Thế Thân khi chí tử:** Khi nhận sát thương khiến HP về `0` (hồi nội tại `30000ms`), giữ lại `1 HP`, giải khống chế (`cleanse`), ẩn thân `2500ms` (`330131`), bất tử `500ms` đầu (`330132`), tăng `50%` tốc chạy (`330133`), xuyên vật thể `1000ms` (`330135`) và để lại khúc gỗ `NPC 20003` (`KakashiWood`) tồn tại `2500ms`.

### Đánh thường: Thập Tự Phi Tiêu (`330100`) / Lôi Độn (`330141`)
- **Dạng thường (`330100`):** Tầm bắn `408px`, thời gian sống đạn `700ms`, gây `1.0 * EnergyAtk` sát thương năng lượng (`basic=True`).
- **Dạng cường hóa (`330141`, Lôi Độn):** Kích hoạt qua buff `330111` (`2500ms`) mỗi khi dùng kỹ năng E, Space hoặc R:
  - Đặt cảnh báo `330151` (`450ms`), sau `50ms` dịch chuyển tới điểm chỉ định (`<= 300px`), ẩn thân `500ms` (`330143`), đặt `330142` (`700ms`) tại điểm xuất phát và `330144` (`500ms`) tại điểm đến.
  - Sau `500ms` (`kakashi_thunder`): hiện hình và giáng sét bán kính `120px` gây `1.0 * EnergyAtk` sát thương chuẩn (`school='true'`, `basic=True`) + làm tê liệt `250ms` (`330145`).

### Chiêu E: Bí Nhẫn Đồng Thuật (`330201`)
- Tiêu hao `10` Chakra, hồi chiêu `10000ms`, tầm chọn `960px`.
- Sao chép kỹ năng E của tank địch chỉ định (gắn `330202` lên mục tiêu `1000ms`) và kích hoạt cường hóa Lôi Độn (`330111`).

### Chiêu Space: Thần Uy Không Gian (`330301` -> `330311`)
- Tiêu hao `75` Chakra, hồi chiêu `30000ms`.
- Vận sức `50ms`, đặt `330301` (`250ms`), sau `250ms` mở **Thần Uy Không Gian** tồn tại `3000ms` (`330302, 330303`), gắn `330307` (đổi Space thành `330311` để đóng sớm) và `330308`.
- Trong `3000ms` (bán kính `192px`):
  - Mọi mục tiêu trong vùng chịu `330304` (bất động/không thể tấn công) và `330305` (giảm `99%` sát thương nhận vào).
  - Mỗi `1000ms` (3 lần), nếu Kakashi đứng trong vùng sẽ hồi `0.75 * EnergyAtk` HP.
- Khi hết `3000ms` tự nhiên (không bị đóng sớm bằng `330311` hoặc chết): nổ bán kính `192px` gây `3.39 * EnergyAtk` sát thương năng lượng.

### Chiêu R: Lôi Thiết Chi Nhẫn (`330401`)
- Tiêu hao `25` Chakra, hồi chiêu `8000ms`.
- Gắn `330402` (`1000ms`), `330403` (`2000ms` — nếu chịu sát thương kỹ năng trong `2000ms` sẽ tự kích hoạt Thế Thân) và cường hóa `330111` (`2500ms`).
- Lướt tối đa `480px` tốc độ `720` (`MoveType = 3`); khi chạm kẻ địch đầu tiên sẽ dừng lại và nổ `330411` bán kính `144px`:
  - Gây `1.75 * EnergyAtk` sát thương năng lượng, làm chậm `50%` trong `2000ms` (`330412`) và đẩy lùi `72px` (tốc độ `480`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5330.json`, `c/5330-0.webp`
- **Hiệu ứng Đạn (`e/bullet/`):** `kakaxi011@4`, `kakaxi@9`
- **Avatar/Face (`e/face/`):** `kakaxi12`
- **Icon/UI/Thumbnail (`l/it/`, `l/t/`):**
  - `l/it/`: `ds_kakaxi`, `gift_kakaxi`, `kakaxi`, `kakaxiegg`, `kakaxi_pf_lock10`, `upitem_kakaxi_A`, `upitem_kakaxi_S`
  - `l/t/`: `kakaxi03`, `kakaxi04`, `kakaxi05`, `kakaxi12`
- **Âm thanh (`s/f/`):** `kakaxi2.mp3`, `kakaxi4.mp3`
