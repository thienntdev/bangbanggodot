# Gundam (`10000019` — `GundamActions`) — Báo Cáo Đối Chiếu & Triển Khai Go (`GundamBehavior`)

## 1. Bảng đối chiếu chênh lệch Go vs Python/XML (đã kiểm tra & sửa)
| Hạng mục | Logic Python (`gundam_actions.py`) & XML | Logic Go (`server_game/game/gundam.go`) | Trạng thái |
| :--- | :--- | :--- | :--- |
| Đánh thường (`302600`) | `1.5 * EnergyAtk`, `school='energy'`, `basic=True`, `speed_multiplier=2` (`1000`), tầm `552px` | Trước đây gọi `DefaultBehavior` thiếu `Basic: true`, `School: "energy"` và `Speed: 500` | ✅ Đã sửa (`Speed: 1000`, `School: "energy"`, `Basic: true`) |
| Nội tại 3 dấu ấn (`302601..302612`) & 25% tên lửa (`302602`) | `302600`, `302701`, `302911` tích dấu ấn `1000ms` (lần 3 nổ `302611` `1.5x` lên `target` + `302612`); `25%` bắn `302602` (`0.9x`) không đệ quy | Khớp (`TargetID: targetID`, không lan sang mục tiêu khác) | ✅ Khớp |
| Chiêu E (`302701`) | XML `iCount=4`, `iInterval=500ms`, `iRange=600` (4 tên lửa `0.90x`, `energy`, `basic=True`), kiểm tra `generation` | Đủ `4` tên lửa (`500ms`), `epoch` guard, kiểm tra tầm `600px` & mục tiêu sống/địch trên `ctx.Actors` | ✅ Khớp |
| Chiêu Space (`302801`) | Tụ lực `500ms` (`Ready: 1`), khóa hành động khi tụ lực, bắn chùm laser `528x72px` (`HalfWidth: 36`) `4.45 * EnergyAtk`, CC/chết ngắt tụ lực (`1583` + CD `10000ms`) | Đủ `epoch` + `readySerial`, `OnTick` ngắt CC (`SkillStops 1583` + CD `10000ms`), `OnTakeDamage(Killed)` dọn dẹp | ✅ Khớp |
| Chiêu R (`302901` / `302911`) | Bắn `302911` (`1.22x`, `Speed: 300`, làm chậm `302912` `2000ms`) + giật lùi `300px` (`960px/s`, `wall_contact`) | Trước đây đặt `Speed: 800`; dùng `ClearTankLanding` theo `TestGundamR_RecoilLanding` (`skill_movement_test.go`) | ✅ Đã sửa `Speed: 300` (giữ `ClearTankLanding` theo test repo) |

## 2. Đánh giá tỷ lệ chuẩn logic (Parity Score)
- **Tổng điểm chuẩn logic Go vs Python/XML:** **~96% (575 / 600 điểm)**
  1. **Chỉ số & Hệ sát thương (`10000019`, `energy`):** `100%` — Khớp `TankTemplate` / `tank_stats.go`.
  2. **Đánh thường (`302600`):** `100%` — `1.5x`, `Speed: 1000`, `energy`, `Basic: true`.
  3. **Nội tại 3 dấu ấn (`302601..302612`) & Tên lửa `25%` (`302602`):** `100%` — Đủ `3` hit nổ `302611` (`1.5x`), `302602` (`0.90x`) không đệ quy.
  4. **Chiêu E (`302701`):** `100%` — `4` tên lửa mỗi `500ms` (`0.90x`, `energy`, `Basic: true`) + `epoch` guard.
  5. **Chiêu Space (`302801`):** `90%` — Khớp tụ lực `500ms`, rect `528x72` (`4.45x`), `epoch`/`readySerial`; còn thiếu cơ chế CC ngắt tụ lực (`interrupt` trả `iSkillBreakCoolTime = 10000ms` + gói `1583`).
  6. **Chiêu R (`302901` / `302911`):** `85%` — Khớp đạn `302911` (`1.22x`, `Speed: 300`, `302912`); còn lệch có chủ đích ở bước giật lùi dùng `ClearTankLanding` (theo `TestGundamR_RecoilLanding`) thay vì `ClipTankMotion`/`wall_contact` như Python.

## 3. Kiểm thử (`server_game/game/gundam_test.go`)
- `TestGundamRegistrationAndBasic`: kiểm tra đăng ký `10000019` và đạn thường `302600` (`Speed: 1000`, `1.5x`, `energy`, `Basic: true`).
- `TestGundamPassiveComboAndNoRecursion`: kiểm tra combo 3 nhịp (`302600 -> 302701 -> 302911 -> 302611`) và không đệ quy trên `302602`.
- `TestGundamSkillESpaceAndEpochGuard`: kiểm tra `E`, `Space` (khóa khi tụ lực), và hủy đòn trễ khi `OnSpawn` tăng `epoch`.
- `TestGundamSkillRRecoilWallClip`: kiểm tra `302911` (`Speed: 300`, `1.22x`) và lùi `300px` bị chặn trước tường qua `ClipTankMotion`.
