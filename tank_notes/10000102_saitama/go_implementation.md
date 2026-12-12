# Saitama (`10000102`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/saitama.go`](../../server_game/game/saitama.go)
> **Unit Test:** [`server_game/game/saitama_test.go`](../../server_game/game/saitama_test.go)
> **Bot AI Kit:** [`server_game/game/bot_tank_kits.go`](../../server_game/game/bot_tank_kits.go)
> **Đăng ký:** `RegisterTankBehavior(10000102, ...)`

---

## 1. Kiến trúc Triển khai Go (`SaitamaBehavior`)

- **Loại sát thương (`School`):** `"physical"` trên toàn bộ đòn đánh thường và kỹ năng (`377100`, `377211`, `377301`, `377331`, `377401`).
- **Tài nguyên (`MP`):** `100 MP`, tự hồi `+10 MP / 3000ms` trong `OnTick`, `+5 MP` khi đánh thường trúng đích (`OnBulletHit`), và `+10 MP` khi đánh trúng trong trạng thái Nghiêm Túc (`serious`).
- **Nội tại tích Stack & Nghiêm Túc (`377111..377120` -> `377121..377128`):**
  - Tích tối đa `10` stack (`377111`..`377120`, mỗi stack thời hạn `5000ms`): nhận từ sát thương mất mỗi `5% MaxHP` (`OnTakeDamage`), hoặc gây sát thương đánh thường (ICD `150ms`) / kỹ năng (ICD `500ms`).
  - Đủ `10` stack kích hoạt Nghiêm Túc `3000ms`: gắn bộ buff `377121 (Tăng tốc đánh/Công)`, `377122 (Giảm CD)`, `377123 (Miễn nhiễm CC)`, `377124 (Hào quang Nghiêm Túc)`, `377126 (Hồi máu định kỳ)`, `377127/377128 (Trigger Nghiêm Túc)`, hồi máu 6 nhịp mỗi `500ms` rồi gắn `377141 (FX kết thúc 100ms)`.
- **Kỹ năng E (`377201` -> `377211`):**
  - Gồng `100ms` (`Ready: 1`, dừng di chuyển), sau đó lướt tối đa `480px` tốc `960` (`ClearTankLanding`) và dừng ngay tại kẻ địch đầu tiên chạm phải trên đường lướt (`SegmentCircleContact` trên `ctx.Actors`), gắn `377202 (Trạng thái đang lướt E)`, nổ tròn `144px` (`2.25x physical`) + `377212 (Choáng 1000ms)`. Chỉ cộng stack / `+10 MP` khi `OnAreaHit(hitCount > 0)`.
- **Kỹ năng Space (`377301` -> `377311`):**
  - Tụ lực tối đa `3000ms` (`Ready: 1`, dừng di chuyển `IsMoveLocked`, khóa chiêu khác) với `DamageReducePct: 0.5`, gắn `377321 (Miễn CC)`, `377322 (FX tụ lực)`, `377323 (Đổi nút Space sang 377311)`, `377324 (Khóa di chuyển/đánh)`, `377325 (Giảm 50% sát thương)`, đổi Slot 2 sang `377311` (`KeepServerCooldown: true`, CD `15000ms` bắt đầu từ lúc tụ lực).
  - Bấm lại (`BypassCooldown`, `BypassMPCost`) hoặc tự thả ở `3000ms`: gỡ `CHARGE_BUFFS`, gửi `SkillStops (1583)` cho `377301`, trả Slot 2 về `377301` (`PreserveCooldown: true`), đánh nón `60°` (`ExactCenter: true`) tầm `240..600px` (`1.58*(1+fraction)` = `1.58x..3.16x`, `SkipStructures: true` không đánh công trình), đẩy từng mục tiêu đi `360px` (`PushDist: 360`, `ClipTankMotion`), gắn `377303 (Đánh dấu bị đẩy Space)`. Nếu đường đẩy chạm tường -> gây thêm `50%` máu đã mất + `377332 (Choáng 1000ms)`. Chỉ cộng stack / `+10 MP` khi `OnAreaHit` (`RequireHPLossForCallback: true`).
- **Kỹ năng R (`377401`):**
  - Gồng `300ms` (`Ready: 1`, dừng di chuyển, bị CC ngắt gồng), quét nón `60°` tầm `360px` (`1.75x physical`), gắn `377403 (Làm chậm 75% giảm dần 2000ms)`, kéo từng mục tiêu tối đa `120px` hướng về tâm con trỏ `Aimed(start, dest, 360, false)` (`PushMaxDist: 120`, tốc `720`).
- **Xuyên 50% giáp Vật Lý (`377121` — `AttrPhysArmorIgnorePct = 33`):**
  - Hỗ trợ `TypeParam == 33` trong `battle_tick.go` và `battle_aoe.go` qua `DamageParams.ArmorReduction` khi gây sát thương vật lý trong Chế Độ Nghiêm Túc.
