# Bí Ngô Vương (`TankID = 10000052`, `PumpkinActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/pumpkin_actions.py` (`PumpkinActions`, `PumpkinGhost`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000052`)
  - `server_game/game/tank_skills.go` (`10000052`: `{327201, 327301, 327101, 327401}`)
  - `server_game/game/skin_catalog.go`
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `327100` (Đầu Bí Ngô)
  - Slot `1` (Chiêu E): `327201` (Quỷ Hỏa Bí Ngô)
  - Slot `2` (Chiêu Space): `327301` (U Linh Chi Vương)
  - Slot `10` (Chiêu R): `327401` (U Linh Đại Quân)
  - Bị động: `327101` (Tà Linh Nhập Thể)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2400` |
| MP | `100` |
| Attack | `107` |
| Armor | `155` |
| Pierce | `18` |
| EnergyAtk | `263` |
| EnergyDef | `180` |
| EnergyPen | `29` |
| FireRateMS | `950` |
| MoveSpeed | `160` |
| Range | `480` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Tà Linh Nhập Thể (`327101`)
- Buff khi spawn: `327102` (Tà Linh Nhập Thể - kích hoạt `327101`).
- Khi có kẻ địch chết (`on_target_death`), chỉ 1 Bí Ngô Vương có `id` nhỏ nhất cùng phe đang sống được phép triệu hồi **Hồn Bí Ngô (`NPC 20001`, `PumpkinGhost`)** tại vị trí tử vong:
  - HP của Hồn Bí Ngô bằng `50%` `MaxHP` của Bí Ngô Vương (`iSpeed=150`, `iFireInterv=1500`, `nFireRange=96`).
  - Tự động đuổi theo và đánh cận chiến (`327112` - Cận chiến) gây `0.5 * EnergyAtk` sát thương năng lượng + gắn buff làm chậm cộng dồn `327113` (Tà Linh Nhập Thể - giảm `25%` tốc chạy, cộng dồn tối đa 5 lần mỗi lần `-5%`, `1500ms`).
  - Mỗi giây mất `12.5%` MaxHP (`327122` - Tà Linh Nhập Thể). Khi chết/tan biến, tự nổ `327121` (Tự bạo khi chết) trong bán kính `168px` gây `1.5 * EnergyAtk` sát thương năng lượng.

### Đánh thường: Đầu Bí Ngô (`327100`)
- Tầm bắn `480px`, thời gian sống đạn `850ms`.
- Gây `1.0 * EnergyAtk` sát thương năng lượng (`school='energy'`, `basic=True`).

### Chiêu E: Quỷ Hỏa Bí Ngô (`327201`)
- Tích trữ tối đa `2` lần (`e_count = 2`), thời gian nạp mỗi lần `8000ms`, khoảng cách giữa 2 lần dùng `4000ms`.
- Ném quả bí ngô tới điểm chỉ định (`<= 480px`, `through_walls=True`), đặt vật thể bẫy `327201` (Quỷ Hỏa Bí Ngô) tồn tại `45000ms`.
- **Khi đồng minh chạm bẫy (bán kính `96px`):**
  - Hồi `1.27 * EnergyAtk` HP và gắn buff `327222` (Quỷ Hỏa Bí Ngô - bất tử `1000ms`).
- **Khi kẻ địch chạm bẫy (bán kính `96px`):**
  - Gây `2.15 * EnergyAtk` sát thương năng lượng và đẩy lùi `240px` (tốc độ `480`, gắn buff `327214` - Đánh dấu va chạm).
  - Nếu trong quá trình đẩy lùi đâm vào tường hoặc xe khác: dừng lại và gây choáng `500ms` (`327231` / `327232` - Choáng do va chạm).

### Chiêu Space: U Linh Chi Vương (`327301`)
- Hồi chiêu `30000ms`, thời gian tụ lực `500ms` (`ready=1`, đứng yên, bị ngắt nếu dính choáng/câm lặng/tàng hình `30/35/66`).
- Sau `500ms`: phóng U Linh Chi Vương `327301` bay thẳng tối đa `960px` (`5000ms`, `through_walls=True`).
- Khi chạm địch hoặc tới cuối tầm bay:
  - Nổ bán kính `192px`: sát thương năng lượng tỉ lệ theo khoảng cách bay:
    $$\text{Dmg} = \text{EnergyAtk} \times \left(1.11 + 6.66 \times \frac{\min(960, \text{distance})}{960}\right)$$
    (tối thiểu `1.11x`, tối đa `7.77x EnergyAtk`).
  - Gây choáng `1500ms` với buff `327302` (U Linh Chi Vương).
  - Đặt cổng truyền tống `327303` (Cổng U Linh) tồn tại và sinh ra lần lượt `6` Hồn Bí Ngô (`NPC 20001`) mỗi `1000ms`.

### Chiêu R: U Linh Đại Quân (`327401`)
- Bật trạng thái duy trì `5000ms` với `327401` (U Linh Đại Quân - triệu hồi liên tục) và `327402` (U Linh Đại Quân - khóa nút R).
- Mỗi `500ms` (tổng `10` đợt), tìm kẻ địch gần nhất trong bán kính `600px` và phóng đạn truy đuổi `327411` (U Linh Đại Quân - `through_walls=True`):
  - Gây `0.65 * EnergyAtk` sát thương năng lượng.
  - Khi trúng mục tiêu, hồi cho Bí Ngô Vương `5%` lượng máu đã mất: `0.05 * (MaxHP - HP)`.
- Khi kết thúc 10 đợt (hoặc bị gián đoạn khi chết): gỡ `327401, 327402` và bắt đầu cooldown `10000ms`.

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5327.json`, `c/5327-0.webp`
- **Hiệu ứng nổ (`e/blow/`):** `blow_nangua_k`, `blow_nangua_pf01_k`
- **Hiệu ứng Buff (`e/buff/`):** `guihuonangua02`
- **Hiệu ứng Đạn (`e/bullet/`):** `bullet_nanguache_k@5`, `bullet_nanguache_pf01_k@5`, `guihuonangua@9`, `guihuonangua_pf02@9`, `nanguatou@5`, `nanguatou_pf02@5`
- **Avatar/Face (`e/face/`):** `nangua_pf02`
- **Vật thể cảnh (`e/item/`, `e/remove/`):**
  - `e/item/`: `si_guihuonangua01`, `si_guihuonangua01_pf02`, `si_nanguache_k`, `si_nanguache_pf01_k`
  - `e/remove/`: `sceneItem_si_guihuonangua02`, `sceneItem_si_guihuonangua02_pf02`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/t/`):**
  - `i/b/buff_guihuonangua`, `buff_guihuonangua_pf02`
  - `i/s/skill_guihuonangua`, `i/s4/skill_guihuonangua`
  - `l/it/`: `ds_nanguache`, `egg_helper_nanguatou`, `gift_nanguache`, `nanguacard`, `nanguacheegg`, `nangua_pf_lock10`, `nangua_syk`, `upitem_nanguache_A`
  - `l/t/`: `nangua_pf01`, `nangua_pf02`, `nangua_pf06`, `nangua_pf10`
- **Âm thanh:** Chưa thấy file `.mp3` riêng mang tên `nangua`/`pumpkin`/`youling` trong `server/public/godot/a/s/` (XML có tham chiếu `bullet/nangua2_3.mp3`).
