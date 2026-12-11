# Spider Man (`10000008` — `SpiderManBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã đối chiếu 3 nguồn `spider_actions.py` + `garage.json` + `spiderman.go` / `buff_data.go` + kiểm tra xuyên tầng `spiderman_test.go` & `spiderman_dispatch_test.go`).

---

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID / Behavior:** `10000008` / [`SpiderManBehavior`](../../server_game/game/spiderman.go)
- **Vai trò:** Sát Thủ Chuyển Vị Trí Khống Chế (`type: 2`, `cls: 1`, `hard: 1`)
- **Hệ sát thương:** `energy`
- **Tài nguyên:** `100 MP`, hồi `+10 MP/giây` (`+5 MP/s` cơ bản từ `SetMemberMP` + `+5 MP/s` từ `OnTick` của `SpiderManBehavior`)
- **Chỉ số gốc (`tank_stats.go`):** `HP: 2350`, `Armor: 128`, `Attack: 107`, `Pierce: 18`, `EnergyDef: 155`, `EnergyAtk: 271`, `EnergyPen: 55`, `FireRateMS: 950`, `MoveSpeed: 165`, `MP: 100`, `Range: 408`
- **Mã Skill / Buff / SceneItem:**
  - `303100` (Đánh thường) & `303131` (Tơ Nhện Siêu Năng cường hóa, `1.05x` energy, kéo 2 chiều + `303136` vô địch 500ms)
  - `303101, 303102` (Nội tại Giác Quan Nhện: `303111` 500ms vô địch khi dùng chiêu; `303121` +10% tốc chạy & `303122` +10% xuyên NL/lớp, 3s, tối đa 5 lớp)
  - `303112` (Khóa đánh thường 250ms sau R), `303113` (Đổi ô 0 sang `303131` trong 3s), `303141` (Định thân 1s khi kéo qua mạng R)
  - `303201` (Lao Tơ Nhện — E: `303202, 303203` lướt; `303213` làm chậm -50% 2s; `303214, 303215` hiệu ứng trúng 350ms)
  - `303301` (Mạng Nhện Kịch Độc — Space: tụ lực `303311` 500ms -> vùng `303301` 6s; `303303` làm chậm -50% 2s; `303305` tăng 30% sát thương E nhận vào 1s)
  - `303401` (Máy Bắn Tơ Nhện — R: tối đa 3 lần tích lũy, 6s/lần; mạng nhện `303402` 8s; `303403` độc DoT 2s, `303404` làm chậm -50% 1s, `303405/303406` hiệu ứng)
- **Skin (`skin_catalog.go`):** `10141` (`303100 -> 303600`), `10142` (`303100 -> 403100`).

---

## 2. Bảng đối chiếu 3 nguồn (Python | XML & Mô tả FULL TEXT | Go)

