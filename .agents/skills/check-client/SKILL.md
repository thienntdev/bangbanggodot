---
name: check-client
description: >-
  Lệnh tắt (/check-client hoặc /check-client <mục>) kích hoạt workflow client-backend-parity:
  kiểm tra tuần tự từng mục to -> mục con xem các feature của client_godot đã triển khai ở server_game chưa và ghi file note theo ngày giờ.
---

# Alias cho `/client-backend-parity`

Khi người dùng gọi `/check-client` (hoặc `/check-client <tên/số mục>`), hãy đọc và thực hiện **đầy đủ 100%** quy trình 4 bước trong:
- `.agents/skills/client-backend-parity/SKILL.md`

- Nếu người dùng không truyền tham số (`/check-client`): tạo file `client_backend_audit/<YYYY-MM-DD_HH-mm-ss>.md` và kiểm tra lần lượt từ `1.1` đến `8.4`.
- Nếu người dùng chỉ định mục (ví dụ `/check-client 4` hoặc `/check-client shop`): vẫn tạo file `client_backend_audit/<YYYY-MM-DD_HH-mm-ss>.md` nhưng tập trung rà tuần tự toàn bộ task con của mục đó.
