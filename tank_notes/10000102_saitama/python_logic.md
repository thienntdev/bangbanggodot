# Saitama (`10000102`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/saitama_actions.py` (272 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Vật lý (`physical`)** toàn bộ bộ kỹ năng (Đánh thường, E, Space, va tường Space, R).
> **Tài nguyên (Resource/Mana):** **Có dùng Mana (MP)** — tối đa `100 MP`, tự hồi `+10 MP / 3000ms` (`saitama_energy`), đánh thường trúng hồi `+5 MP`, và khi đang ở trạng thái **Nghiêm Túc (`serious`)** gây sát thương sẽ hồi `+10 MP` (có ICD `150ms` với đánh thường / `500ms` với kỹ năng) thay cho việc tích stack.

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Saitama (`10000102`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:100`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:100`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000102` | `10000102` | Khớp | Saitama (Kỳ Ngọc / Phồng Tôm) |
| `nExternal` | `820` | — | Khớp | Ngoại hình gốc `qiyu01` |
| `HP` | `3229` | `3229` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `228` | `228` | Khớp | |
| `Attack` (Công vật lý) | `205` | `205` | Khớp | Power gốc cho mọi chiêu `physical` |
| `Pierce` (Xuyên giáp) | `36` | `36` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `200` | `200` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `EnergyPen` (Xuyên năng lượng) | `18` | `18` | Khớp | |
| `FireRateMS` (Tốc đánh) | `900` | `900` | Khớp | `900ms` / phát |
| `MoveSpeed` (Tốc chạy) | `160` | `160` | Khớp | |
| `MP` (Năng lượng tối đa) | `100` | `100` | Khớp | Tự hồi `+10 MP / 3000ms` |
| `Range` (Tầm bắn) | `336` | `336` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:83` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `377100` | Nhất Quyền Phổ Công | `0` | `900ms` (`FireRateMS`) | Đạn tầm `336px`, life `600ms`, `1.0x physical`, trúng đích `+5 MP` |
| Passive | `377101` | Nội tại Tích Nộ / Nghiêm Túc | — | — | Tích 10 stack (`377111..377120`) kích hoạt Nghiêm Túc `3000ms` |
| Slot 1 (E) | `377201` | Nghiêm Túc Đầu Chùy | `15 MP` | `6000ms` | Gồng `100ms` -> lướt `480px` tốc `960`, đụng địch nổ `144px` (`2.25x physical`) + `377212 (Choáng 1000ms)` |
| Slot 2 (Space) | `377301` / `377311` | Nghiêm Túc Ẩu Đả | `60 MP` | `15000ms` | Tụ lực tối đa `3000ms` (bấm lại `377311` để thả sớm), nón `60°` tầm `240..600px`, `1.58*(1+fraction)x`, đẩy `360px` tốc `960`; đụng tường mất thêm `50% máu đã mất` + `377332 (Choáng 1000ms)` |
| Slot 10 (R) | `377401` | Nghiêm Túc Hiên Trác (Lật Bàn) | `25 MP` | `8000ms` | Gồng `300ms` -> nón `60°` tầm `360px`, `1.75x physical`, `377403 (Làm chậm 75% giảm dần 2000ms)`, đẩy lùi `120px` tốc `720`, trúng `N` địch thêm `max(0, N-1)` stack nội tại |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`saitama_actions.py`)

### 2.1. Tài nguyên & Nội tại chính (`377101`, `377102`, `377103`)
- **Khởi tạo (`on_spawn`):**
  - `self.mp = 100`, `self.stacks = 0`, `self.received = 0`, `self.serious = None`, `self.dash = None`, `self.ready = None`.
  - Gắn 3 buff nội tại nền: `377101 (Trigger tích stack khi mất máu)`, `377102 (Trigger tích stack khi đánh trúng)`, `377103 (Trigger hồi MP / tích stack)`.
  - Đặt timer `saitama_energy` lặp mỗi `3000ms`: hồi `+10 MP`.
