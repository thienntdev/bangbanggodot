# Sơn Tinh (`TankID = 10000051`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `SonTinhBehavior`

- **File triển khai:** [sontinh.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/sontinh.go)
- **File test:** [sontinh_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/sontinh_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000051, newSonTinhBehavior)` trong `init()`.

### Trạng thái nội tại cần theo dõi
- **Dạng E — Đại Địa Chi Nộ (`326201`):**
  - `rageUntilMs int64`: mốc kết thúc 4000ms cuồng nộ.
  - Khi đang trong `rageUntilMs`:
    - Đánh thường bắn chùm 3 viên ở các góc `(0, -15, +15)` độ.
    - Mỗi loạt dùng chung `hitSet` (`shared_hits`) để chỉ gây sát thương 1 lần lên mỗi mục tiêu.
    - Tỉ lệ hút máu tăng từ `0.25` lên `0.50`.
  - Khi hết `4000ms`: đặt cooldown slot `1` = `8000ms` và gắn buff `326211` (Đại Địa Chi Nộ - gỡ câm lặng, `500ms`).
- **Dạng Space — Sơn Thần Giáng Lâm (`326301` -> `326371`):**
  - Pha `gathering` (`0ms..2600ms`):
    - Lưu `savedHP`, đặt HP về `Config.HP`, ẩn/không thể bị chọn mục tiêu.
    - Tại `+1000ms`: nổ AOE bán kính `168px` gây `3.51 * Attack` sát thương vật lý + choáng `326312` (`1000ms`), đặt vật thể `326313` (`1600ms`).
    - Tại `+2600ms`: chuyển sang pha `active` (`12000ms`), đổi đòn đánh thường thành `326331` (Cự Thạch), gắn `326309, 326310, 326316, 326321, 326322`.
  - Pha `active` (`2600ms..14600ms`):
    - Nếu nhận sát thương khiến HP về `<= 0` hoặc hết `12000ms`: thoát dạng Sơn Thần sớm, khôi phục `savedHP` (không tính chết), đặt cooldown slot `2` = `30000ms`, gắn `326341, 326343, 326344`.
- **Chiêu R — Đại Địa Nguyền Rủa (`326401`):**
  - Lưu danh sách lời nguyền theo timeline (`now + 1000ms` quét `168px` gắn `326402, 326403, 326404`; `+2500ms` sau đánh dấu gắn `326411`; `+3000ms` sau đánh dấu gây `2.23 * Attack` vật lý + gắn `326422`).
  - Cooldown slot `10` = `10000ms`.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `326100` | Mâu | Đánh thường dạng bình thường (`1.5 * Attack`, `1.5x` speed, `25%` hoặc `50%` lifesteal) |
| `326101` | Thị Huyết | Bị động cộng thêm `3%` máu đã mất của mục tiêu (`ignore_armor=true`) + buff `326112` |
| `326112` | Phản ứng Thị Huyết | Buff đánh dấu `100ms` khi trúng đòn |
| `326201`..`326205` | Đại Địa Chi Nộ | Bộ buff kích hoạt E (`4000ms`) |
| `326211` | Gỡ câm lặng E | Buff `500ms` khi kết thúc E |
| `326301` | Sơn Thần Giáng Lâm | Chiêu Space, cũng là buff gốc `14600ms` |
| `326304`..`326310`, `326316`, `326321`, `326322` | Bộ buff Sơn Thần | Buff ẩn thân/bất tử tụ lực (`2600ms`) và dạng Sơn Thần (`12000ms`) |
| `326312` | Choáng giáng lâm | Choáng `1000ms` khi đáp đất (`+1000ms`) |
| `326313` | Vùng giáng lâm | Vật thể cảnh `1600ms` |
| `326331` | Cự Thạch | Đánh thường dạng Sơn Thần (`1.0 * Attack`, `ignore_armor=true`, nổ lan `120px`) |
| `326332` | Làm chậm Cự Thạch | Giảm `50%` tốc chạy trong `1000ms` |
| `326341`, `326343`, `326344` | Đại Địa Thủ Hộ | Bảo vệ & tăng `150%` giáp khi thoát dạng Sơn Thần (`1000ms`) |
| `326401` | Đại Địa Nguyền Rủa | Chiêu R & vật thể cảnh `1000ms` |
| `326402`, `326403`, `326404` | Dấu ấn Nguyền Rủa | Làm chậm dần & chuẩn bị hóa đá |
| `326411` | Hóa đá Nguyền Rủa | Choáng/hóa đá `500ms` |
| `326422` | Kết thúc Nguyền Rủa | Buff `450ms` đi kèm sát thương `2.23 * Attack` |
