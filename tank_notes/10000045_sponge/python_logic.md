# Bọt Biển (`10000045`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000045`
- **Tên:** Bọt Biển (`Phì Tạo Bảo Bảo` / `SpongeActions`)
- **Vai trò:** Đỡ đòn / Khống chế diện rộng / Hỗn loạn (`肉盾 混乱 群伤`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho toàn bộ đòn đánh và kỹ năng.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `319100`, `319201`, `319301`). `TankTemplate` Go đặt `MP: 100`.
- **Đặc biệt:** Tank **không có chiêu R (`slot 10 = 0`)**, chỉ có Đánh thường, E, Space và Nội tại.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `4250` | |
| Công Vật Lý (`iAttack`) | `107` | |
| Xuyên Vật Lý (`iCentesis`) | `28` | |
| Giáp Vật Lý (`iArmor`) | `275` | |
| Công Năng Lượng (`iEgAtk`) | `201` | Chỉ số scale chính |
| Xuyên Năng Lượng (`iEgCtsis`) | `34` | |
| Giáp Năng Lượng (`iEgArmor`) | `310` | |
| Tốc chạy (`iSpeed`) | `155` | |
| Tốc bắn (`iFireInterv`) | `1000 ms` | |
| Tầm bắn (`nFireRange`) | `336 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `319100` | Đạn năng lượng `1.0x` |
| `1` (E) | `319201` (Thổi Bong Bóng) | Ném bong bóng tới điểm chỉ định (`1s`), nổ `96px` `1.7x` + choáng `1.5s` |
| `2` (Space) | `319301` (Phát Bằng Lái) | Nổ `288px` quanh thân `3.8x` + hỗn loạn `3s` |
| `3` (Bị động) | `319101` (Nhặt Xà Phòng) | Chiêu trúng địch hồi `10% MaxHP` & ném xà phòng `319102` |
| `10` (R) | `0` | Không có chiêu R |

---

## 2. Bị động / Nội tại chính: Nhặt Xà Phòng (`319101` / `319102`)

- **Khởi tạo (`on_spawn`):** Gắn `319101`.
- **Cơ chế (`_passive`):**
  - Khi chiêu **E (`319201`)** hoặc **Space (`319301`)** gây mất máu lên ít nhất 1 địch (`lost = True`):
    1. Bọt Biển hồi **`10% MaxHP`** (`self.max_hp * 0.1`).
    2. Ném 1 cục xà phòng (`319102`) tới vị trí hợp lệ (không kẹt tường) cách bản thân `72..168 px`, bay trong `1000 ms`.
    3. Khi chạm đất: đặt SceneItem `319102` tồn tại tối đa `8000 ms`. Bất kỳ tướng nào chạm vào (`<= 36 px`):
       - **Đồng minh:** hồi `10% MaxHP` của người nhặt.
       - **Địch:** dính `319104` (Nhặt xà phòng — trói chân không thể di chuyển `1000 ms`).

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `319100`
- **Thông số:** `CoolTime = FireRateMS (1000ms)`, `MpCost = 0`, `FlyRange = 336 px`, `LifeTime = 700 ms` (`Speed = 480 px/s`).
- **Cơ chế:** Bắn đạn `energy`, `basic = True`, sát thương `1.0 * EnergyAtk`.

### Chiêu E — `319201` (Thổi Bong Bóng)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, tầm tối đa `360 px` (cắt về `360 px` nếu xa hơn), thời gian bay cố định `1000 ms` (`Speed = dist`).
- **Cơ chế:**
  - Bong bóng bay tới `dest` (chỉ bị chặn nếu chạm mục tiêu có khiên chặn đạn dọc đường).
  - Sau `1000 ms`: nổ bán kính `96 px` tại `dest`, gây `1.7 * EnergyAtk` (`energy`) và gắn `319211` (Thổi bong bóng — lơ lửng không thể di chuyển/tấn công `1500 ms`). Nếu gây sát thương → kích hoạt nội tại `_passive`.

### Chiêu Space — `319301` (Phát Bằng Lái)
- **Thông số:** `CoolTime = 20000 ms`, `MpCost = 0`, bán kính `288 px`.
- **Cơ chế:**
  - Nổ tức thì quanh bản thân bán kính `288 px`: gây `3.8 * EnergyAtk` (`energy`) và gắn `319311` (Phát bằng lái — hỗn loạn hướng di chuyển `3000 ms`). Nếu gây sát thương → kích hoạt nội tại `_passive`.
