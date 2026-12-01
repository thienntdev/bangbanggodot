# Ichigo (`TankID = 10000064`, `IchigoActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/ichigo_actions.py` (`IchigoActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000064`)
  - `server_game/game/tank_skills.go` (`10000064`: `{339201, 339301, 339101, 339401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `339100` (Trảm Nguyệt) — có cường hóa `339121` (Kiếm Áp) hoặc Bankai `339106` (Thiên Tỏa Trảm Nguyệt)
  - Slot `1` (Chiêu E): `339201` (Quỷ Ảnh Bộ)
  - Slot `2` (Chiêu Space): `339301` (Vạn Giải / Bankai) -> đổi thành `339306` (Hắc Lưu Đột Thứ)
  - Slot `10` (Chiêu R): `339401` (Nguyệt Nha Thiên Xung) -> trong Bankai đổi thành `339305` (Nguyệt Nha Tàn Nhẫn)
  - Bị động: `339101` (Trảm Phách Đao)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2450` |
| MP (Năng lượng) | `150` |
| Attack | `259` |
| Armor | `185` |
| Pierce | `55` |
| EnergyDef | `164` |
| EnergyAtk | `107` |
| EnergyPen | `18` |
| FireRateMS | `900` |
| MoveSpeed | `175` |
| Range | `408` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Trảm Phách Đao (`339101`) & Hệ thống Năng lượng
- **Năng lượng:** Tối đa `150`, hồi `5` mỗi `3000ms` (`ichigo_energy`). Buff khi spawn: `339101`, `339102`.
- **Tích tầng khi kỹ năng gây sát thương (`_hit`):** Mỗi `500ms` tối đa 1 lần, nhận `339112` (+15% công), `339113` (-15% sát thương kỹ năng nhận), `339114` (+10% xuyên giáp) trong `5000ms`, cộng dồn tối đa `5` tầng.
- **Cường hóa đòn thường (`339111` - Kiếm Áp `339121`):** Sau mỗi lần thi triển kỹ năng (E, Space, R), đòn đánh thường kế tiếp trong `3000ms` chuyển thành **Kiếm Áp (`339121`)**:
  - Quét vùng chữ nhật `408x72px`, gây `1.0 * Attack` sát thương vật lý (`basic=True`); kẻ địch ở phần cuối (`240px..408px`) chịu `1.5 * Attack` và bị hất tung `250ms` (`339122`).
  - Xóa dấu Tử Thần `339210`; nếu gây sát thương thành công sẽ hồi `1.0 * Attack` HP và `15` MP.

### Đánh thường (`339100` / `339106`)
- **Trảm Nguyệt (`339100`):** tầm `408px`, `700ms`, gây `1.0 * Attack` sát thương vật lý (`basic=True`).
- **Thiên Tỏa Trảm Nguyệt (`339106`, trong Bankai):** tầm `408px`, `500ms`, gây `1.0 * Attack` sát thương vật lý và nổ lan bán kính `96px`.

### Chiêu E: Quỷ Ảnh Bộ (`339201`)
- Tích tối đa `3` lần (`e_count = 3`), nạp mỗi lần `6000ms`, giãn cách dùng `1500ms`, tiêu `40` MP, tầm chọn mục tiêu `<= 432px`.
- Vận sức `50ms` (`ichigo_step`): dịch chuyển tới vị trí mục tiêu, gây `1.25 * Attack` sát thương vật lý, gắn dấu Tử Thần `339210` (`6000ms`, không thể dùng E tiếp lên mục tiêu đang có dấu này), gắn `339204` (-25% sát thương nhận), `339205, 339206` trong `2000ms` và kích hoạt `339111`.

### Chiêu Space: Vạn Giải (`339301`) -> Hắc Lưu Đột Thứ (`339306`)
- **Kích hoạt Vạn Giải (`339301`, `25000ms` CD):**
  - Vận sức `50ms` (`ichigo_form`): giải toàn bộ khống chế (`cleanse`), hồi `75` MP, reset hồi chiêu R, bật trạng thái Bankai trong `10000ms`:
    - `339301` (+100% tốc chạy `2000ms`), `339302` (đổi R thành `339305`), `339303` (đổi Space thành `339306`), `339308` (đổi đánh thường thành `339106`), `339309` và cường hóa `339111`.
- **Tái kích hoạt Hắc Lưu Đột Thứ (`339306`):**
  - Chọn kẻ địch đang bị hất tung (`_airborne`) trong `600px`, dịch chuyển tới và đánh vào tất cả kẻ địch trong `96px` quanh mục tiêu:
  - Ẩn thân & bất tử `1500ms` (`339336, 339346`, `339327` object), gắn `339306` lên mục tiêu, thực hiện `4` nhát chém mỗi `375ms` gây `1.5 * Attack` sát thương vật lý (hiển thị chí mạng).

### Chiêu R: Nguyệt Nha Thiên Xung (`339401`) / Nguyệt Nha Tàn Nhẫn (`339305`)
- Tiêu `30` MP, hồi chiêu `8000ms`, tầm `600px`, đạn xuyên mục tiêu (`through_walls=True`).
- Gây `1.65 * Attack` sát thương vật lý và kích hoạt `339111`:
  - `339401`: làm chậm `50%` trong `1500ms` (`339402`).
  - `339305` (dạng Bankai): hất tung `1500ms` (`339315`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5338.json`, `c/5338-0.webp`, `c/6338.json`, `c/6338-0.webp`, `c/5339.json`, `c/5339-0.webp` (lưu ý `c/6339` hiện không có `6339`, chỉ có `c/6339.json` & `c/6339-0.webp` và `e/death/pingyihuoche_death`).
- **Âm thanh / UI khác:** Chưa thấy asset mang tên `ichigo`/`yihu` riêng ngoài model `c/5339`/`c/6339` trong `server/public/godot/a/`.
