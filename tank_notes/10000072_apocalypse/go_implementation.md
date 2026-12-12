# Triển khai Go & Kiểm kê Assets: Apocalypse (`10000072`)

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000072` (Apocalypse — `Xạ Thủ Liên Xạ Tiếp Viện`)
- **File Go:** [apocalypse.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/apocalypse.go), [apocalypse_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/apocalypse_test.go), [apocalypse_dispatch_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/apocalypse_dispatch_test.go)
- **Python tham chiếu:** [apocalypse_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/apocalypse_actions.py)
- **ID chính:** `346100` (Đánh thường Pháo Hỏa Cường Tập), `346101..346103` (Nội tại Kiên Nghị Hộ Vệ), `346112` (Hồi máu 4%/s x5s), `346113` (ICD nội tại 30s), `346121` (Liên xạ 3s), `346131` (Liên xạ 2 lần sau skill), `346132` (+50% tốc đánh 2s), `346201` (E Oanh Kích Chấn Động / Buff làm chậm 50% từ R), `346203` (FX trúng E 350ms), `346204` (+50% tốc chạy 2s), `346301` (Space Tên Lửa Bộc Phá), `346302` (Object vụ nổ Space 2s), `346303` (Choáng 0.5s), `346401` (R Bách Phát Bách Trúng).

| Trường | XML / Python (Lv1) | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `2375` | `2375` | ✅ Khớp |
| Giáp VL / NL | `125` / `132` | `125` / `132` | ✅ Khớp |
| Công VL / NL | `252` / `107` | `252` / `107` | ✅ Khớp |
| Xuyên VL / NL | `27` / `18` | `27` / `18` | ✅ Khớp |
| Tốc bắn / Tốc chạy / Tầm | `450ms` / `170` / `552` | `450ms` / `170` / `552` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{346201, 346301, 346101, 346401}` | `{346201, 346301, 346101, 346401}` | ✅ Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Chiêu / Cơ chế | Mô tả (`garage.json` & `SkillTemplate` FULL TEXT) | Python (`apocalypse_actions.py`) & XML | Go (`apocalypse.go` & engine) | Trạng thái |
|---|---|---|---|---|
| **Spawn & Reload (`346101..346103`, `346121`)** | `garage 346101`: `Khi máu xuống dưới 50%, lập tức hồi lượng máu bằng 10% máu tối đa của bản thân, và trong 5 giây tiếp theo mỗi giây hồi 4% máu tối đa. Hiệu ứng này chỉ kích hoạt một lần trong 30 giây.` | `on_spawn`: queue `apoc_reload` `+3000ms` (`346121`), gắn `346101..346103`. | `OnSpawnResult` (`apocalypse.go:69-80`) cấp `346101..346103`; `OnTick` (`388-419`) cấp `346121` mỗi `3000ms`. | ✅ Khớp |
| **Nội tại (`on_damage`)** | `SkillTemplate 346101`: `当血量低于50%时，立即恢复自身生命上限10%的生命。且在接下来的5秒内，每秒恢复自身生命上限4%的生命。这个效果30秒内只能触发一次。` | `on_damage`: `alive && hp_loss>0 && hp < max_hp/2 && now>=passive_ready_at` -> ICD `30s`, `cleanse`, `346112`, `346113` (30s), hồi `10%` + `5x4%` MaxHP. | `OnTakeDamage` (`apocalypse.go:336-386`) kiểm tra `!ctx.Killed && damage>0 && HPLoss>0 && HP*2 < MaxHP` -> `CleanseCC`, `HealSelfMaxPct: 0.10`, `346112`/`346113`, 5 tick `0.04`. | ✅ Khớp |
| **Đánh thường (`346100`) & Liên xạ** | `SkillTemplate 346100`: `普通炮弹，造成物理伤害` (`iFlyRange=580`, `iLifeTime=700`) | `cast(0)`: `1.5x` physical `Speed 1243`, tiêu thụ `346131` (`2` lần, `3s`) hoặc `346121` (`1` lần) -> `apoc_burst` ở `+100ms`, `+200ms` nếu còn sống & không bị CC. | `OnUseSkill(0)` (`apocalypse.go:100-171`) kiểm tra `burstCount>0 && burstUntilMS>now` / `reloadReadyUntilMS>now`, bắn `+100ms`/`+200ms` qua `RunEx` bám vị trí sống & kiểm tra `!live.Controlled`. | ✅ Khớp |
| **Gồng chiêu & Ngắt CC (`100ms`)** | `iReadyTime=100` trên E/Space/R | `blocked`/`_speed` khóa di chuyển `0`, `on_control` (`30,35,66`) gọi `interrupt` phát `1583` (`SkillStop`). | `IsMoveLocked` (`apocalypse.go:82-86`), `OnTakeDamage`/`OnTick`/`RunEx` (`apocalypse.go:196-207, 344-350, 392-398`) hủy `epoch` + phát `SkillStops`. | ✅ Khớp |
| **Chiêu E (`346201`)** | `garage 346201`: `Gây 150% sát thương lên kẻ địch trong vùng chữ nhật phía trước và tăng 50% tốc độ di chuyển của bản thân trong 2 giây.` | `in_strip(480, 72)` gây `1.5x` physical + `346203` (350ms FX), self `346204` (`+50%` MS 2s), không gắn slow `346201`. | `OnUseSkill(1)` (`apocalypse.go:216-240`) `AreaHitEvent` `"rect"` `480x72`, `1.5x`, `OnHitBuffs: [346203]`, self `346204`. | ✅ Khớp |
| **Chiêu Space (`346301`)** | `garage 346301`: `Phóng một quả tên lửa có thể bay xuyên công trình và vật cản; trúng kẻ địch đầu tiên sẽ phát nổ, gây 203% Sát Thương Vật Lý lên mọi kẻ địch trong phạm vi nổ và làm choáng mục tiêu 0,5 giây. Tên lửa bay càng xa sát thương càng cao, tối đa 518% Sát Thương Vật Lý.` | `ThroughWalls`, `840px`/`800ms` (`Speed 1050`), chạm địch đầu tiên nổ `120px` gây `(2.03 + 3.15*dist/840)x` + `346303` (`500ms`) + object `346302` (`2000ms`). | `OnUseSkill(2)` (`apocalypse.go:241-255`) bật `SkipDirectDamage: true`, lưu `(spaceStartX, spaceStartY)`; `OnBulletHit` (`apocalypse.go:299-325`) nổ `AreaHitEvent` `120px` với `2.03 + 3.15*ratio` + `346303` + `ObjectEvent 346302`. | ✅ Khớp |
| **Chiêu R (`346401`)** | `garage 346401`: `Chủ động: Bắn tỏa ra phía trước 5 quả đạn pháo, mỗi quả trúng kẻ địch gây 160% Sát Thương Vật Lý và làm chậm 50% trong 2 giây. Khi thi triển sẽ đẩy lùi mục tiêu địch trong vùng hình quạt phía trước. Gây tối đa 250% Sát Thương Vật Lý lên cùng một kẻ địch.` | Đẩy nón `168px/30°` ra `+240px` (`720px/s`, `kind=1`) + 5 đạn `600px` (`857px/s`, `ThroughWalls`, `Basic: true`, `1.6x`) chung `VolleyBudget 2.5x`, trúng gắn `346201`. | `OnUseSkill(10)` (`apocalypse.go:256-291`) `PushDist: 240, PushRadial: true, PushSpeed: 720, PushMoveType: 1` + 5 `FireEvent` chung `VolleyBudget{MaxRaw: power*2.5}`, `OnBulletHit` gắn `346201`. | ✅ Khớp |

