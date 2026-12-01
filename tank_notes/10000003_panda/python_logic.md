# Panda / Po (`10000003`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/panda_actions.py` (227 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Vật lý (`physical`)** toàn bộ bộ kỹ năng (Đánh thường, E, Space, Phản đòn Space, R).
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`301201`), Space (`301301`), R (`301401`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:24` đặt `MP: 100` mặc định, nhưng không có chiêu nào tiêu hao MP).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Panda (`10000003`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:24`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:24`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000003` | `10000003` | Khớp | Gấu Trúc Po (Panda) |
| `nExternal` | `113` | — | Khớp | Ngoại hình gốc |
| `HP` | `4300` | `4300` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `258` | `258` | Khớp | |
| `Attack` (Công vật lý) | `246` | `246` | Khớp | Power gốc cho mọi chiêu `physical` |
| `Pierce` (Xuyên giáp) | `27` | `27` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `335` | `335` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `EnergyPen` (Xuyên năng lượng) | `18` | `18` | Khớp | |
| `FireRateMS` (Tốc đánh) | `900` | `900` | Khớp | `900ms` / phát |
| `MoveSpeed` (Tốc chạy) | `150` | `150` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `336` | `336` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:7` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `301100` | Trúc Tử | `0` | `900ms` (`FireRateMS`) | Đạn tầm `336px`, life `600ms`, tốc `600`, `1.0x physical`, trúng đích hồi `1% MaxHP` |
| Passive | `301101` | Nguyên Thang Diện Điều | — | — | Đánh thường trúng địch hồi `1% MaxHP` |
| Slot 1 (E) | `301201` | Tâm Tĩnh Như Thủy | `0` | `8000ms` | Dùng được cả khi bị CC (`iUseInStun=1`). Gồng `100ms` -> giải CC, khiên `301201 (15% MaxHP 4s)`, kéo địch `192px` về `72px` + `301204 (Choáng 500ms)` + `1.57x physical` |
| Slot 2 (Space) | `301301` | Mê Tung Đại Hiệp | `0` | `20000ms` | Chọn mục tiêu trong `336px`, gồng `100ms` -> dịch chuyển tới mục tiêu gây `2.33x` + `100%` hút máu + `301302 (Chậm 50% 2s)`. Bật aura `5s` (`20` nhịp x `250ms` `192px`, `0.25x` + `100%` hút máu + `301312 (Chậm 25% max 8 tầng)`). Bị đánh `energy` bắn đạn `301331` phản `0.5 * attacker_ap` (`physical`, `100%` hút máu) |
| Slot 10 (R) | `301401` | Dã Tính Phiên Cổn | `0` | `6000ms` | Lăn `336px` tốc `720` (`MoveType=4`), đụng địch gây `1.71x physical` + `301411 (Choáng 1000ms)` + `301412 (Làm chậm 50% giảm dần 2000ms)` |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`panda_actions.py`)

### 2.1. Nội tại (`301101`) & Đánh thường (`301100`)
- Bắn đạn `301100` tầm `336px`, tốc `600`, `1.0 * attack` (`physical`).
- **Nội tại (`on_bullet_hit`):** Mỗi lần đạn `301100` trúng địch, Panda hồi ngay `1% MaxHP` (`restore_hp(0.01 * max_hp)`).

### 2.2. Kỹ năng E (`301201`) — Tâm Tĩnh Như Thủy
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `8000ms`, `iReadyTime = 100ms`.
- **Đặc biệt (`iUseInStun = 1`):** Có thể kích hoạt E **ngay cả khi đang bị khống chế cứng** (Choáng/Trói/Câm lặng) và không bị CC ngắt pha gồng `100ms` (chỉ hủy nếu chết).
- **Hiệu ứng sau `100ms` (`prepared`):**
  - Giải toàn bộ debuff/CC trên bản thân (`_cleanse`: xóa mọi buff có `iAspect == -1` hoặc `EffectType` `30/36`).
  - Cấp **Khiên `301201 (Khiên hấp thụ 15% MaxHP trong 4000ms)`**.
  - Quét địch trong bán kính `192px` theo thứ tự chuẩn `301203 -> 301204 -> 301205`:
    1. Kéo địch (không miễn CC và cách > `72px`) lại gần đến khoảng cách `72px` quanh Panda (cắt va chạm tường).
    2. Gắn `301204 (Choáng 500ms)`.
    3. Gây `1.57 * attack` (`physical`).

### 2.3. Kỹ năng Space (`301301`) — Mê Tung Đại Hiệp
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `20000ms`, tầm chọn mục tiêu `336px`, `iReadyTime = 100ms`.
- **Pha lao tới (`prepared` tại `+100ms`):**
  - Kiểm tra mục tiêu còn sống và trong tầm `336px` (nếu không còn hợp lệ -> hủy và vào CD `20s`, gửi `1583`).
  - Dịch chuyển tức thời (`MoveType = 5`) tới vị trí mục tiêu.
  - Gây `2.33 * attack` (`physical`) với **100% hút máu (`lifesteal = 1.0`)**, gắn `301302 (Làm chậm 50% 2000ms)`.
- **Pha Aura di động (`5000ms`):**
  - Gắn `301303 (Aura sát thương 5000ms)`, `301305 (Kích hoạt phản đòn phép 5000ms)`, `301306 (Khóa tái kích hoạt Space 5000ms)`.
  - Mỗi `250ms` (`20` nhịp, `aura_tick`): gây `0.25 * attack` (`physical`) + **100% hút máu (`lifesteal = 1.0`)** trong bán kính `192px` quanh Panda, và gắn `301312 (Làm chậm 25%, cộng dồn tối đa 8 tầng, mỗi lần `300ms`)`.
  - **Bị động phản đòn (`on_damage` với `school == 'energy'`):** Khi còn aura Space và bị sát thương năng lượng (`energy`) chưa phản đòn, bắn đạn truy đuổi `301331` tới người đánh gây `0.5 * attacker_ap` (`physical`, **100% hút máu**).

### 2.4. Kỹ năng R (`301401`) — Dã Tính Phiên Cổn
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `6000ms`.
- **Cơ chế lăn (`MoveType = 4`):**
  - Lăn thẳng `336px` theo hướng chỉ định với tốc độ `720` (cắt va chạm tường `wall_contact`).
  - Gắn `301403 (Trạng thái đang lăn R 1000ms)` (gỡ ngay khi lăn xong).
  - Trong lúc lăn (`roll_tick` mỗi `20ms`), mỗi địch chạm phải (tối đa 1 lần mỗi địch trong 1 lần lăn):
    - Gắn `301411 (Choáng 1000ms)` và `301412 (Làm chậm 50% giảm dần trong 2000ms)`.
    - Gây `1.71 * attack` (`physical`).
