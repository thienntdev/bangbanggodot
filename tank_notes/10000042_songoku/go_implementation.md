# Songoku (`10000042` — `SongokuBehavior`) — Báo Cáo Audit (`Tạm gác`)

> **Trạng thái:** **Tạm gác (lệch ~85%)** theo quy tắc `>= 50%` của skill `go-python-parity-audit`.

## Lý do tạm gác
- **Python (`songoku_actions.py`) & Go (`songoku.go`)** triển khai bộ kỹ năng cũ (`E 316201` Thuấn Gian Di Động trễ 1s, `Space 316301` Tái Áp Chi Nộ biến hình 12s, không có chiêu R).
- **Mô tả chiêu trên Client (`garage.json`)** mô tả bộ kỹ năng rework hoàn toàn khác (`E 316201` Grudgeless Strike 2 cộng dồn 160%, `Space 316301` Saiyan Thịnh Nộ 8s + Kamehameha 360% 1.5s, `R 316101` Bản Năng Siêu Phàm giảm ST 5–20% + ném 180%/240%), trong khi `tank_skills.go` vẫn là `{316201, 316301, 316101, 0}`.
- Cần chốt lại bộ asset/XML trước khi migrate sang bộ rework mới nên tạm gác chuyển sang tank kế tiếp.
