# Spider Man (`10000008` — `SpiderManBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã audit 3 nguồn `spider_actions.py` + `garage.json` + `spiderman.go` + test xuyên tầng `spiderman_test.go` & `spiderman_dispatch_test.go`).

## 1. Thông tin chung
- **TankID / Behavior:** `10000008` / [`SpiderManBehavior`](../../server_game/game/spiderman.go)
- **Hệ sát thương:** `energy` | **Tài nguyên:** `100 MP` (`+5 MP/s` từ `SetMemberMP` + `+5 MP/s` từ `OnTick` = `+10 MP/s` chuẩn `garage.json`).

## 2. Checklist 8 đầu mục & Sửa chuẩn
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go` (`303201, 303301, 303101, 303401`), khởi tạo sẵn `rCount: 3` trong `RegisterTankBehavior`.
- [x] **2. Đánh thường (`303100` & `303131`):** `303100` (`1.0x`), `303131` cường hóa sửa từ `1.5x` -> **`1.05x`** chuẩn `garage.json` (`303401`), `ImmuneMS: 500` + `303136`, kéo 2 chiều & định thân `303141` nếu kéo qua mạng `303402`.
- [x] **3. Nội tại (`303101` — Giác Quan Nhện):** `OnSpawnResult` cấp `303101, 303102`; `ImmuneMS: 500` khi dùng chiêu; stack `303121, 303122` (`Stacks: 0`, tối đa 5) khi kỹ năng gây sát thương.
- [x] **4. Chiêu E (`303201` — Lao Tơ Nhện):** Sửa `MPGain` từ `25 * hitCount` -> **`25` (chỉ hồi 1 lần mỗi lần lao)** chuẩn `garage.json`; `2.46x` + `0.75` hồi máu; hấp thụ mạng nhện `303402` reset CD E.
- [x] **5. Chiêu Space (`303301` — Mạng Nhện Kịch Độc):** Sửa tick mỗi giây từ `0.6x` -> **`0.30x`** (`SkipStructures: true`), sửa hồi MP trong mạng từ `+20` -> **`+10 MP/s`**, sửa CDR trong mạng thành **giảm `1000ms` mỗi giây** (`+100%` tốc độ hồi chiêu) chuẩn `garage.json`.
- [x] **6. Chiêu R (`303401` — Máy Bắn Tơ Nhện):** Hỗ trợ slot `3, 10`; 3 lần tích lũy (`6000ms`), `1.05x` energy, tạo mạng nhện `303402` (`8000ms`, `0.5x`/s).
- [x] **7. Phi chức năng & Bot AI:** `mu sync.Mutex`, `castEpoch` guard, `OnTakeDamage` dọn sạch mạng/vùng độc/slot swap khi chết.
- [x] **8. Dual-layer Test:** [`spiderman_test.go`](../../server_game/game/spiderman_test.go) & [`spiderman_dispatch_test.go`](../../server_game/handler/spiderman_dispatch_test.go) PASS.
