# Đặc tả Logic Python: Kaneki - Ghoul (`10000076`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000076`
- **Tên:** Kaneki - Ghoul (`金木研` / `jinmuyan`)
- **Python class:** `KanekiActions` ([kaneki_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/kaneki_actions.py))
- **Vai trò:** Đỡ đòn / Hồi phục / Quấy rối (`肉盾 恢复 骚扰`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ kỹ năng (`350100`, `350211`, `350401`).
- **Hệ tài nguyên / Chi phí HP:** **Không tốn Mana** (`MpCost = 0`), nhưng chiêu **E (`350201`)** tiêu hao **15% HP hiện tại** và chiêu **R (`350401`)** tiêu hao **20% HP hiện tại** (giữ tối thiểu `1 HP`).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `4200` |
| Công Vật lý (`iAttack`) | `207` |
| Xuyên Vật lý (`iCentesis`) | `26` |
| Giáp Vật lý (`iArmor`) | `266` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `344` |
| Tốc bắn (`iFireInterv`) | `900 ms` |
| Tốc chạy (`iSpeed`) | `155` |
| Tầm bắn (`nFireRange`) | `336 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `350100 (Kagune)` | Đạn vật lý cơ bản |
| `1` (E) | `350201` → `350211 (Săn Mồi Đói Khát)` | Tốn 15% HP hiện tại, hồi 10% MaxHP & giảm CD còn 1.5s nếu trúng |
| `2` (Space) | `350301 (Tiến Hóa Kagune)` | Dùng được khi bị Choáng, hồi máu + miễn CC + giới hạn sát thương 5% MaxHP |
| `3` (Passive) | `350101 (Khát Máu)` | Cộng dồn hồi máu & tốc chạy tối đa 5 tầng |
| `10` (R) | `350401 (Yến Tiệc Tàn Sát)` | Tích trữ 2 lượt, tốn 20% HP hiện tại, chém nón 408px |

- **External / Skin IDs:** `583` (base), `584`, `585`.

---

## 2. Bị động — `350101 (Khát Máu)`

- **Khởi tạo (`on_spawn`):** Gắn `350101 (Nội tại Khát Máu)` và xóa `hit_caps`.
- **Kích hoạt (`_proc`, ICD `100 ms`):**
  - Mỗi khi E (`350211`) hoặc R (`350401`) gây sát thương làm địch mất máu (`lost > 0`):
    - Cộng dồn 1 tầng `350111 (+10% hiệu quả hồi máu/tầng, tối đa 5 tầng, 5000ms)` và `350112 (+10% Tốc chạy/tầng, tối đa 5 tầng, 5000ms)`.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `350100 (Kagune)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`900 ms`), `FlyRange = 336 px`, `LifeTime = 600 ms` (`Speed = 560 px/s`), `1.0 * Attack` (`physical`, `basic=True`).

### 3.2. Chiêu E — `350201` → `350211 (Săn Mồi Đói Khát)`
- **Hồi chiêu:** `6000 ms`, tiêu hao **15% HP hiện tại** (`hp * 0.85`, tối thiểu `1 HP`).
- **Đạn (`350211`):** `FlyRange = 480 px`, `LifeTime = 600 ms` (`Speed = 800 px/s`), **xuyên tường** (`through_walls=True`), dừng ở mục tiêu đầu tiên.
- **Khi trúng địch (`_e_hit`):**
  - Gây `1.47 * Attack + 10% HP đã mất của Kaneki` (`physical`).
  - Kích hoạt `_proc` (`350111`, `350112`), hồi **10% MaxHP** cho Kaneki, **đặt hồi chiêu E thành `1500 ms`**, và gắn debuff `350215 (Làm chậm 30%, cộng dồn tối đa 3 tầng -15%/tầng, 2500ms)` lên địch.

### 3.3. Chiêu Space — `350301 (Tiến Hóa Kagune)`
- **Hồi chiêu:** `20000 ms`, **dùng được ngay cả khi đang bị Choáng (`iUseInStun = 1`)**.
- **Hiệu ứng (`5000 ms`):**
  - Gắn `350301 (Hồi 5% HP đã mất mỗi 500ms trong 5000ms — 10 đợt)`.
  - Gắn `350302 (Giới hạn sát thương mỗi đòn nhận vào tối đa 5% MaxHP trong 5000ms, EffectType = 48)`.
  - Gắn `350303 (Miễn khống chế cứng 5000ms, EffectType = 54)`.

### 3.4. Chiêu R — `350401 (Yến Tiệc Tàn Sát)`
- **Tích trữ:** Tối đa **2** lượt (`r_count = 2`), hồi 1 lượt mỗi `10000 ms`, giãn cách dùng `5000 ms`.
- **Chi phí:** Tiêu hao **20% HP hiện tại** (`hp * 0.80`, tối thiểu `1 HP`).
- **Vùng ảnh hưởng:** Hình nón `408 px`, góc `60°`, gây `1.64 * Attack + 10% HP đã mất của Kaneki` (`physical`).
- **Khi trúng địch:** Kích hoạt `_proc`, hồi **10% MaxHP** cho Kaneki (mỗi địch trúng), và gắn `350405 (Làm chậm 30% trong 2000ms)` lên địch.
