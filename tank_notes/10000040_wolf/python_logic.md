# Người Sói (`10000040`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000040`
- **Tên:** Người Sói (`Cương Trảo` / `WolfActions`)
- **Vai trò:** Đỡ đòn / Hút máu / Khiêu khích (`肉盾 吸血 生存`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho đòn đánh và sát thương chính; kèm **Sát thương chuẩn (`true`)** từ `% máu đã mất của bản thân` (E `5%`, Space `10%`, R `5%`) và `5% HP hiện tại của mục tiêu` từ nội tại.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `314100`, `314201`, `314301`, `314401`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `4275` | |
| Công Vật Lý (`iAttack`) | `204` | Chỉ số scale chính |
| Xuyên Vật Lý (`iCentesis`) | `26` | |
| Giáp Vật Lý (`iArmor`) | `320` | |
| Công Năng Lượng (`iEgAtk`) | `107` | |
| Xuyên Năng Lượng (`iEgCtsis`) | `18` | |
| Giáp Năng Lượng (`iEgArmor`) | `269` | |
| Tốc chạy (`iSpeed`) | `160` | |
| Tốc bắn (`iFireInterv`) | `950 ms` | |
| Tầm bắn (`nFireRange`) | `336 px` | |

### Bảng ID Kỹ năng (`SLOTS`) & Skin

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `314100` (Lang Trảo) | Đạn vật lý `1.0x`, hút máu `25%` |
| `1` (E) | `314201` (Ngạ Lang Đột Kích) | Lướt `360px`, chạm địch đầu tiên gây `1.67x` + làm chậm `75%` |
| `2` (Space) | `314301` (Nộ Trảo Trào Phúng) | Nổ `192px` `2.68x` + khiêu khích địch đi chậm về phía bản thân |
| `3` (Bị động) | `314101` (Thị Huyết Cuồng Nhiệt) | Hút máu `25%..50%`, tăng tốc `50%`, phản đòn R `25%` khi trúng đòn thường |
| `10` (R) | `314401` (Tàn Sát) | 2 tích trữ, nổ `168px` `1.0x` + `5%` máu mất bản thân |

- **Skin có bộ hiệu ứng riêng (`skin_catalog.go`):** External `10400` (map `314xxx -> 914xxx`).

---

## 2. Bị động / Nội tại chính: Thị Huyết Cuồng Nhiệt (`314101`..`314104`)

- **Khởi tạo (`on_spawn`):** Gắn 4 buff `314101` (Giảm/điều chỉnh hiệu ứng), `314102` (Kích hoạt cộng thêm khi chiêu trúng đích - CD `250ms`), `314103` (Phản đòn khi trúng đòn thường - CD `250ms`), `314104` (Hút máu `25%` tăng theo máu đã mất).
- **Hút máu theo máu đã mất:**
  - Đánh thường (`314100`): hút máu `25%` sát thương gây ra.
  - Kỹ năng (`E, Space, R`): `vamp = 25% + 25% * (MaxHP - HP) / MaxHP` (tối đa `50%` khi sắp hết máu).
- **Cộng thêm khi kỹ năng trúng địch (`passive_ready_at`, CD `250ms`):**
  - Gây thêm `5% * target.HP` sát thương chuẩn (`true`) (riêng Space luôn kích hoạt bất kể CD).
  - Bản thân nhận `314112` (Tăng `50%` tốc chạy trong `1500ms`).
- **Phản đòn khi trúng đánh thường (`on_basic_damage`, CD `250ms`):**
  - Có **25% tỉ lệ** gắn `314121` (`500ms`) + `314122` (`250ms`) và sau `50ms` tự động kích hoạt 1 lần nổ R (`314401`) không tốn tích trữ.

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `314100` (Lang Trảo)
- **Thông số:** `CoolTime = FireRateMS (950ms)`, `MpCost = 0`, `FlyRange = 336 px`, `LifeTime = 600 ms` (`Speed = 560 px/s`).
- **Cơ chế:** Bắn đạn `physical`, `basic = True`, sát thương `1.0 * Attack`, `lifesteal = 25%`.

### Chiêu E — `314201` (Ngạ Lang Đột Kích)
- **Thông số:** `CoolTime = 6000 ms`, `MpCost = 0`, tầm lướt `360 px`, tốc độ `720 px/s` (`500 ms`, `MoveType = 3`), chặn tường.
- **Cơ chế:**
  - Gắn `314202` (Buff lướt `1000ms`), khóa hành động trong lúc lướt (`blocked`).
  - Dọc đường lướt nếu chạm địch đầu tiên: dừng lướt ngay lập tức, gây `1.67 * Attack` (`physical`) + `5% * ownMissingHP` (`true`) + `5% * targetHP` (`true`), gắn `314212` (Làm chậm `-75%` trong `1500ms`) và `314213` (`440ms`), phát skill visual `314211` và kích hoạt `314112` (`+50%` tốc chạy `1500ms`).

### Chiêu Space — `314301` (Nộ Trảo Trào Phúng)
- **Thông số:** `CoolTime = 30000 ms`, `MpCost = 0`, bán kính `192 px`.
- **Cơ chế:**
  - Đánh mọi địch trong `192 px`: gây `2.68 * Attack` (`physical`) + `10% * ownMissingHP` (`true`) + `5% * targetHP` (`true`), hút máu `25%..50%`, gắn `314112` (`+50%` tốc chạy `1500ms`).
  - **Khiêu khích (`_taunt`):** Nếu mục tiêu còn sống và không miễn khống chế: gắn `314303` (Khiêu khích), `314304` (Di chuyển cưỡng bức), `314305` (Giảm `85%` tốc chạy) kéo dài `2500ms` (XML `iPersistTime=2500ms`, Python truyền `3000ms`), mỗi `100ms` kéo mục tiêu tiến chậm (`15%` tốc chạy) về cách Người Sói `72 px` và ép mục tiêu đánh thường vào Người Sói.

### Chiêu R — `314401` (Tàn Sát)
- **Thông số:** Tối đa **2 tích trữ** (`r_count = 2`), nạp `8000 ms/tích trữ`, `CoolTime` giữa 2 lần dùng `4000 ms`, `MpCost = 0`, bán kính `168 px`.
- **Cơ chế:**
  - Nổ quanh thân `168 px`: gây `1.0 * Attack` (`physical`) + `5% * ownMissingHP` (`true`) + (nếu hết CD nội tại) `5% * targetHP` (`true`), hút máu `25%..50%`, gắn `314112` (`+50%` tốc chạy `1500ms`).
