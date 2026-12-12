# Báo cáo Parity Audit — Luffy (`10000046`)

## 1. Thông tin chung & Chỉ số cấu hình

- **TankID:** `10000046` — **Luffy** (`LuffyBehavior` / `LuffyActions`)
- **Phân loại:** Chiến Sĩ Khống Chế Đánh Lui (`cls: 2`, `type: 1`, `hard: 2`)
- **Hệ sát thương:** Vật Lý (`physical`)
- **Danh sách SkillID & BuffID:**
  - `320100` (Đánh thường — Hải Tặc Hỏa Pháo `408px`, `Speed=583`, `1.0x`)
  - `320102` (Nội tại — Thể Chất Cao Su: khi HP tụt xuống `<40% MaxHP`, kẹp HP `>=1` và miễn nhiễm sát thương `3s`, hồi chiêu `30s`)
  - `320101` (Miễn nhiễm mọi sát thương `3000ms`)
  - `320301` (Chiêu E — Súng Khổng Lồ: `360x72px`, `1.24x` physical, đẩy lùi `240px`, va tường/tank khác gây `5% MaxHP` + choáng `1s`)
  - `320311` (`Đang bị đẩy lùi`), `320321` (`Đánh dấu va chạm`), `320411` (`Choáng 1s`)
  - `320201` (Chiêu Space — Súng Cao Su: hình nón `360px` `60°`, kênh `1000ms` 5 nhịp x `0.91x`, trói `320211`)

| Chỉ số | XML / `garage.json` | Go (`tank_stats.go:44`) | Trạng thái |
|---|---:|---:|---|
| HP | 3328 | 3328 | Khớp |
| Attack / Pierce | 274 / 29 | 274 / 29 | Khớp |
| Armor / EnergyDef | 194 / 165 | 194 / 165 | Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục / Nhánh | Mô tả chiêu FULL TEXT (`garage.json` & `SkillTemplate`) | Python (`luffy_actions.py`) & XML | Go (`server_game/game/luffy.go`) | Trạng thái |
|---|---|---|---|---|
| **Đánh thường (`320100`)** | XML `320100`: `iRange=408`, `iLifeTime=700` | `shoot(320100, ..., power, school='physical', basic=True)` | `luffy.go:88-103` (`408px`, `Speed: 583`, `1.0x`, `Basic: true`) | **Khớp 100%** |
| **Nội tại (`320102` -> `320101`)** | **garage.json `320101`:** `["Thể Chất Cao Su", "Khi máu dưới 40%, miễn nhiễm với mọi sát thương trong 3 giây", ..., "Khi máu của bản thân dưới 40%, miễn nhiễm mọi sát thương trong 3 giây. Hiệu ứng này chỉ kích hoạt được 1 lần trong 30 giây.", 30000]` | `commit_hp`: `hp>0 and hp<self.hp and hp<self.max_hp*0.4 and now>=passive_ready_at` -> `passive_ready_at = now+30000`, `max(1, hp)` + buff `320101` (`3s`). | `buff_system.go:checkLuffyPassiveThresholdLocked` (gọi tại `battle_tick.go:2920`, `battle_aoe.go:639`, `buff_system.go:1387`): `HP < 40% MaxHP` -> kẹp `HP >= 1`, `DamageImmuneUntil = now + 3000`, `320101`, CD `30s`. | **Khớp 100%** |
| **Chiêu E (`320301`)** | **garage.json `320301`:** `["Súng Khổng Lồ", ..., "Nắm đấm phình to, gây 124% Sát Thương Vật Lý lên kẻ địch và đẩy lùi nó. Nếu trong lúc bị đẩy lùi kẻ địch va vào tường hoặc đồng đội của ta, nó chịu sát thương bằng 5% máu tối đa và bị choáng 1 giây. Nếu va vào kẻ địch khác thì cả hai cùng chịu sát thương và choáng.", 8000]` | Strip `360x72` (`HalfWidth=36`), `1.24x` physical, `_push` `240px` (`480px/s`, `MoveType: 1`, `320311/320321`), quét va chạm giữa đường đẩy với tường hoặc tank khác (`radius=72`): va tường/đồng minh -> `target` ăn `5% MaxHP` + `320411` (1s); va địch khác -> cả 2 ăn `5%` của `target.max_hp` + `320411` (1s). | `luffy.go:106-184` (`HalfWidth: 36`, `ExactCenter: true`, `1.24x`, push `240px` `480px/s`), `luffy.go:281-360` (`OnTick` quét nội suy va chạm `<=72px` giữa các tank + `hitWall`, dừng `MoveType: 5`, gây `5% MaxHP` + `320411`). | **Khớp 100%** |
| **Chiêu Space (`320201`)** | **garage.json `320201`:** `["Súng Cao Su", ..., "Dùng nắm đấm tấn công dồn dập, khiến kẻ địch chịu 455% Sát Thương Vật Lý trong 1 giây. Trong thời gian này kẻ địch bị Định Thân.", 25000]` | `MoveType: 5`, `IsMoveLocked`, `t=0` gắn `320211` (`1s`) trong nón `360px` `60°`, 5 nhịp mỗi `200ms` x `0.91x` (`ExactCenter`), nhịp `1..4` gắn `320211` (`200ms`), CC/Silence/Chết ngắt `SkillStop 1583`. | `luffy.go:186-225` (`MoveType: 5`, `ExactCenter: true`, `320211` `1s`), `luffy.go:244-279` (`OnTick` CC/dead `SkillStop`, 5 nhịp `0.91x`, không emit `SkillStop` khi xong nhịp 5). | **Khớp 100%** |

---

## 3. Bảng kiểm kê Assets, Skin & Âm thanh

| Asset / ID | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `320100` | Đánh thường | Đạn bay | Đã map đầy đủ |
| `320102` / `320101` | Spawn / Dưới 40% HP | Bản thân Luffy | Đã map đầy đủ |
| `320301` / `320311` / `320321` / `320411` | Chiêu E & Va chạm | Địch bị đẩy / Va chạm | Đã map đầy đủ |
| `320201` / `320211` | Chiêu Space | Địch trong nón | Đã map đầy đủ |

---

## 4. Checklist 8 đầu mục & Parity Score

1. Chỉ số & Assets: **100%**
2. Đánh thường (`320100`, `408px`, `Speed: 583`, `1.0x`): **100%**
3. Nội tại (`320102 -> 320101`, `HP < 40% MaxHP` trên BattleState thật + rescue >= 1 HP + 3s immune + 30s CD): **100%**
4. Chiêu E (`360x72` `HalfWidth=36`, push `240px`, va chạm tường & tank khác `5% MaxHP` + `320411`): **100%**
5. Chiêu Space (`IsMoveLocked`, `360px 60°` `ExactCenter`, 5 nhịp `0.91x`, CC/chết `SkillStop`): **100%**
6. Chiêu R: *Không có (đúng với `garage.json` `skills[3]=0`)*
7. Phi chức năng & Bot AI: **100%**
8. Dual-layer Test (`luffy_test.go` + `luffy_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
