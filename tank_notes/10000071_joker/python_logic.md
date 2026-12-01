# Đặc tả Logic Python: Joker (`10000071`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000071`
- **Tên:** Joker (`小丑` / `xiaochou`)
- **Python class:** `JokerActions` ([joker_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/joker_actions.py))
- **Vai trò:** Sát thủ / Phân thân / Kiểm soát (`法师 分身 控制`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho Đánh thường (`451100`), Hộp E (`451201`), Đạn Space (`451301`), Phân thân nổ R (`451411`); riêng hiệu ứng Xé Hồn của Space (`345303` / `451303`) gây **Sát thương chuẩn (`true`)** theo quãng đường di chuyển.
- **Hệ tài nguyên / Mana:** **Không tiêu hao Mana khi tung chiêu** (`MpCost = 0` cho toàn bộ chiêu; `MP = 100` là thông số nền).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `2700` |
| Công Vật lý (`iAttack`) | `264` |
| Xuyên Vật lý (`iCentesis`) | `26` |
| Giáp Vật lý (`iArmor`) | `176` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `168` |
| Tốc bắn (`iFireInterv`) | `850 ms` |
| Tốc chạy (`iSpeed`) | `155` |
| Tầm bắn (`nFireRange`) | `480 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `451100 (Phi Đao Mê Hoặc)` | Đạn vật lý cơ bản |
| `1` (E) | `451201 (Hộp Ma Quái)` | Tích trữ tối đa 3 hộp |
| `2` (Space) | `451301 (Át Chủ Bài)` | Đạn xuyên tường + Xé Hồn theo quãng đường |
| `3` (Passive) | `451101 (Sức Mạnh Joker)` | Hồi 8% MaxHP + giảm 8% CD còn lại mỗi lần kỹ năng trúng địch |
| `10` (R) | `451401 (Phân Thân Lừa Đảo)` | Blink + tàng hình + để lại phân thân nổ sau 2s |

- **External / Skin IDs:** `533` (base), `534` (`2907111`), `535` (`2907112`), `10622` (`2907101`, ngoại hình `xiaochou_pf01`), `10705` (`2907113`).

---

## 2. Bị động — `451101 (Sức Mạnh Joker)`

- **Khởi tạo (`on_spawn`):** Gắn buff `451101 (Nội tại Sức Mạnh Joker)` và `451102 (Dấu ấn nội tại)` (vĩnh viễn, `PersistTime = -1`).
- **Điều kiện kích hoạt (`_proc`, ICD `250 ms`):**
  - Kích hoạt mỗi khi:
    - Hộp E (`451201`) nổ trúng địch.
    - Đạn Space (`451301`) trúng địch.
    - Xé Hồn (`345303` / `451303`) gây sát thương chuẩn mỗi `24 px` mục tiêu di chuyển.
    - Phân thân R (`451401`) nổ trúng địch, hoặc khi phân thân chịu mỗi `8% MaxHP` sát thương (`self.received >= 0.08 * max_hp`).
  - **Hiệu ứng khi kích hoạt:**
    - Hồi **8% MaxHP** (`self.max_hp * 0.08`) cho bản thân.
    - Giảm **8%** thời gian hồi chiêu còn lại (`remaining * 0.92`) cho **cả E (`e_next_charge`), Space (`cooldowns[2]`), và R (`cooldowns[10]`)**.
    - Đặt thời gian chờ nội tại `passive_ready_at = now + 250 ms`.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `451100 (Phi Đao Mê Hoặc)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`850 ms`)
- **Đạn:** `FlyRange = 480 px`, `LifeTime = 850 ms` (`Speed ≈ 565 px/s`), `1.0 * Attack` (`physical`, `basic=True`).

### 3.2. Chiêu E — `451201 (Hộp Ma Quái)`
- **Tích trữ:** Tối đa **3** hộp (`e_count = 3`), hồi 1 tích trữ mỗi `8000 ms`, giãn cách giữa 2 lần đặt `1000 ms`.
- **Tầm đặt:** `<= 600 px` (trong bản đồ).
- **Cơ chế:**
  - Đặt vật thể sân `451201 (Hộp Ma Quái)` tại `dest`.
  - Sau `1000 ms`, hủy vật thể (`removed`, `destroyed=True`) và phát nổ bán kính `144 px`:
    - Sát thương: `3.54 * Attack` (`physical`).
    - Gắn debuff `451204 (Làm chậm 50%, giảm dần 5% mỗi 500ms trong 1500ms)`.
    - Kích hoạt bị động `_proc` (hồi 8% MaxHP + giảm 8% CD còn lại) nếu trúng địch (tôn trọng ICD 250ms).

### 3.3. Chiêu Space — `451301 (Át Chủ Bài)`
- **Hồi chiêu:** `25000 ms`, `FlyRange = 480 px`, `LifeTime = 600 ms` (`Speed = 800 px/s`), **xuyên tường** (`through_walls=True`).
- **Sát thương va chạm đầu:** `4.12 * Attack` (`physical`), kích hoạt `_proc` khi trúng địch.
- **Hiệu ứng Xé Hồn (`on_bullet_hit` -> `joker_tear_start` -> `joker_tear`):**
  - Khi trúng địch: gắn buff `451302 (Chuẩn bị Xé Hồn 500ms)`.
  - Sau `500 ms`, chuyển sang buff `345303 (Xé Hồn 3000ms)` (trong XML tương ứng `451303`).
  - Trong `3000 ms`, theo dõi quãng đường mục tiêu di chuyển (tick `20 ms`): mỗi **24 px** di chuyển gây `0.36 * Attack` **sát thương chuẩn (`true`, periodic)** và kích hoạt `_proc` (tôn trọng ICD `250 ms`).

### 3.4. Chiêu R — `451401 (Phân Thân Lừa Đảo)`
- **Hồi chiêu:** `8000 ms`
- **Cơ chế:**
  - Tạo **Phân Thân (`JokerClone`, template `451401`)** tại vị trí cũ (`start`) với chỉ số/HP bằng Joker, tồn tại `2000 ms`.
  - Joker dịch chuyển (`blink_destination`) tối đa `336 px` theo hướng chỉ định (`MoveType = 5`) và nhận tàng hình `451403 (Tàng hình 2000ms, EffectType = 26)`.
  - Bất kỳ đòn đánh thường hoặc chiêu thức nào của Joker đều gỡ ngay `451403 (Tàng hình)`.
  - **Phân Thân (`JokerClone`):**
    - Nếu nhận mỗi `8% MaxHP` sát thương khi Joker còn sống -> kích hoạt `_proc` cho Joker.
    - Khi hết `2000 ms` hoặc bị đánh hết HP -> phát nổ (`451411 (Phân thân phát nổ)`), bán kính `144 px`, gây `2.7 * Attack` (`physical`) và kích hoạt `_proc`.
