# Ichigo (`10000064` — `IchigoBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã đối chiếu 3 nguồn `ichigo_actions.py` + `garage.json` + `ichigo.go` / `buff_data.go` / `battle_aoe.go` + test xuyên tầng `ichigo_test.go` & `ichigo_dispatch_test.go`).

---

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID / Behavior:** `10000064` / [`IchigoBehavior`](../../server_game/game/ichigo.go)
- **Vai trò:** Sát Thủ Tích Lũy Bạo Phát (`type: 1`, `cls: 1`, `hard: 3`)
- **Hệ sát thương:** `physical`
- **Tài nguyên:** `150 MP` (hồi `+5 MP/3s`, Kiếm Áp trúng hồi `+15 MP`, Bankai hồi `+75 MP`; E tốn `40 MP`, R tốn `30 MP`)
- **Chỉ số gốc (`tank_stats.go`):** `HP: 2450`, `Armor: 185`, `Attack: 259`, `Pierce: 55`, `EnergyDef: 164`, `EnergyAtk: 107`, `EnergyPen: 18`, `FireRateMS: 900`, `MoveSpeed: 175`, `MP: 150`, `Range: 408`
- **Mã Skill / Buff / SceneItem:**
  - `339100` (Đánh thường Trảm Nguyệt `1.0x`), `339106` (Thiên Tỏa Trảm Nguyệt khi Bankai, `96px` splash), `339121` (Kiếm Áp cường hóa `408x72px`: `0..240px` `1.0x`, `240..408px` `1.5x` + hất tung `339122` `0.25s`, `339127` FX, xóa `339210`, hồi `100% ATK` + `15 MP`)
  - `339101, 339102` (Nội tại: `339111` cường hóa Kiếm Áp `3s`; `339112` `+5%` ATK, `339113` `-10%` ST kỹ năng nhận, `339114` `+10%` xuyên giáp VL, kéo dài `5s`, tối đa `5` lớp)
  - `339201` (Quỷ Ảnh Bộ — E: tích lũy `3` lần, nạp `6s`, tầm `432px`, `40 MP`, `1.25x`, `25%` DR `339204` + `339205/339206` `2s`, Ấn Tử Thần `339210` `6s`)
  - `339301` (Vạn Giải / Bankai — Space: `25s` CD, xóa bất lợi, `+75 MP`, `339301/339309` `+100%` tốc chạy `2s`, đổi đánh thường -> `339106` `10s`, làm mới R -> `339305`, mở `339306` Hắc Lưu Đột Thứ: `4` nhát `0.75x * 2.0` chí mạng + hất tung `339315` `1.5s`, biến mất `339336/339346`, SceneItem `339327`)
  - `339401` / `339305` (Nguyệt Nha Thiên Xung — R: `30 MP`, `8s` CD, `600px` xuyên tường/xuyên mục tiêu, `1.65x`, `339402` chậm `-50%` `1.5s` hoặc `339315` hất tung `1.5s`)
- **Skin (`skin_catalog.go`):** Đã map đầy đủ trong `skin_catalog.go` (`339* -> 439*` và `339* -> 472*`).

---

## 2. Bảng đối chiếu 3 nguồn (Python | XML & Mô tả FULL TEXT | Go)

