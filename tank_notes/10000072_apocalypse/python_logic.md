# Đặc tả Logic Python: Apocalypse (`10000072`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000072`
- **Tên:** Apocalypse (`天启` / `tianqi`)
- **Python class:** `ApocalypseActions` ([apocalypse_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/apocalypse_actions.py))
- **Vai trò:** Xạ thủ liên thanh / Cấu rỉa tầm xa (`射手 连射 补刀`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ kỹ năng (`346100`, `346201`, `346301`, `346401`).
- **Hệ tài nguyên / Mana:** **Không tiêu hao Mana khi tung chiêu** (`MpCost = 0`; `MP = 100` là thông số nền).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `2375` |
| Công Vật lý (`iAttack`) | `252` |
| Xuyên Vật lý (`iCentesis`) | `27` |
| Giáp Vật lý (`iArmor`) | `125` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `132` |
| Tốc bắn (`iFireInterv`) | `450 ms` |
| Tốc chạy (`iSpeed`) | `170` |
| Tầm bắn (`nFireRange`) | `552 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `346100 (Pháo Hỏa Cường Tập)` | Bắn thường 1.5x Attack, hỗ trợ liên thanh 3 viên |
| `1` (E) | `346201 (Chấn Động Oanh Kích)` | Dải chữ nhật 480x144 + tăng tốc bản thân |
| `2` (Space) | `346301 (Phi Đạn Bộc Phá)` | Tên lửa xuyên tường, sát thương tăng theo quãng đường |
| `3` (Passive) | `346101 (Kiên Nghị Hộ Vệ)` | Nạp liên thanh mỗi 3s + hồi máu khẩn cấp khi HP < 50% |
| `10` (R) | `346401 (Đạn Vô Hư Phát)` | Đẩy lùi cận chiến + bắn 5 đạn nón xuyên tường (trần 2.5x/mục tiêu) |

- **External / Skin IDs:** `543` (base), `544` (`2907211`), `545`, `10670` (`2907213`), `10671` (`2907214`).

---

## 2. Bị động — `346101 (Kiên Nghị Hộ Vệ)`

1. **Khởi tạo (`on_spawn`):**
   - Gắn 3 buff nội tại vĩnh viễn: `346101 (Kích hoạt khi HP < 50%)`, `346102 (Chu kỳ nạp đạn 3s)`, `346103 (Cơ chế liên thanh)`.
   - Bắt đầu vòng lặp `apoc_reload` mỗi `3000 ms`: gắn `346121 (Nạp đạn liên thanh 3000ms)` lên bản thân (khi bắn thường sẽ kích hoạt 1 lần liên thanh 3 viên).
2. **Hồi phục khẩn cấp khi HP < 50% (`on_damage`, ICD `30000 ms`):**
   - Khi nhận sát thương (`hp_loss > 0`) làm HP tụt xuống dưới **50% MaxHP** (`self.hp < self.max_hp / 2`) và hết hồi chiêu nội tại `30000 ms`:
     - Giải sạch hiệu ứng khống chế (`cleanse`).
     - Gắn `346112 (Hồi máu theo giây 4%/s trong 5000ms)` và `346113 (Đếm ngược hồi chiêu nội tại 30000ms)`.
     - Hồi ngay **10% MaxHP**, sau đó mỗi `1000 ms` trong 5 giây hồi thêm **4% MaxHP** (tổng `10% + 5 * 4% = 30% MaxHP`).

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `346100 (Pháo Hỏa Cường Tập)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`450 ms`)
- **Đạn:** `FlyRange = 580 px`, `LifeTime = 700 ms`, tốc độ `1.5x` (`Speed ≈ 1243 px/s`), `1.5 * Attack` (`physical`, `basic=True`).
- **Liên thanh 3 viên (`burst`):**
  - Nếu đang có `346131 (Liên thanh sau chiêu)` (`burst_count > 0`, tối đa 2 lần sau mỗi chiêu E/Space/R) hoặc đang có `346121 (Nạp đạn liên thanh 3s)`:
    - Tiêu hao 1 lượt (`burst_count -= 1` hoặc xóa `346121 (Nạp đạn liên thanh 3s)`).
    - Bắn thêm 2 viên đạn nữa tại `+100 ms` và `+200 ms` cùng hướng ban đầu (tổng 3 viên). Khi hết `burst_count`, gỡ `346131` và `346132 (+50% Tốc đánh 2000ms)`.

### 3.2. Cơ chế Gồng chung (`ready`, `100 ms`) cho E, Space, R
- Khi cast E, Space, hoặc R: hủy chuyển động hiện tại, khóa di chuyển (`speed = 0`) và tấn công trong `100 ms`, phát `SkillEvent(..., ready=1)`.
- Nếu bị CC (`EffectType` trong `30, 35, 66`) trong `100 ms` -> ngắt chiêu (`1583`), trả lại tốc độ.
- Khi kết thúc `100 ms`: đặt `burst_count = 2` và gắn `346131 (Liên thanh sau chiêu)` + `346132 (+50% Tốc đánh 2000ms)`.

### 3.3. Chiêu E — `346201 (Chấn Động Oanh Kích)`
- **Hồi chiêu:** `6000 ms`
- **Vùng ảnh hưởng:** Hình chữ nhật (`strip`) dài `480 px`, nửa bề rộng `72 px`.
- **Sát thương & Hiệu ứng:** `1.5 * Attack` (`physical`), gắn `346203 (Hiệu ứng trúng đòn 350ms)` và `346201 (Làm chậm 50% trong 2000ms)` lên địch; gắn `346204 (+50% Tốc chạy 2000ms)` lên bản thân.

### 3.4. Chiêu Space — `346301 (Phi Đạn Bộc Phá)`
- **Hồi chiêu:** `25000 ms`
- **Đạn:** `FlyRange = 840 px`, `LifeTime = 800 ms` (`Speed = 1050 px/s`), **xuyên tường** (`through_walls=True`), chạm địch đầu tiên phát nổ bán kính `120 px` và tạo `SceneItem 346302 (Hiệu ứng nổ tên lửa 2000ms)`.
- **Công thức sát thương:** `ratio = min(1, dist(start, hit_pos) / 840)`, `raw = Attack * (2.03 + 3.15 * ratio)` (`2.03x` ở cự ly gần tới `5.18x` ở tầm `840 px`), gây choáng `346303 (Choáng 500ms)`.

### 3.5. Chiêu R — `346401 (Đạn Vô Hư Phát)`
- **Hồi chiêu:** `8000 ms`
- **Đẩy lùi cận chiến:** Đẩy lùi các địch trong hình nón `168 px`, góc `30°` ra thêm `240 px` với tốc độ `720 px/s` (`MoveType = 1`).
- **Bắn 5 đạn hình nón:** 5 góc `-15°, -7.5°, 0°, +7.5°, +15°`, tầm `600 px`, `LifeTime = 700 ms` (`Speed ≈ 857 px/s`), **xuyên tường** (`through_walls=True`), `1.6 * Attack` (`physical`, `basic=True`), dùng chung `VolleyBudget` giới hạn tối đa `2.5 * Attack` raw mỗi mục tiêu, và gắn `346201 (Làm chậm 50% trong 2000ms)` khi trúng.
