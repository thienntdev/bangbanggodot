# Thợ Săn Thời Gian (`10000050`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000050`
- **Tên:** Thợ Săn Thời Gian (`Thời Không Liệp Nhân` / `TimeHunterActions`)
- **Vai trò:** Pháp sư / Khống chế diện rộng / Quấy rối (`法师 群控 骚扰`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho toàn bộ đòn đánh và kỹ năng.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `325100`, `325201`, `325601`, `325501`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2800` | |
| Công Vật Lý (`iAttack`) | `107` | |
| Xuyên Vật Lý (`iCentesis`) | `18` | |
| Giáp Vật Lý (`iArmor`) | `162` | |
| Công Năng Lượng (`iEgAtk`) | `250` | Chỉ số scale chính |
| Xuyên Năng Lượng (`iEgCtsis`) | `29` | |
| Giáp Năng Lượng (`iEgArmor`) | `162` | |
| Tốc chạy (`iSpeed`) | `160` | |
| Tốc bắn (`iFireInterv`) | `1050 ms` | |
| Tầm bắn (`nFireRange`) | `480 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `325100` (Chất Tử Pháo) | Đạn năng lượng `1.0x` |
| `1` (E) | `325201` (Hồi Ngược Thời Gian) | Đánh dấu vị trí & HP hiện tại; sau `3.5s` quay về & hồi lại HP |
| `2` (Space) | `325601` (Thời Không Hắc Động) | Kênh `3s` (10 nhịp) hút địch trong `264px` & gây `1.26x..0.63x` |
| `3` (Bị động) | `325401` (Phản Chấn Thời Không) | Bị đánh thường trúng → phản sóng `192px` `1.5x` + chậm `25%` (CD `1s`) |
| `10` (R) | `325501` -> Recast `325701` | Đặt trùng động `3.8s` nổ `192px` `3.24x`; Recast `325701` dịch chuyển tới trùng động |

---

## 2. Bị động / Nội tại chính: Phản Chấn Thời Không (`325401`)

- **Khởi tạo (`on_spawn`):** Gắn `325401`.
- **Cơ chế (`on_basic_damage`, CD `1000 ms`):** Khi bị đòn đánh thường trúng và còn sống:
  - Gắn `325412` (`500ms`) lên bản thân.
  - Phát xung bán kính `192 px` quanh thân: gây `1.5 * EnergyAtk` (`energy`) và gắn `325413` (Làm chậm `-25%` trong `1000 ms`) lên mọi địch trong tầm.

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `325100` (Chất Tử Pháo)
- **Thông số:** `CoolTime = FireRateMS (1050ms)`, `MpCost = 0`, `FlyRange = 480 px`, `LifeTime = 850 ms` (`Speed ≈ 565 px/s`).
- **Cơ chế:** Bắn đạn `energy`, `basic = True`, `1.0 * EnergyAtk`.

### Chiêu E — `325201` (Hồi Ngược Thời Gian)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, tổng thời gian `3500 ms`.
- **Cơ chế:**
  - Lưu lại vị trí `pos` và lượng HP tại thời điểm bấm E, đặt SceneItem `325221` tại `pos`.
  - Gắn `325201`, `325202` (-50% hiệu ứng bất lợi? `3500ms`), `325211` (+50% tốc chạy `3500ms`), `325212` (`2000ms`); trong `2s` đầu miễn nhiễm câm lặng.
  - Sau `2000 ms`: gắn `325213` (`1500ms`).
  - Sau `3500 ms`: dịch chuyển (`blink_destination`, `MoveType = 5`) quay lại `pos`, đặt lại HP về mức đã lưu (`min(max_hp, saved_hp)`), xóa `325221` và các buff `3252xx`.

### Chiêu Space — `325601` (Thời Không Hắc Động)
- **Thông số:** `CoolTime = 30000 ms`, `MpCost = 0`, `Ready = 200 ms`, bán kính `264 px`, 10 nhịp sát thương mỗi `300 ms` (tổng `3000 ms`).
- **Cơ chế:**
  - Gồng `200 ms` (đứng yên), đặt SceneItem `325614`, gắn `325611`, `325612`, `325613`.
  - Tại `index = 0..10` (mỗi `300 ms`):
    - Bản thân nhận `325605` (Giảm 50% sát thương nhận `500ms`) và `325613` (`500ms`).
    - Với địch trong `264 px`: ở `index = 1..10` gây `EnergyAtk * (1.26 - 0.63 * dist / 264)` (`energy`, `periodic=True`); ở `index = 0..9` gắn `325601, 325603 (-75% slow), 325604, 325607` và hút nhẹ địch về tâm (`72px`).
  - Kết thúc ở `index = 10` (hoặc khi bị Silence/Stun): gửi `1583` (`SkillStops` `325601`), xóa `325614`, gắn `325621` (`100ms`).

### Chiêu R — `325501` -> Recast `325701` (Trùng Động Thời Không)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, tầm đặt `480 px` (Recast tối đa `600 px`), thời gian nổ `3800 ms`.
- **Cơ chế:**
  - Đặt cảnh báo `325501` (`300ms`) -> chuyển thành NPC/Object `325511` tại `dest`, và đặt `325504` (`3800ms`).
  - Gắn `325502` (`3500 ms`, đổi slot 10 sang **Recast `325701`** qua `1579`) và `325503` (khóa slot `300ms`).
  - **Recast `325701` (trong `3500ms`):** Gồng `50 ms` rồi dịch chuyển ngay (`blink_destination`, `MoveType = 5`) tới `dest`, trả slot 10 về `325501`.
  - **Nổ tại `3800 ms`:** Xóa trùng động và nổ bán kính `192 px` gây `3.24 * EnergyAtk` (`energy`) + gắn `325522` (Làm chậm `-50%` trong `1500 ms`).
