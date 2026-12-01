# Dracula (`TankID = 10000057`, `DraculaActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/dracula_actions.py` (`DraculaActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000057`)
  - `server_game/game/tank_skills.go` (`10000057`: `{332201, 332301, 332101, 332401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `332100` (Siêu Âm Ba)
  - Slot `1` (Chiêu E): `332201` (Hắc Dực Biên Bức) — khi đang bay đổi thành `332221` (Hủy dạng dơi)
  - Slot `2` (Chiêu Space): `332301` (Tiên Huyết Nghi Thức)
  - Slot `10` (Chiêu R): `332401` (Huyết Sắc Khế Ước)
  - Bị động: `332101` (Huyết Sắc Khế Ước)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2425` |
| MP | `100` |
| Attack | `238` |
| Armor | `155` |
| Pierce | `24` |
| EnergyDef | `182` |
| EnergyAtk | `107` |
| EnergyPen | `18` |
| FireRateMS | `850` |
| MoveSpeed | `165` |
| Range | `408` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Huyết Sắc Khế Ước (`332101`)
- Buff khi spawn: `332101` (hút máu kỹ năng cơ bản `25%`, tăng thêm theo lượng máu đã mất: `vampire = 0.25 + (1 - hp/max_hp)`), `332102`, `332103`.
- **Hút máu & Rút máu (`_dot`):** Mỗi khi đòn đánh thường hoặc kỹ năng gây mất máu lên địch:
  - Gắn `332111` (`3000ms`) lên mục tiêu: mỗi `1000ms` mất `1%` MaxHP (sát thương chuẩn).
  - Gắn `332112` (`3000ms`) lên Dracula: mỗi `1000ms` hồi `1%` MaxHP.

### Đánh thường: Siêu Âm Ba (`332100`)
- Tầm bắn `408px`, thời gian sống đạn `700ms`.
- Gây `1.0 * Attack` sát thương vật lý (`school='physical'`, `basic=True`) và kích hoạt DOT `332111` / hồi máu `332112`.

### Chiêu E: Hắc Dực Biên Bức (`332201` -> `332221`)
- Hồi chiêu `8000ms`.
- Khi kích hoạt:
  - Gây `0.68 * Attack` sát thương vật lý (có hút máu kỹ năng) trong bán kính `120px`.
  - Hóa thân thành dơi trong `3000ms` (gắn bộ buff `332202..332210`, miễn sát thương vật lý & đạn thường, khóa kỹ năng khác, đổi nút E sang `332221` để hủy sớm sau `500ms`).
  - Mỗi `500ms` (tổng `6` đợt), tự động bắn dơi `332211` đuổi theo kẻ địch gần nhất trong `360px` gây `0.66 * Attack` sát thương vật lý.
- Khi kết thúc (tự động sau `3000ms` hoặc hủy sớm bằng `332221`):
  - Gỡ `332202..332210`, gắn `332221` (`500ms`), nổ bán kính `120px` gây `0.95 * Attack` sát thương vật lý.

### Chiêu Space: Tiên Huyết Nghi Thức (`332301`)
- Hồi chiêu `30000ms`, tầm chọn mục tiêu `264px` (không dùng được khi đang nối dây R `self.link`).
- Khóa cả Dracula (`332311`) và mục tiêu (`332313`) trong `1500ms` (ngắt nếu bị khống chế loại `35/66`, lúc đó cooldown còn `6000ms`).
- Sau `1500ms` (`dracula_swap`):
  - Hoán đổi tỉ lệ % HP giữa 2 bên; nếu mục tiêu là kẻ địch, máu của Dracula không bị giảm xuống thấp hơn hiện tại, đồng thời gây thêm `3.58 * Attack` sát thương vật lý (có hút máu kỹ năng) và kích hoạt DOT `332111`/`332112`.

### Chiêu R: Huyết Sắc Khế Ước (`332401`)
- Tầm chọn kẻ địch `360px`, nối dây liên kết tối đa `5000ms` (gắn `332401` lên mục tiêu và `332402` lên Dracula; đứt nếu khoảng cách vượt `360px`).
- Mỗi `1000ms` (5 nhịp):
  - Hút `10%` `Attack` & `Armor` của mục tiêu trong `1500ms` (`332413, 332415` cho Dracula; `332414, 332416` cho mục tiêu).
  - Gây `1.0 * Attack` sát thương vật lý (có hút máu kỹ năng) và kích hoạt DOT `332111`/`332112`.
- Khi dây kết thúc, bắt đầu tính hồi chiêu `6000ms` trên slot 10.

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5332.json`, `c/5332-0.webp`, `c/6332.json`, `c/6332-0.webp`
- **Hiệu ứng nổ (`e/blow/`):** `skill_degula02_pf02`
- **Hiệu ứng Buff (`e/buff/`):** `buff_degula01_pf02..04`, `buff_degula_e`, `buff_degula_e_pf01`
- **Hiệu ứng Đạn (`e/bullet/`):** `bianfu`, `bianfu02`, `bianfu12@8`, `bullet_degula01_pf02@4`, `bullet_degula02_pf02@8`, `degula01@8`, `degula@9`
- **Hiệu ứng Tử vong & Face:** `e/death/bianfu_death`, `e/face/bianfuxia_pf11`, `e/face/degula_pf02`
- **Hiệu ứng Liên kết (`e/link/`):** `buff_degula_r.{base,head,rope}`, `buff_degula_r_pf01.{base,head,rope}`
- **Hiệu ứng Skill Use (`e/use/`):** `skill_degula01_pf02`, `skill_degula_e`, `skill_degula_e_pf01`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/t/`):**
  - `i/b/buff_degula01_pf02`, `buff_degula02_pf02`
  - `i/s/skill_degula01_pf02..03_pf02`, `i/s4/skill_degula01_pf02..03_pf02`
  - `l/it/`: `degulacard`, `degulaegg`, `degula_pf_lock10`, `degula_syk`, `ds_degula`, `gift_degula`, `upitem_degula_{A,S}`
  - `l/t/`: `degula03..05`, `degula_pf02`
- **Âm thanh (`s/f/`):** `degula1.mp3`, `degula2.mp3`, `degula4_1.mp3`, `degula4_2.mp3`
