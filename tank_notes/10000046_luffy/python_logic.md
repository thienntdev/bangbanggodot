# Luffy (`10000046`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000046`
- **Tên:** Luffy (`Thảo Mạo Tiểu Tử` / `LuffyActions`)
- **Vai trò:** Đấu sĩ / Khống chế / Đẩy lùi (`战士 控制 击退`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ đòn đánh và kỹ năng (`320100`, `320201`, `320301`, va chạm đẩy lùi).
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `320100`, `320301`, `320201`). `TankTemplate` Go đặt `MP: 100`.
- **Đặc biệt:** Tank **không có chiêu R (`slot 10 = 0`)**; E là `320301` (Cự Nhân Chi Thương) và Space là `320201` (Cao Su Thương).

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `3328` | |
| Công Vật Lý (`iAttack`) | `274` | Chỉ số scale chính |
| Xuyên Vật Lý (`iCentesis`) | `29` | |
| Giáp Vật Lý (`iArmor`) | `194` | |
| Công Năng Lượng (`iEgAtk`) | `107` | |
| Xuyên Năng Lượng (`iEgCtsis`) | `18` | |
| Giáp Năng Lượng (`iEgArmor`) | `165` | |
| Tốc chạy (`iSpeed`) | `165` | |
| Tốc bắn (`iFireInterv`) | `900 ms` | |
| Tầm bắn (`nFireRange`) | `408 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `320100` (Hải Tặc Hỏa Pháo) | Đạn vật lý `1.0x` |
| `1` (E) | `320301` (Cự Nhân Chi Thương) | Đấm thẳng `360x72px` `1.24x` + đẩy `240px`, đập tường/địch choáng `1s` + `5% MaxHP` |
| `2` (Space) | `320201` (Cao Su Thương) | Kênh `1s`, đấm nón `360px 60°` 5 nhịp `0.91x` + trói |
| `3` (Bị động) | `320101` (Cao Su Thể Chất) | HP `< 40%` miễn nhiễm toàn bộ sát thương `3s` (CD `30s`) |
| `10` (R) | `0` | Không có chiêu R |

---

## 2. Bị động / Nội tại chính: Cao Su Thể Chất (`320101` / `320102`)

- **Khởi tạo (`on_spawn`):** Gắn `320102` (Buff theo dõi ngưỡng máu `40%`, CD `30000 ms`).
- **Kích hoạt (`commit_hp` khi HP mới `< 40% MaxHP` và hết CD `30000 ms`):**
  - Đặt hồi chiêu nội tại `30000 ms`.
  - Giữ máu tối thiểu `1 HP` (không chết bởi đòn kích hoạt).
  - Gắn `320101` (Cao Su Thể Chất — **miễn nhiễm toàn bộ sát thương trong `3000 ms`**).

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `320100`
- **Thông số:** `CoolTime = FireRateMS (900ms)`, `MpCost = 0`, `FlyRange = 408 px`, `LifeTime = 700 ms` (`Speed ≈ 583 px/s`).
- **Cơ chế:** Bắn 1 viên đạn `physical`, `basic = True`, sát thương `1.0 * Attack`.

### Chiêu E — `320301` (Cự Nhân Chi Thương)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, vùng chữ nhật dài `360 px`, nửa bề rộng `72 px` (`in_strip(360, 72)`).
- **Cơ chế:**
  - Gây `1.24 * Attack` (`physical`) lên mọi địch trong vùng.
  - Đẩy lùi mục tiêu không miễn khống chế đi `240 px` với tốc độ `480 px/s` (`MoveType = 1`, gắn `320311` + `320321`).
  - **Va chạm khi đẩy (`luffy_push`):** Trong quá trình bị đẩy, nếu mục tiêu đụng tường hoặc đụng một tướng khác (mỗi cặp chỉ va chạm 1 lần): dừng đẩy và gây cho mục tiêu (và tướng địch bị đụng trúng) **`5% * target.MaxHP` sát thương** + gắn **`320411` (Choáng `1000 ms`)**.

### Chiêu Space — `320201` (Cao Su Thương)
- **Thông số:** `CoolTime = 25000 ms`, `MpCost = 0`, hình nón bán kính `360 px`, góc `60°` (`in_cone(360, 60)`), thời gian kênh `1000 ms` (5 nhịp mỗi `200 ms`).
- **Cơ chế:**
  - Kênh chiêu `1000 ms`: đứng yên (`Speed = 0`), khóa hành động; nếu bị Silence/ngắt thì gửi `1583` (`SkillStops` `320201`).
  - Lúc bắt đầu (`t = 0`): gắn `320211` (Trói chân `1000ms` trong Python / `200ms` trong XML) lên địch trong nón.
  - Tại các mốc `200, 400, 600, 800, 1000 ms`: mỗi nhịp gây `0.91 * Attack` (`physical`, tổng `4.55x`) cho địch trong hình nón `360px, 60°`, và ở 4 nhịp đầu gắn lại `320211 (200ms)`.