- **Cơ chế tích Stack (`377111..377120`):**
  - Tối đa `10` stack; mỗi stack có thời hạn `5000ms` (`377111 (1 stack: +5% Công VL)` ... `377120 (10 stack: +50% Công VL)`). Nếu stack hiện tại đã hết hạn thì reset về `0` trước khi cộng.
  - **2 nguồn tích stack (khi chưa vào trạng thái Nghiêm Túc):**
    1. **Nhận sát thương (`on_damage`):** Cộng dồn `received += hp_loss`; mỗi khi đủ `5% MaxHP` (`step = 0.05 * max_hp`), cộng `+1` stack (có thể cộng nhiều stack nếu 1 đòn mất >= `10%`, `15%`...).
    2. **Gây sát thương (`damage`):** Khi đòn đánh thường hoặc kỹ năng gây mất máu (`lost > 0`) và hết hồi nội bộ `proc_clocks[basic]` (`150ms` cho đánh thường, `500ms` cho kỹ năng): cộng `+1` stack (hoặc `+10 MP` nếu đang trong trạng thái Nghiêm Túc).
- **Trạng thái Nghiêm Túc (`serious` — khi đạt 10 stack):**
  - Kéo dài `3000ms`, gắn bộ buff:
    - `377121 (Tăng +50% Tốc đánh / Công theo cấu hình)`
    - `377122 (Giảm cooldown / thông số Nghiêm Túc)`
    - `377123 (Miễn nhiễm khống chế CC-immune trong 3000ms)`
    - `377124 (Hiệu ứng hào quang Nghiêm Túc 3000ms)`
    - `377126 (Hồi máu định kỳ mỗi 500ms)`
    - `377127 (Trigger trạng thái Nghiêm Túc)`
    - `377128 (Trigger trạng thái Nghiêm Túc)`
  - **Hồi máu theo tick (`saitama_heal`):** Tổng cộng `6` lần mỗi `500ms` (`500, 1000, 1500, 2000, 2500, 3000ms`), mỗi lần hồi `5% * (max_hp - hp)` (5% máu đã mất).
  - Sau lần hồi thứ 6 (`3000ms`): kết thúc `serious`, reset `stacks = 0`, gỡ toàn bộ buff `377111..377129`, gắn `377141 (Hiệu ứng kết thúc Nghiêm Túc 100ms)`.

### 2.2. Đánh thường (`377100`)
- Chi phí `0 MP`, Cooldown = `FireRateMS` (`900ms`).
- Bắn đạn `377100` tầm `336px`, tốc độ `600`, gây `1.0 * attack` (`physical`).
- **Bị động kèm theo:** Trúng địch gây mất máu -> hồi `+5 MP`; đồng thời kích hoạt clock `150ms` để cộng `+1` stack nội tại (hoặc `+10 MP` nếu đang `serious`).

### 2.3. Kỹ năng E (`377201`) — Nghiêm Túc Đầu Chùy
- **Chi phí & Hồi chiêu:** `15 MP`, Cooldown `6000ms`.
- **Pha gồng (`100ms`):** Khóa di chuyển (`speed = 0`) và cấm hành động (`blocked('attack') = True`), phát hiệu ứng gồng `377201 (ready=1)`.
- **Pha lướt (`saitama_ready` tại `+100ms`):**
  - Lướt cố định `480px` (`aimed(start, dest, 480, fixed=True)`) với tốc độ `960` (`MoveType = 3`), tối đa `~500ms`.
  - Gắn `377202 (Trạng thái đang lướt E - kiểm tra va chạm)`.
  - Kiểm tra va chạm theo từng bước `20ms` (`saitama_dash`):
    - Nếu chạm phải bất kỳ địch nào (`actor_contact` với mục tiêu gần nhất): dừng lướt ngay tại vị trí an toàn trước mục tiêu (`stop_position`), gỡ `377202 (Trạng thái đang lướt E)`, phát `377211` tại điểm va chạm và gây nổ tròn bán kính `144px`:
      - Sát thương `2.25 * attack` (`physical`).
      - Gắn `377212 (Choáng 1000ms)` lên toàn bộ địch trong bán kính `144px`.
    - Nếu lướt hết quãng đường không chạm ai: kết thúc lướt, gỡ `377202 (Trạng thái đang lướt E)`.

### 2.4. Kỹ năng Space (`377301` / `377311`) — Nghiêm Túc Ẩu Đả
- **Chi phí & Hồi chiêu:** `60 MP`, Cooldown `15000ms`.
- **Pha tụ lực (tối đa `3000ms`):**
  - Đứng yên (`speed = 0`), có thể bấm Space lần 2 bất cứ lúc nào để thả sớm (`377311`).
  - Miễn nhiễm khống chế (`cc_immune = True`) và **không bị ngắt khi còn sống** (`interrupt` bỏ qua nếu `alive and ready.slot == 2`).
  - Gắn bộ `CHARGE_BUFFS`:
    - `377321 (Miễn nhiễm khống chế khi tụ lực Space)`
    - `377322 (Hiệu ứng hình ảnh tụ lực Space)`
    - `377323 (Đổi nút Space Slot 2 sang 377311 để thả sớm)`
    - `377324 (Khóa di chuyển và đánh thường khi tụ lực)`
    - `377325 (Giảm 50% sát thương nhận vào khi tụ lực Space)`
