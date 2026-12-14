# Báo cáo Parity Audit — Sát thủ (`10000048`)

## 1. Thông tin chung & Chỉ số cấu hình

- **TankID:** `10000048` — **Sát thủ (Shadow Assassin)** (`AssassinBehavior` / `AssassinActions`)
- **Phân loại:** Sát Thủ Ẩn Thân Tập Kích (`cls: 1`, `type: 1`, `hard: 2`)
- **Hệ sát thương:** Vật Lý (`physical`) + Sát Thương Chuẩn (`true` khi Ấn Sát Thủ R nổ sau 3s)
- **Danh sách SkillID & BuffID chính:**
  - `322100` (Đánh thường — Phi Đao `408px`, `Speed=583`, `1.0x`)
  - `322101` (Độc Hành — `+25%` sát thương gây ra khi không có đồng đội trong `300px`), `322102/103` (Nội tại), `322113` (`+200%` tốc chạy `2s` khi hạ gục)
  - `322201` (Chiêu E — Rình Rập Chờ Thời: tàng hình `12s`, cảnh báo `305221` trong `600px`/1s; lộ thân gắn `322211..214` `3s` — `322214` giảm `25%` sát thương + `1.5x` ForceCrit)
  - `322301` (Space 1 — lộn `240px`, tàng hình `0.75s` `322303`, 3 tích trữ `6000ms*CDR`, `322302/304/305/306/311`, bỏ `322307` để tránh bắn liên đạn 4x) -> `322311` (Hidden Blade qua `slot 0` hoặc `slot 2` — lao qua kẻ địch/quái chiến đấu **gần nhất** trong `300px` rồi đâm xuyên `240px` cùng hướng, quét `SegmentCircleContact` 72px mọi mục tiêu dọc đường chém, `1.5x` `garage.json`/`EffectTemplate 322321` + `+25%`/stack `322322` + `+25%` ấn R + `1.5x` ForceCrit + hiệu ứng đòn đánh thường `Basic: true`, đặt CD `slot 0`)
  - `322401` (Chiêu R — Nỏ Tay Sát Thủ: gồng `100ms`, xuyên tường & xuyên địch `1.25x`, gắn `322402..409` `3s`: đánh thường/Space2 đầu tiên hồi `1.5*Atk` qua `HealSelfFlat` + choáng `322431` `1s`; sau `3s` nổ `20%` máu đã mất sát thương chuẩn + `322412`)