- **Dọn dẹp khi chết (`OnTakeDamage` với `isKill == true`):**
  - Tăng `castCancelGen` hủy E/R đang gồng, tắt `charging`/`serious`/`stacks`, gỡ `CHARGE_BUFFS`, trả Slot 2 về `377301` và gửi `SkillStops (1583)`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`saitama_actions.py`) | Go (`saitama.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School | `physical` toàn bộ | `School: "physical"` toàn bộ | Khớp |
| MP & Tự hồi | `100 MP`, `+10 MP / 3000ms` | `100 MP`, `+10 MP / 3000ms` trong `OnTick` | Khớp |
| Nội tại tích Stack | Mất `5% MaxHP` -> +1; đánh thường/skill (ICD 150/500ms) -> +1; 10 stack -> Nghiêm Túc `3s` hồi `5%` máu đã mất/500ms | Đủ `OnTakeDamage`, `OnBulletHit`, `OnAreaHit` + 6 tick `HealSelfMissingPct: 0.05` | Khớp |
| Đánh thường (`377100`) | `1.0x`, `560px/s`, `+5 MP`, +1 stack (ICD 150ms) | `DamageMult: 1.0`, `Speed: 560`, `+5 MP`, +1 stack (ICD 150ms) | Khớp |
| E (`377201`) | `15 MP`, CD `6s`, gồng `100ms`, lướt `480px` dừng ngay khi đụng địch đầu tiên (trượt không nổ), nổ `144px` (`2.25x`) + `377212 (Choáng 1000ms)` | `15 MP`, CD `6s`, gồng `100ms` (`RunEx` vị trí sống, ngắt CC), `DashImpacts` dừng tại địch đầu tiên (trượt không nổ), nổ `144px` (`2.25x`, `ExactCenter`) + `377212`, `RequireHPLossForCallback` | Khớp |
| Space (`377301`/`377311`) | `60 MP`, CD `15s`, tụ `0..3s` giảm `50%` dmg + miễn CC, nón `60°` (`240..600px`), `1.58*(1+f)`, đẩy `360px`, đập tường `50%` máu đã mất + `377332 (Choáng 1000ms)` | `DamageReducePct: 0.5`, `Ready: 1 -> 0 -> 1583`, dừng di chuyển, khóa skill khác, `PushDist: 360`, `SkipStructures: true`, `WallSlamMissingPct: 0.5` + `377332`, `OnAreaHit(hitCount > 0)` | Khớp |
| R (`377401`) | `25 MP`, CD `8s`, gồng `300ms`, nón `60°` (`360px`), `1.75x`, `377403 (Làm chậm 75% 2s)`, kéo về tâm `120px`, thêm `max(0, count-1)` stack | Gồng `300ms` (`Ready: 1`, ngắt CC), nón `360px`, `1.75x`, `377403`, kéo về tâm con trỏ `Aimed(..., 360, false)` với `PushMaxDist: 120`, `OnAreaHit(hitCount)` cộng đúng `hitCount` stack | Khớp |
| Bot AI Kit | `bot_setup.py` (`10000102`) | `bot_tank_kits.go` (`case 10000102`) | Đã thêm |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/qiyu01.webp` | Ngoại hình mặc định `10000102` (`nExternal=820`) | **Đã dùng** | Tank gốc |
| **Model Tank (Skin)** | `l/t/qiyu02.webp`, `l/t/qiyu03.webp`, `l/t/qiyu_pf01.webp` | Ngoại hình nâng cấp / Skin `qiyu_pf01` | **Chỉ ngoại hình / Chưa map `skin_catalog.go`** | Có đủ bộ FX `_pf01_` riêng bên dưới |
| **Face Icon** | `e/face/qiyu03`, `e/face/qiyu_pf01` | Avatar/mặt `qiyu03` & `qiyu_pf01` | **Đã dùng (gốc) / Chưa mở (pf01)** | |
| **Bullet FX (Gốc)** | `e/bullet/bullet_qiyu@4` | Đạn đánh thường `377100` | **Đã dùng** | `saitama.go` bắn `377100` |
| **Skill Use FX (Gốc)** | `e/use/skill_qiyu_e01`, `e02`, `k01`, `k02`, `r01`, `r02` | Hiệu ứng E (`377201`/`377211`), Space (`377301`), R (`377401`) | **Đã dùng** | `saitama.go` phát `SkillEvent` tương ứng |
| **Buff FX (Gốc)** | `e/buff/buff_qiyu_b01..b09`, `b11`, `k01` | Hiệu ứng stack `377111..377120`, Nghiêm Túc, tụ lực Space | **Đã dùng** | `saitama.go` gắn/gỡ theo stack & trạng thái |
| **Skin `_pf01_` FX** | `e/bullet/bullet_qiyu_pf01@4`, `e/buff/buff_qiyu_pf01_{b01..b11,e01,k01}`, `e/use/skill_qiyu_pf01_{e01,e02,k01,k02,r01,r02}` | Bộ hiệu ứng riêng của skin `qiyu_pf01` | **Chưa map `skin_catalog.go`** | Sẵn sàng map nếu thêm item skin vào shop |
| **UI Skill/Buff Icons** | `i/b/buff_qiyu_{k,r,pfe,pfk,pfr}.webp`, `i/s/skill_qiyu_{e,k,r,pfe,pfk,pfr}.webp`, `i/s4/skill_qiyu_...webp` | Icon HUD buff & chiêu E/Space/R (gốc + `_pf01`) | **Đã dùng (gốc)** | Bản `_pf` dùng cho skin |
| **Shop / Bag Icons** | `l/it/ds_qiyu.webp`, `qiyuegg.webp`, `qiyu_pf_lock01.webp`, `qiyu_syk.webp`, `upitem_qiyu_S.webp` | Mảnh, Trứng, Thẻ tank, Thẻ trải nghiệm, Đạo cụ nâng bậc | **Tài nguyên shop/bag** | Dùng cho hệ thống vật phẩm |
| **Âm thanh (`a/s/`)** | *(0 file mang tên `qiyu` / `saitama`)* | Âm thanh riêng của Saitama | **Không có file riêng** | Dùng âm thanh chung từ client/skill mặc định |
