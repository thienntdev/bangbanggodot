# PvP Map & Mode Parity Notes (`map_notes/`)

> Tổng hợp đối chiếu toàn bộ **22 Map PvP chính thức** giữa Python (`BangBang_Offline/server/`), dữ liệu gốc (`server/public/godot/a/m/<id>/map.json` + XML), Go (`server_game/`), và Client (`client_godot/battle/`).

- **Danh sách tổng hợp:** [AUDIT_LIST.md](AUDIT_LIST.md)
- **Tài liệu chi tiết theo nhóm chế độ:**
  - [Tử chiến BO3 & Thành phố chết (`Map 30, 40`)](death_mode_30_40.md)
  - [Căn cứ, Hộ tống & Cổng dịch chuyển (`Map 12, 14, 50, 70, 169, 35`)](base_escort_portals.md)
  - [Mục tiêu NPC đặc biệt: Bò, Mascot KFC, Totem, Robos, Maya, Lôi điện (`Map 1, 17, 18, 19, 20, 21, 35, 36`)](special_npc_maps.md)
  - [Chiếm cờ, Cát lún & Đấu trường chuẩn (`Map 4, 7, 9, 10, 34, 37, 170`)](occupy_quicksand_standard.md)

## Tổng kết tiến độ
- **Số map đã kiểm tra & vá đạt 100% Parity:** `22 / 22` Map PvP
- **Lỗi nghiêm trọng đã xử lý dứt điểm:**
  1. **Map Sinh tồn (`30, 40`) kết thúc sau 1 ván:** Do `handlePlayerKillDeathLocked` chưa loại trừ `ModeType == 4`, làm kill +1 đè vào `bs.Scores` (`WinTarget=2`). Đã tách bạch hoàn toàn + thêm pha khóa 5s + reset hiệp hoàn chỉnh + đồng bộ gói `1733/1734/1735/1736` + cơ chế lỗ khí/phóng xạ Map 40.
  2. **Thiếu toàn bộ NPC Chunk 9 (`Robot`, `Bò/Xe mỏ`, `Mascot KFC`, `Totem`, `BombCart 2 phe`, `BaseRobot`, `Nhện mìn`, `Tù trưởng`, `Trụ Sét/Năng lượng`, `Lốc xoáy`):** Đã viết `LoadMapChunk9Data` + `pvp_map_objectives.go` đọc trực tiếp từ `map.json`, đồng bộ `1556` (`-1` HP sentinel), `1564` MoveEvent, `1589` PortalData và Bot AI.
