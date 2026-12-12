# Audit Report: Special NPC Maps — Maps 1, 17, 18, 19, 20, 21, 35, 36

## 1. Thông tin Map & Dữ liệu gốc (Map Info & XML / map.json)

| Map ID | ModeType | WinTarget | Thời gian (s) | Chunk2 NPCs | Mục tiêu đặc trưng (Chunk 9 / Chunk 13) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **1** | `3` | `25` | `240` | `45` | Maya: Tù Trưởng `2102`, 2 ổ Nhện mìn `2104` tại `(1284,492)` & `(876,924)`, `MayaQuest 90s`, `rules=17, paths=10, air_drops=3` |
| **17** | `3` | `25` | `240` | `42` | KFC Mascot `2401/2402` x2 đi tuần + hồi máu, `air_drops=2` |
| **18** | `3` | `25` | `210` | `30` | Totem `2107/2108` x2 (+1 điểm, miễn khống chế) |
| **19** | `3` | `25` | `240` | `108` | `2` Robo `2100/2101` + `4` Portals (`1589`) |
| **20** | `3` | `25` | `240` | `18` | `2` Bò `2301` + `2` Chuồng bò `2302` (chăn bò) |
| **21** | `3` | `25` | `240` | `54` | Tháp Năng Lượng `1703/1704` + Tháp Sét `1701/1702`, `air_drops=3` |
| **35** | `3` | `25` | `240` | `44` | `2` Robo `2100/2101` + `4` Portals (`1589`) |
| **36** | `3` | `25` | `240` | `18` | `2` Xe mỏ / Bò `2303, 2305` + `2` Chuồng/Trạm `2304`, `air_drops=2` |

---

## 2. Đối chiếu 3 nguồn: Python vs Go vs Client Godot (3-Source Comparison & Parity Gaps)

| Map | Python (`maya_map.py`, `fastfood_map.py`, `totem_objectives.py`, `robo_actions.py`, `cow_objectives.py`, `lightning_map.py`) | Go (`pvp_map_objectives.go`, `battle_tick.go`, `battle_aoe.go`, `bot_teamwork.go`, `bot_ai.go`) | Client Godot (`battle_state.gd`) | Trạng thái |
| :--- | :--- | :--- | :--- | :--- |
| **Map 1 (Maya)** | `2102` Tù Trưởng (`HP=1494, Armor=225/225, Speed=90, range=480, skill 1000041 4000ms`); `2104` Nhện mìn (`HP=139, Armor=113/113, Speed=140, range=100`, nổ `144px` `500` phys) tại `(1284,492)` & `(876,924)`; sự kiện `MayaQuest 90s` (`+3` điểm) + kích hoạt từ phá hòm Maya | `LoadMapChunk9Data` + `MayaChieftain` + `MineSpider` + `MayaQuest 90s` + trigger phá hòm trong `battle_tick.go` | Nhận spawn `1556`, di chuyển `1564`, điểm `CampScoreChanged` | Khớp 100% |
| **Map 17 (KFC)** | `2401/2402` Mascot (`HP=5000, Armor=25/25, Speed=60`, buff `249/250`), tuần tra theo route, hồi đồng minh trong `216px` `300 + 5% MaxHP` mỗi `10s` bằng skill `1000058`, `+1` điểm khi hạ, hồi sinh `30s` | Đầy đủ tuần tra route, hồi máu `1000058`, cộng điểm và hồi sinh `30s` | `1556`, `1564`, skill & heal sync | Khớp 100% |
| **Map 18 (Totem)** | `2107/2108` (`HP=336, Armor=226/226`, buff `260/261`), miễn khống chế, không rớt đồ (`NoDrop`), `+1` điểm khi phá, hồi sinh `30s` | Triển khai CC immune, `NoDrop=true`, `+1` điểm, hồi sinh `30s` | Cập nhật `1556` & điểm đội | Khớp 100% |
| **Map 19 & 35 (Robo & Portals)** | `2100/2101` (`HP=1800, Armor=100/200, Speed=60, range=480`, buff `30101`), 3-burst `1000006` (`0/300/600ms`, chu kỳ `2250ms`), `+1` điểm, hồi sinh `30s`; `4` portals `1589` | Triển khai `Robo` burst `1000006` + `4` portals `SyncPortalData` (`1589`) | Nhận `1564`, `1589`, `NpcSkills` | Khớp 100% |
| **Map 20 & 36 (Chăn Bò / Xe mỏ)** | Bò `2301` (`20`) / `2303,2305` (`36`) sentinel `HP=-1`; Chuồng `2302` (`20`) / `2304` (`36`) `HP=-1`; lùa khi địch `<=240px` (buff `50313`), tốc độ `100 + 12*(n-1)`, về chuồng `+1` điểm cho `BarnCamp`, hồi sinh `3s` | `Herders`, `BarnCamp`, cộng điểm, respawn `3s`, bot `cowPlan`, `DamageImmune`/`Untargetable` miễn target | `battle_state.gd` xử lý `m_hp = -1` không phải trạng thái chết và tween `1564` | Khớp 100% |
| **Map 21 (Tháp Năng Lượng & Sét)** | `1703/1704` (`HP=10800, Armor=226`, buff `1030003/1030004`, mỗi `30s` cấp `10001321/10001322` + skill `1000132` trong `300px`, `+1` điểm, hồi sinh `30s`); `1701/1702` (`HP=-1, DamageImmune`, buff `1030005`, mỗi `5s` phóng sét lan `1000114 -> 1001114` tối đa `5` mục tiêu `450px/360px`, gây `150` sát thương chuẩn sau `1000ms` qua `10001141`) | `EnergyTower` + `ElectricTower` + `PendingElectricZaps` (`0` sát thương khởi đầu ở đòn sét, xử lý `10001141` sau `1000ms`), bot tránh target trụ bất tử `DamageImmune` | Hiển thị chain lightning skill và trừ máu chuẩn xác | Khớp 100% |

