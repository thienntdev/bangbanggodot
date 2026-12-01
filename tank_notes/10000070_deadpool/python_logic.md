# Đặc tả Logic Python: Deadpool (`10000070`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000070`
- **Tên:** Deadpool (`死亡侍者` / `sishi`)
- **Python class:** `DeadpoolActions` ([deadpool_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/deadpool_actions.py))
- **Vai trò:** Chiến binh / Tái sinh / Bắt lẻ (`战士 重生 爆发`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho Đánh thường (`344100`), E1 (`344201`), Space (`344301` và va chạm tường/địch); riêng E2 tái kích hoạt (`344202`) gây **Sát thương chuẩn (`true`)** theo % HP đã mất của mục tiêu.
- **Hệ tài nguyên / Mana:** **Không tiêu hao Mana khi tung chiêu** (`MpCost = 0` cho toàn bộ chiêu; `MP = 100` trong `TankConfig` chỉ mang tính cấu hình nền).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1 & `TankBaseTemplate_table.xml`)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `3250` |
| Công Vật lý (`iAttack`) | `234` |
| Xuyên Vật lý (`iCentesis`) | `35` |
| Giáp Vật lý (`iArmor`) | `212` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `207` |
| Tốc bắn (`iFireInterv`) | `850 ms` |
| Tốc chạy (`iSpeed`) | `170` |
| Tầm bắn (`nFireRange`) | `336 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID (Base) | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `344100 (Bắn tỉa / Đánh thường)` | Đạn vật lý cơ bản |
| `1` (E) | `344201 (Dấu Ấn Hủy Diệt)` → `344202 (Thuấn Di Truy Hồn)` | Đổi slot tạm sang `344202` khi đánh trúng dấu ấn |
| `2` (Space) | `344301 (Song Đao Đỏ)` | Chém và đẩy lùi mục tiêu |
| `10` (R) | `344101 (Tái Sinh Bất Diệt)` | Kích hoạt cửa sổ hồi sinh 2 giây (`nSkill4` / `SLOTS[10]`, không có slot 3 passive riêng) |

- **External / Skin IDs:**
  - Base / nâng cấp: `523` (Lv1–3), `524` (item `2907021`), `525` (item `2907022`), `344` (item `2904911`).
  - Skin bộ hiệu ứng riêng (`_pf01`): `10618` (item `2907011`, bộ skill/buff `450xxx`).

---

## 2. Cơ chế Sinh tồn & Tái Sinh (`on_spawn`, `commit_hp`, `attr_bonus`)

1. **Khởi tạo (`on_spawn`):**
   - Reset `ready = None`, `rebirth = None`, `mark = None`, `untargetable = False`, `damage_immune = False`.
   - Gửi đồng bộ slot 1 (`_cooldown(1, True)`) về `344201 (Dấu Ấn Hủy Diệt)`.
2. **Chống chết & Tái sinh (`commit_hp` khi đang có buff `344101 (Cửa sổ Tái Sinh Bất Diệt 2000ms)`):**
   - Nếu `self.alive` và lượng máu sau sát thương về `0` (`hp == 0`) trong khi có `344101 (Cửa sổ Tái Sinh Bất Diệt 2000ms)` và chưa ở trạng thái `rebirth`:
     - Không tính tử vong: không thưởng kill, không cộng điểm, không đặt lịch hồi sinh thường.
     - Gọi `prepare_displacement(..., interrupt=False)`, `interrupt` chiêu đang gồng `344202 (Thuấn Di Truy Hồn)` nếu có, xóa `344101 (Cửa sổ Tái Sinh Bất Diệt)`, giải sạch khống chế (`cleanse`), khóa đứng tại chỗ.
     - Đặt `rebirth` kéo dài `1000 ms`, bật `untargetable = True`, `damage_immune = True`, khóa di chuyển (`_speed = 0`), khóa tấn công/kỹ năng (`blocked`), chặn buff từ địch (`reject_buff`) và chặn hồi máu khác (`restore_hp`).
     - Giữ HP = `1`, gắn buff `344103 (Bất tử 1000ms)` và `344104 (Biến mất 1000ms)`, gửi `MoveType=5` dừng tại chỗ và `sync_speed`.
3. **Trở lại chiến trường sau `1000 ms` (`_event` `'deadpool_return'`):**
   - Tắt `rebirth`, khôi phục `damage_immune` và `untargetable`.
   - Gỡ `344103 (Bất tử 1000ms)` và `344104 (Biến mất 1000ms)`.
   - Hồi HP lên **50% MaxHP** (`self.max_hp * 0.5`).
   - Gắn các buff sau hồi sinh lên bản thân:
     - `344106 (Hiệu ứng Tái Sinh 2000ms)`
     - `344108 (Miễn khống chế cứng 4000ms)`
     - `344109 (+50% Tốc chạy 4000ms)`
     - `344110 (-50% Sát thương nhận vào 4000ms)`
     - Cộng dồn vĩnh viễn tối đa **3 tầng** (`PersistTime = -1`, `StackCount = 3`):
       - `344111 (-10% thời gian hồi sinh thường/tầng)`
       - `344112 (+10% Công vật lý/tầng trong XML + 5%/tầng trong Python attr_bonus = +15% Công vật lý/tầng)`
       - `344113 (-10% Sát thương nhận vào/tầng)`
   - Tạo vật thể sân `344107 (Hiệu ứng vùng Tái Sinh)` tại vị trí hiện tại, tự hủy sau `1000 ms` (`object_expire`).

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `344100 (Bắn tỉa)`
- **Slot:** `0`
- **Hồi chiêu:** `fire_interval(now)` (gốc `850 ms`)
- **Tầm bắn / Thời gian bay:** `FlyRange = 336 px`, `LifeTime = 600 ms` (`Speed ≈ 560 px/s`)
- **Sát thương:** `1.0 * Attack` (`physical`, `basic=True`, có thể chí mạng)

### 3.2. Chiêu E — `344201 (Dấu Ấn Hủy Diệt)` & `344202 (Thuấn Di Truy Hồn)`
- **Giai đoạn 1 (`344201 (Dấu Ấn Hủy Diệt)`):**
  - **Hồi chiêu:** `6000 ms`, `MpCost = 0`
  - **Đạn:** `FlyRange = 600 px`, `LifeTime = 600 ms` (`Speed = 1000 px/s`), `Width = 48 px`, **xuyên tường** (`through_walls=True`), **không xuyên nhiều tướng** (chạm địch đầu tiên).
  - **Sát thương:** `1.85 * Attack` (`physical`).
  - **Khi đạn trúng địch (`on_bullet_hit`):**
    - Gắn lên địch `344211 (Dấu ấn hủy diệt 6000ms, chỉ 1 mục tiêu của caster)`.
    - Nếu gắn thành công: lưu `self.mark` (gồm `target`, `target_generation`, `version`), gắn lên bản thân `344212 (Đổi slot E sang 344202 trong 6000ms)` và gửi `1579` đổi slot 1 sang `344202 (Thuấn Di Truy Hồn)` với `end = 0`.
  - **Tự đồng bộ mất dấu ấn (`update` / `remove_buff`):** Nếu mục tiêu chết, hết hạn `344211 (Dấu ấn hủy diệt)` hoặc gỡ `344212 (Đổi slot E)`, xóa `self.mark` và trả slot 1 về `344201 (Dấu Ấn Hủy Diệt)`.
- **Giai đoạn 2 (`344202 (Thuấn Di Truy Hồn)`):**
  - **Điều kiện kích hoạt:** Có `self.mark`, có `344212 (Đổi slot E)`, mục tiêu còn sống, không `untargetable`, vẫn có `344211 (Dấu ấn hủy diệt)`, khoảng cách `<= 600 px`, và đồng đội nhìn thấy (`team_visible`). Không tốn hồi chiêu riêng.
  - **Gồng ngắn (`50 ms`):** Xóa `344212 (Đổi slot E)`, phát `SkillEvent` với `ready=1` và đặt lịch `deadpool_recast` sau `50 ms`.
  - **Ngắt chiêu (`interrupt` / `on_control` / `update`):** Nếu trong `50 ms` bị CC (`EffectType` trong `30, 35, 66`) hoặc bị khóa slot 1 (`skill_sealed`) hoặc kích hoạt `rebirth`, hủy recast và gửi `1583` (`344202`).
  - **Thực thi sau `50 ms` (`_event` `'deadpool_recast'`):**
    - Kiểm tra lại mục tiêu còn sống, không `untargetable`, còn `344211 (Dấu ấn hủy diệt)`.
    - Dịch chuyển (`blink_destination`) tới cạnh mục tiêu (`MoveType = 5`), phát `SkillEvent` `344202 (Thuấn Di Truy Hồn)`.
    - Gây **25% lượng HP đã mất** của mục tiêu (`(target.max_hp - target.hp) * 0.25`) dưới dạng **Sát thương chuẩn (`true`)**.
    - Gắn lên bản thân: `344204 (+50% Tốc chạy 2000ms)` và `344206 (Xuyên vật cản 2000ms)`.
    - Gắn lên mục tiêu: `344205 (Hiệu ứng phản hồi 500ms)` và `344207 (-50% Sát thương gây ra 2000ms)`.

### 3.3. Chiêu Space — `344301 (Song Đao Đỏ)`
- **Hồi chiêu:** `15000 ms`, `MpCost = 0`, chọn 1 mục tiêu địch (`target_id`) trong tầm `168 px` (`team_visible`).
- **Sát thương chém ban đầu:** `3.58 * Attack` (`physical`).
- **Đẩy lùi (`_push`):**
  - Nếu mục tiêu còn sống và không `cc_immune`:
  - Hướng đẩy: từ vị trí Deadpool hướng qua vị trí mục tiêu, quãng đường `480 px` (cắt qua `wall_contact(..., radius=36)`), tốc độ `720 px/s` (`MoveType = 1`, `forced_until = now + duration`).
  - Gắn `344303 (Trạng thái đang bị đẩy 1000ms / theo duration)` lên mục tiêu bị đẩy.
  - Theo dõi va chạm từng `20 ms` (`deadpool_push`):
    - Kiểm tra va chạm với các tướng địch khác (`actor_contact(..., radius=72)`), mỗi cặp `(other.id, other.generation)` chỉ tính **1 lần** (`hits` set).
    - Mỗi lần va vào 1 địch khác: gây `2.5 * Attack` (`physical`) cho **cả `target` và `other`**, đồng thời gắn `344305 (Hất tung / Choáng 1500ms)` cho cả hai (nhưng vẫn giữ chuyển động đẩy tiếp của `target` nếu `target` còn sống).
    - Khi kết thúc đẩy (`now >= end`): xóa `344303 (Trạng thái đang bị đẩy)`, dừng mục tiêu (`MoveType = 5`). Nếu đường đẩy có va tường (`cast['wall']`), gây thêm `2.5 * Attack` (`physical`) lên `target` và gắn `344307 (Choáng va tường 1500ms)`.

### 3.4. Chiêu R — `344101 (Tái Sinh Bất Diệt)`
- **Slot:** `10`
- **Hồi chiêu:** `8000 ms`, `MpCost = 0`
- **Hiệu ứng:** Phát `SkillEvent` `344101` và gắn buff `344101 (Cửa sổ Tái Sinh Bất Diệt 2000ms)` lên bản thân. Nếu chịu sát thương chí tử trong `2000 ms` này sẽ kích hoạt chuỗi Tái Sinh ở mục 2.
