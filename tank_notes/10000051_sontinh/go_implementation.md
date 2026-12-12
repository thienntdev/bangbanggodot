# Sơn Tinh (`10000051`) — Go Implementation & Parity Audit

## 1. Nguồn đối chiếu (4 mảnh)
- **Python:** `BangBang_Offline/server/sontinh_actions.py` (`SonTinhActions`)
- **XML:** `BangBang_Offline/data/xmlpack/{Skill,Effect,Buff}Template_table.xml` (`326*`)
- **Garage:** `server/public/godot/a/l/garage.json` (`10000051`, `326100/326101/326201/326301/326331/326371/326401`)
- **Go:** `server_game/game/sontinh.go`, `server_game/game/actor_behavior.go`, `server_game/game/battle_aoe.go`, `server_game/game/battle_tick.go`, `server_game/game/buff_system.go`, `server_game/handler/handler_battle.go`

## 2. Bảng đối chiếu & Trace 1-đối-1

| Kỹ năng / Cơ chế | Python (`sontinh_actions.py`) + XML + `garage.json` | Go (`sontinh.go` + Engine) | Trạng thái |
| :--- | :--- | :--- | :--- |
| **Nội tại `326101`** (Thị Huyết) | Đánh thường hút 25% máu (50% khi bật E); đòn đánh thường gây thêm `3%` máu đã mất của mục tiêu (`ignore_armor=True`) + buff `326112` | `sontinh.go`: `PreMissingPct: 0.03`, `Lifesteal: 0.25` (hoặc `0.50` khi E active), `OnBulletHit` gắn `sonPassiveMark (326112)` | Khớp 100% |
| **Đánh thường `326100`** (Mâu) | `1.5x` physical, `580px`, `Speed=870`, `StopAtWalls`, giảm 75% sát thương lên công trình (`StructureDmgMult=0.25`) | `sontinh.go:fireBasicVolleyLocked`: `DamageMult: 1.5`, `StopAtWalls: true`, `StructureDmgMult: 0.25`, `PreMissingPct: 0.03` | Khớp 100% |
| **E `326201`** (Đại Địa Chi Nộ) | Không cast lại được khi đang cuồng nộ (`4000ms`), buff `326201..326205`; đòn thường chia 3 tia `(0, -15, +15)` dùng chung `VolleyBudget`; **CD `8000ms` chỉ chạy khi hết E hoặc khi chết** + gắn `326211` | `sontinh.go`: chặn recast khi `rageEndPending && now < rageEndMS`; `endRageLocked` chạy khi hết `4000ms` trong `OnTick` hoặc `ctx.Killed` trong `OnTakeDamage`, phát `CooldownMS: 8000` + `326211` | Khớp 100% |
| **Space `326301 -> 326371`** (Sơn Thần Giáng Lâm) | `100ms` tụ chiêu (`Ready: 1`, `IsMoveLocked`, CC/chết ngắt phát `SkillStop` + CD `30s`) -> lưu `saved_hp`, hồi đầy HP (`HealSelfMaxPct: 1.0`), `ImmuneMS: 2600`, blink `ClearTankLanding` (`<=480px`), `Object 326309` (`1000ms`), `sonGatherBuffs`; `+1000ms`: `3.51x` physical `168px` `ExactCenter` (`StructureDmgMult: 0.25`) + choáng `326312` (`1s`) + `Object 326313` (`1600ms`); `+2600ms`: dạng Sơn Thần `12s`, swap slot 0 -> `326331`, gắn `sonActiveBuffs` | `sontinh.go` + `buff_system.go:checkDeathRescueExLocked` + `handler_battle.go:SetSelfHP`: `100ms` windup, `savedHP`, `1000ms` land `3.51x` `ExactCenter`, `+2600ms` swap `326331`; chết hụt trong dạng Sơn Thần (`326321`) được rescue ở `HP=1` (không tính mạng/kill) và khôi phục `savedHP` qua `SetSelfHP`, swap trả slot `0->326100, 2->326301`, CD `30s`, gắn `sonEndBuffs` (`326341/343/344`) | Khớp 100% |
| **Cự Thạch `326331`** (Đánh thường dạng Sơn Thần) | `100ms` tụ chiêu (`IsMoveLocked`, `Object 326351` `500ms`), `552px`, `Speed=828`, `1.0x` physical **bỏ qua giáp (`IgnoreArmor: true`)** + `3%` máu đã mất + `StructureDmgMult: 0.25`; khi trúng nổ lan `120px` `ExactCenter` (`ExcludeTargetID`) gây `1.0x` bỏ qua giáp + `3%` máu đã mất + `326332` (`-50%` `1s`) + `326112` | `sontinh.go` + `battle_tick.go`/`battle_aoe.go` (`IgnoreArmor`): `100ms` ready windup, `IgnoreArmor: true`, `PreMissingPct: 0.03`, `OnBulletHit` nổ `120px` `ExactCenter` `IgnoreArmor` `ExtraTrueMissingPct: 0.03` | Khớp 100% |
| **R `326401`** (Lời Nguyền Của Đất) | `<=480px`, CD `10000ms`, `Object 326401` (`1000ms`); `+1000ms`: `168px` `ExactCenter` `NoDamage` gắn `326402/403/404`; `+3500ms`: target còn `326403` bị hóa đá `326411` (`500ms`); `+4000ms`: target còn `326403` chịu `2.23x` physical `168px` `ExactCenter` + `326422` (`450ms`) | `sontinh.go:OnTick`: tất cả `AreaHits` R dùng `ExactCenter: true`, mốc `+1000ms` và `+3500ms` dùng `NoDamage: true`, mốc `+3500ms` và `+4000ms` check `MarkBuff: sonBuffCurse2 (326403)` | Khớp 100% |

## 3. Kiểm thử (Gate C)
- Unit tests: `server_game/game/sontinh_test.go` (`TestSonTinhRegistration`, `TestSonTinhBasicAndRageVolley`, `TestSonTinhSpaceAndCurseLifecycle`)
- Dispatch tests: `server_game/handler/sontinh_dispatch_test.go` (`TestSonTinhDispatch_BasicPreMissingSpaceFormRescueBoulderIgnoreArmorAndRCurse`)
