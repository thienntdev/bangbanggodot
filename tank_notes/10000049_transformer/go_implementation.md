# Báo cáo Parity Audit — Transformer (`10000049`)

## 1. Thông tin chung & Chỉ số cấu hình

- **TankID:** `10000049` — **Transformer (Bumblebee)** (`TransformerBehavior` / `TransformerActions`)
- **Phân loại:** Pháp Sư Tân Thủ Sát Thương Nhóm (`cls: 1`, `type: 2`, `hard: 1`)
- **Hệ sát thương:** Năng Lượng (`energy`)
- **Danh sách SkillID & BuffID chính:**
  - `324100` (Đánh thường — Cơ Quan Pháo `480px`, `Speed=565`, `1.0x` energy)
  - `324101` (Nội tại — Chuyên Gia Súng Pháo) -> `324111` (Bỏ qua `10%` EnergyDef/tầng, max 3 tầng `5s`) + `324112` (`+10%` tốc chạy/tầng, max 3 tầng `5s`)
  - `324201` (Chiêu E — Đạn Xung Điện Từ: gồng `100ms`, xuyên tường, nổ `144px` `2.12x` energy, `-25%` lên công trình, `324202` chậm `50%`, `324203` dấu ấn `2s`)
  - `324301` (Chiêu Space — Pháo Chùm Tia Tụ Năng: tầm `<=960px`, gồng `100ms` -> chờ `1000ms` nổ `192px` `2.5x + 15% MaxHP` energy, `-50%` công trình, nhân `1.5x` nếu có `324413`, choáng `324313` `0.5s`)
  - `324401` (Chiêu R — Pháo Laser Hút Năng: 2 tích trữ `6000ms*CDR`, CD `3s`, gồng `100ms`, xuyên tường & xuyên địch `HitRadius=84`, `1.92x` energy, giảm `1.2s` CD E & `0.9s` charge CD R mỗi mục tiêu, gắn `324402/403/404`)
  - `324411` (Choáng phản ứng E<->R `1s` + `15% MaxHP` năng lượng), `324413` (`+50%` sát thương Space `3s`)

