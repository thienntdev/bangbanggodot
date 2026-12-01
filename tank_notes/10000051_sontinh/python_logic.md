# Sơn Tinh (`TankID = 10000051`, `SonTinhActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/sontinh_actions.py` (`SonTinhActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000051`)
  - `server_game/game/tank_skills.go` (`10000051`: `{326201, 326301, 326101, 326401}`)
  - `server_game/game/skin_catalog.go` (dòng 412)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `326100` (Mâu) — khi ở dạng Sơn Thần (`active`) chuyển thành `326331` (Cự Thạch)
  - Slot `1` (Chiêu E): `326201` (Đại Địa Chi Nộ)
  - Slot `2` (Chiêu Space): `326301` (Sơn Thần Giáng Lâm) — đổi thành `326371` (Sơn Thần Giáng Lâm - dạng biến thân)
  - Slot `10` (Chiêu R): `326401` (Đại Địa Nguyền Rủa)
  - Bị động: `326101` (Thị Huyết)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2575` |
| MP | `100` |
| Attack | `257` |
| Armor | `144` |
| Pierce | `30` |
| EnergyAtk | `107` |
| EnergyDef | `159` |
| EnergyPen | `18` |
| FireRateMS | `600` |
| MoveSpeed | `155` |
| Range | `552` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Thị Huyết (`326101`)
- Buff nội tại: `326101` (Thị Huyết - kích hoạt hiệu ứng `326111`).
- Mỗi phát bắn thường trúng mục tiêu (`_hit()`):
  - Gây thêm sát thương vật lý xuyên giáp (`ignore_armor=True`, `basic=True`, có hút máu):
    $$\text{BonusDmg} = 0.03 \times (\text{target.MaxHP} - \text{target.HP})$$
  - Gắn buff `326112` (Trạng thái phản ứng Thị Huyết, `100ms`) lên mục tiêu.
  - Nếu đang ở dạng Cự Thạch (`326331`), gắn thêm buff `326332` (Cự Thạch - làm chậm `-50%` tốc chạy trong `1000ms`, hồi dần mỗi `200ms`).

### Đánh thường: Mâu (`326100`) / Cự Thạch (`326331`)
- Tốc độ đạn: `speed_multiplier = 1.5` (tăng `50%` theo mô tả bị động `326101`).
- Hút máu cơ bản: `lifesteal = 0.25` (`25%`); nếu đang trong trạng thái E (`326201` - Đại Địa Chi Nộ) thì `lifesteal = 0.50` (`50%`).
- **Dạng thường (`326100`, Mâu):**
  - Tầm bắn `580px`, thời gian sống đạn `700ms`.
  - Sát thương vật lý (`basic=True`): `1.5 * Attack`.
- **Dạng Sơn Thần (`326331`, Cự Thạch):**
  - Độ trễ chuẩn bị `100ms`, đặt vật thể hiệu ứng `326351` (Cự Thạch kích hoạt).
  - Tầm bắn `552px`, thời gian sống đạn `700ms`.
  - Sát thương vật lý (`basic=True`, `ignore_armor=True`): `1.0 * Attack`.
  - Nổ lan bán kính `120px` quanh mục tiêu trúng đạn (`1.0 * Attack`, `ignore_armor=True` và gắn `326332` - Cự Thạch làm chậm).

### Chiêu E: Đại Địa Chi Nộ (`326201`)
- Kích hoạt trạng thái cuồng nộ trong `4000ms`, gắn bộ buff `RAGE`:
  - `326201` (Đại Địa Chi Nộ - tăng `25%` tốc đánh, `4000ms`)
  - `326202` (Đại Địa Chi Nộ - tăng `25%` tốc chạy, `4000ms`)
  - `326203` (Đại Địa Chi Nộ - trạng thái cuồng nộ, `4000ms`)
  - `326204` (Đại Địa Chi Nộ - tăng `25%` hút máu đạn thường, `4000ms`)
  - `326205` (Đại Địa Chi Nộ - khóa/câm lặng nút E trong lúc hiệu lực, `4000ms`)
- Trong thời gian hiệu lực (`4000ms`):
  - Đánh thường bắn chùm 3 tia theo góc `(0, -15, +15)` độ.
  - Dùng `shared_hits` để đảm bảo mỗi mục tiêu chỉ chịu tối đa 1 lần sát thương trên mỗi loạt bắn 3 tia.
  - Hút máu tăng lên `50%` (`0.50`).
- Khi hết trạng thái (`_end_rage`, sau `4000ms`):
  - Bắt đầu tính hồi chiêu slot `1`: `8000ms` (hồi chiêu chỉ tính sau khi buff kết thúc).
  - Gắn buff `326211` (Đại Địa Chi Nộ - gỡ trạng thái câm lặng, `500ms`).

### Chiêu Space: Sơn Thần Giáng Lâm (`326301` -> `326371`)
- Thời gian chuẩn bị `100ms` (`blocked` / `_speed = 0`), tầm chọn điểm tối đa `480px` (`blink_destination`).
- **Pha 1 — Biến mất / Tụ lực (`gathering`, `0ms` -> `2600ms`):**
  - Dịch chuyển tới điểm đích hợp lệ (`<= 480px`), trở nên không thể bị chọn làm mục tiêu (`untargetable`).
  - Lưu lại lượng máu hiện tại `saved_hp` và đặt HP hiện tại về `max_hp`.
  - Tạo vật thể cảnh `326309` (Hiệu ứng Sơn Thần Giáng Lâm).
  - Gắn các buff biến thân (`FORM`):
    - `326301` (Sơn Thần Giáng Lâm - lưu trạng thái quay về, `14600ms`)
    - `326304` (Sơn Thần Giáng Lâm - ẩn thân/biến mất, `2600ms`)
    - `326305` (Sơn Thần Giáng Lâm - bất tử trong lúc tụ lực, `2600ms`)
    - `326306` (Sơn Thần Giáng Lâm - bảo vệ khi nhận sát thương chí tử, `14600ms`)
    - `326307` (Sơn Thần Giáng Lâm - thay thế chiêu Space thành `326371`, `14600ms`)
    - `326308` (Sơn Thần Giáng Lâm - câm lặng nút Space, `14600ms`)
    - `326316` (Sơn Thần Giáng Lâm - giảm `75%` hiệu ứng khống chế nhận vào, `14600ms`)
- **Mốc `+1000ms` (`son_land`):**
  - Giáng xuống gây sát thương diện rộng bán kính `168px`: `3.51 * Attack` (vật lý) và gây choáng `326312` (Sơn Thần Giáng Lâm - choáng `1000ms`).
  - Đặt vật thể cảnh `326313` (Vùng giáng lâm Sơn Thần) trong `1600ms`.
- **Mốc `+2600ms` (`son_form`) — Pha 2: Dạng Sơn Thần (`active`, kéo dài `12000ms`):**
  - Mở lại khả năng bị chọn mục tiêu, đòn đánh thường chuyển thành `326331` (Cự Thạch).
  - Gắn thêm buff:
    - `326309` (Sơn Thần Giáng Lâm - giảm `25%` tốc đánh, `14600ms`)
    - `326310` (Sơn Thần Giáng Lâm - giảm `25%` tốc chạy, `14600ms`)
    - `326316` (Sơn Thần Giáng Lâm - giảm `75%` khống chế, `14600ms`)
    - `326321` (Sơn Thần Giáng Lâm - biến hình Sơn Thần `1245`, `12000ms`)
    - `326322` (Sơn Thần Giáng Lâm - chuyển đòn đánh thường sang `326331`, `12000ms`)
- **Kết thúc dạng Sơn Thần (khi hết `12000ms` hoặc HP dạng Sơn Thần `<= 0`):**
  - Khôi phục lại `saved_hp` ban đầu (không tính chết, không thưởng mạng/kill).
  - Đặt hồi chiêu slot `2`: `30000ms`.
  - Gắn các buff kết thúc:
    - `326341` (Sơn Thần chịu sát thương chí tử kích hoạt bảo vệ, `100ms`)
    - `326343` (Đại Địa Thủ Hộ - tăng `150%` giáp vật lý & khiên năng lượng, `1000ms`)
    - `326344` (Đại Địa Thủ Hộ - trạng thái hóa đá/bảo vệ kết thúc, `1000ms`)

### Chiêu R: Đại Địa Nguyền Rủa (`326401`)
- Hồi chiêu `10000ms`, tầm thi triển tối đa `480px`.
- Đặt vật thể cảnh `326401` (Vòng nguyền rủa Đại Địa) tồn tại `1000ms`.
- **Mốc `+1000ms` (`son_curse_area`):**
  - Quét kẻ địch trong bán kính `168px`, gắn dấu ấn:
    - `326402` (Đại Địa Nguyền Rủa - làm chậm tăng dần từ `-10%`, mỗi `250ms` tăng thêm `-10%` trong `2500ms`)
    - `326403` (Đại Địa Nguyền Rủa - hiệu ứng lời nguyền `3000ms`)
    - `326404` (Gắn trạng thái phản ứng `3000ms`)
- **Mốc `+2500ms` sau khi đánh dấu (`son_petrify`, tổng `+3500ms`):**
  - Gắn buff `326411` (Đại Địa Nguyền Rủa - hóa đá/choáng `500ms` theo cấu hình `BuffTemplate_table.xml`).
- **Mốc `+3000ms` sau khi đánh dấu (`son_curse_end`, tổng `+4000ms`):**
  - Gây sát thương vật lý `2.23 * Attack` và gắn buff `326422` (Xóa trạng thái phản ứng, `450ms`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5326.json`, `c/5326.webp`
