# Panda / Po (`10000003`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/panda.go`](../../server_game/game/panda.go)
> **Unit Test:** [`server_game/game/panda_test.go`](../../server_game/game/panda_test.go)
> **Bot AI Kit:** [`server_game/game/bot_tank_kits.go`](../../server_game/game/bot_tank_kits.go) (`case 10000003`)
> **Đăng ký:** `RegisterTankBehavior(10000003, ...)`

---

## 1. Kiến trúc Triển khai Go (`PandaBehavior`)

- **Loại sát thương (`School`):** `"physical"` toàn bộ.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ chiêu).
- **Nội tại (`301101`):** `OnBulletHit` của `301100` trả về `HealSelfMaxPct: 0.01` (`1% MaxHP`).
- **E (`301201`):** Gồng `100ms` (check `castEpoch`), sau đó `CleanseCC: true`, cấp khiên `301201 (15% MaxHP 4s)`, kéo địch trong `192px` về tâm (`PushTargets: true, PushMoveType: 5`), nổ `1.57x physical` + `301204 (Choáng 500ms)`.
- **Space (`301301`):** Dịch chuyển tức thời `MoveType: 5` (`ClearTankLanding`, tầm `336px`), gây `2.33x physical` + `100%` hút máu + `301302 (Chậm 50% 2s)`, bật aura `5s` (`20` nhịp x `250ms`, `192px`, `0.25x`, `Lifesteal: 1.0`, `301312`).
- **R (`301401`):** Lăn `336px` tốc `720` (`ClipTankMotion`, `MoveType: 4`), `AreaHitEvent` hình `rect` (`HalfWidth: 36`), gây `1.71x physical` + `301411 (Choáng 1s)` + `301412 (Làm chậm 50% giảm dần 2s)`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`panda_actions.py`) | Go (`panda.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `physical`, không dùng MP (`0 MP`) | `School: "physical"`, `BypassMPCost: true` | Khớp |
| Nội tại (`301100` hit) | Hồi `1% MaxHP` | `HealSelfMaxPct: 0.01` | Khớp |
| E (`301201`) | Dùng được khi bị CC (`iUseInStun=1`), `cleanse`, khiên `15% MaxHP`, kéo `192px` về `72px`, `301204 (Choáng 500ms)`, `1.57x` | `CleanseCC`, khiên `15% MaxHP`, `PushTargets` + `301204`, `1.57x` | **Xấp xỉ** (kéo về tâm thay vì dừng ở `72px`, và `CanCastSlot` cần mở `iUseInStun` nếu bị stun) |
| Space (`301301` & `301331`) | Dịch chuyển `336px`, `2.33x` + `100%` hút máu, aura `5s` (`20` nhịp `0.25x`), phản đòn `301331` khi nhận dmg `energy` (`0.5 * attacker_ap`) | Đủ dịch chuyển `ClearTankLanding`, `2.33x`, `20` nhịp `0.25x` + `Lifesteal: 1.0`, phản đòn `301331` | **Xấp xỉ** (`OnTakeDamage` chưa truyền `school` nên phản mọi nguồn sát thương trong lúc bật aura) |
| R (`301401`) | Lăn `336px` tốc `720`, chạm dọc đường `20ms` (`1.71x`, `301411` + `301412`) | `ClipTankMotion` `336px` tốc `720`, quét `rect` (`HalfWidth: 36`) `1.71x`, `301411` + `301412` | Khớp |
| Bot AI Kit | `bot_tank_kits.go` | Đã có `case 10000003` | Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/animalpanda.webp`, `gongfuxiongmao03..05.webp` | Ngoại hình gốc `10000003` (`nExternal=113`) | **Đã dùng** | Tank gốc |
| **Model Tank (Skin)** | `l/t/gongfuxiongmao_pf01..02.webp`, `e/face/gongfuxiongmao_pf02` | Ngoại hình & avatar skin | **Chỉ ngoại hình** | |
| **FX (Blow/Buff/Use/Death)** | `e/blow/blow_xiongmao_k`, `e/buff/buff_xiongmao01..03`, `e/use/skill_xiongmao01`, `e/death/(3c)animalpanda_death` | Hiệu ứng E, Space, R, chết | **Đã dùng** | Client phát theo skill/tank |
| **UI Icons** | `i/b/buff_xiongmao02..04(.webp/_pf01)`, `i/s/skill_xiongmao01..04(.webp/_pf01)`, `i/s4/...` | Icon HUD buff & skill | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/gongfuxiongmao_pf01.webp`, `gongfuxiongmao_pf_lock10.webp`, `upitem_kongfupanda_S.webp` | Skin & Nguyên liệu S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/xiongmao_attack.mp3`, `xiongmao_hudun.mp3`, `xiongmao_mantou.mp3`, `xiongmao_r.mp3`, `xiongmao_shengnongdaxia.mp3` | Âm thanh riêng của Panda (đánh, khiên, chiêu) | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo tank/skill |
