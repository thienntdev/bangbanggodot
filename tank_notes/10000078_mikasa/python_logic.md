# Đặc tả Logic Python: Mikasa (`10000078`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000078`
- **Tên:** Mikasa (`三笠` / `sanli`)
- **Python class:** `MikasaActions` ([mikasa_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/mikasa_actions.py)) & [`melee_common.py`](file:///f:/Work/bangbang-godot/BangBang_Offline/server/melee_common.py)
- **Vai trò:** Sát Thủ Chuyển Vị Trí Bạo Phát (`刺客 位移 爆发` — `garage.json`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ kỹ năng (`352100`, `352501`/`352201`, `352301`).
- **Hệ tài nguyên / Khí Ga (Mana):** **Dùng Mana (`MaxMP = 150`, hồi `5 MP / 1000 ms`)**:
  - Đánh thường (`352100 (Tiến Kích Chi Nhẫn)`) trúng địch hồi **`+5 MP`**.
  - Chiêu E (`352201 (Móc Câu Phóng)`) tiêu hao **`50 MP`**.
  - Chiêu R (`352401 (Nạp Đầy Cực Tốc)`) hồi ngay **`+75 MP`**.

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1–Lv6)

| Thuộc tính | Lv1 | Lv4 | Lv6 |
|---|---|---|---|
| HP (`iHp`) | `2850` | `3363` | `3990` |
| Công Vật lý (`iAttack`) | `186` | `219` | `260` |
| Xuyên Vật lý (`iCentesis`) | `23` | `23` | `23` |
| Giáp Vật lý (`iArmor`) | `167` | `167` | `167` |
| Công Năng lượng (`iEgAtk`) | `107` | `126` | `150` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` | `18` | `18` |
| Giáp Năng lượng (`iEgArmor`) | `146` | `146` | `146` |
| Tốc bắn (`iFireInterv`) | `900 ms` | `900 ms` | `900 ms` |
| Tốc chạy (`iSpeed`) | `165` | `165` | `165` |
| Tầm bắn (`nFireRange`) | `408 px` | `408 px` | `408 px` |
| MP / Hồi MP (`iMp` / `iMpRecover` / `iMpRecInterv`) | `150` / `5 MP / 1000 ms` | `150` / `5 MP / 1000 ms` | `150` / `5 MP / 1000 ms` |

### Bảng Skill IDs, Buff IDs & Skins

- **Skill IDs:** `352100 (Tiến Kích Chi Nhẫn — đánh thường)`, `352101 (Ý Chí Hồng Liên — nội tại)`, `352201 (Móc Câu Phóng — chiêu E)`, `352501 (Đạn móc phóng — dây móc E)`, `352601 (Va chạm khi bay E)`, `352301 (Hồi Toàn Trảm Kích — chiêu Space)`, `352401 (Nạp Đầy Cực Tốc — chiêu R)`.
- **Buff IDs:** `352101 (Nội tại Ý Chí Hồng Liên — EffectType 67)`, `352201 (Định thân khi phóng móc — EffectType 36, Aspect 1)`, `352302 (Dấu ấn Hồi Toàn Trảm +25%/tầng, tối đa 3 tầng, 4000ms — EffectType 2)`, `352404 (Bá thể R 4000ms — EffectType 54)`, `352405 (+25% tốc chạy R 4000ms — EffectType 201 TypeParam 11)`, `352406 (Khiên hấp thụ 25% MaxHP 4000ms — EffectType 28)`, `352407 (Khóa R khi đang nạp — EffectType 66 EffectValB 8)`, `352502 (Trạng thái đang bay — Space chí mạng 1000ms — EffectType 31)`, `352504 (-50% sát thương kỹ năng nhận vào 2000ms — EffectType 201 TypeParam 20)`, `352601 (Va chạm khi bay E / miễn khống chế khi lướt — EffectType 46)`, `352602 (Làm chậm địch 50% trong 2000ms — EffectType 201 TypeParam 11)`.
- **Skins (`ItemTemplate_table.xml`):**
  - `603` (Mặc định), `604` (`2907811 (Mikasa II)` Lv4), `605` (`2907812 (Mikasa III)` Lv5) → dùng bộ hiệu ứng gốc `352*`.
  - `10648` (`2907813 (Xạ Thủ Bóng Đêm)` / `pf01`) → đổi sang `474100..474602` (`59101..59141`).
  - `10649` (`2907814 (Nữ Anh Hùng)` / `pf02`) → đổi sang `475100..475602` (`59201..59241`).

---

## 2. Bị động — `352101 (Ý Chí Hồng Liên)`

- **Khởi tạo (`on_spawn`):** Gắn `352101 (Nội tại Ý Chí Hồng Liên)` và khởi chạy event `mikasa_energy` hồi `5 MP / 1000 ms`.
- **Hiệu ứng:** Mọi đòn sát thương vật lý (`school == 'physical'`) của Mikasa áp dụng cờ `inverse_armor = True` (giáp vật lý của địch càng cao thì sát thương nhận vào càng lớn, bỏ qua giáp vật lý thông thường).

---

## 3. Chi tiết từng kỹ năng & Luồng phi chức năng

### 3.1. Đánh thường — `352100 (Tiến Kích Chi Nhẫn)`
- **Slot:** `0`, **Guard:** `start == dest` thì bỏ qua (`return []`).
- **Thông số:** `Cooldown = fire_interval(now)` (`900 ms`), `FlyRange = 408 px`, `LifeTime = 700 ms` (`Speed ≈ 583 px/s`), `1.0 * Attack` (`physical`, `basic=True`).
- **Nội tại trúng đòn (`on_bullet_hit`):** Nếu `flight['basic']` (`352100`), hồi **`+5 MP`** (`self._resource(5)`).

### 3.2. Chiêu E — `352201 (Móc Câu Phóng)` → `352501 (Đạn móc phóng)` → `352601 (Va chạm khi bay)`
- **Slot:** `1`, **Guard:** `self.blocked('attack', now)` hoặc `start == dest` hoặc `not self.e_count` hoặc `self.mp < 50`.
- **Tích trữ:** Tối đa **3** lượt (`e_count = 3`), hồi 1 lượt mỗi `4000 ms`, giãn cách dùng `1500 ms`, tiêu hao **`50 MP`**.
- **Móc cáp (`352501`):** Tầm tối đa `720 px` (`aimed(start, dest, 720)`), bay trong `round(dist(start, end) * 1000 / 1800)` ms (tối đa `400 ms`). Gắn `352201 (Định thân khi phóng móc)` (`_speed = 0`, `blocked = True`, trừ R `slot 10`).
  - `_flight` quét va chạm `wall_contact(start, end)` và `rect_contact(start, end, water_rects(now))`:
    - **Trúng tường / nước:** Phát `1564 (blown_bullets)` để ghim đầu móc tại `latch`, tính `dest` trước bề mặt tường `36 px` (`wall_contact(origin, latch, 36)`), kéo Mikasa lao tới (`720 px/s`, `MoveType = 3`, miễn khống chế khi `self.dash` đang chạy). Gắn `352502 (Trạng thái đang bay — 1000ms)`, `352504 (-50% ST kỹ năng nhận vào — 2000ms)`, `352601 (Va chạm khi bay — duration)`. Dọc đường lướt (`mikasa_dash` tick 20ms), địch (`enemies(self)`) chạm phải nhận `1.0 * Attack` (`physical`) + `352602 (Làm chậm 50% trong 2000ms)`. Hết lướt → gọi `_remove_hook_line()` (`expired_bullets`) + xóa `352601`.
    - **Không trúng tường:** Sau khi bay hết tầm, gỡ `352201` và phát `1564 (expired_bullets)` xóa dây móc.

### 3.3. Chiêu Space — `352301 (Hồi Toàn Trảm Kích)`
- **Slot:** `2`, **Guard:** `self.blocked('attack', now)` (nhưng khi đang bay E `self.dash` thì `blocked` trả `False`, còn khi đang phóng móc `self.hook` hoặc gồng R `self.ready` thì chặn), hoặc `not self.space_count`. Cho phép cast tại chỗ (`start == dest`).
- **Tích trữ:** Tối đa **3** lượt (`space_count = 3`), hồi 1 lượt mỗi `4000 ms`, giãn cách dùng `1500 ms`.
- **Vùng ảnh hưởng:** Vòng tròn bán kính `144 px` quanh `start`, quét `enemies(self, area=True)`.
- **Sát thương & Hiệu ứng:**
  - Sát thương cơ bản `1.0 * Attack` (`physical`), **gấp đôi (`2.0 * Attack`, `critical_display = True`)** nếu có `352502 (Trạng thái đang bay)`.
  - Cộng dồn `352302 (Dấu ấn Hồi Toàn Trảm, tối đa 3 tầng, 4000ms)` lên địch: mục tiêu có `stacks` tầng nhận thêm `0.25 * stacks` (`1.25x / 1.50x / 1.75x`).
  - Hút máu **`50%`** (`lifesteal = 0.50`).

### 3.4. Chiêu R — `352401 (Nạp Đầy Cực Tốc)`
- **Slot:** `10`, **Điều kiện:** `not (self.reload or self.ready)`, `start != dest`, dùng được khi đang bị CC (`iUseInStun = 1`).
- **Cơ chế & Lifecycle:**
  1. Nếu đang móc / bay E → gọi `prepare_displacement(interrupt=False)`, `_remove_hook_line()` (`expired_bullets`), hủy `352201 (Định thân)` + `352601 (Va chạm khi bay)`.
  2. Giải sạch CC (`cleanse(now)`: xóa mọi debuff `Aspect == -1` **và** mọi buff địch có `EffectType in (30, 35, 36, 39, 62, 66)`).
  3. Gồng **`150 ms`** (`ready = 150ms`, `_speed = 0`, `blocked = True`), phát `SkillEvent(352401, start, dest, ready=1)`.
  4. Hết `150 ms` (`mikasa_reload`): giải CC lần nữa, lướt lùi `336 px` (`aimed(..., 336, fixed=True)`, `Speed = 960 px/s`, `MoveType = 3`), hồi **`+75 MP`**, tạo khiên **`25% MaxHP`** (`352406 (Khiên 4000ms)`), gắn `352404 (Bá thể 4000ms)`, `352405 (+25% tốc chạy 4000ms)`, `352407 (Khóa R trong lúc nạp)`.
  5. **Hồi chiêu (`7000 ms`)**: chỉ bắt đầu khi khiên `352406` bị phá (`remove_buff(352406)` → `_end_reload`), hết `4000 ms`, hoặc chết (`interrupt` khi `!alive`).
- **Ngắt (`interrupt`):** Nếu `alive and self.dash` → miễn ngắt (`return []`). Nếu không: hủy `ready` (`1583` cho `352401`), xóa dây móc `_remove_hook_line()`, xóa `352201` + `352601`, nếu `!alive` gọi `_end_reload`.
