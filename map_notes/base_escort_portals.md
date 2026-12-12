# Audit Report: Base, Escort & Portals — Maps 12, 14, 50, 169, 70, 35

## 1. Thông tin Map & Dữ liệu gốc (Map Info & XML / map.json)

| Map ID | ModeType | Thời gian (s) | Chunk2 NPCs | Chunk9 / Portals / Air Drops | Mô tả cơ chế |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **12** | `1` (Base) | `900` | `100` | `air_drops = 3`, không có `base_waves` | Căn cứ chuẩn (thắng khi phá nhà chính hoặc % HP nhà chính cao hơn khi hết giờ) |
| **14** | `1` (Base) | `900` | `131` | `air_drops = 4`, không có `base_waves` | Căn cứ chuẩn, không spawn robot wave |
| **50** | `1` (Base) | `900` | `70` | `rules = 7, paths = 21, base_waves = 6, air_drops = 3` | Căn cứ có `BaseRobot` `2431` (Camp 1) & `2432` (Camp 2) đi theo đường |
| **169** | `1` (Base) | `900` | `67` | `air_drops = 3`, không có `base_waves` | Căn cứ chuẩn, bỏ spawn robot hardcode sai trước đây |
| **70** | `1` (Escort Race) | `900` | `61` | `bomb_carts = 2, air_drops = 1` | Hộ tống 2 xe bom `1601` đua về `100%` quãng đường |
| **35** | `3` (Kill + Portals) | `240` (`win=25`) | `44` | `portals = 4, robos = 2` | Có 4 Cổng dịch chuyển Chunk 13 (`S1589`) + 2 Robo `2100/2101` |

---

## 2. Đối chiếu 3 nguồn: Python vs Go vs Client Godot (3-Source Comparison & Parity Gaps)

| Hạng mục | Python (`base_mode.py`, `escort_mode.py`, `map_portals.py`, `robo_actions.py`) | Go (`pvp_map_objectives.go`, `battle_tick.go`, `battle_map_features.go`, `bot_teamwork.go`) | Client Godot (`battle_state.gd`, `protocol_schema.gd`) | Trạng thái |
| :--- | :--- | :--- | :--- | :--- |
| **Maps 12, 14, 169 (Base thuần)** | Chỉ có nhà chính & trụ, không spawn robot trên các map không có `base_waves` | Đã xóa bỏ spawn robot hardcode sai; giữ đúng luật phá căn cứ / so % HP | Hiển thị trụ, nhà chính, air drop chuẩn | Khớp 100% |
| **Map 50 (`BaseRobot` 2431/2432)** | Đọc từ Chunk 9 (`base_waves=6`, `paths=21`), `HP=2598, Armor=191/191, Speed=90, range=650`, interval `90s`, begin `7s/10s`, skill `1000165` (`2400ms`) | Parse `npcCreateRules` + `paths` qua `LoadMapChunk9Data`; spawn & di chuyển wave robot qua `pvp_map_objectives.go` | Nhận `1556`, `1558`, `1564` MoveEvent và skill NPC | Khớp 100% |
| **Map 70 (`BombCart` 1601 Escort)** | `HP=7500, Armor=113`, tốc độ theo số người hộ tống `[0,50,60,70,75,80]`, giảm `90%` sát thương khi đang được hộ tống, buff `70000x1..4`, hồi sinh `10s`, thắng khi đạt `100%` hoặc `bombCartProgressLocked` lúc hết giờ | Triển khai đầy đủ `BombCart`, `determineWinner()` so `bombCartProgressLocked`, bot `escortPlan`, guard không gửi `1710` cho Map 70 | Nhận `1556`, `1564` di chuyển xe bom và buff tốc độ/giáp | Khớp 100% |
| **Map 35 (4 Portals + 2 Robo)** | 4 Portals Chunk 13 (`1 <-> 2`), đồng bộ `1589`; 2 Robo `2100/2101` (`HP=1800, Armor=100/200, Speed=60, range=480`) | `LoadMapPortals` + `SnapshotPortals()` (`1589`) + `Robo` burst `1000006` | `SyncPortalData` (`1589`) + tween Robo qua `1564` | Khớp 100% |

---

## 3. Kiểm kê NPC / Vật thể / Buff / Gói tin mạng (Inventory)

- **NPCs:**
  - Map `50`: `2431` (Camp 1 BaseRobot), `2432` (Camp 2 BaseRobot) — `HP=2598, Armor=191/191, Speed=90, range=650`.
  - Map `70`: `1601` (BombCart x2) — `HP=7500, Armor=113`, speeds `[0,50,60,70,75,80]`.
  - Map `35`: `2100` / `2101` (Robo x2) — `HP=1800, Armor=100/200, Speed=60, range=480` + 4 Portals Chunk 13.
- **Skills & Buffs:**
  - Map `50`: Skill `1000165` (`2400ms`).
  - Map `70`: Buff `70000x1..4`, giảm `90%` damage nhận vào khi có người hộ tống.
  - Map `35`: Robo buff `30101`, 3-burst skill `1000006` (`0/300/600ms`, interval `2250ms`).
- **Gói tin mạng:** `1556`, `1558`, `1563`, `1564`, `1589` (`MsgSyncPortalData`), skill broadcast `NpcSkills`, và chặn `1710` trên Mode `1` / Map `70`.

---

## 4. Checklist 6 trục & Parity Score

| Trục kiểm tra | Maps 12, 14, 169 | Map 50 | Map 70 | Map 35 |
| :--- | :--- | :--- | :--- | :--- |
| **1. Map Config & Chunk 9/13** | Đạt | Đạt | Đạt | Đạt |
| **2. Win/Lose & Tie-break** | Đạt | Đạt | Đạt | Đạt |
| **3. NPC Wave / Escort / Portal** | Đạt | Đạt | Đạt | Đạt |
| **4. Damage / Armor / Buff Rules** | Đạt | Đạt | Đạt | Đạt |
| **5. Protocol & Bot Teamwork** | Đạt | Đạt | Đạt | Đạt |
| **6. Automated Test Coverage** | Đạt | Đạt | Đạt | Đạt |
| **Parity Score** | **100%** | **100%** | **100%** | **100%** |
