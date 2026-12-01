# Minion (`TankID = 10000060`, `MinionActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/minion_actions.py` (`MinionActions`, `MinionTurret`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000060`)
  - `server_game/game/tank_skills.go` (`10000060`: `{335201, 335301, 335101, 335401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `335100` (Banana)
  - Slot `1` (Chiêu E): `335201` (Gelu Paor!) — đạn pháo đài `335211`
  - Slot `2` (Chiêu Space): `335301` (BEE DO BEE DO!)
  - Slot `10` (Chiêu R): `335401` (Súng Đóng Băng Cấp Tốc / 急速冷冻枪)
  - Bị động: `335101` (Dong~Wastel!)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2250` |
| MP | `100` |
| Attack | `234` |
| Armor | `180` |
| Pierce | `30` |
| EnergyDef | `153` |
| EnergyAtk | `107` |
| EnergyPen | `18` |
| FireRateMS | `1000` |
| MoveSpeed | `165` |
| Range | `480` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Dong~Wastel! (`335101`) & Năng lượng
- **Năng lượng:** Tối đa `100`, tự hồi `5` điểm mỗi `1000ms` (`minion_energy`).
- Khi pháo đài (`20006`) hoặc thiết bị nổ (`20007`) hết hạn hoặc bị phá hủy, rơi ra linh kiện `335101` tồn tại `5000ms` (chỉ chính Minion sở hữu mới nhặt được trong bán kính `72px`).
- Khi nhặt linh kiện (`_pickup`):
  - Hồi `10` MP.
  - Giảm `4000ms` thời gian hồi chiêu cho cả E (nạp kế tiếp), Space (`slot 2`) và R (`slot 10`).
  - Tạo khiên `335103` bằng `1.0 * Attack` (giảm dần `10%` mỗi giây trong `4` giây).

### Đánh thường: Banana (`335100`)
- Tầm bắn `480px`, thời gian sống đạn `850ms`.
- Gây `1.0 * Attack` sát thương vật lý (`school='physical'`, `basic=True`); tăng thêm `+25%` nếu mục tiêu đang chịu hiệu ứng `335311` từ Space.

### Chiêu E: Gelu Paor! (`335201` -> `NPC 20006`, đạn `335211`)
- Tiêu hao `30` MP, tích tối đa `2` lần (`e_count = 2`), thời gian nạp mỗi lần `6000ms`, giãn cách dùng `1000ms`, tầm đặt `480px` (không đặt lên tường/nước).
- Triệu hồi **Pháo đài hỏa tiễn (`NPC 20006`, `MinionTurret`)** có `60%` MaxHP của Minion, mất `5%` MaxHP mỗi giây (`335221`, tối đa `20s`).
- Mỗi `1000ms`, pháo đài bắn đạn đuổi `335211` (`480px`, `0.5 * Attack` sát thương vật lý), tích lũy dấu `335212` trên mục tiêu trong `1500ms` (`+2.5%` sát thương mỗi tầng, tối đa `40` tầng = `+100%`), và nhận `+25%` sát thương nếu mục tiêu đang chịu `335312`.

### Chiêu Space: BEE DO BEE DO! (`335301` -> `NPC 20007`)
- Hồi chiêu `25000ms`, tầm đặt `600px`.
- Đặt tín hiệu chuẩn bị `335301` & `335304`; sau `1000ms` (`minion_device_start`):
  - Nổ bán kính `240px` gây `3.98 * Attack` sát thương vật lý.
  - Đặt thiết bị cảnh báo `20007` (`335321`) tồn tại `3000ms`:
    - Kẻ địch trong `240px` chịu `335311, 335312` (+`25%` sát thương từ đòn thường & pháo đài).
    - Kẻ địch trong vành đai `240px..264px` chịu `335313, 335314` (giảm `75%` tốc chạy & tốc đánh trong `3000ms`).
    - Minion đứng trong `264px` nhận `335315` (giảm `25%` sát thương nhận vào).
- Khi hết `3000ms`, thiết bị phát nổ và rơi linh kiện `335101`.

### Chiêu R: Súng Đóng Băng Cấp Tốc (`335401`)
- Hồi chiêu `8000ms`, vận sức `600ms` (`ready=1`, đứng yên).
- Sau `600ms` (`minion_laser`), bắn tia thẳng dài `600px`, rộng `96px`:
  - Gây `1.99 * Attack` sát thương vật lý và đóng băng mục tiêu `1250ms` (`335402`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5335.json`, `c/5335-0.webp`, `c/6335.json`, `c/6335-0.webp`
- **Hiệu ứng nổ (`e/blow/`):** `blow_minions[_pf01,_pf02]`
- **Hiệu ứng Đạn (`e/bullet/`):** `bullet_minions01@12`, `bullet_minions02`, `bullet_minions_pf01@12`, `bullet_minions_pf02@12`
- **Tử vong / Face / Vật thể (`e/death/`, `e/face/`, `e/item/`):**
  - `e/death/minionspao_death`, `minionspao01_death`, `minionspao02_death`
  - `e/face/minions_pf02`
  - `e/item/si_minions[_pf02]`, `si_minions01[_pf02]`, `si_minions02[_pf02]`, `si_minions_pf_{01,02}`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/t/`):**
  - `i/b/buff_minions03[_pf02]`, `buff_minions_pf_03`
  - `i/s/skill_minions01..03_pf02`, `sklii_minions01..03`, `sklii_minions_pf01..03`
  - `l/it/`: `ds_xiaohuangren`, `gift_minions`, `minionscard`, `minionsegg`, `minions_pf01`, `minions_pf_lock10`, `upitem_minions_S`
  - `l/t/`: `minions`, `minions2`, `minions3_vn`, `minions_pf01`, `minions_pf02`
- **Âm thanh:** Chưa thấy file `.mp3` riêng mang tên `minion`/`xiaohuang` trong `server/public/godot/a/s/` (XML có tham chiếu `bullet/xiaohuangmeng_k_02.mp3`).
