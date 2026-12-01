# Captain (`10000031`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/captain.go`](../../server_game/game/captain.go)
> **Unit Test:** [`server_game/game/captain_test.go`](../../server_game/game/captain_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000031, ...)`

---

## 1. Kiến trúc Triển khai Go (`CaptainBehavior`)

- **Loại sát thương (`School`):** `"physical"` toàn bộ.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ skill).
- **Nội tại (`323101`):** Hào quang mỗi `1000ms` gắn `323102..323104` (`+10%` chỉ số) trong `OnTick`; dùng chiêu E/Space/R kích hoạt `323121, 323122` (`+25% tốc chạy, -25% CD` `2s`).
- **E (`323201` -> `323211`):** Tích trữ `2` lần (nạp `8s`/lần, CD `4s`), lượt đi `Piercing: true` (`0.76x physical`, `323202` choáng `500ms`), lượt về `Piercing: true` (`1.59x physical`, `323212` choáng `1000ms` và giảm `1.2s` nạp E).
- **Space (`323301`):** Gồng `500ms` -> cấp khiên `1591` (`7.2 * 221`) giảm `-159` mỗi `500ms` trong `5s`, kèm `323302 (Miễn CC 5s)` và `323303 (+50% tốc chạy giảm dần 5s)`.
- **R (`323401`):** `ImmuneMS: 1250` (`323401, 323402`), CD `6000ms`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`captain_actions.py`) | Go (`captain.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `physical`, không dùng MP (`0 MP`) | `School: "physical"`, `BypassMPCost: true` | Khớp |
| Nội tại (`323101`) | Hào quang `480px` & `_inspire` cho đồng minh + bản thân | Gắn `323102..323104` & `323121/323122` cho bản thân | **Xấp xỉ** (chưa lan tỏa buff hào quang sang đồng minh lân cận trong `480px`) |
| Đánh thường (`323100`) | Tầm `336px`, tốc `600`, `1.0x physical` | `336px`, tốc `600`, `1.0x physical` | Khớp |
| E (`323201` -> `323211`) | `2` charge, đi `0.76x` + `323202`, về `1.59x` + `323212` + `-1.2s` nạp E (xuyên tường & địch) | Đủ `2` charge, đi `0.76x Piercing`, về `1.59x Piercing` + `OnBulletHit` `-1.2s` nạp E | Khớp |
| Space (`323301`) | Gồng `500ms`, khiên `7.2*Atk` giảm `10%/500ms` + `323302`/`323303` cho đồng minh `360px` | Gồng `500ms`, khiên `1591` giảm `-159/500ms` + `323302`/`323303` cho bản thân | **Xấp xỉ** (chưa cấp khiên Space cho đồng minh lân cận trong `360px`) |
| R (`323401`) | Bất tử `1250ms` cho bản thân + 1 đồng minh trong `600px` | `ImmuneMS: 1250` cho bản thân | **Xấp xỉ** (chưa cấp bất tử R cho đồng minh được chọn) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/meiguoduizhang03.webp`, `meiguoduizhang04.webp`, `meiguoduizhang05.webp` | Ngoại hình gốc `10000031` (`nExternal=173`) | **Đã dùng** | Tank gốc |
| **Shop / Bag Icons** | `l/it/gift_captain.webp`, `gift_captain01.webp` | Hộp quà Captain | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/meiguoduizhang_attack.mp3`, `meiguoduizhang_e.mp3`, `meiguoduizhang_hudun.mp3` | Âm thanh đánh thường, E, khiên | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo tank/skill |