| Hạng mục | Logic Python (`ichigo_actions.py`) | Mô tả chiêu (`garage.json` — FULL TEXT) | Logic Go (`ichigo.go` / `buff_data.go` / `battle_aoe.go`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Chỉ số & Nội tại (`339101..339114`)** | `150 MP`, `+5/3s`; kỹ năng trúng đích cộng `339112..339114` (Python `0.15`), tối đa 5 lớp, 5s, ICD 500ms. | `339101`: *"Khi kỹ năng gây sát thương, công Vật Lý tăng #COLOR_00ff00_5%_END#, xuyên giáp Vật Lý tăng #COLOR_00ff00_10%_END# và sát thương kỹ năng phải chịu giảm #COLOR_00ff00_10%_END#, kéo dài #COLOR_00ff00_5_END# giây, cộng dồn tối đa #COLOR_00ff00_5_END# lớp."* | Đã sửa `buff_data.go`: `339112` = **`0.05`** (`5%` ATK), `339113` = **`-0.10`** (`-10%` ST kỹ năng nhận), `339114` = `0.10` (`10%` xuyên giáp VL), `Stacks: 0`, max 5, 5s. | Khớp | Đã sửa `339112/339113` |
| **Đánh thường (`339100`, `339106`) & Kiếm Áp (`339121`)** | `339100`: `1.0x`; `339106`: splash `96px` (`ExactCenter`); `339121` (`408x72` tới tâm địch & bị chặn bởi tường nước tạm): `0..240` `1.0x`, `240..408` `1.5x` + `339122`, đánh cả NPC/công trình, hồi `100% ATK` + `15 MP` (1 lần/nhát), xóa `339210` & gắn `339127`. | `339101`: *"Sau khi thi triển kỹ năng, đòn đánh thường kế tiếp sẽ dùng Trảm Phách Đao phóng kiếm áp về phía trước, gây #PH_100%_IC# Sát Thương Vật Lý lên mọi kẻ địch trong vùng hình chữ nhật phía trước; luồng phong áp từ nhát chém gây thêm #COLOR_00ff00_50%_END# sát thương lên kẻ địch ở cuối vùng và hất tung chúng #COLOR_00ff00_0,25_END# giây; nếu gây sát thương sẽ hồi #PH_100%_IC# máu và #COLOR_00ff00_15_END# điểm năng lượng."* + `339201`: *"Kiếm áp trúng mục tiêu mang Ấn Tử Thần sẽ xóa Ấn Tử Thần."* | Đủ 2 vùng `0..240px` (`1.0x`) & `>240..408px` (`1.5x` + `339122`), `HalfWidth: 36`, `ExactCenter: true`, `BlockedByDynamicWater: true`, bỏ `SkipNPCs: true` + bật `CountNPCHitsInCallback: true` (`HitSet` + closure `slashed` hồi máu theo `PhysAttack/MaxHP` + `15 MP` 1 lần/nhát, cả khi chém NPC/công trình), gắn `339127`, **`RemoveOnHitBuffs: [339210]`**, và `339106` splash `96px` (`ExactCenter: true`). | Khớp Python 100% | Đã đồng bộ `ExactCenter`, NPC & nước tạm |
| **E — Quỷ Ảnh Bộ (`339201`)** | `3` tích lũy (`6s`/lần), `40 MP`, `1.5s` CD giữa các lần, tầm `432px`, không dùng lên mục tiêu đã mang `339210`; sau `50ms` blink tới mục tiêu, phát `339201`, gây `1.25x` + `339210` (6s), nhận `339204, 339205, 339206` (2s) + cường hóa Kiếm Áp. | `339201`: *"Dịch chuyển tức thời tới vị trí mục tiêu và giảm #COLOR_00ff00_25%_END# mọi sát thương phải chịu trong #COLOR_00ff00_2_END# giây tiếp theo. Nếu mục tiêu là kẻ địch, gây #PH_125%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên nó và gắn Ấn Tử Thần kéo dài #COLOR_00ff00_6 giây_END#; không thể dùng kỹ năng này lên kẻ địch đã mang ấn."* | Khởi tạo `eCount: 3`, `HasCount/Count/NextChargeMS`, kiểm tra tầm `<= 432px` và chặn cast lên mục tiêu đang mang `339210` (`eMarkedUntilMS`), gắn đủ **`339204, 339205, 339206`** và `SkillEvent(339201)`. | Khớp | Đã bổ sung guard `339210` & `339205/339206` |
| **Space — Vạn Giải / Hắc Lưu Đột Thích (`339301` -> `339306`)** | `25s` CD, gồng `50ms`, xóa bất lợi, `+75 MP`, `339301..339309`, làm mới R (`339305`), mở `339306` (`600px` tới mục tiêu, `4` nhát x `375ms` gây `0.75x * 2` chí mạng + hất tung `339315` `1.5s`, biến mất `339336/339346`, `339327`). | `339301`: *"Vạn Giải: Xóa trạng thái bất lợi của bản thân, lập tức hồi #COLOR_00ff00_75_END# điểm năng lượng, đồng thời tăng #COLOR_00ff00_100%_END# tốc độ di chuyển trong #COLOR_00ff00_2 giây_END#; trong #COLOR_00ff00_10_END# giây tiếp theo, đánh thường nhận hiệu ứng bùng nổ... Hắc Lưu Đột Thích: Dịch chuyển tức thời tới mục tiêu địch đang bị hất tung gần nhất, gây #COLOR_00ff00_4_END# lần #PH_75%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên mục tiêu và mọi kẻ địch xung quanh, đồng thời hất tung chúng #COLOR_00ff00_1,5 giây_END#."* | Cast được khi bị CC để `CleanseCC` (`handler_battle.go`), `+75 MP`, `10s` Bankai, `339306` 4 nhát `0.75x` `ForceCrit: true` + `339315` (`1.5s`), `339336/339346`, `339327` (`DestroyOnExpire: true`), trả `SlotSwap` khi hết Bankai/chết. | Khớp | Giữ nguyên |
| **R — Nguyệt Nha Thiên Xung (`339401` / `339305`)** | `30 MP`, `8s` CD, `600px`, `1.65x`, `Piercing`, `ThroughWalls`, `339402` (`1.5s` chậm -50%) hoặc `339315` (`1.5s` hất tung). | `339401`: *"Chọn hướng giải phóng toàn bộ linh áp, gây #PH_165%_IC# Sát Thương Vật Lý lên mục tiêu trên đường đi và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển của chúng trong #COLOR_00ff00_1,5_END# giây; đòn Nguyệt Nha Thiên Xung đầu tiên sau khi Vạn Giải sẽ gây hiệu ứng hất tung."* | Hỗ trợ slot `3, 10`, `Piercing: true`, `ThroughWalls: true`, `1.65x`, `339402` hoặc `339315` (`1.5s`), cộng stack `339112..339114`. | Khớp | Giữ nguyên |

---

## 3. Kiểm kê Assets, Âm thanh, Skin & Bot AI
- **Skill / Bullet (`a/e/index.json`):** `339100` (`{'b': 10001}`), `339106` (`{'b': 10002}`), `339121` (`{'s': 10003}`), `339201` (`{'b': 10021, 'r': 1}`), `339305` (`{'b': 10032}`), `339401` (`{'b': 10032}`) -> dùng đủ.
- **Buffs (`a/e/index.json`):** `339112`, `339122`, `339127`, `339204`, `339210`, `339306`, `339308`, `339309`, `339315`, `339402` -> dùng đủ.
- **SceneItems (`a/e/index.json`):** `339327` (`si_sishen01`) -> dùng đủ.
- **Âm thanh (`a/s/f/`):** Không có file âm thanh riêng tên `ichigo`/`yihu`.
- **Bot AI (`bot_tank_kits.go`):** `case 10000064` (`L312`, `L1117-1140`) dùng đúng `339111`, `339303`, `339210`, `339308`.

---

## 4. Checklist 8 đầu mục & Tiến độ
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go`, `buff_data.go` (`339112 = 0.05`, `339113 = -0.10`), `skin_catalog.go`, khởi tạo `eCount: 3`.
- [x] **2. Đánh thường (`339100`, `339106`, `339121` Kiếm Áp):** Đủ 2 vùng, `slashed` 1 lần/nhát, gắn `339127` và xóa `339210` (`RemoveOnHitBuffs`).
- [x] **3. Nội tại (`339101..339114`):** `+5%` ATK, `-10%` ST kỹ năng nhận, `+10%` xuyên giáp VL (tối đa 5 lớp, 5s).
- [x] **4. Chiêu E (`339201`):** `HasCount/Count/NextChargeMS`, kiểm tra tầm `<= 432px`, chặn dùng lên mục tiêu đang có `339210`, đủ `339204/339205/339206` & `SkillEvent(339201)`.
- [x] **5. Chiêu Space (`339301` -> `339306`):** `CleanseCC`, `+75 MP`, 4 nhát `0.75x` `ForceCrit: true`, `339315`, `339327`.
- [x] **6. Chiêu R (`339401` / `339305`):** `Piercing`, `ThroughWalls`, `1.65x`, `339402`/`339315`.
- [x] **7. Phi chức năng & Bot AI:** `OnTakeDamage` (`ctx.Killed`) dọn Bankai/Kiếm Áp/SlotSwap; `bot_tank_kits.go` dùng đúng `339111, 339210, 339303, 339308`.
- [x] **8. Dual-layer Test:** [`ichigo_test.go`](../../server_game/game/ichigo_test.go) & [`ichigo_dispatch_test.go`](../../server_game/handler/ichigo_dispatch_test.go) PASS (`go test -count=1 ./...`).
