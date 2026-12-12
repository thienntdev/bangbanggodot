---
name: pvp-map-parity-audit
description: >-
  Quy trình đối chiếu, kiểm kê NPC/vật thể/cơ chế đặc trưng và đồng bộ logic toàn bộ các Map & Chế độ chơi PvP
  giữa Python (BangBang_Offline), dữ liệu XML/map.json, Backend Go (server_game) và Client Godot (client_godot).
  Kích hoạt khi người dùng yêu cầu kiểm tra, đối chiếu, bổ sung NPC trên map (robot, bò, totem, mascot, xe hộ tống, nhện, lốc),
  sửa luật chế độ chơi PvP (tử chiến BO3, chiếm cờ, căn cứ, hộ tống) hoặc chạy /audit-map.
---

# PvP Map & Mode Parity Audit Skill

Dùng skill này để kiểm tra và chuẩn hóa toàn bộ **Map PvP, NPC trên map, Vật thể tương tác, Luật chế độ chơi, Đồng bộ gói tin mạng và Bot AI** giữa **Python (`BangBang_Offline/server/`)**, **XML/Map JSON (`BangBang_Offline/data/xmlpack/`, `server/public/godot/a/m/`)**, **Go (`server_game/`)**, và **Client (`client_godot/`)**.

> [!IMPORTANT]
> **Nguyên tắc bắt buộc khi Audit Map PvP:**
> 1. **`BangBang_Offline/` chỉ để tham khảo:** Tuyệt đối **không sửa** file trong `BangBang_Offline/`. Mọi bản sửa chỉ thực hiện ở `server_game/`, `client_godot/` (nếu cần đồng bộ hiển thị/handler), và tài liệu `map_notes/`.
> 2. **Không mặc định `map.json` giống nhau:** Mỗi `MapID` trong Python cài module riêng và đọc các mảng dữ liệu khác nhau trong `map.json` (`npcs`, `robos`, `flags`, `portals`, `base_waves`, `route`/chỉ số chuồng, vật thể hồi sinh...). Bắt buộc đọc **đồng thời** module Python + dữ liệu thật trong `server/public/godot/a/m/<map_id>/map.json` + XML (`AINpcTemplate_table.xml`, `AINpcArmsTemplate_table.xml`, `AINpcLevelTemplate_table.xml`, `MapTemplate_table.xml`, `BattleExpTemplate_table.xml`).
> 3. **Tách bạch Luật thắng Chế độ chơi (Anti-Bug Check):** Phải kiểm tra `handlePlayerKillDeathLocked` (`battle_tick.go`) vs `tickModesLocked` (`battle_modes.go`) vs `pk_rules.go`:
>    - **Chế độ Sinh tồn / Tử chiến (`ModeType == 4`, Map `30, 40`):** Thắng theo **số hiệp (BO3 — 2 ván thắng)**, tuyệt đối **không** cộng `bs.Scores` theo mạng kill hay cho kết thúc trận ngay khi đủ `2` kill trong hiệp 1; giữa các hiệp phải reset đầy đủ trạng thái (vị trí, HP/MP, buff, đạn, NPC, drop) và gửi đúng gói vòng đấu (`1734`, `1735`, `1736` nếu client hỗ trợ).
>    - **Chế độ Căn cứ (`ModeType == 1`, Map `12, 14, 50, 169`):** Thắng theo phá nhà chính hoặc `% HP` nhà chính khi hết giờ; không lấy mạng kill làm điều kiện thắng.
>    - **Chế độ Chiếm cờ (`ModeType == 2`, Map `7, 9, 10, 37, 170`):** Thắng theo điểm cờ (`WinTarget = 1000`); kiểm tra `x2` khi chiếm cả 3 cờ.
>    - **Chế độ Hộ tống (Map `70`):** Đọc đúng cơ chế thắng/tốc độ/xe 2 phe trong `escort_mode.py`.
> 4. **Đủ NPC & Object trên map + Đồng bộ Client thật:** Mọi NPC di chuyển hoặc mục tiêu map (**Robot lính đẩy đường, Bò/Xe mỏ, Mascot KFC, Totem, Xe hộ tống, Nhện mìn, Tù trưởng Maya, Cổng dịch chuyển, Vùng lốc/Cát lún, Lỗ khí Map 40**) không chỉ tồn tại dưới dạng biến server ngầm mà phải **phát sinh đúng `MapNPC`/`Object`, có `ObjectKind`/`TemplateID`/`fHpCoef` chuẩn S1556, cập nhật di chuyển/va chạm/HP, thưởng/buff, và hồi sinh đúng chu kỳ**.
> 5. **Trung thực dữ liệu:** Chỉ khẳng định map đã chuẩn khi đã đọc code Python + `map.json` + Go + `client_godot/battle/` và chạy `go build ./...` + `go test -count=1 ./...` pass toàn bộ sau chỉnh sửa cuối cùng.

