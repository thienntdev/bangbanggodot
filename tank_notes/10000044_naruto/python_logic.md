# Naruto (`10000044`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000044`
- **Tên:** Naruto (`Tuyền Qua` / `NarutoActions`)
- **Vai trò:** Sát thủ / Khống chế / Cơ động (`刺客 控制 爆发`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ đòn đánh và kỹ năng; riêng đòn thứ 4 của Phân Thân Liên Đạn (`318211`) gây `10% MaxHP` mục tiêu dưới dạng **Sát thương chuẩn (`true`)**.
- **Hệ tài nguyên / Mana (Chakra):**
  - **Có dùng MP (`MaxMP = 100`)**, tự hồi `+10 MP` mỗi `3000 ms` (`iMpRecover=10`, `iMpRecInterv=3000`).
  - Tiêu hao từng chiêu: Đánh thường `0 MP`, E `25 MP`, Space `50 MP`, R `25 MP`.
  - Hồi MP chủ động: đánh thường trúng địch `+5 MP`, R trúng địch `+25 MP`, hạ gục/hỗ trợ `+50 MP`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2575` | |
| Công Vật Lý (`iAttack`) | `239` | Chỉ số scale chính |
| Xuyên Vật Lý (`iCentesis`) | `47` | |
| Giáp Vật Lý (`iArmor`) | `165` | |
| Công Năng Lượng (`iEgAtk`) | `107` | |
| Xuyên Năng Lượng (`iEgCtsis`) | `18` | |
| Giáp Năng Lượng (`iEgArmor`) | `135` | |
| Tốc chạy (`iSpeed`) | `160` | |
| Tốc bắn (`iFireInterv`) | `850 ms` | |
| Tầm bắn (`nFireRange`) | `480 px` | |
| MP / Hồi MP | `100` / `+10 mỗi 3s` | Chakra |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `318100` (Phong Kiếm) / `318211` (Phân Thân Liên Đạn) | Đạn `1.0x` (hoặc `1.5x` + 50% hút máu khi Cửu Vĩ); `+5 MP` & giảm CD khi trúng |
| `1` (E) | `318201` (Phân Thân Tứ Liên Đạn) | `25 MP`, giảm 50% sát thương nhận `2.5s`, 4 phát `318211` xuyên |
| `2` (Space) | `318301` (Toàn Phong Thủ Lý Kiếm) | `50 MP`, gồng `0.5s`, nổ `3.5x` + xoáy 8 nhịp `0.5x` |
| `3` (Bị động) | `318101` (Nhân Trụ Lực) | Hạ gục/hỗ trợ `+50 MP` + vào Cửu Vĩ `5s` |
| `10` (R) | `318401` (Loa Toàn Hoàn) | `25 MP`, lướt `480px` hất/kéo `1.96x`, lùi `240px` + hồi `25 MP` |

---

## 2. Bị động / Nội tại chính: Nhân Trụ Lực (`318101`..`318103`)

- **Khởi tạo (`on_spawn`):** Gắn `318101`, `318102`, `318103` và hồi `+10 MP` mỗi `3000 ms`.
- **Trên mỗi đòn đánh thường (`_basic_hit` của `318100` / `318211`):**
  - Đốt `5 MP` mục tiêu (nếu có) và hồi **`+5 MP`** cho Naruto.
  - Giảm hồi chiêu 3 chiêu E/Space/R đi `5%` giá trị gốc (`E: -250ms`, `Space: -1250ms`, `R: -400ms`).
  - Nếu mục tiêu đang có `318313` (từ xoáy Space): đòn đánh thường gây **`1.5x`** sát thương.
- **Hạ gục hoặc Hỗ trợ (`on_target_death`, cửa sổ `5000ms`):**
  - Hồi **`+50 MP`** và kích hoạt trạng thái **Cửu Vĩ (`318111..318117`, `5000 ms`)**: `+100%` tốc đánh, `+100%` tốc chạy, giảm CD, đánh thường gây `1.5 * Attack` và hút máu `50%`.

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `318100` (Phong Kiếm)
- **Thông số:** `CoolTime = FireRateMS (850ms)`, `MpCost = 0`, `FlyRange = 408 px`, `LifeTime = 700 ms` (`Speed ≈ 583 px/s`).

### Chiêu E — `318201` (Phân Thân Tứ Liên Đạn)
- **Thông số:** `CoolTime = 5000 ms`, `MpCost = 25`.
- **Cơ chế:**
  - Gắn `318201` (`5000ms`, đổi đánh thường sang `318211` qua `1579`) và `318202` (Giảm `50%` sát thương nhận trong `2500 ms`), nạp `4` phát `318211`.
  - **Đạn cường hóa `318211`:** tầm `480 px`, `LifeTime = 500 ms` (`Speed = 960 px/s`), **xuyên mục tiêu & xuyên tường**, sát thương `0.75 * Attack * (0.75 + min(1, dist/480))` (càng xa càng đau, tới `1.75x`).
  - Tích cộng dồn lên cùng mục tiêu trong `1500 ms`: lần 1 `318212` (-25% tốc chạy), lần 2 `318213` (-50%), lần 3 `318214` (-75%), lần 4 → gỡ `318212..318214`, gây `10% MaxHP` chuẩn (`true`) và gắn `318216` (Hất tung / Choáng `1000 ms`).

### Chiêu Space — `318301` (Toàn Phong Thủ Lý Kiếm)
- **Thông số:** `CoolTime = 25000 ms`, `MpCost = 50`, `Ready = 500 ms`, `FlyRange = 528 px`, `LifeTime = 500 ms` (`Speed = 1056 px/s`).
- **Cơ chế:**
  - Gồng `500 ms` (đứng yên; bị CC cứng hoặc Silence hủy và trả CD `5000 ms` + `1583`).
  - Bắn phi tiêu `318301` xuyên tường; khi trúng địch hoặc hết tầm → nổ bán kính `144 px` gây `3.5 * Attack` (`physical`), gắn `318302` (Câm lặng `1000ms`) và `318303` (Làm chậm `-50%` `2000ms`).
  - Đặt xoáy `318304` tại điểm nổ trong `4000 ms` (8 nhịp mỗi `500 ms`): mỗi nhịp gây `0.5 * Attack` (`physical`, `periodic=True`) + `318311` (Làm chậm cộng dồn) + `318313` (+50% sát thương đánh thường nhận).

### Chiêu R — `318401` (Loa Toàn Hoàn)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 25`, lướt `480 px` tốc độ `960 px/s` (`MoveType = 3`).
- **Cơ chế:**
  - Gắn `318402` (Hấp thụ đạn `1000ms`) và `318416` (Buff lướt).
  - Nếu chạm địch dọc đường: dừng lướt, nổ `144 px` gây `1.96 * Attack` (`physical`), kéo địch trong `72..144 px` về `72 px`, trói `318413` (`1000 ms`), hồi **`+25 MP`**, gắn `318414` (+50% tốc đánh `3s`) + `318415` (+50% tốc chạy `3s`), và lùi ngược `240 px` (`Speed = 960`, `MoveType = 4`).