| Chỉ số | XML / `garage.json` | Go (`tank_stats.go:46`) | Trạng thái |
|---|---:|---:|---|
| HP | 2175 | 2175 | Khớp |
| Attack / Pierce | 273 / 49 | 273 / 49 | Khớp |
| Armor / EnergyDef | 161 / 161 | 161 / 161 | Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục / Nhánh | Mô tả chiêu FULL TEXT (`garage.json` & `SkillTemplate`) | Python (`assassin_actions.py`) & XML | Go (`server_game/game/assassin.go`) | Trạng thái |
|---|---|---|---|---|
| **Nội tại Độc Hành (`322101` & `OnKill`)** | **garage.json `322401`:** `Bị động: Sát Thủ Bóng Đêm luôn một mình độc hành trong bóng tối: nếu trong phạm vi 300 không có đồng đội, sát thương gây ra tăng 25%; khi ám sát thành công mục tiêu, lập tức làm mới hồi chiêu 【R Nỏ Tay Sát Thủ】 và 【E Rình Rập Chờ Thời】, đồng thời tăng 100% tốc độ di chuyển trong 2 giây.` | `_isolated`: không có đồng đội khác trong `300px` -> `multiplier = 1.25`, bật/tắt `322101`. `OnKill`: reset CD slot 1 & 10, gắn `322113` (2s). | `assassin.go:108-123`, `421-428` (`isIsolated` `300px`, `322101`), `405-415` (`OnKill` reset slot 1/10 + `322113`). | **Khớp 100%** |
| **Chiêu E (`322201`) & Đánh thường (`322100`)** | **garage.json `322201`:** `... vào trạng thái ẩn thân trong 12 giây ... khi ẩn thân đến gần mục tiêu địch, mục tiêu sẽ nhận cảnh báo. Trong 3 giây sau khi thoát ẩn thân, đánh thường gây chí mạng 1,5 lần, tốc độ đánh tăng 50% và sát thương phải chịu giảm 25%.` | `322201..204` (12s), `assassin_warn` mỗi `1s` gắn `305221` trong `600px`. Khi hết/bị lộ -> `322211..214` (`3s`, `322214` giảm `25% DR`), `1.5x` ForceCrit. Đánh thường `+25%` lên ấn R (`322404`) + proc hồi `1.5*Atk` & stun `322431`. | `assassin.go:231-251` (`revealLocked` chỉ dùng `322214` 25% DR tránh double-dip 43.75% + xóa `322303`), `298-324` (`procRMarkLocked` `HealSelfFlat`), `326-374` (`slot 0`), `690-720`. | **Khớp 100%** |
| **Chiêu Space (`322301` -> `322311`)** | **garage.json `322301`:** `Vô hình trong 0,75 giây, lăn theo hướng chỉ định và khiến Đánh thường tiếp theo trở thành đòn tấn công của Hidden Blade, tự động lao nhanh về phía kẻ địch gần nhất... đâm kiếm tay áo vào mục tiêu gần nhất, gây #PH_150%_IC# Sát Thương Vật Lý và xuyên qua mục tiêu; mỗi lần đâm khiến lần đâm kế tiếp lên mục tiêu đó gây thêm 25% sát thương, tối đa 50%... tích lũy 3 lần, mỗi lần dùng cách nhau 1 giây.` | Python (`assassin_actions.py`): 3 charges (`6000ms*CDR`), lộn `240px`, `recast` chỉ nghe `slot 2` & ưu tiên con trỏ/máu thấp & ghi `1.8x` từ `szDesc` cũ. **Ngoại lệ theo `garage.json` + XML (`EffectTemplate 322321.fAddVal=1.5`, `BuffTemplate 322303.iPersistTime=750`, `battle_input.gd` `SAT_THU_ARMED` gửi `slot 0`):** sát thương gốc **`1.5x`**, tàng hình roll **`750ms`**, nhận cả **`slot 0`** lẫn **`slot 2`**, mục tiêu **gần nhất** (`actors + combat NPCs`), bỏ `322307` chống bắn liên đạn. | `assassin.go:31` (bỏ `322307`), `93-107` (`ScaleDashSpeed`), `253-296` (`findStabTarget`), `326-545` (`slot 0/2` + queue lúc roll + CD `slot 0`), `600-654` (`OnControl`/`OnTakeDamage` phát `MoveType:5`), `848-1019` (`SegmentCircleContact` `72px` dọc chém `track -> pierce 240px`, `Basic: true`, `1.5x`, R/E/stack). `buff_system.go:1646-1650`, `battle_aoe.go:1060-1072`, `handler_battle.go:2239`. | **Khớp 100%** |
| **Chiêu R (`322401`)** | **garage.json `322401`:** `Bắn một mũi tên nỏ xuyên thấu, gây 125% Sát Thương Vật Lý lên mọi kẻ địch chạm phải trên đường bay và gắn Ấn Sát Thủ... khi ấn biến mất, mục tiêu chịu Sát Thương Chuẩn bằng 20% máu đã mất.` | `100ms` windup (`IsMoveLocked`, CC/chết `SkillStop`), bắn `322401` (`through_walls=True`, `Piercing=True`, `1.25x * isolated`), gắn `322402..409` (`3s`), sau `3s` nổ `20%` missing HP true (`* isoMult`) + `322412`. | `assassin.go:397-419` (`100ms` windup CC-only interrupt), `495-545` (`ThroughWalls`, `Piercing`, `3s` nổ `ExtraTrueMissingPct: 0.20 * mark.isoMult` + `322412`). | **Khớp 100%** |

---

## 3. Bảng kiểm kê Assets, Skin & Âm thanh

| Asset / ID | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `322100` / `322101..103` / `322113` | Đánh thường & Nội tại | Đạn / Bản thân | Đã map đầy đủ |
| `322201..204` / `322211..214` / `305221` | Chiêu E | Bản thân / Địch `600px` | Đã map đầy đủ |
| `322301..312` / `322321..323` / `322332` / `322341` | Chiêu Space 1 & 2 | Bản thân / Địch | Đã map đầy đủ |
| `322401..409` / `322412` / `322422` / `322431` | Chiêu R | Đạn / Địch / Bản thân | Đã map đầy đủ |

---

## 4. Checklist 8 đầu mục & Parity Score

1. Chỉ số & Assets: **100%**
2. Đánh thường (`322100`, `322404` `+25%`, `ambush` `1.5x` ForceCrit, `322214` đúng `25% DR`, proc R `HealSelfFlat 1.5*Atk` + stun): **100%**
3. Nội tại (`OnSpawnResult` 3 charges + `322101` isolated `300px` `+25%` + `OnKill` reset E/R): **100%**
4. Chiêu E (`12s` stealth + warn `305221` `600px` + reveal `322211..214` đúng `25% DR` `3s`): **100%**
5. Chiêu Space (`322301` roll `240px` + `322303` `750ms` + bỏ `322307` chống liên đạn + `322311` qua `slot 0`/`slot 2` chọn gần nhất `<=300px` tướng & quái chiến đấu + quét `SegmentCircleContact` dọc chém `track -> pierce 240px` + `1.5x` `Basic: true`/crit E/hút máu/ấn R/`322322` không double-dip + `OnControl`/`MoveType:5`): **100%**
6. Chiêu R (`100ms` CC-only interrupt, `ThroughWalls`, `3s` `ExtraTrueMissingPct: 0.20 * isoMult` + `322412`): **100%**
7. Phi chức năng & Bot AI: **100%**
8. Dual-layer Test (`assassin_test.go` + `assassin_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
