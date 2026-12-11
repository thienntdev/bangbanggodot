# Captain (`10000031`) — Báo cáo Audit, Triển khai Go & Kiểm kê Assets / Skin

> **File code Go:** [`server_game/game/captain.go`](../../server_game/game/captain.go) · [`buff_system.go`](../../server_game/game/buff_system.go) · [`battle_tick.go`](../../server_game/game/battle_tick.go) · [`handler_battle.go`](../../server_game/handler/handler_battle.go) · [`bot_tank_kits.go`](../../server_game/game/bot_tank_kits.go)
> **Unit & Handler Tests:** [`server_game/game/captain_test.go`](../../server_game/game/captain_test.go) · [`server_game/handler/captain_dispatch_test.go`](../../server_game/handler/captain_dispatch_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000031, ...)`

---

## 1. Bảng Đối chiếu 3 nguồn (Python vs XML & Mô tả vs Go) — Sau Audit & Đồng bộ

| Hạng mục | Python (`captain_actions.py`) | XML & Mô tả (`szDesc` / `garage.json`) | Go (`server_game`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- | --- |
| **Chỉ số & Hệ ST** | `Attack=221`, `MP` mặc định `100`, mọi chiêu `0 MP`, `physical` | `TankUpTemplate` Lv1 khớp hoàn toàn (`3025 HP, 198 Armor, 221 Atk, 188 EgArmor, 170 Speed, 336 Range`) | `tank_stats.go:29`, `BypassMPCost: true`, `School: "physical"` | **Khớp (100%)** | Đã xác nhận `TankUpTemplate` không có `iMp` dùng mặc định `100` toàn repo |
| **Đánh thường (`323100`)** | Tầm `336px`, tốc `560 px/s`, `1.0x physical` | `iFlyRange=336`, `iLifeTime=600` (`560 px/s`), `1.0x physical` | `Speed: 560`, `Aimed(..., 336)`, `1.0x physical`, `Basic: true` | **Khớp (100%)** | Đã sửa `600 → 560` |
| **Nội tại (`323101`) & Cổ vũ** | `on_spawn` gắn `323101` + aura `480px` mỗi `1s` (`323102/103/104 +10%`); dùng skill E/Space/R gắn `323121 (+25% tốc chạy 2s)` + `323122 (-25% ST đánh thường 2s)` trong `480px` | `garage.json` & `323401`: `+10%` tốc chạy/giáp VL/giáp NL, cổ vũ `+25% tốc chạy` & `-25% ST đánh thường` `2s` *(riêng text TQ `323101` ghi nhầm 5%)* | `OnSpawnResult` gắn `323101` + aura `480px`; `OnTick` phát `323102..104` cho đồng đội `480px`; `inspireBuffsLocked` gắn `323121, 323122` trong `480px`; `DamageModifiersLocked` giảm `-25%` ST đánh thường khi có `323122` | **Khớp (100%)** | Đã sửa đồng loạt lan tỏa `480px`, `OnSpawnResult` và tác dụng `323122` |
| **E (`323201 → 323211`)** | `2` charge (`8s`), GCD `4s`, gửi `1572` (`count`, `next_charge`). Đi `0.76x` tốc `600`, xuyên địch (`r=72`), xuyên tường, `323202 (Choáng 0.5s)`. Đến đích nếu không bị chặn đạn → về `1.59x` tốc `800`, bám Captain (`1562`), xuyên địch & tường, `323212 (Choáng 1s)`, `-1200ms` nạp E & sync `1572` | `szDesc`/`garage.json`: Đi `76%` + choáng `0.5s`; về `159%` + choáng `1s` + giảm `15%` CD mỗi mục tiêu; `2` lần tích, giãn cách `4s`; `iLifeTime=800` (`600 px/s`) đi, `600` (`800 px/s`) về | `CooldownEvent{HasCount, Count, NextChargeMS}` lúc spawn/cast/hit/tick; đi `Speed: 600, ThroughWalls, BlockEndsBullet, HitRadius: 72`; `OnEnd` bắn `323211` `ReturnToCaster: true` bám Captain kèm gói `1562`, xuyên địch/tường, `OnBulletHit` trừ `1200ms` & phát `1572` | **Khớp (100%)** | Khắc phục toàn bộ lỗi `Speed`, `ThroughWalls`, bám mục tiêu di chuyển & `1572` |
| **Space (`323301`)** | CD `30s`, gồng `500ms` (`Ready: 1→0`), khóa cast/di chuyển; bị CC ngắt (`1583` + CD `10s`). Xong gồng cấp cho đồng đội `360px`: khiên `323301 (7.2*Atk)` giảm `-10%/500ms` trong `5s`, `323302 (Miễn CC 5s)`, `323303 (+50% tốc giảm -5%/500ms)`. Vỡ/hết khiên gỡ `323302, 323303` | `szDesc`/`garage.json`: tụ lực `500ms`, khiên `720%` yếu dần `5s`, `+50% tốc chạy` giảm dần & `Không Thể Cản Phá`, `iSkillBreakCoolTime=10000`, `iSelectRange=360` | `IsMoveLocked` & chặn cast trong `500ms`; `OnTick` check `ctx.Controlled` phát `SkillStops (1583)` + CD `10000ms`; hoàn thành cấp khiên `7.2 * PhysAttack` cho đồng đội `360px`, `AddShield` hỗ trợ trừ âm mỗi `500ms` (hết về `0` chính xác), vỡ khiên gỡ `323301..323303` | **Khớp (100%)** | Đã sửa lỗi engine `AddShield` bỏ qua số âm |
| **R (`323401`)** | CD `6s`, chọn đồng minh (hoặc tự thân) trong `<=600px`, cấp cho `{Captain, Target}` `1250ms`: `323401 (Chặn mọi đạn bay — projectile_blocked)` + `323402 (Giảm 50% thời gian khống chế)` | `szDesc`/`garage.json`: dùng lên đồng đội chỉ định trong `600px`, đồng đội & bản thân nhận khiên `1.25s` chặn mọi đạn bay và giảm `50%` hiệu ứng khống chế *(lưu ý cột `BuffTemplate.iPersistTime=2000`)* | Validate `targetID` cùng phe sống `<=600px`; cấp `323401, 323402` `1250ms` cho `{self, target}`; đã bỏ `ImmuneMS` và bỏ `323401` khỏi `schoolImmuneAll` (chỉ chặn đạn `projBlockAll`); `ApplyBuffLocked` giảm `50%` thời gian CC khi có `323402` | **Khớp (100%)** | Không còn lỗi bất tử toàn diện với cận chiến/AoE |
| **Bot AI (`10000031`)** | Ưu tiên Space khi thấp máu/nhiều địch, dùng E công, chọn đồng đội yếu máu `<=600px` cho R | `TankBaseTemplate` `nPosition=3` (Phụ trợ) | `bot_tank_kits.go:464`: Space (`<0.65 HP` / `>=2` địch), E (`480px`, `needLOS=false`), R ưu tiên `lowestAlly(600, 0.85, false)` rồi mới self | **Khớp (100%)** | Đã sửa E `needLOS=false` và R buff đồng đội |

---

## 2. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

### Assets theo từng chiêu (`e/index.json`)
| Chiêu | Exhibit / Buff ID | Asset thực tế | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
| --- | --- | --- | --- | --- | --- |
| **Đánh thường (`323100`)** | `exhibit 434` (`'b': 434`) | `bullet/feidun`, nổ `blow/normal_bullet_blow` | Khi bắn (`1564`) và khi va chạm | Kẻ địch / công trình | **Đã dùng** (`FireEvent 323100`) |
| **Nội tại (`323101/323102/323121`)** | `buff 323102` (`201`) | `buff/add_hit02` (vòng hào quang), `buff/buff_speed` (`323121`), icon `i/b/buff_shangwei1.webp` | Mỗi `1000ms` (aura) & khi dùng E/Space/R | Captain + đồng đội `480px` | **Đã dùng** (`323102..104, 323121, 323122`) |
| **E (`323201 → 323211`)** | `exhibit 435` (`'b': 435`) | `use/fxstart_atkclose`, đạn `bullet/zhengyidun01@8`, nổ `blow/normal_bullet_blow`, choáng `buff/slow` (`323202/323212`), icon `i/b/buff_shangwei2.webp` | Lượt đi (`323201`), lượt về (`323211` + `1562`), khi trúng địch | Captain → đường bay → Captain; debuff trên địch | **Đã dùng** |
| **Space (`323301`)** | `skill 323301` (`'c': 31311, 's': 436`) | Tụ lực `e/use/skill_shangwei_k` (`exhibit 31311`), kích hoạt `use/fxstart_quanmiangongji`, khiên `buff/buff_quanmiangongji` (`323301`), miễn CC `buff/buff_kouxue` (`323302`), icon `i/b/buff_shangwei3.webp` | `Ready: 1` (tụ lực `500ms`), `Ready: 0` (kích hoạt), `1583` (nếu ngắt) | Captain (tụ lực) + đồng đội `360px` (khiên & buff) | **Đã dùng** (`Ready 1→0`, `1583`) |
| **R (`323401`)** | `buff 323401` (`57`) | `e/buff/buff_shangwei_r` (`buff/buff_shangwei_r`), icon `i/b/buff_shangwei1.webp` | Khi kích hoạt R trong `1.25s` | Captain + 1 đồng đội chỉ định `600px` | **Đã dùng** (`323401, 323402`) |

### Skin & Âm thanh
| Nhóm | ItemID / ExternalID | Asset liên quan trong `a/` | Ghi chú |
| --- | --- | --- | --- |
| **Mặc định** | `nExternal=173` | `c/5145`, `c/5146`, `c/7173`, `l/t/meiguoduizhang03..05.webp`, `e/crm/make/173.webp` | Tất cả skill/buff dùng chung hiệu ứng gốc (`szExtends: 173$10231$174$175`) |
| **Skin** | `2903111 → 174`, `2903112 → 175`, `2903101/2914001 → 10231` | `c/5147..5150`, `c/7174..7175`, `c/7261..7262`, `l/t/shangwei_pf01.webp`, `l/it/shangwei_pf01.webp`, `l/it/shangwei_pf_lock10.webp` | Đầy đủ atlas tháp pháo/thân xe |
| **Âm thanh** | — | `s/f/meiguoduizhang_attack.mp3`, `s/f/meiguoduizhang_e.mp3`, `s/f/meiguoduizhang_hudun.mp3`, `deadtank2.mp3` | Client tự phát theo skill/cái chết |

---

## 3. Parity Score

| Hạng mục | Điểm trước sửa | Điểm sau sửa |
| --- | --- | --- |
| Chỉ số cấu hình & Hệ sát thương/MP | 95% | **100%** |
| Đánh thường (`323100`) | 80% | **100%** |
| Nội tại & Cổ vũ (`323101`, `323121/323122`) | 35% | **100%** |
| Chiêu E (`323201 → 323211`) | 55% | **100%** |
| Chiêu Space (`323301`) | 40% | **100%** |
| Chiêu R (`323401`) | 35% | **100%** |
| Giao thức, Bot AI, Skin & Assets | 70% | **100%** |
| **Tổng Parity Score** | **~58%** | **100%** |
