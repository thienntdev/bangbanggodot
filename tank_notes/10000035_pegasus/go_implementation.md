# Pegasus (`10000035`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/pegasus.go`](../../server_game/game/pegasus.go)
> **Tests:** [`server_game/game/pegasus_test.go`](../../server_game/game/pegasus_test.go) · [`server_game/handler/pegasus_dispatch_test.go`](../../server_game/handler/pegasus_dispatch_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000035, ...)` (`ActorBehavior` + `SpawnResultBehavior` + `MoveLockable` + `AssistBehavior`)

---

## 1. Kiến trúc Triển khai Go (`PegasusBehavior`)

- **Loại sát thương (`School`):** `"energy"` toàn bộ.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ skill).
- **Nội tại (`309111` / `309131` — 3 lớp khiên):** `wardCount = 3` (làm mới khi dùng E/Space/R, khi hạ địch, hoặc sau `5000ms` thoát giao tranh trong `OnTick`).
- **E (`309201` -> `309211`):** Biến mất bất tử & không thể chọn mục tiêu tối đa `3000ms` (`ImmuneMS: 3000`, `309201..309210` trong đó `309209 BanActions ValB=2` chỉ khóa slot 1 trong `1000ms` đầu; `309208 ValB=61` khóa đánh thường/Space/R trong `3000ms` mà vẫn di chuyển tự do); `SlotSwaps` chuyển slot `1 -> 309211` kèm đồng hồ chờ `1000ms` qua gói `1579` (không gửi `Cooldowns` `3000ms` cho `309201` đè lên slot 1). Từ `1s..3s` người chơi có thể bấm E chủ động (`309211`) hoặc để tự kích hoạt khi hết `3000ms` trong `OnTick`: xóa buff biến mất, `ClearImmune`, sau `200ms` nổ `144px ExactCenter: true` (`2.17x energy`) + `309222 (Choáng 1000ms)` và bắt đầu hồi chiêu `8000ms * (1 - CDR)` (gửi đồng bộ qua cả `1579` lẫn `1572`).
- **Space (`309301`):** Gồng `150ms` (`IsMoveLocked`, `RunEx` bám vị trí sống lúc phóng & ngắt bởi CC) -> bắn `12` tia sao băng tỏa `360°` (`Piercing: true`, `ThroughWalls: true`, `480px`, `2.1x energy` giảm `5%` mỗi tia tiếp theo qua `VolleyBudget`). Hạ địch (`OnKill`) hoặc hỗ trợ (`OnAssist`) trong `5000ms` reset CD E.
- **R (`309401`):** `2` charge (nạp `6s`/lần, CD `3s`), đạn `Piercing: true` (`600px`, `2.26x energy`) + `309402 (Chậm 50% 2s)`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`pegasus_actions.py`) | Go (`pegasus.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `energy`, không dùng MP (`0 MP`) | `School: "energy"`, `BypassMPCost: true` | Khớp |
| Nội tại (`309111`/`309131`) | `3` lớp khiên chặn hoàn toàn sát thương trước khi trừ HP; hồi khi hết giao tranh `5s`/hạ địch/dùng skill | `OnSpawnResult` cấp `309101..309105` + `309111` (`RemainingHits=3`), `buff_system.go` chặn đòn trực tiếp trước khi trừ HP, hồi ở `OnKill`/skill/`OnTick` | Khớp (100%) |
| E (`309201` -> `309211`) | Biến mất `3s`, sau `1s` (`309209` `1s` + `1579` `end=begin+1000`) cho phép chủ động tái kích hoạt `309211` hoặc tự kích hoạt ở `3s`, sau `200ms` nổ `144px` (`2.17x`) + `309222 (Choáng 1s)` rồi mới tính CD `8s * (1-CDR)` | `309209` giữ đúng `1000ms` (`309201..08, 309210` `3000ms`), E1 chỉ swap `1 -> 309211` (`CooldownMS: 1000`) không gửi `3000ms` CD đè client, tái kích hoạt ở `1s..3s` hoặc `OnTick` ở `3s` đặt CD `pegScaledCD(8000, CDRPct)` đồng bộ `1579`/`1572` và nổ `ExactCenter` `144px` `2.17x` + `309222` | Khớp |
| Space (`309301`) | `12` tia `30°`, gồng `150ms` khóa di chuyển + bám vị trí sống, xuyên tường, `2.1x` (giảm `5%` mỗi tia sau), hạ địch hoặc hỗ trợ (`on_target_death`) mục tiêu trúng Space trong `5s` reset CD E | `IsMoveLocked` trong `150ms` gồng, `RunEx` bám vị trí sống & ngắt CC, `12` tia `30°` `Piercing: true`, `ThroughWalls: true`, `VolleyBudget{PerTargetDecay: 0.95}`, cả `OnKill` và `OnAssist` (`AssistBehavior`) chỉ kích hoạt trên nạn nhân trong `spaceAssists` và không gửi `309201` đè slot khi `vanishActive` | Khớp (100%) |
| R (`309401`) | `2` charge nạp `6s`, xuyên tường & địch `600px` `2.26x` + `309402 (Chậm 50% 2s)` | Đủ `2` charge nạp `6s` (scale CDR + sync `OnTick`, `ExactCooldown: true` khi cạn charge), `Piercing: true`, `ThroughWalls: true` `600px` `2.26x` + `309402`; đồng bộ `309202` xuyên đạn thường cho mục tiêu tàng hình và `IsBorrowed` cho Kakashi mượn E không cấp ward `309131` | Khớp |

> **Parity Score (Gate A–D PASS):** **100%** — Đã xác minh qua `go build ./...` & `go test -count=1 ./...` PASS (`game 2.629s`, `handler 114.441s`, `protocol 0.501s`) và Gate D Reviewer ([Pegasus Gate D Reviewer](conversation://355431ed-e803-4889-a38f-e26ff178b995)): **APPROVED** (`pegasus_test.go`, `kakashi_test.go`, `handler/pegasus_dispatch_test.go`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank (Skin)** | `l/t/tianma_pf01.webp`, `tianma_pf02.webp` | Ngoại hình skin Thiên Mã | **Chỉ ngoại hình** | |
| **Buff / Use FX** | `e/buff/buff_tianma_b01`, `buff_tianma_e01`, `e/use/skill_tianma_e01` (+ `_pf01`) | Hiệu ứng nội tại & E | **Đã dùng** | |
| **UI Icons** | `i/b/buff_tianma_{e,r}(_pf01).webp`, `i/s/skill_tianmahuixingquan(02).webp`, `skill_tianmaliuxingquan(02).webp`, `i/s4/...` | Icon HUD buff & skill R/Space | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/ds_tianma.webp`, `gift_tianma.webp`, `tianmacard.webp`, `tianmaegg.webp`, `tianma_pf02.webp`, `tianma_pf_lock10.webp` | Mảnh, Quà, Thẻ, Trứng, Skin | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/tianmahuixingquan.mp3`, `tianmaliuxingquan.mp3` | Âm thanh R (Tuệ Tinh Quyền) & Space (Lưu Tinh Quyền) | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo skill |
