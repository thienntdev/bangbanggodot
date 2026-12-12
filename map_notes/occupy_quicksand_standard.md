# Audit Report: Occupy, Quicksand & Standard PvP — Maps 4, 7, 9, 10, 34, 37, 170

## 1. Thông tin Map & Dữ liệu gốc (Map Info & XML / map.json)

| Map ID | ModeType | WinTarget | Thời gian (s) | Chunk2 NPCs | Cờ chiếm đóng / Vật thể đặc trưng |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **4** | `3` (Kill) | `25` | `240` | `71` | `kp14 = 8`, `air_drops = 3`, hỗ trợ passive buffs `10400231..233` |
| **34** | `3` (Kill) | `25` | `210` | `91` | `air_drops = 3`, chuẩn XML `win=25`, hỗ trợ passive buffs `10400231..233` |
| **7** | `2` (Occupy) | `1000` | `600` | `26` | `flags = 1` (Chiếm 1 cờ trung tâm) |
| **9** | `2` (Occupy) | `1000` | `600` | `44` | `flags = 3` (Chiếm 3 cờ, giữ đủ 3 cờ `x2` tốc độ điểm) |
| **10** | `2` (Occupy) | `1000` | `600` | `38` | `flags = 3` (Chiếm 3 cờ, `x2` điểm) |
| **37** | `2` (Occupy) | `1000` | `600` | `37` | `flags = 1` (Chiếm 1 cờ) |
| **170** | `2` (Occupy + Quicksand) | `1000` | `600` | `49` | `flags = 3` + `4` Cơn Lốc (`Tornado` `3260216`, `HP=-1, Speed=100`, spawn `0/60/180/270s`) |

---

## 2. Đối chiếu 3 nguồn: Python vs Go vs Client Godot (3-Source Comparison & Parity Gaps)

| Nhóm Map | Python (`occupy_rules.py`, `quicksand_map.py`, `pk_rules.py`) | Go (`battle_map_features.go`, `pvp_map_objectives.go`, `handler_battle.go`) | Client Godot (`battle_state.gd`, `protocol_schema.gd`) | Trạng thái |
| :--- | :--- | :--- | :--- | :--- |
| **Maps 7, 9, 10, 37 (Occupy)** | Bán kính cờ `60px`, chu kỳ cộng điểm `3000ms`, chiếm đủ `3/3` cờ nhận `x2` điểm, thắng ở `1000` điểm hoặc hết `600s`; gói tin `1565`, `1731`, `1732`, không dùng `1710` | Triển khai đầy đủ flag capture radius `60px`, tick `3000ms`, `x2` 3 cờ; gửi `1565` & `1731` khi vào trận/rejoin; chặn `1710` ở Mode 2 | Đọc `1565`, `1731` (`MsgNotifyOccupyScoreInit`), `1732` cập nhật tiến trình cờ & thanh điểm | Khớp 100% |
| **Map 170 (Quicksand + 3 Flags)** | `3` cờ chuẩn Occupy + `4` Lốc xoáy `3260216` (`HP=-1, Speed=100`), xuất hiện tại mốc `0s, 60s, 180s, 270s`, `0` sát thương, buff khống chế `10400191/193/196` | Parse route từ Chunk 9, spawn theo đúng mốc `0/60/180/270s`, `DamageImmune`, gây `0` dmg và áp dụng `10400191/193/196`, phát `1556` + `1564` | Tween Tornado qua `1564`, `m_hp = -1` hoạt động bình thường | Khớp 100% |
| **Maps 4 & 34 (Kill + Buffs)** | Map `4` (`win=25, t=240`) & Map `34` (`win=25, t=210`), `air_drops = 3`, passive buffs `10400231..233` | Đồng bộ đúng `WinTarget` & `TimeLimit` theo XML, xử lý air drop `1563` và passive buffs `10400231..233` | Nhận `1563` & buff chuẩn | Khớp 100% |

---

## 3. Kiểm kê NPC / Vật thể / Buff / Gói tin mạng (Inventory)

- **Objects & NPCs:** Cờ chiếm đóng (`1..3` cờ tùy map `7, 9, 10, 37, 170`), `Tornado` `3260216` (Map `170`, `HP=-1, Speed=100`), vật thể rương/tường từ Chunk 2.
- **Buffs:** `10400191`, `10400193`, `10400196` (Map `170` lốc xoáy); `10400231`, `10400232`, `10400233` (passive buffs).
- **Gói tin mạng:**
  - `1565`: Đồng bộ vị trí/trạng thái cờ chiếm đóng
  - `1731` (`MsgNotifyOccupyScoreInit` / `EncodeNotifyOccupyScoreInit`): Khởi tạo điểm Occupy khi vào trận / rejoin
  - `1732`: Cập nhật tiến trình chiếm cờ & điểm
  - `1556`, `1563`, `1564`: Đồng bộ lốc xoáy `3260216` và tiếp tế air drop

---

## 4. Checklist 6 trục & Parity Score

| Trục kiểm tra | Maps 4, 34 | Maps 7, 9, 10, 37 | Map 170 |
| :--- | :--- | :--- | :--- |
| **1. Map Config & XML Parity** | Đạt | Đạt | Đạt |
| **2. Win/Lose & Occupy Scoring** | Đạt | Đạt | Đạt |
| **3. Environment & Tornado Schedule** | Đạt | Đạt | Đạt |
| **4. Buffs & Damage Rules** | Đạt | Đạt | Đạt |
| **5. Protocol (`1565/1731/1732/1564`)** | Đạt | Đạt | Đạt |
| **6. Automated Test Coverage** | Đạt | Đạt | Đạt |
| **Parity Score** | **100%** | **100%** | **100%** |
