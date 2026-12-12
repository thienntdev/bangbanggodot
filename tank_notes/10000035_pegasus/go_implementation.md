# Pegasus (`10000035`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/pegasus.go`](../../server_game/game/pegasus.go)
> **Unit Test:** [`server_game/game/pegasus_test.go`](../../server_game/game/pegasus_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000035, ...)`

---

## 1. Kiến trúc Triển khai Go (`PegasusBehavior`)

- **Loại sát thương (`School`):** `"energy"` toàn bộ.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ skill).
- **Nội tại (`309111` / `309131` — 3 lớp khiên):** `wardCount = 3` (làm mới khi dùng E/Space/R, khi hạ địch, hoặc sau `5000ms` thoát giao tranh trong `OnTick`).
- **E (`309201` -> `309211`):** Biến mất bất tử (`ImmuneMS: 3000`, `VANISH 309201..309210`), bấm lại sau `>= 1000ms` (`BypassCooldown`, `BypassMPCost`) hoặc tự hiện hình ở `3000ms` -> sau `200ms` nổ `144px` (`2.17x energy`) + `309222 (Choáng 1000ms)`.
- **Space (`309301`):** Gồng `150ms` -> bắn `12` tia sao băng tỏa `360°` (`Piercing: true`, `480px`, `2.1x energy`). Hạ địch trong `5000ms` (`OnKill`) reset CD E.
- **R (`309401`):** `2` charge (nạp `6s`/lần, CD `3s`), đạn `Piercing: true` (`600px`, `2.26x energy`) + `309402 (Chậm 50% 2s)`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`pegasus_actions.py`) | Go (`pegasus.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `energy`, không dùng MP (`0 MP`) | `School: "energy"`, `BypassMPCost: true` | Khớp |
| Nội tại (`309111`/`309131`) | `3` lớp khiên chặn hoàn toàn sát thương trước khi trừ HP; hồi khi hết giao tranh `5s`/hạ địch/dùng skill | `OnSpawnResult` cấp `309101..309105` + `309111` (`RemainingHits=3`), `buff_system.go` chặn đòn trực tiếp trước khi trừ HP, hồi ở `OnKill`/skill/`OnTick` | Khớp (100%) |
| E (`309201` -> `309211`) | Biến mất `3s` (hiện sớm sau `1s`), sau `200ms` nổ `144px` (`2.17x`) + `309222 (Choáng 1s)` | Đủ `ImmuneMS: 3000`, hiện sớm/tự hiện xóa `ClearImmune`, sau `200ms` nổ `144px` `2.17x` + `309222` | Khớp |
| Space (`309301`) | `12` tia `30°`, xuyên tường, `2.1x` (giảm `5%` mỗi tia sau), hạ địch trong `5s` reset CD E | `12` tia `30°` `Piercing: true`, `ThroughWalls: true`, `VolleyBudget{PerTargetDecay: 0.95}`, ngắt CC lúc gồng `150ms`, `OnKill` trong `5s` reset CD E | Khớp (100%) |
| R (`309401`) | `2` charge nạp `6s`, xuyên tường & địch `600px` `2.26x` + `309402 (Chậm 50% 2s)` | Đủ `2` charge nạp `6s` (scale CDR + sync `OnTick`), `Piercing: true`, `ThroughWalls: true` `600px` `2.26x` + `309402` | Khớp |

> **Parity Score (Gate A–D PASS):** **100%** — Đã xác minh qua `pegasus_test.go`, `handler/pegasus_dispatch_test.go` và Gate D Reviewer (`9752a90e`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank (Skin)** | `l/t/tianma_pf01.webp`, `tianma_pf02.webp` | Ngoại hình skin Thiên Mã | **Chỉ ngoại hình** | |
| **Buff / Use FX** | `e/buff/buff_tianma_b01`, `buff_tianma_e01`, `e/use/skill_tianma_e01` (+ `_pf01`) | Hiệu ứng nội tại & E | **Đã dùng** | |
| **UI Icons** | `i/b/buff_tianma_{e,r}(_pf01).webp`, `i/s/skill_tianmahuixingquan(02).webp`, `skill_tianmaliuxingquan(02).webp`, `i/s4/...` | Icon HUD buff & skill R/Space | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/ds_tianma.webp`, `gift_tianma.webp`, `tianmacard.webp`, `tianmaegg.webp`, `tianma_pf02.webp`, `tianma_pf_lock10.webp` | Mảnh, Quà, Thẻ, Trứng, Skin | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/tianmahuixingquan.mp3`, `tianmaliuxingquan.mp3` | Âm thanh R (Tuệ Tinh Quyền) & Space (Lưu Tinh Quyền) | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo skill |
