# Đặc tả Logic Python: Zoro (`10000077`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000077`
- **Tên:** Zoro (`索隆` / `suolong`)
- **Python class:** `ZoroActions` ([zoro_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/zoro_actions.py))
- **Vai trò:** Chiến binh / Phản đòn / Bùng nổ (`战士 反弹 爆发`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho Đánh thường (`351100`), E (`351201`), Space (`351301`), R phản công (`351411`); riêng Space (`351301`) gây thêm **5% HP đã mất** dưới dạng **Sát thương chuẩn (`true`)**.
- **Hệ tài nguyên / Mana:** **Không tiêu hao Mana khi tung chiêu** (`MpCost = 0`; `MP = 100` là thông số nền).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `3125` |
| Công Vật lý (`iAttack`) | `206` |
| Xuyên Vật lý (`iCentesis`) | `26` |
| Giáp Vật lý (`iArmor`) | `191` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `165` |
| Tốc bắn (`iFireInterv`) | `850 ms` |
| Tốc chạy (`iSpeed`) | `175` |
| Tầm bắn (`nFireRange`) | `336 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `351100 (Hải Tặc Pháo Hỏa)` | 1 tia thường hoặc 3 tia chùm sau khi dùng E |
| `1` (E) | `351201 (Cư Hợp Trảm)` | Lướt blink 456px, reset CD khi hạ địch có dấu ấn |
| `2` (Space) | `351301 (Tam Thiên Thế Giới)` | Tích trữ 3 lượt, kiếm khí xuyên tường + 5% HP đã mất chuẩn |
| `3` (Passive) | `351101 (Quỷ Trảm Ấn Ký)` | Dấu ấn giảm 25% sát thương, đánh thường lên dấu ấn giảm CD & hồi máu |
| `10` (R) | `351401 (Không Thủ Bạch Nhận)` → `351411 (Kiếm Khí)` | Chặn đạn 2s và phản kiếm khí theo hướng chuột |

- **External / Skin IDs:** `593` (base), `594`, `595`.

---

## 2. Bị động — `351101 (Quỷ Trảm Ấn Ký)`

1. **Khởi tạo (`on_spawn`):** Gắn `351101 (Nội tại Quỷ Trảm Ấn Ký)`.
2. **Gắn Dấu Ấn (`_mark`, thời lượng `3000 ms`):**
   - Mọi chiêu E (`351201`), Space (`351301`), R phản công (`351411`) khi trúng địch đều gắn `351111 (Phản hồi ấn ký 3000ms)`, `351112 (Quỷ Trảm Ấn Ký 3000ms)`, `351113 (-25% Sát thương gây ra 3000ms)`.
3. **Kích hoạt khi Đánh thường (`_basic_hit`):**
   - Nếu mục tiêu đang có `351112 (Quỷ Trảm Ấn Ký)`: làm mới thời lượng `3000 ms`, hồi `0.25 * Attack` HP cho Zoro, và **giảm `500 ms` hồi chiêu** cho cả E, Space (tích trữ), R.
4. **Reset chiêu E khi Hạ gục (`on_target_death`):**
   - Nếu mục tiêu chết khi đang mang `351112 (Quỷ Trảm Ấn Ký)` do Zoro gắn: **reset hồi chiêu E (`351201`) về `0`** và phát `SkillEvent` `351121 (Hiệu ứng giảm hồi chiêu)`.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `351100 (Hải Tặc Pháo Hỏa)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`850 ms`), `FlyRange = 336 px`, `LifeTime = 600 ms` (`Speed = 560 px/s`), `1.0 * Attack` (`physical`, `basic=True`).
- **Chùm 3 tia (`scatter`, `scatter_count = 3` sau chiêu E):** 3 phát đánh thường tiếp theo bắn 3 tia góc `-15°, 0°, +15°` (cùng 1 mục tiêu chỉ nhận tối đa 1 tia mỗi lần bắn). Hết 3 lần thì gỡ `351204`.

### 3.2. Chiêu E — `351201 (Cư Hợp Trảm)`
- **Hồi chiêu:** `10000 ms`, gồng `50 ms` (`ready=1`).
- **Dịch chuyển & Vùng ảnh hưởng:** Blink `456 px` (`MoveType = 5`), quét dải chữ nhật dài `min(432, dist)` bề rộng toàn phần `96 px` (**nửa bề rộng `48 px`**, `in_strip(..., 96)` tới tâm mục tiêu):
  - Gây `2.07 * Attack` (`physical`), gắn `351202 (Hiệu ứng trúng đòn 625ms)` và dấu ấn Quỷ Trảm (`351111..351113`).
- **Buff nhận được:** `scatter_count = 3`, `351204 (Bắn 3 tia 5000ms)`, `351205 (+50% Tốc đánh 2000ms)`, `351206 (+50% Tốc chạy 2000ms)`.

### 3.3. Chiêu Space — `351301 (Tam Thiên Thế Giới)`
- **Tích trữ:** Tối đa **3** lượt (`space_count = 3`), hồi 1 lượt mỗi `10000 ms`, giãn cách dùng `1500 ms`.
- **Đạn:** `FlyRange = 480 px`, `LifeTime = 600 ms` (`Speed = 800 px/s`), **xuyên tường & xuyên mục tiêu** (`Piercing = True, ThroughWalls = True`), mô tả chiêu quy định giảm `50%` sát thương lên công trình.
- **Sát thương & Hiệu ứng:** Gắn dấu ấn `351111..351113`, gây `3.22 * Attack` (`physical`) + **5% HP đã mất** sát thương chuẩn (`true`), và gắn `351303 (Làm chậm 50%, giảm dần 5%/400ms trong 2000ms)`.

### 3.4. Chiêu R — `351401 (Không Thủ Bạch Nhận)` → `351411 (Kiếm Khí)`
- **Hồi chiêu:** `10000 ms`
- **Cơ chế:** Gắn `351401 (Chặn đạn bay trong 2000ms — không miễn nhiễm đòn ngoài projectile)` và `351402 (Khóa Space trong 2000ms)`.
- Bị khống chế sẽ ngắt ngay (`interrupt()` xóa `351401`, `351402`).
- Mỗi lần chặn 1 đạn bay chưa phản (`not reflected`) của địch trong `2000 ms`, gửi `S1590` để client trả `C510` (tọa độ chuột) và bắn `351411 (Kiếm khí phản đòn)` (`480 px`, `LifeTime 500 ms` -> `Speed = 960 px/s`, xuyên tường & xuyên mục tiêu, không gây sát thương lên công trình, `1.5 * Attack` `physical`, gắn dấu ấn `351111..351113`).
