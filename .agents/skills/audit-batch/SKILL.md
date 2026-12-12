---
name: audit-batch
description: >-
  Lệnh tắt (/audit-batch <danh sách tank>) để chạy /audit lần lượt từng tank theo đúng quy trình 5 bước
  của skill go-python-parity-audit: xong hẳn từng tank (note + test -count=1 pass) mới sang tank tiếp theo,
  tạm gác nếu lệch >= 50%, cập nhật tank_notes/AUDIT_LIST.md & README.md và tổng kết Parity Score.
---

# Batch Tank Parity Audit (`/audit-batch`)

Khi người dùng gọi `/audit-batch <danh sách tank>` (hoặc paste danh sách tank bất kỳ), thực hiện tuần tự từng tank theo đúng quy trình sau:

1. Đọc và tuân thủ **100%** quy trình 5 bước trong `.agents/skills/go-python-parity-audit/SKILL.md`:
   - Lấy **logic chức năng + logic phi chức năng** từ Python (`BangBang_Offline/server/`).
   - **Nếu mô tả chiêu (`server/public/godot/a/i/tips.json`, `garage.json`, `SkillTemplate_table.xml` `szDesc`) lệch so với Python → LÀM THEO MÔ TẢ CHIÊU.**
   - **Số liệu lấy từ Mô tả Chiêu** (chỉ fallback XML/Python nếu mô tả không ghi).
2. **Yêu cầu bắt buộc cho mỗi tank:**
   - Chia nhỏ 8 đầu mục (`Chỉ số & Assets` → `Đánh thường` → `Nội tại/Spawn` → `E` → `Space` → `R` → `Phi chức năng & Bot AI` → `Dual-layer Test`), làm xong mục nào đánh dấu `[x]` + note ngay.
   - **Bắt buộc đọc hết class cha / mixin / module phụ được `import` trong `*_actions.py`** và **cấm viết `go_implementation.md` bản rút gọn** (phải có đủ Thông tin chung, Bảng 3 nguồn FULL TEXT, Kiểm kê Assets/Skin/Sound/Bot AI, và Checklist 8 mục).
   - Nếu tank nào lệch **`>= 50%`**: đánh dấu `[~] Tạm gác (lệch ~XX%)` vào `tank_notes/README.md` + `tank_notes/AUDIT_LIST.md` và chuyển ngay sang tank kế tiếp.
   - Nếu tank `< 50%` lệch: **bắt buộc sửa chuẩn dứt điểm tới 100%** (kể cả khi cần mở rộng `ActorContext`/`BattleState`/`room.go`/`handler_battle.go` và vượt qua đủ 4 cổng **Gate A–D** — Trace 1-đối-1 + Check bẫy Engine + Test số HP thật/thời gian/vị trí sống + Reviewer `research` độc lập — không dừng ở bản xấp xỉ 97–99%), cập nhật `tank_notes/<id>_<slug>/go_implementation.md` + `README.md` + `AUDIT_LIST.md`, chạy `go build ./...` và `go test -count=1 ./...` PASS cho tank đó rồi mới sang tank tiếp theo.
3. **Tổng kết cuối lô:** Lập bảng tổng kết **Parity Score (`%`)** và trạng thái của toàn bộ các tank trong danh sách.
