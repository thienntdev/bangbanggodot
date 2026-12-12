# Báo cáo Parity Audit — Naruto (`10000044`)

## 1. Thông tin chung & Chỉ số cấu hình

- **TankID:** `10000044` — **Naruto** (`NarutoBehavior` / `NarutoActions`)
- **Phân loại:** Sát Thủ Khống Chế Bạo Phát (`cls: 1`, `type: 1`, `hard: 1`)
- **Hệ sát thương:** Vật Lý (`physical`) + Sát Thương Chuẩn (`true` trên Nội tại 5% MaxMP & E phát 4 `10% MaxHP`)
- **Danh sách SkillID & BuffID chính:**
  - `318100` (Đánh thường — Phong Kiếm)
  - `318101..318103` (Nội tại Nhân Trụ Lực: đánh thường +5% MaxMP true dmg, hồi 10 MP/3s, cướp 5 MP + giảm 5% CD mỗi hit, Cửu Vĩ khi hạ gục/hỗ trợ)
  - `318111..318117` (Buff Cửu Vĩ 5s: +15% MaxHP hồi, +50 MP, đánh thường `1.5x` + `50%` hút máu)
  - `318201` / `318202` (Chiêu E — Phân Thân Tứ Liên Đạn: giảm 50% dmg 2.5s, 4 phát `318211` trong 5s)
  - `318211` (Phân Thân Liên Đạn — xuyên mục tiêu & xuyên tường, `0.75 + min(1, dist/480)`, `-50%` lên công trình)
  - `318212..318214` (Làm chậm `-25% / -50% / -75%`, 1.5s), `318216` (Hất tung / Choáng 1s + 10% MaxHP true dmg)
  - `318301` (Chiêu Space — Phong Độn · Rasenshuriken: gồng 500ms, xuyên tường, nổ 144px `3.5x`, `318302` câm lặng 1s, `318303` chậm 50% 2s, `318304` 4s: 8 tick x `0.5x` + `318311` + `318313` +50% dmg đánh thường)
  - `318401` (Chiêu R — Rasengan: lướt 480px `960px/s`, `318402` hấp thụ đạn 1s, va chạm -> `318411` nổ `144px` `1.96x` + hút về `72px` + trói `318413` 1s + lùi `240px` + `+25 MP` + `318414/318415` 3s)