---

## Bản đồ đối chiếu Map PvP chuẩn (Python ↔ Go)

| Nhóm / MapID | Module Python tham chiếu | File Go hiện tại | Trọng tâm cần kiểm tra |
| :--- | :--- | :--- | :--- |
| **Lõi trận PvP & Hồi sinh/Thưởng** | `battle_runtime.py`, `battle_entry.py`, `pk_rules.py`, `battle_map.py`, `battle_levels.py` | `battle_tick.go`, `pk_rules.go`, `map_spawns.go`, `handler_battle.go` | Thời lượng, `WinTarget`, `ModeType`, `BattleLevel`/`Exp`, `RespawnDelay`, tường `-1`/nước `-2`, `entry` snapshot & `rejoinBattle` |
| **Vật thể map & Pickups chung** | `map_objects.py`, `robo_actions.py` | `map_objects.go`, `battle_drops.go`, `battle_repair.go`, `battle_turret.go` | `robos` từ map, trụ (`Type 4`), căn cứ (`Type 3`), hộp máu (`Type 6`), hòm/airdrop (`105, 106, 412..418`), thùng nổ/vật cản (`Type 1`) |
| **Base Mode (`12, 14, 50, 169`)** | `base_mode.py` | `battle_modes.go`, `map_objects.go` | `BaseRobot` waves dùng đúng `WaveRules` từ `map.json`, AI đẩy đường + `firing_position` + bắn `1000165`, exp cấp độ trận |
| **Chiếm cờ (`7, 9, 10, 37, 170`)** | `occupy_rules.py` | `battle_flag.go`, `battle_tick.go` | Snapshot cờ khi vào trận, bán kính `60px`, `3000ms`/nhịp, `x2` khi đủ 3 cờ, gói `1732` / `FlagSnapshot` |
| **Sinh tồn / Tử chiến (`30, 40`)** | `death_mode.py`, `death_city.py` | `battle_modes.go`, `battle_tick.go` | **BO3 đủ 2 ván thắng** (không bị kill count kết thúc sớm ở ván 1), reset hiệp hoàn chỉnh, bo `60s`, Map 40 (`death_city`: hố khí `30s`, phóng xạ, buff `108001..108003`, `10301006..10301007`) |
| **Hộ tống (`70`)** | `escort_mode.py` | `battle_modes.go`, `pk_rules.go` | `BombCart` 2 phe, bảng tốc độ `(0,50,60,70,75,80)`, `90%` giảm sát thương, spawn object `1601` (`1556`) & đồng bộ tọa độ di chuyển lên client |
| **Bò & Xe mỏ (`20, 36`)** | `cow_objectives.py` | *(Chưa có file riêng)* | `CowObject` / xe mỏ (`fHpCoef=-1` trong `1556`), đi theo `route` rút gọn góc, buff người lùa (`50313`), điểm chuồng (`50315`), hồi sinh |
| **Đồ ăn nhanh (`17`)** | `fastfood_map.py` | *(Chưa có)* | `Mascot` (*Ông già KFC A/B*, `5000 HP`) tuần tra & hồi máu |
| **Totem (`18`)** | `totem_objectives.py` | *(Chưa có)* | `TotemObject` đọc từ `AINpcTemplate`/`Arms`/`Level`, hồi sinh `30s`, không rơi drop |
| **Maya (`1`)** | `maya_map.py` | `battle_map_features.go` | `MineSpider` (Nhện mìn), `MayaChieftain` (Tù trưởng rơi buff khi chết), bẫy/buff map Maya |
| **Lôi Điện (`21`)** | `lightning_map.py` | `battle_map_features.go` | Mục tiêu năng lượng (`TotemObject`) & trụ sét phòng thủ nhà chính |
| **Cổng dịch chuyển (`35, 40`)** | `map_portals.py` | `map_objects.go`, `battle_map_features.go` | Chunk tag `13`, `portal_snapshot` khi vào trận, snap tức thời + `stop_move` + CD |
| **Sa mạc / Cát lún (`170`)** | `quicksand_map.py` | `battle_map_features.go` | Vùng cát lún kéo/làm chậm, lốc xoáy tuần tra theo tuyến, 3 buff `10400231..10400233` |

