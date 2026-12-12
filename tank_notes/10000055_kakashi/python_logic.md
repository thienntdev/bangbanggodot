# Đặc tả Logic Python: Kakashi (`10000055`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000055` (`Kakashi` / `复制忍者` / `kakaxi`)
- **Python class:** `KakashiActions`, `KakashiWood` ([kakashi_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/kakashi_actions.py)), `BorrowedKits` ([kakashi_borrowing.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/kakashi_borrowing.py)), `BorrowedE` ([borrowed_e.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/borrowed_e.py)), và [`melee_common.py`](file:///f:/Work/bangbang-godot/BangBang_Offline/server/melee_common.py)
- **Vai trò:** Sát Thủ Sao Chép Linh Động (`type: 2`, `cls: 1`, `hard: 3` — `garage.json`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho đánh thường (`330100`), Kamui nổ (`330301`), Raikiri (`330401`); **Chuẩn (`true`)** cho Lôi Độn (`330141`) và sát thương phụ kỹ năng (`+50%` theo mô tả `330401`).
- **Tài nguyên:** `MaxMP = 150` (Chakra), hồi `+5 MP / 1000 ms` (`kakashi_regen`), kỹ năng trúng tank địch hồi `+10 MP`.

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1–Lv6)

| Thuộc tính | Lv1 | Lv4 | Lv6 |
| --- | --- | --- | --- |
| HP (`iHp`) | `2225` | `2626` | `3115` |
| Công Vật lý (`iAttack`) | `252` | `298` | `353` |
| Xuyên Vật lý (`iCentesis`) | `49` | `49` | `49` |
| Giáp Vật lý (`iArmor`) | `147` | `147` | `147` |
| Công Năng lượng (`iEgAtk`) | `252` | `298` | `353` |
| Xuyên Năng lượng (`iEgCtsis`) | `49` | `49` | `49` |
| Giáp Năng lượng (`iEgArmor`) | `165` | `165` | `165` |
| Tốc bắn (`iFireInterv`) | `1000 ms` | `1000 ms` | `1000 ms` |
| Tốc chạy (`iSpeed`) | `170` | `170` | `170` |
| Tầm bắn (`nFireRange`) | `408 px` | `408 px` | `408 px` |
| MP / Hồi MP | `150` / `5 MP / 1000 ms` | `150` / `5 MP / 1000 ms` | `150` / `5 MP / 1000 ms` |

### Bảng Skill IDs, Buff IDs, Object IDs & Skins

- **Skill IDs:** `330100 (Thập Tự Phi Tiêu — đánh thường)`, `330101 (Thế Thân Thuật — nội tại)`, `330141 (Lôi Độn Thuật — đánh thường cường hóa)`, `330201 (Bí Nhẫn Đồng Thuật — chiêu E)`, `330301 (Không Gian Kamui — chiêu Space)`, `330311 (Đóng Không Gian Kamui sớm)`, `330401 (Lưỡi Đao Raikiri — chiêu R)`, `330411 (Hiệu ứng va chạm Raikiri)`.
- **Buff IDs:** `330101..330103 (3 buff nội tại khi spawn; 330105 là CD 30s miễn tử)`, `330111 (Cường hóa đòn đánh thường thành Lôi Độn 2500ms)`, `330122 (Ấn Kamui +5%/tầng theo mô tả 330401, tối đa 5 tầng, 5000ms)`, `330131 (Ẩn thân Thế Thân 2500ms)`, `330132 (Bất tử Thế Thân 500ms)`, `330133 (+50% tốc chạy Thế Thân 2500ms)`, `330135 (Xuyên vật thể 1000ms)`, `330143 (Biến mất Lôi Độn 500ms — không thể chọn/bất tử/bị khóa)`, `330145 (Tê liệt Lôi Độn 250ms)`, `330202 (Mắt Sharingan 1000ms trên mục tiêu bị sao chép)`, `330203 (Đang giữ chiêu E sao chép)`, `330304 (Bất động Kamui 300ms)`, `330305 (Giảm 99% ST VL/NL & miễn ST chuẩn 300ms)`, `330307 (Đổi Space sang 330311)`, `330308 (Khóa đóng sớm Space 1000ms)`, `330402 (Lướt va chạm Raikiri 1000ms)`, `50353 (Marker MOVE_DASH)`, `330403 (Phản đòn Thế Thân nếu trúng kỹ năng 2000ms)`, `330412 (Làm chậm -50% Raikiri 2000ms)`.
- **SceneItem / NPC IDs:** `330142 (Lôi Độn điểm xuất phát 700ms)`, `330144 (Lôi Độn điểm đáp 500ms)`, `330151 (Cảnh báo Lôi Độn 450ms)`, `330301 (Tiền hiệu ứng mở Kamui 250ms)`, `330302 (Vùng Kamui 1 — nổ khi kết thúc)`, `330303 (Vùng Kamui 2)`, `20003 (Cọc gỗ Thế Thân 2500ms)`.
- **Skins (`ItemTemplate_table.xml`):**
  - `383` (Mặc định), `384` (`2905511 (Kakashi 2)` Lv4), `385` (`2905512 (Kakashi 3)` Lv5).
  - `10644` (`2905514 (Thượng Nhẫn VI)` / `pf01`) → `470100..470412`, `20003 -> 20013`.

---

## 2. Chi tiết từng chiêu thức, Bị động & Phi chức năng (Python)

### 2.1. Bị động — `330101..330103 (Thế Thân Thuật)` & `330122 (Ấn Kamui)`
- `on_spawn`: gắn `330101`, `330102`, `330103`, chạy `kakashi_regen` `+5 MP / 1000ms`.
- Khi kỹ năng (`not basic`, `not reflected`, `not npc`) gây mất HP lên tank địch: hồi `+10 MP` và cộng `1` tầng `330122` (`5000ms`, tối đa 5 tầng).
- Khi chịu sát thương chí tử (`prevent_lethal_hit` / `commit_hp`, CD `30000ms`): giữ `1 HP`, `cleanse`, sinh `20003 (Cọc gỗ Thế Thân 2500ms)`, gắn `330131 (2500ms)` + `330132 (500ms)` + `330133 (2500ms)` + `330135 (1000ms)`. Phá `330131` nếu tấn công hoặc nhận sát thương mất HP.

### 2.2. Đánh thường — `330100 (Thập Tự Phi Tiêu)` / `330141 (Lôi Độn Thuật)`
- Guard `start == dest` (`return []`).
- **Dạng thường (`330100`):** `408px`, `LifeTime 700ms` (`Speed ≈ 583`), `1.0 * EnergyAtk` (`energy`, `basic=True`).
- **Cường hóa (`330141` khi có `330111`):**
  1. `t=0`: Gỡ `330111`, đổi slot 0 về `330100`, đặt cảnh báo `330151 (450ms)`, vào trạng thái `ready` `50ms` (`Ready: 1`, `_speed=0`, `blocked=True`).
  2. `t=50ms` (`kakashi_ready`): Phát `Ready: 0`, dịch chuyển `blink_destination(aimed(start, dest, 300))`, đặt `330142 (700ms)` và `330144 (500ms)`, vào trạng thái `vanish` `500ms` (`330143`, miễn sát thương, miễn CC, không thể chọn, khóa hành động & di chuyển).
  3. `t=550ms` (`kakashi_thunder`): Thoát `vanish`, gỡ `330143`, giáng sét bán kính `120px` gây `1.0 * EnergyAtk` sát thương chuẩn (`true`, `basic=True`) và tê liệt `250ms` (`330145`).

### 2.3. Chiêu E — `330201 (Bí Nhẫn Đồng Thuật)` & `BorrowedKits`
- Tiêu hao `10 MP`, CD `10000ms`, tầm `960px`.
- Guard sao chép: `target != None`, `target.alive`, `not target.is_untargetable()` (cấm copy địch đang ẩn thân/biến mất), `not npc`, `tank_id != 10000055`, `dist <= 960`, địch phải visible (`team_visible`).
- Gắn `330202 (1000ms)` lên mục tiêu, `330203` lên bản thân, đổi slot 1 sang chiêu E của tank mục tiêu, cường hóa `330111`.
- Khi thi triển chiêu mượn (`view.run('cast', 1, ...)`): dùng chỉ số của Kakashi (`borrowed_e.py`), hỗ trợ các chuỗi 2 nhịp (như E1 → E2) cho tới khi hoàn thành chuỗi rồi mới trả slot 1 về `330201` kèm phần CD còn lại.

### 2.4. Chiêu Space — `330301 (Không Gian Kamui)` → `330311 (Đóng sớm)`
- Tiêu hao `75 MP`, CD `30000ms`.
- Tiến trình 2 bước trước khi mở: `50ms` `ready` (`Ready: 1 -> Ready: 0`) → đặt tiền hiệu ứng `330301` trong `250ms` → mở vùng `330302` (`DestroyOnExpire=true` khi hết hạn nổ) + `330303` (`3000ms`), gắn `330307` + `330308` (`1000ms`).
- Mỗi `250ms`: gắn `330304 (Bất động)` + `330305 (99% DR + miễn ST chuẩn)` cho mọi mục tiêu trong `192px` (cả phe mình & địch). Mỗi `1000ms` (3 lần): hồi `0.75 * EnergyAtk` nếu Kakashi đứng trong `192px`.
- Hết `3000ms`: nổ `192px` gây `3.39 * EnergyAtk` (`energy`) (+ `0.50 * EnergyAtk` chuẩn theo mô tả `330401`), kích hoạt hồi `10 MP` + `330122`. Đóng sớm bằng `330311` (sau `>= 1000ms`) hoặc chết: gỡ ngay `330302/330303` & gỡ `330304/330305` khỏi các mục tiêu bên trong, không gây nổ.

### 2.5. Chiêu R — `330401 (Lưỡi Đao Raikiri)`
- Tiêu hao `25 MP`, CD `8000ms`, guard `start == dest`.
- Lướt tối đa `480px` tốc độ `720 px/s` (`MoveType = 3`, `50353`, `330402`), gắn `330403 (2000ms)` & `330111 (2500ms)`.
- Dừng ngay tại **kẻ địch đầu tiên** va phải dọc đường lướt (`kakashi_dash` mỗi `20ms`), phát `330411`, nổ tròn `144px`: `1.75 * EnergyAtk` (`energy`) (+ `0.50 * EnergyAtk` chuẩn), `330412 (-50% tốc, 2s)`, đẩy lùi **`72px` hướng tâm ra ngoài** từ điểm va chạm (`Speed = 480`). Nếu lướt hết không chạm ai → không nổ sát thương. Trong `2000ms` (`330403`), nhận sát thương kỹ năng → kích hoạt Thế Thân (`lethal=False`).
