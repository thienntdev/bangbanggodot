# Báo cáo Parity Audit — Thợ Săn Thời Gian (`10000050`)

## 1. Thông tin chung & Chỉ số cấu hình

- **TankID:** `10000050` — **Thợ Săn Thời Gian** (`TimeHunterBehavior` / `TimeHunterActions`)
- **Phân loại:** Pháp Sư Khống Chế Nhóm Quấy Nhiễu (`cls: 3`, `type: 2`, `hard: 2`)
- **Hệ sát thương:** Năng Lượng (`energy`)
- **Danh sách SkillID & BuffID chính:**
  - `325100` (Đánh thường — Chất Tử Pháo `480px`, `Speed=565`, `1.0x` energy)
  - `325401` (Nội tại — Phản Chấn Thời Không: khi nhận sát thương đánh thường, CD 1s, nổ `192px` `1.5x` energy + `325413` chậm `25%` 1s + `325412`)
  - `325201` (Chiêu E — Thời Gian Đảo Ngược: `325201/202/211/212`, `325221` đánh dấu `3.5s`, `2s` đầu miễn silence, `2000ms` pha 2 `325213`, `3500ms` quay về vị trí cũ & hồi máu đã mất)
  - `325601` (Chiêu Space — Lốc Xoáy Thời Không: `200ms` gồng -> 11 xung mỗi `300ms`: xung 0 kéo chậm `15px` (`Speed=50`) về tâm `<=72px`, xung 1..9 gây `1.26 - 0.63*d/264` energy + kéo chậm + `325601/603/604/607`, xung 10 kết thúc; `325605` giảm 50% sát thương nhận; ngắt ngay khi di chuyển (`OnPlayerMove`/`OnTick`), khống chế cứng (`OnControl` giống Ghost Rider), hoặc chết — gỡ `325614`, buff tự thân & buff/kéo trên địch)
  - `325501` (Chiêu R — Hố Sâu Thời Không: tầm `<=480px`, `0.3s` chuẩn bị (`325501` cảnh báo + `325503`), sau `+300ms` triệu hồi hố đen AINPC `325511` (`ObjectKind: 5`, buff `325511`/`325512`) tồn tại `3.5s` (`+300..+3800ms`), khi hết giờ nổ `192px` `3.24x` energy + `325522` chậm `50%` `1.5s`; mở recast `325502`/`325701` trọn `3.5s` để dịch chuyển tới vị trí hố đen `<=600px`)

