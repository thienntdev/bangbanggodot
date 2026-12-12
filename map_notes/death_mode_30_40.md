# Audit Report: Death Mode (Sinh Tử) — Map 30 & Map 40

## 1. Thông tin Map & Dữ liệu gốc (Map Info & XML / map.json)

| Map ID | ModeType | WinTarget | Thời gian (s) | Chunk2 NPCs | Cơ chế môi trường / Đặc trưng |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **30** | `4` (Death) | `2` ván (BO3) | `150` / ván | `53` | Hầm Mỏ Sập (`9000030`), vùng tâm `(1092, 852)`, bán kính `250px`, `2` Air Drops |
| **40** | `4` (Death) | `2` ván (BO3) | `150` / ván | `50` | Thành Phố Chết (`108001..108003`), `2` họng xả khí độc mỗi `20s` từ `+30s`, phóng xạ `(1092, 840)`, `2` Portals (`1589`), `2` Air Drops |

---

## 2. Đối chiếu 3 nguồn: Python vs Go vs Client Godot (3-Source Comparison & Parity Gaps)

| Hạng mục | Python (`death_mode.py`, `death_city.py`, `map_portals.py`, `battle_entry.py`) | Go (`battle_modes.go`, `death_mode_helpers.go`, `battle_tick.go`, `handler_battle.go`) | Client Godot (`battle_state.gd`, `protocol_schema.gd`) | Trạng thái |
| :--- | :--- | :--- | :--- | :--- |
| **BO3 & Cô lập điểm kill** | Thắng `2` ván (`WinTarget = 2`); kill trong ván không cộng điểm tổng trận | `InitModeAndMapFeatures` đặt `WinTarget = 2`; `handlePlayerKillDeathLocked` kiểm tra `&& bs.ModeType != 4` | Nhận `1735`, `1733`, `1734`, `1736` cập nhật HUD BO3 | Khớp 100% |
| **Nghỉ giữa ván & Reset ván mới** | Nghỉ `5s` cuối ván (`50353`, `336302`, `4083`), sau đó `resetDeathRoundLocked` hồi HP/MP, vị trí spawn, buff, NPC, portal, drop, bullet | Thực thi đủ pha freeze `5s` -> `resetDeathRoundLocked` + phát `1733`, `1734`, `1736` + `OnSpawn`/`OnSpawnResult` | Khôi phục trạng thái vòng mới qua `1733/1734/1736` và gói spawn | Khớp 100% |
| **Map 30 — Sập hầm mỏ** | Tâm `(1092, 852)`, bán kính `250px`, buff `9000030` và `10300061..63`, `2%` MaxHP mỗi `500ms` sát thương chuẩn | Triển khai trong `death_mode_helpers.go` / `battle_modes.go` | Hiển thị hiệu ứng buff/damage qua broadcast chuẩn | Khớp 100% |
| **Map 40 — Khí độc, Phóng xạ & Portal** | `108001..108003`, `2` vent mỗi `20s` từ `+30s` (`10301001->10301002` `50` + `25/500ms` + `10301004` + `10301006..1007`); phóng xạ `(1092, 840)` `5%..10%` MaxHP/s (`10301021..23`); `2` portals chống ping-pong | Triển khai đủ khí độc, phóng xạ và `PortalExitByChar` + `SyncPortalData` (`1589`) | Xử lý `1589` (`SyncPortalData`) và buff/damage | Khớp 100% |
| **Gói tổng kết `1710`** | Không dùng `1710` cho Mode 4 | Guard trong `handler_battle.go` không phát `1710` ở Mode `1, 2, 4` | Không ghi đè màn hình BO3 | Khớp 100% |

---

## 3. Kiểm kê NPC / Vật thể / Buff / Gói tin mạng (Inventory)

- **Buffs / Effects Map 30:** `9000030`, `10300061`, `10300062`, `10300063`, khóa giữa ván `(50353, 336302, 4083)`.
- **NPCs / Objects Map 40:** `108001`, `108002`, `108003`, `2` Cổng dịch chuyển (`LoadMapPortals`, `Index`, `DestIndex`, `State = 1 <-> 2`).
- **Buffs / Effects Map 40:** `10301001`, `10301002`, `10301004`, `10301006`, `10301007`, `10301021`, `10301022`, `10301023`.
- **Gói tin mạng liên quan:**
  - `1589` (`MsgSyncPortalData` / `EncodeSyncPortalData`)
  - `1733` (`MsgNotifyCampWinRound` / `EncodeNotifyCampWinRound`)
  - `1734` (`MsgNotifyNewRoundStart` / `EncodeNotifyNewRoundStart`)
  - `1735` (`MsgNotifyCampAddWinRound` / `EncodeNotifyCampAddWinRound`)
  - `1736` (`MsgNotifyDeadModeAliveCnt` / `EncodeNotifyDeadModeAliveCnt`)
  - `1563` (`MsgNotifyAirDropProp` / `EncodeNotifyAirDropProp`)

---

## 4. Checklist 6 trục & Parity Score

| Trục kiểm tra | Map 30 | Map 40 | Ghi chú kiểm chứng |
| :--- | :--- | :--- | :--- |
| **1. Map Config & Spawn/Chunk** | Đạt | Đạt | Đọc từ `map.json` + XML `MapTemplate` |
| **2. Win/Lose & Scoring Logic** | Đạt | Đạt | `ModeType = 4`, BO3 (`2` thắng), fix lỗi kết thúc sau 1 ván |
| **3. Environment & Hazard Mechanics** | Đạt | Đạt | Sập hầm mỏ (`30`), khí độc `20s` + phóng xạ + `2` portals (`40`) |
| **4. Buffs & Status Effects** | Đạt | Đạt | Khóa `5s` + buff môi trường chuẩn ID |
| **5. Protocol & Client Sync** | Đạt | Đạt | Đầy đủ `1733/1734/1735/1736` và `1589` kể cả lúc rejoin |
| **6. Automated Test Coverage** | Đạt | Đạt | `TestDeathModeBO3_FullTwoRoundsAndKillIsolation`, `TestDeathCityMap40_VentsRadiationAndPortals`, `TestPvPMapDispatch_DeathModeBO3AndMap70Portals` |
| **Parity Score** | **100%** | **100%** | Đồng bộ hoàn chỉnh Go - Python - Client |