---

## Quy trình Audit & Triển khai 5 bước (6 trục)

### Bước 1: Xác định Map / Chế độ & Đọc đủ nguồn dữ liệu
1. Xác định rõ phạm vi được yêu cầu: 1 `MapID` cụ thể, 1 nhóm chế độ (`Death`, `Base`, `Escort`, `Occupy`), hay `all`.
2. Đọc **đầy đủ** các file liên quan:
   - Python: `battle_entry.py`, `pk_rules.py`, `battle_runtime.py` + module riêng của map (`base_mode.py`, `death_mode.py`, `death_city.py`, `escort_mode.py`, `cow_objectives.py`, `fastfood_map.py`, `totem_objectives.py`, `maya_map.py`, `lightning_map.py`, `map_portals.py`, `quicksand_map.py`, `occupy_rules.py`, `map_objects.py`, `robo_actions.py`).
   - Dữ liệu map & XML: `server/public/godot/a/m/<map_id>/map.json` + các bảng `MapTemplate_table.xml`, `AINpcTemplate_table.xml`, `AINpcArmsTemplate_table.xml`, `AINpcLevelTemplate_table.xml`, `BuffTemplate_table.xml`, `SkillTemplate_table.xml`.
   - Go: `map_objects.go`, `map_spawns.go`, `battle_modes.go`, `battle_map_features.go`, `battle_flag.go`, `battle_drops.go`, `battle_repair.go`, `battle_turret.go`, `battle_tick.go`, `pk_rules.go`, `handler_battle.go`, `protocol/messages.go`, `bot_ai.go`, `bot_teamwork.go`.
   - Client Godot: kiểm tra `client_godot/battle/` xem client xử lý các packet của map đó như thế nào (`1556` với `fHpCoef=-1`, move NPC, `1710`/`1732`/`1734..1736`, thông báo UI `3996`, hiệu ứng cổng/lốc/xe).

---

### Bước 2: Đối chiếu chi tiết theo 6 trục

1. **Trục 1 — Dữ liệu Map & Cấu hình (`map.json` + `MapTemplate` + `AINpcTemplate`):**
   - Kiểm tra `DurationSec`, `WinTarget`, `ModeType`, điểm spawn theo phe, vùng tường `-1` / nước `-2` / bụi / khu an toàn.
   - Kiểm tra Go đã parse hết mọi chunk/field mà Python đọc từ `map.json` chưa (`npcs`, `robos`, `flags`, `portals`, `base_waves`, `cows`/`route`, `totems`, `mascots`, `air_drops`, `vents`...).
2. **Trục 2 — NPC Map & Mục tiêu Di động (`Robot`, `Bò`, `Mascot`, `Totem`, `BombCart`, `Nhện`, `Tù trưởng`):**
   - Kiểm tra danh sách đầy đủ NPC xuất hiện lúc bắt đầu trận và theo wave định kỳ.
   - Kiểm tra chỉ số (`HP`, `Attack`, `Speed`, `AlertRange`, `SkillID`, `fHpCoef=-1` cho mục tiêu bất tử/đẩy đường), hành vi AI (tuần tra, bám lane, `firing_position`, nhặt/đẩy theo đồng minh gần), sát thương/buff khi trúng hoặc khi hạ gục, và chu kỳ hồi sinh.
3. **Trục 3 — Luật Chế độ chơi, Tỉ số, Hiệp đấu & Điều kiện thắng:**
   - Rà soát **tách bạch tuyệt đối** điều kiện tăng tỉ số & kết thúc trận giữa Deathmatch (`ModeType 3/7`), Base (`ModeType 1`), Occupy (`ModeType 2`), Escort (`Map 70`), Death BO3 (`ModeType 4`).
   - Với **Tử chiến (`30, 40`)**: xác minh số hiệp thắng = `2` (BO3), kiểm tra hòa hiệp (so sống sót + tổng %HP), pha khóa 5 giây giữa hiệp, reset sạch toàn bộ trận sang hiệp 2/3, và đóng/giảm bán kính vòng bo sau `60s`.