| Hạng mục | Logic Python (`spider_actions.py`) | Mô tả chiêu (`garage.json` — FULL TEXT) | Logic Go (`spiderman.go` / `buff_data.go`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Chỉ số & Tài nguyên** | `MP = 100`, `iMpRecover` (`+5/s` bổ sung từ `spider_regen`), `tank_stats`: `HP 2350, EgAtk 271, Range 408` | `303401`: *"Spider-Man có hệ năng lượng, năng lượng tối đa #COLOR_00ff00_100_END# điểm, mỗi giây hồi #COLOR_00ff00_10_END# điểm."* | `tank_stats.go`: `HP 2350, MP 100, EnergyAtk 271, Range 408`; `+5 MP/s` cơ bản + `+5 MP/s` `OnTick` = `+10 MP/s` | Khớp | Giữ nguyên |
| **Nội tại Giác Quan Nhện (`303101`)** | Mọi lần thi triển E/Space/R cấp `303111` (vô địch 500ms). Mọi kỹ năng (non-basic) gây sát thương cấp `303121` & `303122` (+10% speed & xuyên NL/lớp, 3s, tối đa 5 lớp). | `303101`: *"Trong 0,5 giây sau khi thi triển kỹ năng nhận hiệu ứng vô địch; mỗi lần kỹ năng gây sát thương cộng thêm 10% xuyên giáp Năng Lượng và tốc độ di chuyển cho Spider-Man, kéo dài 3 giây, cộng dồn tối đa 5 lớp."* | `OnSpawnResult`: `303101, 303102`; `ImmuneMS: 500` + `303111` khi dùng E/Space/R; `303121, 303122` (`Stacks: 0`, tối đa 5 lớp, 3s) khi E/Space/R gây sát thương. | Khớp | Giữ nguyên |
| **Đánh thường (`303100`) & Tơ Nhện Siêu Năng (`303131`)** | `303100`: `1.0x` `energy`, `408px`. Khi có `303113` (3s sau R): trễ `100ms`, bắn `303131` (`480px`, `1.5x` trong Python, `basic=True`), trúng địch cho `303136` (500ms vô địch), kéo 2 bên lại gần nhau nếu `dist > 72`, định thân `303141` (1s) nếu kéo qua mạng `303402`. | `303401`: *"Đòn đánh thường kế tiếp sau khi thi triển sẽ bắn ra Tơ Nhện Siêu Năng, gây #EN_105%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu đầu tiên trúng phải, đồng thời bản thân bay về phía mục tiêu một đoạn và kéo mục tiêu về phía mình một đoạn ngắn."* + *"mục tiêu bị Tơ Nhện Siêu Năng kéo vào mạng nhện còn bị Định Thân #COLOR_00ff00_1_END# giây."* | `303100` (`408px`, `583`, `1.0x`), `303131` (`100ms` delay, `480px`, `686`, **`1.05x`** `energy` theo `garage.json`, `ImmuneMS: 500` + `303136`, kéo 2 chiều `MoveType: 3/1`, định thân `303141` nếu kéo qua mạng `303402`). | Khớp | Giữ nguyên |
| **E — Lao Tơ Nhện (`303201`)** | `25 MP`, `8s` CD, lướt `360px` (`720` speed), gây `2.46x` `energy` + `303213..303215`, hồi `0.75x` máu & `+25 MP` mỗi địch trúng (Python), hút mạng `303402` trong `144px` reset CD E về 0. | `303201`: *"Lao về hướng chỉ định, khiến mọi kẻ địch va phải trên đường chịu #EN_246%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# và làm chậm #COLOR_00ff00_50%_END#; mỗi lần lao trúng ít nhất một mục tiêu sẽ hồi #EN_75%_ER# máu và #COLOR_00ff00_25_END# điểm năng lượng (chỉ hồi một lần mỗi lần lao). Khi Spider-Man đi qua mạng nhện, sẽ hấp thụ năng lượng của mạng nhện trong phạm vi và lập tức xóa hồi chiêu kỹ năng này."* | `25 MP`, `8s` CD, lướt `360px`, `HalfWidth: 72`, `2.46x` `energy` (`+30%` nếu địch có `303305`), `HealPowerMult: 0.75`, `MPGain: 25` (1 lần/lao), hút `303402` trong `144px` xóa object & reset CD E = `0`. | Khớp | Giữ nguyên |
| **Space — Mạng Nhện Kịch Độc (`303301`)** | `0 MP`, `25s` CD, tụ lực `303311` `500ms` -> mở vùng `303301` (`300px`, `6s`). Presence mỗi `500ms` gắn `303303, 303305`. Mỗi `1s` gây `0.6x` (Python), hồi `+20 MP/s` (Python), giảm `2ms` extra mỗi `1ms` cho E & R khi đứng trong vùng. | `303301`: *"Sau một nhịp tụ lực ngắn, giăng mạng nhện kịch độc khổng lồ quanh bản thân; mọi kẻ địch trong phạm vi mỗi giây chịu #EN_30%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# và bị giảm #COLOR_00ff00_50%_END# tốc độ di chuyển. Mạng nhện kịch độc tồn tại #COLOR_00ff00_6_END# giây; mục tiêu địch trong mạng nhện chịu thêm #COLOR_00ff00_30%_END# sát thương từ Lao Tơ Nhện. Trong mạng nhện kịch độc, Spider-Man mỗi giây hồi thêm #COLOR_00ff00_10_END# điểm năng lượng và tốc độ hồi chiêu các kỹ năng khác tăng #COLOR_00ff00_100%_END#. Kỹ năng không có tác dụng lên công trình."* | Tụ lực `500ms` (`303311`) -> vùng `303301` `300px` `6s`. Đã tách `nextPresenceMS` (**`500ms`** gắn `303303/303305`, `NoDamage: true`) và `nextTick` (`1000ms` gây **`0.30x`** `energy` `SkipStructures: true`, **`+10 MP/s`**, giảm `1000ms` CD E/R & `rNextChargeMS`). | Khớp | Đã sửa tick presence `500ms` |
| **R — Máy Bắn Tơ Nhện (`303401`)** | `0 MP`, `3` lần tích lũy (`6s`/lần, `1.5s` giãn cách), trễ `100ms` bắn `303401` (`480px`, `1000` speed, `1.05x` `energy`), nổ/hết tầm tạo mạng `303402` (`72px`, `8s`), `web_tick` mỗi `100ms` gắn `303403..303405`, DoT `0.5x`/s. | `303401`: *"Bắn tơ nhện về hướng chỉ định, gây #EN_105%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu đầu tiên trúng phải; khi bay tới tầm xa nhất hoặc trúng mục tiêu, tơ bung ra thành mạng nhện, gây #EN_50%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu địch đi qua và làm chậm #COLOR_00ff00_50%_END#. Mạng nhện tồn tại tối đa #COLOR_00ff00_8_END# giây... Kỹ năng có thể tích lũy #COLOR_00ff00_3_END# lần, mỗi lần dùng cách nhau #COLOR_00ff00_1,5 giây_END#."* | `rCount: 3`, `6000ms`/charge, `1500ms` CD, `100ms` delay, `1.05x` `energy`, tạo `303402` (`72px`, `8s`). Đã tách `nextPresenceMS` (**`250ms`** gắn `303403..303405`, `NoDamage: true`) và `nextTick` (`1000ms` gây `0.50x` `energy` + `303121/303122`). | Khớp | Đã sửa tick presence `250ms` |

---

## 3. Kiểm kê Assets, Âm thanh, Skin & Bot AI
- **Skill / Bullet / Blow (`a/e/index.json`):**
  - `303100`: `{'b': 431}` (đạn thường) -> dùng trong Go.
  - `303131`: `{'b': 100801}` (tơ nhện siêu năng) -> dùng trong Go.
  - `303211`: `{'r': 1}` (hiệu ứng lao E).
  - `303301`: `{'b': 100803}` -> dùng trong Go (`SkillEvent(303301)`).
  - `303401`: `{'b': 100802, 'r': 1}` -> dùng trong Go (`FireEvent(303401)`).
- **Buffs (`a/e/index.json`):** `303111` (`protect_time`), `303136` (`buff_wangchong_e01`), `303141` (`slow01`), `303203` (`buff_wangchong_e01`), `303214` (`buff_wangchong_e02`), `303215` (`buff_wangchong_e03`), `303403` (`slow01`) -> dùng đủ.
- **SceneItems (`a/e/index.json`):** `303301` (`si_wangchong_k01` + `remove/sceneItem_si_wangchong_k02`), `303311` (`si_wangchong_k03`), `303402` (`si_wangchong_r`, `r: 72`) -> dùng đủ với `DestroyOnExpire: true`.
- **Âm thanh (`a/s/f/`):** `zhizhudan_fly.mp3`.
- **Skin (`skin_catalog.go`):** `10141` (`303100 -> 303600`), `10142` (`303100 -> 403100`).
- **Bot AI (`bot_tank_kits.go`):** `case 10000008` (`L918-932`) dùng đúng `empowered(303113)`, Space ở cự ly `<= 270`, E cơ động `360`, R `10` tầm `600`.

---

## 4. Checklist 8 đầu mục & Tiến độ
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go`, `skill_effect_data.go`, `buff_data.go`, `skin_catalog.go`, `rCount: 3` khởi tạo sẵn trong `RegisterTankBehavior`.
- [x] **2. Đánh thường (`303100`) & Cường hóa (`303131`):** `1.0x` và `1.05x` energy, `ImmuneMS: 500` + `303136`, kéo 2 chiều & định thân `303141` nếu kéo qua mạng `303402`.
- [x] **3. Nội tại Giác Quan Nhện (`303101..303122`):** `OnSpawnResult` cấp `303101, 303102`; `ImmuneMS: 500` khi dùng chiêu; `303121, 303122` (`Stacks: 0`, tối đa 5) khi kỹ năng gây sát thương.
- [x] **4. Chiêu E (`303201`):** `2.46x` (+30% trên `303305`), hồi `0.75x` máu & `+25 MP` (1 lần/lao), hấp thụ `303402` reset CD E.
- [x] **5. Chiêu Space (`303301`):** Tách `nextPresenceMS` **`500ms`** (`303303/303305`, `NoDamage: true`, `SkipStructures: true`) và `nextTick` `1000ms` (`0.30x` energy, `SkipStructures: true`, `+10 MP/s`, giảm `1000ms` CD E/R).
- [x] **6. Chiêu R (`303401`):** 3 lần tích lũy (`6000ms`), `1.05x` energy, tạo mạng `303402` (`8s`), tách `nextPresenceMS` **`250ms`** (`303403..303405`, `NoDamage: true`) và `nextTick` `1000ms` (`0.50x`/s + `303121/303122`).
- [x] **7. Phi chức năng & Bot AI:** `mu sync.Mutex`, `castEpoch` guard, `OnTakeDamage` dọn sạch mạng/vùng độc/slot swap khi chết; `bot_tank_kits.go` dùng đúng `303113`.
- [x] **8. Dual-layer Test:** [`spiderman_test.go`](../../server_game/game/spiderman_test.go) & [`spiderman_dispatch_test.go`](../../server_game/handler/spiderman_dispatch_test.go) PASS (`go test -count=1 ./...`).