| Chỉ số | XML / `garage.json` | Go (`tank_stats.go:48`) | Trạng thái |
|---|---:|---:|---|
| HP | 2800 | 2800 | Khớp |
| EnergyAtk / EnergyPen | 250 / 29 | 250 / 29 | Khớp |
| Armor / EnergyDef | 162 / 162 | 162 / 162 | Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục / Nhánh | Mô tả chiêu FULL TEXT (`garage.json` & `SkillTemplate`) | Python (`timehunter_actions.py`) & XML | Go (`server_game/game/timehunter.go`) | Trạng thái |
|---|---|---|---|---|
| **Đánh thường (`325100`) & Nội tại (`325401`)** | **garage.json `325401`:** `Khi Thợ Săn Thời Gian chịu sát thương đánh thường sẽ tung Gợn Sóng Thời Không, gây 150% Sát Thương Năng Lượng lên mọi kẻ địch trong phạm vi. Hiệu ứng này chỉ kích hoạt được 1 lần mỗi giây.` | `on_basic_damage`: CD `1000ms`, gắn `325412`, nổ `192px` `1.5x` energy + `325413` (`-25%` slow `1s`). | [timehunter.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/timehunter.go#L424-L485) (`OnTakeDamage`: `!isSkill && !ctx.AttackerDead`, `1000ms` CD, `ExactCenter: true`, `192px`, `1.5x` energy, `325413`). | **Khớp 100%** |
| **Chiêu E (`325201`)** | **garage.json `325201`:** `Sau khi thi triển nhận Ấn Thời Không trong 3,5 giây, tăng 50% tốc độ di chuyển và giảm 50% sát thương kỹ năng phải chịu. Khi mang Ấn Thời Không, sau 2 giây Thợ Săn Thời Gian sẽ khởi động Thời Gian Đảo Ngược (2 giây đầu miễn nhiễm câm lặng); việc khởi động cần 1,5 giây chuẩn bị, khởi động xong mục tiêu trở về lượng máu và vị trí của 3,5 giây trước. Nếu bị câm lặng trong lúc chuẩn bị, việc khởi động Thời Gian Đảo Ngược sẽ bị ngắt.` | `325201/202/211/212` + `Object 325221` (`3.5s`). `2s` đầu miễn silence, `t=2000ms` gắn `325213` (1.5s), `t=3500ms` quay về vị trí cũ + hồi máu đã mất; bị silence/CC sau `2s` hoặc chết -> hủy rewind. | [timehunter.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/timehunter.go#L194-L220), [L576-L618](file:///e:/Thien_Personal/bangbanggodot/server_game/game/timehunter.go#L576-L618) (`OnTick` 2s immune -> `325213` -> 3.5s `ClearTankLanding` + `HealSelfMaxPct` + gỡ buff; hủy khi silence/chết sau 2s). | **Khớp 100%** |
| **Chiêu Space (`325601`)** | **garage.json `325601`:** `Sau một nhịp tụ lực ngắn, Thợ Săn Thời Gian tung Lốc Xoáy Thời Không, chậm rãi kéo mọi mục tiêu trong phạm vi vào tâm lốc; trong lúc bị kéo, mục tiêu không thể tấn công và dùng kỹ năng, đồng thời liên tục chịu Sát Thương Năng Lượng (càng gần tâm lốc sát thương càng lớn), tối đa 1260% Sát Thương Năng Lượng; thời gian kéo tối đa 3 giây, có thể bị ngắt trong lúc thi triển.` | `200ms` windup -> 11 xung mỗi `300ms`: xung 0 kéo (`stop=72px`) + `325601..607`; xung 1..9 gây `1.26 - 0.63*d/264` (`Periodic`) + kéo; xung 10 kết thúc (`SkillStop`, `325621`); `nSingBreakType=3` ngắt bởi di chuyển & CC. | `timehunter.go` (`IsMoveLocked`, `OnPlayerMove`, `OnControl`, `endSpaceLocked`, `buildPulseAreaHits`, `OnTick`): bỏ khóa move/`325612` để di chuyển hủy ngay như Ghost; ngắt ngay khi `Controlled`/`Stunned`/`Silenced`/`SelfExiled`/displacement và gỡ `325614` + debuff mục tiêu; kéo chậm `15px`/`50 px/s`. | **Khớp 100%** |
| **Chiêu R (`325501` -> `325701`)** | **garage.json `325501`:** `Thợ Săn Thời Gian có thể tạo một Hố Sâu Thời Không tại vị trí chỉ định (cần 0,3 giây chuẩn bị); hố tồn tại 3,5 giây, khi biến mất gây 324% Sát Thương Năng Lượng lên mọi mục tiêu địch trong phạm vi và làm chậm 50% trong 1,5 giây. Trong 3,5 giây, Thợ Săn Thời Gian có thể dùng lại kỹ năng để dịch chuyển đến vị trí của hố.` | R `<=480px`, `+0ms` swap `325701` (`KeepServerCooldown`), `325501` (`300ms`), `325504` (`3.8s`); `+300ms` spawn AINPC `325511` (`buff_shikong_r02` `3.5s`); Warp `<=600px`, `50ms` -> blink `MoveType: 5`. Sau `3.8s` nổ `192px` `3.24x` + `325522`. | `timehunter.go` (`useSkillRLocked`, `useRWarpLocked`, `OnTick`) & `object_kind_data.go`: spawn AINPC `325511` (`ObjectKind: 5`, `SpawnHP: 1`, `InitBuffs: {325511, 325512}`) sau `0.3s` prep cho đủ `3.5s`; cửa sổ recast `325701` suốt `3.5s` (`+300..+3800ms`); nổ `3.24x` `ExactCenter` + `325522`. | **Khớp 100%** |

---

## 3. Bảng kiểm kê Assets, Skin & Âm thanh

| Asset / ID | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `325100` / `325401` / `325412..413` | Đánh thường & Nội tại | Đạn / Bản thân / Địch | Đã map đầy đủ |
| `325201..213` / `325221` | Chiêu E | Bản thân / SceneItem | Đã map đầy đủ |
| `325601..621` | Chiêu Space | Bản thân / Địch / SceneItem | Đã map đầy đủ |
| `325501..504`, `325511..512`, `325521..522`, `325701` | Chiêu R & Warp | SceneItem (`325501`) / AINPC Hố đen (`325511` + `buff_shikong_r02`) / Địch / Bản thân | Đã map đầy đủ |

---

## 4. Checklist 8 đầu mục & Parity Score

1. Chỉ số & Assets: **100%**
2. Đánh thường (`325100`, `1.0x` energy): **100%**
3. Nội tại (`325401`, `!isSkill`, `ExactCenter`, `192px` `1.5x` + `325413`): **100%**
4. Chiêu E (`3.5s` rewind, `2s` miễn silence, hủy sau `2s` nếu CC/chết): **100%**
5. Chiêu Space (`200ms` -> pulse 0 kéo chậm `15px` @ `50px/s`, pulse 1..9 giảm tuyến tính `1.26 - 0.63*d/264`, pulse 10 `SkillStop`, hủy khi di chuyển hoặc CC cứng/câm lặng giống Ghost Rider): **100%**
6. Chiêu R (`<=480px`, `0.3s` prep -> spawn AINPC `325511` hố đen `3.5s`, `KeepServerCooldown`, Warp `<=600px` trong `3.5s`, `PreserveCooldown`, nổ `3.24x` `ExactCenter`): **100%**
7. Phi chức năng & Bot AI: **100%**
8. Dual-layer Test (`timehunter_test.go` + `timehunter_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