| Chỉ số | XML / `garage.json` | Go (`tank_stats.go:47`) | Trạng thái |
|---|---:|---:|---|
| HP | 2600 | 2600 | Khớp |
| EnergyAtk / EnergyPen | 264 / 29 | 264 / 29 | Khớp |
| Armor / EnergyDef | 159 / 159 | 159 / 159 | Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục / Nhánh | Mô tả chiêu FULL TEXT (`garage.json` & `SkillTemplate`) | Python (`transformer_actions.py`) & XML | Go (`server_game/game/transformer.go`) | Trạng thái |
|---|---|---|---|---|
| **Đánh thường (`324100`) & Nội tại (`324101`)** | **garage.json `324401`:** `Bị động: Khi kỹ năng trúng mục tiêu, trong 5 giây tiếp theo Transformer nhìn thấu điểm yếu phòng thủ của kẻ địch, khiến mọi sát thương của mình bỏ qua 10% giáp Năng Lượng của mục tiêu và tốc độ di chuyển tăng 10%; hiệu ứng này cộng dồn được, tối đa 3 lớp.` | `shoot(324100, ..., 1.0x energy)`. `_passive`: gắn `324111` + `324112` (cộng dồn tối đa 3 tầng, `5s`). | `transformer.go:118-123` (`Stacks: 0` để cộng dồn +1/lần tối đa 3 tầng), `141-155` (`324100` `1.0x` energy). | **Khớp 100%** |
| **Chiêu E (`324201`)** | **garage.json `324201`:** `Bắn đạn điện từ vào kẻ địch; khi trúng gây 212% Sát Thương Năng Lượng và làm chậm 50% trong 2 giây. Nếu kẻ địch bị trúng đang chịu làm chậm từ 【Pháo Laser Hút Năng】 thì sẽ bị choáng 1 giây và chịu thêm Sát Thương Năng Lượng bằng 15% máu tối đa của mục tiêu. Sát thương gây lên công trình giảm 25%.` | CD `8000ms`, gồng `100ms` (`IsMoveLocked`, CC-only interrupt), bắn `through_walls=True`. Trúng nổ `144px` (`ExactCenter`), `2.12x` energy + `324202/203`, phản ứng với `324402` -> `324411` + `15% MaxHP` energy + `324413`. *(Bổ sung theo `index.json` `[1,3,144,720,1]` & yêu cầu gameplay: ném tới điểm chỉ định `<=720px` và luôn nổ `144px` tại điểm cuối kể cả khi không va trực diện, xuyên vật phẩm cản đường).* | `transformer.go:181-260`, `400-439`: `Aimed(..., 720, false)` giữ đúng điểm chỉ định `<=720px`, `ThroughWalls: true`, `OnlyCombatTargets: true`, `SkipDirectDamage: true`, `ExplodeOnExpire: true`, `BlowOnEnd: true`; `ClipBulletNPCFilterEx` (`battle_tick.go:5220-5244`, `handler_battle.go:486`) đồng bộ điểm dừng client không kẹt hòm phá hủy; `OnBulletHit` nổ `144px` `ExactCenter: true` `2.12x` + `StructureDmgMult: 0.75`. | **Khớp 100%** |
| **Chiêu Space (`324301`)** | **garage.json `324301`:** `Phóng pháo chùm tia vào vị trí chỉ định; sau 1 giây gây 250% Sát Thương Năng Lượng lên mọi kẻ địch trong phạm vi, kèm Sát Thương Năng Lượng bằng 15% máu tối đa của mục tiêu, đồng thời làm choáng mục tiêu 0,5 giây. Sát thương gây lên công trình giảm 50%.` | Tầm `<=960px`, gồng `100ms` -> tạo `Object 324301` (`1s`) -> nổ `192px` (`ExactCenter`): `(2.5*EgAtk + 15%*MaxHP)` nhân `1.5x` nếu có `324413` + `324313` (0.5s) + passive. | `transformer.go:162-166` (`<=960px` guard), `392-399`, `443-474` (`192px` `ExactCenter: true`, `DamageMult: 2.5`, `AddTargetMaxHPPct: 0.15`, `MarkBuff: 324413`, `MarkBonusMult: 1.5`, `StructureDmgMult: 0.5`). | **Khớp 100%** |
| **Chiêu R (`324401`)** | **garage.json `324401`:** `Bắn về hướng chỉ định một tia laser xuyên qua kẻ địch, gây 192% Sát Thương Năng Lượng lên mọi kẻ địch chạm phải trên đường đi và giảm 50% tốc độ di chuyển của chúng trong 2 giây. Mỗi mục tiêu trúng phải giảm 15% hồi chiêu của kỹ năng này và 【E Đạn Xung Điện Từ】. Nếu kẻ địch bị trúng đang chịu làm chậm từ 【Đạn Xung Điện Từ】 thì sẽ bị choáng 1 giây và chịu thêm Sát Thương Năng Lượng bằng 15% máu tối đa của mục tiêu, đồng thời trong 3 giây tiếp theo mục tiêu chịu thêm 50% sát thương từ 【Space Pháo Chùm Tia Tụ Năng】. Tích lũy 2 lần, cách nhau 3 giây.` | `2` charges (`6000ms*CDR`), CD `3s`, gồng `100ms`, `through_walls=True`, `iFlyRange=720` (`fixed` theo hướng nhắm), `Piercing=True`, `HitRadius=84`, `1.92x` energy, hết `720px` gửi `expired_bullets` (`m_overVec`). Trúng mỗi địch: `-1200ms` CD E + `-900ms` charge R, gắn `324402/403/404`, phản ứng `324203`. | `transformer.go:167-184`, `262-316`, `409-439`: `Aimed(..., 720, true)` phóng đủ `720px`, `ThroughWalls: true`, `OnlyCombatTargets: true`, `Piercing: true`, `HitRadius: 84`, `ExplodeOnExpire: false` / `BlowOnEnd: false` (hết `720px` tự biến mất qua `m_overVec`), `ReduceMS: 1200`, `-900ms` charge + `1572`. Client `battle_fx.gd` đã bỏ `edge(...)` ép bay full map. | **Khớp 100%** |

---

## 3. Bảng kiểm kê Assets, Skin & Âm thanh

| Asset / ID | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `324100` / `324101` / `324111..112` | Đánh thường & Nội tại | Đạn / Bản thân | Đã map đầy đủ |
| `324201..203` | Chiêu E | Đạn / Địch | Đã map đầy đủ |
| `324301` / `324313` | Chiêu Space | SceneItem / Địch | Đã map đầy đủ |
| `324401..404` / `324411` / `324413` | Chiêu R & Phản ứng | Đạn / Địch | Đã map đầy đủ |

---

## 4. Checklist 8 đầu mục & Parity Score

1. Chỉ số & Assets: **100%**
2. Đánh thường (`324100`, `1.0x` energy): **100%**
3. Nội tại (`OnSpawnResult` 2 charges + `324111/112` `Stacks: 0` max 3): **100%**
4. Chiêu E (`ThroughWalls`, `144px` `ExactCenter` `2.12x`, `0.75x` công trình, phản ứng `324402` + `15% MaxHP`): **100%**
5. Chiêu Space (`<=960px`, `1000ms` -> `192px` `2.5x + 15% MaxHP` * `1.5x` `324413`, `0.5x` công trình): **100%**
6. Chiêu R (`ThroughWalls`, `HitRadius: 84`, `Piercing`, `ReduceMS: 1200`, `-900ms` charge, phản ứng `324203` + `15% MaxHP`): **100%**
7. Phi chức năng & Bot AI: **100%**
8. Dual-layer Test (`transformer_test.go` + `transformer_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