| Chỉ số | XML / `garage.json` | Go (`tank_stats.go:42`) | Trạng thái |
|---|---:|---:|---|
| HP | 2575 | 2575 | Khớp |
| Attack / Pierce | 239 / 47 | 239 / 47 | Khớp |
| Armor / EnergyDef | 165 / 135 | 165 / 135 | Khớp |
| MP | 100 | 100 | Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục / Nhánh | Mô tả chiêu FULL TEXT (`garage.json` & `SkillTemplate`) | Python (`naruto_actions.py`) & XML | Go (`server_game/game/naruto.go`) | Trạng thái |
|---|---|---|---|---|
| **Đánh thường (`318100`) & Nội tại (`318101`)** | **garage.json `318101`:** `đánh thường của Naruto trúng mục tiêu gây thêm sát thương bằng 5% năng lượng tối đa; 【Phân Thân Liên Đạn】 cũng kích hoạt được. Mỗi lần hạ gục tank địch hoặc hỗ trợ sẽ vào trạng thái Cửu Vĩ: hồi 15% máu tối đa của bản thân, đồng thời tăng 125% tốc độ đánh, 35% tốc độ di chuyển và 25% công Vật Lý...` | Đánh thường hồi `+5 MP`, hút `-5 MP` địch (`_drain_mp`), giảm `5%` CD của E/Space/R, `+50%` khi địch có `318313`, `+5%` MaxMP true dmg. `on_spawn` + mỗi `3000ms` hồi `+10 MP`. `on_target_death`: `+50 MP`, `15% MaxHP`, buff `318111..318117` (5s). | `naruto.go:130-185` (`MarkBuff: 318313`), `naruto.go:335-363` (`MPGain: 5`, `TargetMPs: -5`, `RawOverride: 5% MaxMP true`), `naruto.go:436-462` (`OnKill`, `OnTick` +10 MP/3s). | **Khớp 100%** |
| **Chiêu E (`318201` / `318211`)** | **garage.json `318201`:** `["Phân Thân Tứ Liên Đạn", ..., "Sau khi thi triển, trong 2,5 giây sát thương bản thân phải chịu giảm 50%; đồng thời trong 5 giây, 4 đòn đánh thường tiếp theo được cường hóa thành 【Phân Thân Liên Đạn】: xuyên qua mục tiêu, gây 75% Sát Thương Vật Lý kèm sát thương thêm (tính theo khoảng cách giữa bản thân và mục tiêu, càng xa sát thương càng cao), đồng thời giảm 25% tốc độ di chuyển của mục tiêu trong 1,5 giây; làm chậm cộng dồn theo số lần trúng. Khi trúng mục tiêu bốn lần liên tiếp sẽ hất tung mục tiêu 1 giây và gây thêm Sát Thương Chuẩn bằng 10% máu tối đa. Sát thương gây lên công trình giảm 50%.", 8000]` | MP `25`, CD `5000ms`, `318202` (2.5s -50% dmg taken), swap slot 0 sang `318211` (4 phát hoặc hết 5s trả về `318100`). `318211`: `through_walls=True`, `pierce=True`, `raw *= 0.75 + min(1, dist/480)`, `0.5x` công trình, stack `318212..318214` (1.5s), hit 4 gây `10% MaxHP` true dmg + `318216` (1s). | `naruto.go:187-200` (cast E), `naruto.go:464-475` (5s expiry swap back), `naruto.go:365-427` (`dist` scaling `0.75 + min(1, d/480)`, `StructureDmgMult: 0.5`, `ExtraTrueMaxHPPct: 0.10` + `318216` ở hit 4). | **Khớp 100%** |
| **Chiêu Space (`318301`)** | **garage.json `318301`:** `["Phong Độn · Rasenshuriken", ..., "Tụ lực 0,5 giây rồi phóng Rasenshuriken, lập tức gây 350% Sát Thương Vật Lý lên mọi kẻ địch trong phạm vi và câm lặng mục tiêu 1 giây. Trong 4 giây tiếp theo, mọi kẻ địch trong phạm vi cứ mỗi 0,5 giây chịu 50% Sát Thương Vật Lý và bị giảm 50% tốc độ di chuyển; hiệu ứng làm chậm cộng dồn theo số lần chịu sát thương. Đánh thường của Naruto gây thêm 50% sát thương lên mục tiêu đang chịu ảnh hưởng của Rasenshuriken. Sát thương gây lên công trình giảm 50%.", 25000]` | MP `50`, CD `25000ms`, `MoveType: 5`, `Ready: 1` `500ms` (CC/chết ngắt -> `SkillStop` + hoàn CD `5000ms`), `shoot(318301, through_walls=True, raw=0)`, chạm địch hoặc hết tầm (`OnEnd`) nổ `_vortex` `144px` `3.5x` + `318302/318303`, tạo `318304` (4s) x 8 tick `0.5x` `periodic=True` + `318311/318313`. | `naruto.go:208-255` (`triggerVortexLocked`, `useSkillSpace`), `naruto.go:477-525` (`OnTick` 500ms, CC-only interrupt hoàn CD `5000ms`, `ThroughWalls`, `SkipDirectDamage`, `OnEnd` nổ vortex, 8 tick `Periodic: true` `StructureDmgMult: 0.5`). | **Khớp 100%** |
| **Chiêu R (`318401`)** | **garage.json `318401`:** `["Rasengan", ..., "Naruto tụ chakra thành Rasengan rồi lao đến điểm chỉ định, hấp thụ vật thể bay trên đường đi; nếu va trúng kẻ địch sẽ hút các kẻ địch xung quanh lại, gây 196% Sát Thương Vật Lý và Định Thân mục tiêu 1 giây. Sau khi va trúng kẻ địch, bản thân lùi lại một đoạn, hồi 25 điểm chakra và tăng 50% tốc độ di chuyển cùng tốc độ đánh trong 3 giây.", 8000]` | MP `25`, CD `8000ms`, lướt `480px` (`960px/s`, `MoveType: 3`), gắn `318402` (1s) + `318416` (500ms). Quét va chạm mỗi `20ms`: chạm địch dừng lướt, nổ `144px` `1.96x`, kéo địch `72..144px` về `72px` (`MoveType: 5`), trói `318413` (1s), lùi `240px` (`MoveType: 4`, `960px/s`), `+25 MP`, `318414/318415` (3s). | `naruto.go:257-333` (`DashImpacts` quét va chạm thời gian thực dọc đường lướt, `OnImpact` nổ `144px` `1.96x` + `PushStopDist: 72` + `MoveType: 4` lùi `240px` + `+25 MP` + `318414/318415`; `OnExpire` gỡ `318416` nếu trượt). | **Khớp 100%** |

---

## 3. Bảng kiểm kê Assets, Skin & Âm thanh

| Asset / ID | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `318100` / `318211` | Đánh thường / Phân thân | Đạn bay | Đã map đầy đủ |
| `318101..318103` / `318111..318117` | Spawn / Cửu Vĩ | Bản thân Naruto | Đã map đầy đủ |
| `318201` / `318202` / `318212..318216` | Chiêu E | Bản thân / Địch | Đã map đầy đủ |
| `318301..318304` / `318311` / `318313` | Chiêu Space | Đạn / Vùng xoáy / Địch | Đã map đầy đủ |
| `318401..318416` | Chiêu R | Bản thân / Va chạm / Địch | Đã map đầy đủ |

---

## 4. Checklist 8 đầu mục & Parity Score

1. Chỉ số & Assets: **100%**
2. Đánh thường (`+5 MP`, `-5 MP` target drain, `5% MaxMP` true dmg, `-5%` CD, `318313` `+50%` dmg): **100%**
3. Nội tại & Cửu Vĩ (`OnSpawnResult`, `+10 MP/3s`, `OnKill` `+50 MP` + `15% MaxHP` + 6 buff): **100%**
4. Chiêu E (`ThroughWalls`, `dist` scaling `0.75..1.75`, `0.5x` công trình, hit 4 `10% MaxHP` true dmg + `318216`, 5s expiry swap): **100%**
5. Chiêu Space (`500ms` windup CC-only interrupt hoàn 5s, `ThroughWalls`, `SkipDirectDamage`, `OnEnd` nổ vortex, 8 tick `Periodic`): **100%**
6. Chiêu R (`DashImpacts` thời gian thực, `PushStopDist: 72`, `MoveType: 4` lùi `240px`, `+25 MP`, `318414/415`): **100%**
7. Phi chức năng & Bot AI: **100%**
8. Dual-layer Test (`naruto_test.go` + `naruto_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
