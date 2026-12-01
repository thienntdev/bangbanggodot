# Quan Vũ (`TankID = 10000056`, `QuanVuActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/quanvu_actions.py` (`QuanVuActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000056`)
  - `server_game/game/tank_skills.go` (`10000056`: `{331201, 331301, 331101, 331221}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `331100` (Thanh Long Đao Khí)
  - Slot `1` (Chiêu E): `331201` (Thanh Long Ngự Đao Quyết — Phá Không Trảm) -> pha 2 `331211` (Ngự Khí Trảm)
  - Slot `2` (Chiêu Space): `331301` (Thanh Long Yển Nguyệt Trảm)
  - Slot `10` (Chiêu R): `331221` (Thanh Long Tảo Diệp Trảm)
  - Bị động: `331101` (Thanh Long Chi Hồn)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `3325` |
| MP | `100` |
| Attack | `250` |
| Armor | `260` |
| Pierce | `33` |
| EnergyDef | `230` |
| EnergyAtk | `107` |
| EnergyPen | `18` |
| FireRateMS | `1000` |
| MoveSpeed | `155` |
| Range | `336` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Thanh Long Chi Hồn (`331101`) & Buff ngưỡng máu (`331102`)
- **Tăng sát thương (`331102`):** Gây thêm `+25%` sát thương lên mục tiêu có `HP < 50% MaxHP` (`target.hp * 2 < target.max_hp`).
- **Hiệu ứng trảm sát Space (`331101`):** Chỉ kích hoạt khi chiêu Space (`331301`) trảm sát thành công mục tiêu (`victim.hp <= victim.max_hp * 0.30`):
  - Hồi `25%` lượng máu đã mất (`0.25 * (max_hp - hp)`).
  - Reset hoàn toàn hồi chiêu E (`slot 1`), nạp đầy `3` lần R (`slot 10`), và giảm hồi chiêu Space (`slot 2`) xuống còn `1500ms`.

### Đánh thường: Thanh Long Đao Khí (`331100`)
- Tầm bắn `336px`, thời gian sống đạn `600ms`.
- Gây `1.0 * Attack` sát thương vật lý (`school='physical'`, `basic=True`).

### Chiêu E: Thanh Long Ngự Đao Quyết (`331201` -> `331211`)
- Hồi chiêu `8000ms`. Chia làm 2 thức:
  - **Thức 1 — Phá Không Trảm (`331201`):**
    - Lướt xuyên vật cản tối đa `480px` tốc độ `960` (`MoveType = 3`), gắn `331202` (`1000ms` - va chạm) và `331206` (`2000ms` - bá thể miễn khống chế).
    - Chạm kẻ địch (`331203`) gây `2.0 * Attack` sát thương vật lý và trói chân `1000ms` (`331204`).
    - Mở khóa Thức 2 trong `3000ms` (`331205`, đổi slot 1 sang `331211`).
  - **Thức 2 — Ngự Khí Trảm (`331211`):**
    - Tầm chọn mục tiêu `216px`. Dịch chuyển ngay tới mục tiêu, làm choáng `1000ms` (`331211`) và gắn buff chảy máu `331212` (`900ms`, mỗi `300ms` gây `0.5 * Attack` sát thương vật lý, kèm 1 lần sát thương tức thì `0.5 * Attack`).

### Chiêu Space: Thanh Long Yển Nguyệt Trảm (`331301`)
- Hồi chiêu `25000ms`, tầm chọn mục tiêu `288px`.
- Gắn buff `331304` (tăng `60%` tốc chạy trong `2000ms`).
- Nếu HP mục tiêu `<= 30% MaxHP` (`331301`): trảm sát ngay lập tức (bỏ qua miễn sát thương thường, trừ `execute_immune`/`death_floor`).
- Nếu không trảm sát: gây `3.6 * Attack` sát thương vật lý (`331302`), đồng thời đẩy lùi mục tiêu `72px` với tốc độ `480` (`331303`).

### Chiêu R: Thanh Long Tảo Diệp Trảm (`331221`)
- Tích tối đa `3` lần (`iStackCount = 3`), thời gian nạp mỗi lần `6000ms`, giãn cách dùng `1500ms` (`R_USE_INTERVAL_MS`).
- Quét vòng tròn bán kính `240px` quanh bản thân gây `1.5 * Attack` sát thương vật lý và làm chậm `50%` trong `1500ms` (`331222`).
- Nếu gây sát thương trúng ít nhất 1 mục tiêu: giảm `1000ms` hồi chiêu slot E và nhận buff `331224` (giảm `50%` sát thương kỹ năng nhận vào trong `1500ms`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5331.json`, `c/5331-0.webp`, `c/6331.json`, `c/6331-0.webp`
- **Hiệu ứng nổ (`e/blow/`):** `guanyu_skill032_pf02`
- **Hiệu ứng Đạn (`e/bullet/`):** `guanyu`, `guanyu_bullet_pf02`, `guanyu_jin`
- **Avatar/Face (`e/face/`):** `guanyu_pf01`, `guanyu_pf02_t`
- **Hiệu ứng Skill Use (`e/use/`):** `guanyu_skill01_pf02`, `guanyu_skill022_pf02`, `guanyu_skill031_pf02`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/pvh/`, `l/t/`):**
  - `i/b/`: `guanyu_buff022_pf02`, `guanyu_buff023_pf02`
  - `i/s/`: `guanyu_skill022_pf02`, `i/s4/guanyu_skill022_pf02`
  - `l/it/`: `ds_guanyu`, `gift_guanyu`, `gift_guanyu01`, `guanyucard`, `guanyuegg`, `guanyu_pf_lock10`, `guanyu_syk`, `upitem_guanyu_A`
  - `l/pvh/g33101`
  - `l/t/`: `guanyu03`, `guanyu04`, `guanyu05`, `guanyu_pf01`, `guanyu_pf02_t`
- **Âm thanh (`s/f/`):** `guanyu1.mp3`, `guanyu2_1.mp3`, `guanyu2_2.mp3`, `guanyu2_3.mp3`, `guanyu4.mp3`