- **Hiệu ứng Buff (`e/buff/`):** `buff_shanjing_k`, `buff_shanjing_k_pf01`, `buff_shanjing_k_pf02`, `buff_shanjing_r`, `buff_shanjing_r_pf01`, `buff_shanjing_r_pf02`
- **Hiệu ứng Đạn (`e/bullet/`):** `shanjing101@3`, `shanjingshixue`, `shanjingshixue101`, `shanjingshixue201`
- **Avatar/Face (`e/face/`):** `shanjing101`, `shanjing201`
- **Hiệu ứng Remove/SceneItem (`e/remove/`):** `sceneItem_si_shanjing_r01`, `sceneItem_si_shanjing_r01_pf01`, `sceneItem_si_shanjing_r01_pf02`
- **Hiệu ứng Skill Use (`e/use/`):** `skill_shanjing_k`, `skill_shanjing_k_pf01`, `skill_shanjing_k_pf02`
- **Icon/UI/Thumbnail (`l/it/`, `l/pvh/`, `l/t/`):**
  - `l/it/ds_shanjing`, `shanjing_pf_lock10`, `shanjing_syk`, `upitem_shanjing_A`, `upitem_shanjing_S`
  - `l/pvh/g32601`, `l/pvh/g32602`
  - `l/t/shanjing03`, `shanjing04`, `shanjing05`, `shanjing101`, `shanjing201`
- **Âm thanh (`s/f/`):** `son_tinh_e_shanjing2_v3.mp3`