---

## 3. Kiểm kê Assets, Skin & Âm thanh

| Asset | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `bullet_tianqi01@3`, `02@6`, `03@6` (+ `_pf01`) | Đánh thường / Space / R | Đạn bay | ✅ Đã dùng |
| `tianqi02_blow`, `tianqi03_blow` (+ `_pf01`) | Trúng E / Space | Mục tiêu | ✅ Đã dùng |
| `si_tianqi01_blow` (`346302`) | Nổ Space | Bản đồ (`2000ms`) | ✅ Đã dùng |
| `buff_tianqi01`, `buff_tianqi03` | `346112`, `346121`, `346204` | Bản thân | ✅ Đã dùng |
| `skill_tianqi01..03` (+ `_pf01`) | Thi triển E / Space / R | Bản thân | ✅ Đã dùng |
| `tianqi_e.mp3`, `tianqi_k_01.mp3`, `tianqi_p.mp3` | E / Đánh thường / Bị động | Client audio | ✅ Đã dùng |

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường & Liên xạ: **100%**
3. Nội tại / Spawn: **100%**
4. Chiêu E (`346201`): **100%**
5. Chiêu Space (`346301`): **100%**
6. Chiêu R (`346401`): **100%**
7. Ngắt CC & Vòng đời: **100%**
8. Dual-layer Test (`apocalypse_test.go` + `apocalypse_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
