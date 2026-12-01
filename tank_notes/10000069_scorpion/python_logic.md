# Bò Cạp Độc (`TankID = 10000069`, `ScorpionActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/scorpion_actions.py` (`ScorpionActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000069`)
  - `server_game/game/tank_skills.go` (`10000069`: `{343201, 343301, 343101, 343401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `343100` (Độc Châm) — khi đang bật E đổi thành `343211` (Ô Nhiễm Chí Mạng)
  - Slot `1` (Chiêu E): `343201` (Ô Nhiễm Chí Mạng)
  - Slot `2` (Chiêu Space): `343301` (Bộc Phá Độc Tố)
  - Slot `10` (Chiêu R): `343401` (Phun Độc)
  - Bị động: `343101` (Độc Tố Xâm Nhập)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2650` |
| MP | `100` |
| Attack | `107` |
| Armor | `164` |
| Pierce | `18` |
| EnergyDef | `140` |
| EnergyAtk | `256` |
| EnergyPen | `29` |
| FireRateMS | `1000` |
| MoveSpeed | `165` |
| Range | `480` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Độc Tố Xâm Nhập (`343101`)
- Buff khi spawn: `343101`, `343102`.
- Đòn đánh thường (`343100` / `343211`) và chiêu R (`343401`) trúng kẻ địch đều tích `1` tầng độc (tối đa `10` tầng, kéo dài `5000ms` tính từ lần trúng mới nhất, dùng bộ buff `343111..343120`).
- Mỗi `1000ms`, mục tiêu chịu sát thương năng lượng theo số tầng độc `DOT = (0.10, 0.13, 0.16, 0.20, 0.24, 0.31, 0.38, 0.48, 0.60, 0.75) * EnergyAtk`, đồng thời Bò Cạp Độc được hồi máu `50%` lượng sát thương độc gây ra.

### Đánh thường (`343100` / `343211`)
- **Dạng thường (`343100`, Độc Châm):** tầm `510px`, `850ms`, gây `1.0 * EnergyAtk` sát thương năng lượng (`basic=True`) và tích `1` tầng độc.
- **Dạng cường hóa E (`343211`, Ô Nhiễm Chí Mạng):** tầm `630px`, `850ms`, đạn bay xuyên mục tiêu và xuyên tường, gây `1.0 * EnergyAtk` sát thương năng lượng (`basic=True`) và tích `1` tầng độc lên mọi mục tiêu trúng đạn.

### Chiêu E: Ô Nhiễm Chí Mạng (`343201`)
- Hồi chiêu `6000ms`.
- Kích hoạt trong `3000ms`:
  - `343201`: chuyển đòn đánh thường thành `343211` (xuyên mục tiêu, tăng tầm & tốc độ đạn).
  - `343202`: tăng `200%` tốc độ đánh.
  - `343203`: tăng `50%` tốc độ di chuyển.

### Chiêu Space: Bộc Phá Độc Tố (`343301`)
- Tích tối đa `2` lần (`space_count = 2`), thời gian nạp mỗi lần `15000ms`, giãn cách dùng `5000ms`.
- Quét toàn bộ kẻ địch trong bán kính `600px`:
  - Gây `2.37 * EnergyAtk` sát thương năng lượng (`50%` hút máu) và gắn `343302, 343304` (giảm `25%` sát thương mục tiêu gây ra trong `3000ms`), `343305`.
  - Tiêu thụ toàn bộ tầng độc hiện có trên từng mục tiêu và kích nổ bán kính `120px`:
    - Sát thương nổ: `(1.0 + 0.5 * ((stacks - 1) // 3)) * EnergyAtk` (`25%` hút máu).
    - Nếu mục tiêu đạt đủ `10` tầng độc khi kích nổ: gắn tê liệt `343321, 343322` (cấm di chuyển & đánh thường trong `2000ms`).

### Chiêu R: Phun Độc (`343401`)
- Hồi chiêu `8000ms`.
- Phun liên tục `5` đợt (tại `0, 300, 600, 900, 1200ms`) theo hình nón phía trước (bán kính `480px`, góc `±15°`):
  - Mỗi đợt gây `0.58 * EnergyAtk` sát thương năng lượng và tích `1` tầng độc (`343111..343120`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/6344.json`, `c/6344-0.webp`
- **Hiệu ứng Đạn (`e/bullet/`):** `bullet_duxie01[_pf01]`, `bullet_duxie02@8[_pf01]`, `bullet_duxie11@4`, `bullet_duxie12@8`, `xiezi`
- **Face / Skill Use (`e/face/`, `e/use/`):**
  - `e/face/duxie_pf01`, `duxie_pf11`
  - `e/use/skill_duxie01[_pf01]`, `skill_duxie02[_pf01]`, `skill_duxie11`, `skill_duxie12`
- **Icon/UI/Thumbnail (`i/s/`, `l/it/`, `l/t/`):**
  - `i/s/scorpion_ss_{e,r,space}`, `skill_duxie01..03[_pf01]` (và `i/s4/`)
  - `l/it/`: `ds_duxie`, `duxieegg`, `duxie_pf01`, `duxie_pf_lock10`, `gift_duxie`, `upitem_duxie_A`
  - `l/t/`: `duxie03..05`, `duxie_pf01`, `duxie_pf11`
- **Âm thanh (`s/f/`):** `duxienvwang_k.mp3`, `duxienvwang_p_01.mp3`, `duxienvwang_p_02.mp3`, `duxienvwang_r.mp3`
