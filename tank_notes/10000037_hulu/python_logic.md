# Hồ Lô (`10000037`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000037`
- **Tên:** Hồ Lô (`Hồ Lô` / `HuluActions`)
- **Vai trò:** Hỗ trợ / Khiên / Hồi máu diện rộng / Triệu hồi tháp pháo (`辅助 护盾 群疗`)
- **Hệ sát thương:** **Năng lượng (`energy`)** — tất cả sát thương và lượng hồi máu/khiên đều nhân theo `EnergyAtk` (`iEgAtk`) và xuyên giáp năng lượng (`EnergyPen` / `iEgCtsis`).
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho toàn bộ skill `311100`, `311201`, `311301`, `311401`; Python không kiểm tra/trừ MP). Trong `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2525` | |
| Công Vật Lý (`iAttack`) | `107` | Không dùng cho bộ chiêu |
| Xuyên Vật Lý (`iCentesis`) | `18` | |
| Giáp Vật Lý (`iArmor`) | `150` | |
| Công Năng Lượng (`iEgAtk`) | `227` | Chỉ số scale chính (bị động, E, Space, R) |
| Xuyên Năng Lượng (`iEgCtsis`) | `31` | |
| Giáp Năng Lượng (`iEgArmor`) | `149` | |
| Tốc chạy (`iSpeed`) | `160` | |
| Tốc bắn (`iFireInterv`) | `950 ms` | |
| Tầm bắn (`nFireRange`) | `480 px` | |

### Bảng ID Kỹ năng (`SLOTS`) & Skin (`TankExternalTemplate`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `311100` (Lá Hồ Lô) | Đạn năng lượng cơ bản |
| `1` (E) | `311201` (Cức Thứ Thủy Thuẫn) | Khiên đồng minh + tăng công + chuyển hóa khiên thành máu |
| `2` (Space) | `311301` (Thanh Mộc Bảo Hồ) | Đặt vùng hồi máu + giảm sát thương + Bá Thể |
| `3` (Bị động) | `311101` (Hóa Sinh Thuật) | Buff nội tại kích hoạt xung hồi máu `311111` |
| `10` (R) | `311401` (Y Dạng Họa Hồ) | Triệu hồi trụ NPC `20017` (Hồ Lô Pháo Tháp) |

- **External / Skin IDs (`TankExternalTemplate`):** `223` (Mặc định), `224` (`2903711` — skin mở khóa Lv.4), `225` (`2903712`), `10700` (External mở rộng), cùng dùng `Npc:20017;Skill:311411;311111;`.

---

## 2. Bị động / Nội tại chính & Bị động kèm chiêu

### Nội tại: Hóa Sinh Thuật — `311101` (Hóa Sinh Thuật) & `311111` (Xung hồi máu Hóa Sinh Thuật)
- **Khởi tạo (`on_spawn`):** Gắn buff `311101` (Hóa Sinh Thuật, `iPersistTime = -1`, `iCoolTime = 3000ms`, `iDeadExist = 1`) và lên lịch event `hulu_passive` mỗi `3000ms`.
- **Cơ chế:** Mỗi `3000ms` (khi còn sống, đúng `generation`), phát skill visual `311111` (Xung hồi máu Hóa Sinh Thuật) tại vị trí bản thân và hồi `0.5 * EnergyAtk` máu cho **tất cả đồng minh còn sống** (gồm cả bản thân) trong bán kính `360 px`.
  *(Lưu ý: XML `311101` mô tả text "4 giây" nhưng Python và `BuffTemplate` `311101` đều dùng `3000ms`.)*

### Bị động kèm chiêu
- **E (`311201`):** Trong lúc còn khiên `311201` (Cức Thứ Thủy Thuẫn), mục tiêu được tăng `+10% Attack` qua `311202` (Tăng công vật lý 10% - 6s) và `+10% EnergyAtk` qua `311203` (Tăng công năng lượng 10% - 6s); đồng thời `311204` (HoT chuyển hóa khiên mỗi 1200ms) đánh dấu chu kỳ chuyển hóa khiên còn lại thành máu.
- **Space (`311301`):** Vùng `264 px` cấp đồng thời `311312` (Giảm 25% sát thương nhận - 550ms) và `311313` (Bá Thể - miễn khống chế 550ms).

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `311100` (Lá Hồ Lô)
- **Thông số:** `CoolTime = FireRateMS (950ms)`, `MpCost = 0`, `FlyRange = 480 px`, `LifeTime = 850 ms` (tốc độ ~`565 px/s`), `Width = 48 px`.
- **Cơ chế:** Bắn 1 viên đạn `school = 'energy'`, `basic = True`, sát thương `1.0 * EnergyAtk`.