4. **Trục 4 — Cơ chế Môi trường, Bẫy, Buff Map & Pickups:**
   - Cổng dịch chuyển (`35, 40`), Lốc & Cát lún & Buff thưởng (`170`), Tháp sét (`21`), Ổ nhện & Tù trưởng (`1`), Hố khí & Phóng xạ (`40`), Hòm air-drop (`60s`), Hộp sửa máu (`Type 6`), Thùng nổ/chướng ngại vật (`Type 1`).
5. **Trục 5 — Giao thức Mạng & Hiển thị Client (`server_game` ↔ `client_godot`):**
   - Kiểm tra các gói tin lúc vào trận (`1550`, `1551`, `1556`, cờ, cổng, hiệp đấu `1586`) và lúc `rejoinBattle`.
   - Kiểm tra đồng bộ realtime trong `broadcastTickResult` (`handler_battle.go`): spawn NPC mới, cập nhật vị trí di chuyển của NPC/Robot/Bò/Xe hộ tống, xóa vật thể (`1564`), thông báo map (`ModeAnnouncements`), buff & HP/MaxHP/Hòa/Thắng từng hiệp.
6. **Trục 6 — Bot AI & Kiểm thử xuyên tầng (`game` + `handler`):**
   - Kiểm tra `bot_ai.go` / `bot_teamwork.go` đã biết ưu tiên mục tiêu của map đó chưa (ăn bò/hộ tống xe, phá robot/totem, chiếm cờ, tránh vùng độc/lốc/bo).
   - Viết test kiểm chứng ở cả tầng `game` và tầng `handler` (`WSConn` + `processTick` + `executeActorSkill` + `handlePlayerKillDeathLocked`).

---

### Bước 3: Lập báo cáo & Ghi chú vào `map_notes/`

Tạo hoặc cập nhật tài liệu tại `map_notes/`:
- `map_notes/AUDIT_LIST.md`: bảng danh sách toàn bộ Map PvP kèm trạng thái (`[ ]` / `[x]`) và Parity Score (`%`).
- `map_notes/README.md`: tổng quan tiến độ và bảng liên kết từng map.
- `map_notes/<map_id>_<slug>.md`: báo cáo chi tiết cho từng map gồm 4 phần:
  1. **Thông tin Map & Dữ liệu gốc (`MapTemplate`, `map.json`, `AINpcTemplate`)**
  2. **Bảng đối chiếu 3 nguồn (`Python` vs `Data/map.json/Client` vs `Go`) + Mức độ lệch**
  3. **Bảng kiểm kê NPC, Vật thể, Buff Map & Gói tin mạng (`S→C` / `C→S`)**
  4. **Checklist triển khai & Parity Score theo 6 trục (`%`)**

---

### Bước 4: Quy tắc Sửa chuẩn & Chia nhỏ đầu mục

1. Nếu **chỉ audit / rà soát** theo yêu cầu tổng quan: lập đủ bảng Gap Report & Parity Score vào `map_notes/` trước, nêu rõ các lỗi nghiêm trọng ưu tiên sửa trước (như lỗi thắng 1 ván ở map sinh tồn, thiếu NPC `robos`/`cow`/`totem`/`mascot`, hoặc thiếu đồng bộ client).
2. Khi **triển khai sửa / port cho từng Map** (hoặc khi người dùng chỉ định sửa map cụ thể):
   - Chia nhỏ theo đúng 6 đầu mục (`1. Parse map.json & XML` → `2. NPC & Moving Objectives AI` → `3. Mode Rules / Round Lifecycle` → `4. Hazards & Map Buffs` → `5. Protocol & Client Sync` → `6. Bot AI & Dual-layer Tests`).
   - Đánh dấu `[x]` ngay vào `map_notes/<map_id>_<slug>.md` sau từng mục, kiểm tra kỹ không làm hỏng logic các map PvP/PvE khác dùng chung `BattleState` / `handler_battle.go`.
   - Đồng bộ `map_notes/AUDIT_LIST.md` & `map_notes/README.md` ngay khi xong mỗi map.

---

### Bước 5: Xác nhận (Verification) — Không dùng cache

Sau mọi chỉnh sửa ở `server_game/`:
1. Chạy trong `server_game`:
   - `go build ./...`
   - `go test -count=1 ./...`
2. Xác nhận **100% packages pass** (`exit code 0`), không có test bị skip hoặc nới lỏng assertion.
3. Trong báo cáo kết quả cho người dùng, trích dẫn chính xác đường dẫn file (`file://`), tên hàm, `MapID`, `TemplateID`, `MsgID`, và kết quả chạy test thực tế.