- **Pha tung đòn (`_release` khi bấm thả hoặc hết `3000ms`):**
  - `fraction = min(1.0, max(0.0, elapsed / 3000.0))`
  - Gỡ toàn bộ `CHARGE_BUFFS`, trả nút Space về `377301`, gửi `1583 (SkillStop 377301)`.
  - Quét hình nón `60°` phía trước với bán kính `240 + 360 * fraction` (`240px` đến `600px`).
  - Sát thương: `1.58 * (1 + fraction) * attack` (`physical`, từ `1.58x` đến `3.16x`).
  - **Đẩy lùi & Đập tường (`_push` + `saitama_wall`):**
    - Địch không miễn CC bị ngắt chiêu (`interrupt`) và đẩy lùi `360px` theo hướng đấm với tốc độ `960` (`MoveType = 1`).
    - Gắn `377303 (Đánh dấu mục tiêu đang bị đẩy lùi bởi Space)`.
    - Nếu đường đẩy chạm tường (hoặc nước cản): dừng tại mép tường (`wall_contact`) và đánh dấu `wall = True`. Khi kết thúc đẩy (`saitama_wall`): gỡ `377303 (Đánh dấu bị đẩy)`, nếu `wall == True` gây thêm **sát thương đập tường = `50%` máu đã mất của mục tiêu (`0.5 * (target.max_hp - target.hp)`)** và gắn `377332 (Choáng 1000ms)`.

### 2.5. Kỹ năng R (`377401`) — Nghiêm Túc Hiên Trác (Lật Bàn)
- **Chi phí & Hồi chiêu:** `25 MP`, Cooldown `8000ms`.
- **Pha gồng (`300ms`):** Khóa di chuyển (`speed = 0`), phát `377401 (ready=1)`. Nếu bị CC (trói/choáng/câm lặng) làm gián đoạn trong `300ms` gồng -> ngắt chiêu (`1583`).
- **Pha quét (`saitama_ready` tại `+300ms`):**
  - Quét hình nón `60°` phía trước, bán kính `360px`.
  - Sát thương `1.75 * attack` (`physical`).
  - Gắn `377403 (Làm chậm 75% giảm dần trong 2000ms)` lên địch trúng chiêu.
  - Đẩy lùi địch (không miễn CC) `120px` theo hướng R với tốc độ `720` (`MoveType = 1`).
  - **Bị động ẩn của R:** Đếm số mục tiêu bị gây mất máu (`count`); nếu trúng nhiều hơn 1 mục tiêu, cộng thêm `max(0, count - 1)` stack nội tại (ngoài 1 stack từ `damage()`).

---

## 3. Các Trường hợp Biên & Ràng buộc Bắt buộc khi Port sang Go
1. **Giảm 50% sát thương khi tụ lực Space (`377325`):** Phải set `DamageReducePct: 0.5, DamageReduceMS: 3000` khi bắt đầu Space và clear (hoặc để `0`) khi thả sớm/chết.
2. **Đập tường Space (`saitama_wall`):** Phải kiểm tra đích đẩy `360px` có bị `MoveWalls` (`ClipTankMotion`) cắt ngắn hơn `360px` hay không; nếu bị cắt do tường -> lúc kết thúc đẩy gây `0.5 * (target.MaxHP - target.HP)` và gắn `377332 (Choáng 1000ms)`.
3. **Space không bị CC ngắt:** Trong `OnTakeDamage` / CC, Space chỉ bị hủy khi **chết (`isKill == true`)**, không bị ngắt bởi choáng thường nhờ `377321 (Miễn nhiễm khống chế)`. Ngược lại, gồng E (`100ms`) và gồng R (`300ms`) có thể bị hủy khi chết hoặc bị CC.
4. **Dọn dẹp khi chết:** Hủy mọi `ready` (gửi `1583 SkillStops`), hủy `dash`, gỡ `CHARGE_BUFFS`, trả Slot 2 về `377301`, reset `serious`, `stacks`, `received`.