---

## 3. Kiểm kê NPC / Vật thể / Buff / Gói tin mạng (Inventory)

- **NPC IDs:** `2102`, `2104` (Map 1); `2401`, `2402` (Map 17); `2107`, `2108` (Map 18); `2100`, `2101` (Maps 19, 35); `2301`, `2302` (Map 20); `2303`, `2304`, `2305` (Map 36); `1701`, `1702`, `1703`, `1704` (Map 21).
- **Buffs & Skills:** `1000041` (Maya), `249/250` & `1000058` (KFC), `260/261` (Totem), `30101` & `1000006` (Robo), `50313` (Chăn bò), `1030003/1030004/1030005`, `1000132`, `10001321/10001322`, `1000114`, `1001114`, `10001141` (Map 21).
- **Gói tin mạng:** `1556`, `1558`, `1563`, `1564` (MoveEvent không ghi đè `SetMemberPos`), `1589` (`SyncPortalData`), `AddedObjects`, `RemovedObjects`, `NpcSkills`, `CampScoreChanged`.

---

## 4. Checklist 6 trục & Parity Score

| Trục kiểm tra | Maps 1, 17, 18 | Maps 19, 35 | Maps 20, 36 | Map 21 |
| :--- | :--- | :--- | :--- | :--- |
| **1. Map Config & Chunk 9 Rules** | Đạt | Đạt | Đạt | Đạt |
| **2. Win/Lose & Objective Score** | Đạt | Đạt | Đạt | Đạt |
| **3. NPC AI, Route & Skill Timing** | Đạt | Đạt | Đạt | Đạt |
| **4. Armor / Sentinel -1 HP / Immunity** | Đạt | Đạt | Đạt | Đạt |
| **5. Protocol Sync & Bot Plan** | Đạt | Đạt | Đạt | Đạt |
| **6. Automated Test Coverage** | Đạt | Đạt | Đạt | Đạt |
| **Parity Score** | **100%** | **100%** | **100%** | **100%** |
