# Triển khai Go & Kiểm kê Assets: Na Tra (`10000082`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `3050` | `3050` | ✅ Khớp |
| Giáp VL (`Armor`) | `216` | `216` | ✅ Khớp |
| Công VL (`Attack`) | `243` | `243` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `32` | `32` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `189` | `189` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `850` | `850` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `175` | `175` | ✅ Khớp |
| Tầm bắn (`Range`) | `480` | `480` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{356201, 356301, 356101, 356401}` | `{356201, 356301, 356101, 356401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- Đầy đủ Skill ID (`356100..356801`) và Buff ID (`356101..356502`).

---

## 2. Kiến trúc triển khai Go (`server_game/game/nezha.go`)

- **Struct `NezhaBehavior`** đăng ký cho `TankID = 10000082`:
  - `epoch uint64`, `spawnBuffSent bool`, `readyUntilMS int64`, `eFollowUntilMS int64`, `formActive bool`, `formUntilMS int64`, `formCount int`, `passiveControlAtMS int64`, `rootImmUntil map[uint32]int64`.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`nezha_actions.py`) | Go (`nezha.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`356100`/`356601`) | 1 tia (`1.0x`) thường; 9 tia (`-160°..+160°`, `ForceCrit`) khi biến hình | 1 `FireEvent` hoặc 9 `FireEvent` (`ForceCrit: true, DamageMult: 0.5`) | ✅ Khớp |
| Nội tại (`356101..356103`) | Chịu đòn cộng `356121`+`356122` (max 5 tầng); dùng chiêu gắn `356111`+`356112` (`1.5s`) | `OnTakeDamage` gắn `356121`+`356122`; các chiêu gắn `356111`+`356112` (`1.5s`) | ✅ Khớp |
| Chiêu E (`356201`/`356221`→`356211`) | Gồng `50ms`, ném 1 hoặc 3 vòng `2.12x` + `356202`, bay về giảm CD `1.5s`; E2 lướt `240px` | `DelayedAction` `50ms` -> 1 hoặc 3 `FireEvent` `ThroughWalls: true` `2.12x`, `OnBulletHit` gắn `356202` + giảm CD E; E2 lướt `240px` & trả slot | ✅ Khớp |
| Chiêu Space (`356301`) | Gồng `100ms`, biến mất `1s` (`356302`, giải CC, hồi `40%` missing HP), đáp nổ `216px` `2.1x` + `356322`, biến hình `12s` (`SlotSwap` `{356601, 356221, 356411}`) | `DelayedAction` `100ms` -> `ImmuneMS: 1000`, `CleanseCC: true`, `HealSelfMissingPct: 0.40`; sau `1s` nổ `216px` `2.1x` + `SlotSwaps` biến hình `12s` (`FORM_BUFFS`) | ⚠️ Xấp xỉ (tăng công/HP tạm thời qua `FORM_BUFFS` thay vì gói `1560` thay đổi `MaxHP` động) |
| Chiêu R (`356401`/`356411`) | 1 hoặc 3 dải `1.69x` + trói `356402` (`1s`), lan `144px` sau `1s` | 1 hoặc 3 `FireEvent` `ThroughWalls: true` `1.69x`, `OnBulletHit` trói `356402` + `DelayedAction` `1000ms` lan `AreaHitEvent` `144px` | ✅ Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6357.json`, `c/6357-0.webp` | Model Na Tra | Đã dùng | Khung model tank |
| Đạn & Nổ (`e/bullet/`, `e/blow/`) | `bullet_nezha01..04`, `nezha_bullet_blow` (+ `_pf01`, `_pf02`) | `356100`, `356201`, `356401`, `356601` | Đã dùng | Đầy đủ bản gốc & skin |
| Buff (`e/buff/`) | `buff_nezha01..03`, `buff_nezha_b` (+ `_pf01`, `_pf02`) | Biến hình, giảm CD, trói | Đã dùng | Đầy đủ hiệu ứng |
| SceneItem (`e/item/`, `e/remove/`) | `si_nezha_k01`, `sceneItem_si_nezha_k02` (+ `_pf01`, `_pf02`) | `356314` (Cảnh báo Space) | Đã dùng | Đáp & hủy cảnh báo |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_nezha01..04`, `natra_ss_*`, `natra_sss_*` | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `nezha01..03`, `nezha_pf01/02`, `ds_nezha`, `nezhaegg`, `upitem_nezha_S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`) | *(không có file `.mp3` riêng cho `nezha` / `natra`)* | — | Chưa có asset | Dùng âm thanh chung |

---

## 4. Unit Test (`server_game/game/nezha_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000082)` và cấp `356101..356103`.
- Kiểm tra E (`356201` -> `356211`) ném vòng + lướt E2, và R (`356401`) trói `356402` + lan `144px` sau `1s`.
- Kiểm tra Space (`356301`) biến mất `1s` -> đáp nổ `216px` `2.1x` -> biến hình `12s` (`SlotSwaps` 3 skill + đánh thường 9 tia `356601` + E/R 3 hướng).
- Kiểm tra `OnTakeDamage` cộng dồn `356121`, `356122`.