### Chiêu E — `311201` (Cức Thứ Thủy Thuẫn)
- **Thông số:** `CoolTime = 6000 ms`, `MpCost = 0`, `Range = 480 px`, `SelectLimit = 1` (chỉ chọn đồng minh hoặc bản thân).
- **Điều kiện:** `target` phải tồn tại, còn sống, cùng phe (`target.camp == self.camp`) và khoảng cách `<= 480 px`.
- **Cơ chế:**
  - Cấp cho `target` khiên `311201` (Cức Thứ Thủy Thuẫn - 6000ms) với giá trị `2.25 * EnergyAtk`.
  - Nếu gắn khiên thành công (đúng `buff_version`), gắn thêm `311202` (+10% Attack 6s), `311203` (+10% EnergyAtk 6s), `311204` (Chuyển hóa khiên 6s).
  - Lên lịch 5 lần `hulu_convert` tại các mốc `+1200ms, +2400ms, +3600ms, +4800ms, +6000ms` (trước khi khiên tự hết hạn): mỗi lần chuyển hóa `min(shield.remaining, 0.45 * EnergyAtk)` thành hồi máu cho `target`; nếu chuyển hóa hết toàn bộ lượng khiên còn lại thì gỡ buff `311201`.

### Chiêu Space — `311301` (Thanh Mộc Bảo Hồ)
- **Thông số:** `CoolTime = 25000 ms`, `MpCost = 0`, `Range = 480 px`, `SelectRange = 264 px`.
- **Điều kiện:** Điểm `dest` nằm trong map và cách vị trí đứng `<= 480 px`.
- **Cơ chế:**
  - Tạo SceneItem `311301` (Thanh Mộc Bảo Hồ) tại `dest`, tồn tại `end = now + 4000 ms`.
  - Ngay khi đặt (`t = 0`): gọi `_area(..., healing=False)` — chưa hồi máu, chỉ gắn `311312` (Giảm 25% sát thương nhận) và `311313` (Bá Thể - miễn khống chế) với thời lượng `min(550, end - now)` cho mọi đồng minh sống trong bán kính `264 px`.
  - Mỗi `500 ms` (`t = 500..4000 ms`): gọi `_area(..., healing=True)` — hồi `0.5 * EnergyAtk` máu cho mọi đồng minh sống trong bán kính `264 px`, đồng thời gia hạn `311312` và `311313` (`min(550, end - now)`).
  - Khi `now >= end`: gọi `remove_object` xóa SceneItem `311301`.

### Chiêu R — `311401` (Y Dạng Họa Hồ)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, `Range = 336 px`.
- **Điều kiện:** `dest` trong map, khoảng cách `<= 336 px`, `clamp_tank_position(dest) == dest` và không chạm tường (`wall_contact(dest, dest, 36) is None`).
- **Cơ chế triệu hồi NPC `20017` (`HuluTurret`):**
  - Sinh 1 trụ `20017` tại `dest` (`Speed = 0`, không thể bị đẩy/kéo bởi `MoveType`, vẫn có thể bị choáng/khống chế).
  - Chỉ số trụ kế thừa `Attack/EnergyAtk/Armor/EnergyDef/Pierce/EnergyPen` tại thời điểm đặt, `MaxHP = 50% MaxHP` của Hồ Lô (`self.max_hp * 0.5`), `FireInterv = 1000 ms`, `Range = 360 px`.
  - Khi xuất hiện (`on_spawn`): gắn `311421` (Trinh sát tàng hình - 10s) và `311431` (Mất 2% MaxHP mỗi giây).
  - **Phản tàng hình (`turret_reveal` mỗi `250 ms`):** Gắn `311422` (Lộ diện 300ms) lên mọi địch còn sống trong bán kính `480 px`.
  - **Tự rã & Tấn công (`turret_tick` mỗi `1000 ms`, `tick = 1..10`):**
    - Ở `tick = 10` (`10000 ms`): trụ tự hủy (`HP = 0`).
    - Ở `tick = 1..9`: trụ tự mất `2% MaxHP`; nếu còn sống, không bị khóa tấn công và tìm được địch gần nhất trong `360 px` không bị tường chắn (`wall_contact is None`) và không untargetable → bắn tia laser `311411` (Hồ Lô Kích Quang) dài tới `360 px` (cắt theo tường), bề rộng tiếp xúc `48 px` (`halfWidth = 24`), gây `0.5 * EnergyAtk` (`school = 'energy'`, `basic = True`) và gắn `311412` (Y Dạng Họa Hồ - làm chậm `-25%` tốc chạy, cộng dồn tối đa 5 tầng mỗi tầng `-5%` trong `2000 ms`, kèm `311413` đánh dấu giảm tốc).
