# Songoku (`10000042`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000042`
- **Tên:** Songoku (`Tái Áp` / `SongokuActions`)
- **Vai trò:** Đấu sĩ / Biến hình / Đột kích (`战士 变身 爆发`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho toàn bộ đòn đánh và kỹ năng.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `316100`, `316201`, `316301`). `TankTemplate` Go đặt `MP: 100`.
- **Đặc biệt:** Tank **không có chiêu R (`slot 10 = 0`)**, chỉ có Đánh thường, E, Space và Nội tại.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `3203` | |
| Công Vật Lý (`iAttack`) | `107` | |
| Xuyên Vật Lý (`iCentesis`) | `18` | |
| Giáp Vật Lý (`iArmor`) | `194` | |
| Công Năng Lượng (`iEgAtk`) | `247` | Chỉ số scale chính |
| Xuyên Năng Lượng (`iEgCtsis`) | `38` | |
| Giáp Năng Lượng (`iEgArmor`) | `194` | |
| Tốc chạy (`iSpeed`) | `165` | |
| Tốc bắn (`iFireInterv`) | `900 ms` | |
| Tầm bắn (`nFireRange`) | `336 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `316100` (Quy Phái Khí Công) | Đạn năng lượng `1.0x` |
| `1` (E) | `316201` (Thuấn Gian Di Động) | Sau `1s` dịch chuyển tới mục tiêu, gây `2.0x` + choáng `1s` |
| `2` (Space) | `316301` (Tái Áp Chi Nộ) | Nổ `144px` `2.0x` + đẩy lùi + biến hình Siêu Saiyan `12s` |
| `3` (Bị động) | `316101` (Phẫn Nộ Chi Hồn) | Mỗi địch trong `432px` tăng `+20%` tốc bắn (tối đa 3 tầng = `+60%`) |
| `10` (R) | `0` | Không có chiêu R |

---

## 2. Bị động / Nội tại chính: Phẫn Nộ Chi Hồn (`316101` / `316141`)

- **Khởi tạo (`on_spawn`):** Gắn `316141` (Buff quét aura mỗi `1000 ms`).
- **Cơ chế (`goku_aura` mỗi `1000 ms`):**
  - Nếu đang ở trong trạng thái biến hình Siêu Saiyan (`316311..316314`) → gỡ buff tốc bắn `316131..316133`.
  - Nếu chưa biến hình: đếm số **tướng địch** (không tính NPC) còn sống trong bán kính `432 px`, tối đa `3` → gắn `316131` (+20% tốc bắn), `316132` (+40%), hoặc `316133` (+60%) với thời lượng `1100 ms`.

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `316100` (Quy Phái Khí Công)
- **Thông số:** `CoolTime = FireRateMS (900ms)`, `MpCost = 0`, `FlyRange = 336 px`, `LifeTime = 600 ms` (`Speed = 560 px/s`).
- **Cơ chế:** Bắn 1 viên đạn `energy`, `basic = True`, sát thương `1.0 * power` (khi biến hình Siêu Saiyan được nhân `2.0 / 2.1 / 2.3 / 2.5` theo cấp biến hình).

### Chiêu E — `316201` (Thuấn Gian Di Động)
- **Thông số:** `CoolTime = 6000 ms`, `MpCost = 0`, `Range = 432 px` (chọn đồng minh hoặc địch nhìn thấy, không untargetable).
- **Cơ chế:**
  - Gắn `316201` (Dấu ấn Thuấn Gian Di Động `1000ms`) lên `target`.
  - **Không bị hủy bởi CC địch** (chỉ hủy nếu Songoku chết trước khi kích hoạt).
  - Sau `1000 ms` (`goku_teleport`): nếu `target` còn sống cùng `generation`, Songoku dịch chuyển (`blink_destination`, `MoveType = 5`) tới vị trí `target`.
  - Nếu `target` là **địch**: gây `2.0 * power` (`energy`) và gắn `316213` (Choáng `1000 ms`).

### Chiêu Space — `316301` (Tái Áp Chi Nộ / Biến Hình Siêu Saiyan)
- **Thông số:** `CoolTime = 20000 ms`, `MpCost = 0`, bán kính nổ `144 px`.
- **Cơ chế:**
  - Trước khi đẩy lùi, đếm số tướng địch trong bán kính `432 px` (`count = 0..3`).
  - Nổ quanh thân bán kính `144 px`: gây `2.0 * power` (`energy`), gắn `316302` (Làm chậm `-30%` trong `2000ms`), và đẩy lùi mục tiêu không miễn khống chế ra xa thêm `144 px` (`Speed = 720`, `MoveType = 1`).
  - Kích hoạt **Biến hình Siêu Saiyan `12000 ms`** theo `count` (`0..3`, tương ứng cấp 1..4):
    - `316311 + count`: sát thương đầu ra nhân `2.0 / 2.1 / 2.3 / 2.5` (`+100% / +110% / +130% / +150%`).
    - `316321 + count`: giảm sát thương nhận `10% / 20% / 40% / 60%`.
    - `316331 + count`: tăng tốc chạy `+10% / +20% / +40% / +60%`.
  - (Nếu bị Groot xóa buff phòng thủ `strip_defenses` sẽ mất cả bộ buff Siêu Saiyan và quay lại tính aura `31613x`.)
