# Iron Man (`10000001`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/ironman.go`](../../server_game/game/ironman.go)
> **Unit Test:** [`server_game/game/ironman_test.go`](../../server_game/game/ironman_test.go)
> **Dispatch Test:** [`server_game/handler/ironman_dispatch_test.go`](../../server_game/handler/ironman_dispatch_test.go)
> **Bot AI Kit:** [`server_game/game/bot_tank_kits.go`](../../server_game/game/bot_tank_kits.go) (`case 10000001`)
> **Đăng ký:** `RegisterTankBehavior(10000001, ...)`

---

## 1. Kiến trúc Triển khai Go (`IronManBehavior`)

- **Loại sát thương (`School`):** `"physical"` trên toàn bộ đòn đánh thường, nổ khiên, E, Space, và R.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ skill; không hồi MP).
- **Nội tại Khiên (`363102 - Khiên 30% MaxHP`):**
  - Theo dõi `shieldHP` (`30% MaxHP = 698`). Khi nhận sát thương làm vỡ khiên -> nổ tròn `300px` (`2.36x physical`), gắn `363104 (FX vỡ khiên 500ms)` và `363103 (Chờ hồi khiên 15000ms)`, sau `15000ms` trong `OnTick` tự hồi lại `363102 (Khiên 30% MaxHP)`.
- **Combo E (`363201`) + R (`363401`):**
  - Sử dụng `BuffEvent.RequireBuff` mới bổ sung ở `buff_system.go`:
    - E (`363201` -> `363204`, `6` đợt x `500ms`, `144px`, `0.75x`): gắn `363206 (Đánh dấu giảm hồi máu 50% 1s)`; nếu địch đang có `363402 (Đánh dấu R 1s)` -> gắn `363203 (Choáng 1000ms)`.
    - R (`363401`, đạn tầm `600px`, `2.67x`): gắn `363402 (Đánh dấu R 1s)` + `363403 (Làm chậm 75% giảm dần 2.5s)`; nếu địch đang có `363206 (Đánh dấu E 1s)` -> gắn `363203 (Choáng 1000ms)`.
- **Space (`363301` -> `363601` — Tia Hủy Diệt):**
  - Gồng `50ms`, khởi tạo CD `20s` trên slot 2, làm mới khiên `363102 (30% MaxHP)`, gắn `CHANNEL_BUFFS` (`363301..363309`), bắn tia `363501` (`rect` `600px`, `HalfWidth: 24`, `1.25x`, `Lifesteal: 0.25`) mỗi `200ms` trong `4000ms`. Sau `1000ms` mở nút hủy `363601` bằng `SlotSwapEvent{SlotNo: 2, SkillID: 363601, KeepServerCooldown: true}` (giữ CD `20s` trên server); khi người chơi bấm hủy sau `1s`, hết `4s`, hoặc tử trận -> gọi `SlotSwapEvent{SlotNo: 2, SkillID: 363301, PreserveCooldown: true}` trả về `363301` và giữ nguyên thời gian CD `20s` còn lại.
- **R (`363401` — Trọng Pháo Năng Lượng):**
  - Gồng `100ms`, bắn đạn `Speed: 750`, tầm `600px`, `OnlyEnemyAndMonsters: true` + `SkipStructures: true` (xuyên tường không/vật phẩm tĩnh/trụ, chỉ trúng tank địch và quái), `ExplodeOnExpire: false` (hết `600px` không trúng mục tiêu sẽ thu hồi qua `ExpiredIDs` / `m_overVec`, không nổ giữa không trung và không bay full map).

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`ironman_actions.py`) | Go (`ironman.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `physical`, không dùng MP (`0 MP`) | `School: "physical"`, `BypassMPCost: true` | Khớp |
| Nội tại Khiên (`363102`) | Spawn có khiên `30% MaxHP`, vỡ nổ `300px` (`2.36x`) + `363104 (FX 500ms)`, hồi sau `15s` (`363103`) | Theo dõi `shieldHP` qua `OnTakeDamage`, vỡ nổ `300px` (`2.36x`), hồi sau `15s` trong `OnTick` | **Xấp xỉ** (khiên kích hoạt theo `shieldHP` ở `OnTakeDamage` vì engine chưa có callback `OnShieldBreak` riêng) |
| Đánh thường (`363100`) | Tầm `480px`, `1.0x physical` | `480px`, `Speed: 700`, `1.0x physical` | Khớp |
| E (`363201` -> `363204`) | CD `8s`, gồng `100ms`, tầm `600px`, `SceneItem 363201->363204`, `6` đợt x `500ms`, `144px` `0.75x`, `363206 (Mark E)`, combo `363402` -> `363203 (Choáng 1s)` | Đủ gồng `100ms`, kiểm tra tầm `600px`, `StructureDmgMult: 0.5` (giảm 50% sát thương công trình theo mô tả), `SceneItem DestroyOnExpire`, `6` đợt `144px` `0.75x`, `363206`, `RequireBuff: 363402` -> `363203 (Choáng 1s)` | Khớp |
| Space (`363301`/`363601`) | CD `20s`, gồng `50ms`, khóa chiêu khác, làm mới khiên `363102`, tia `363501` `200ms/nhịp` x `4s`, `1.25x` + `25%` hút máu, hủy sớm sau `1s`, xoay tia theo `514`, trả `363301` vẫn giữ CD `20s` | Đủ gồng `50ms`, CD `20s`, khóa chiêu khác khi `channeling`/`readySkill`, `UpdateChannelAim` xoay tia theo `Msg 514`, `SkipStructures: true`, làm mới khiên, tia `200ms/nhịp` x `4s`; sau `1s` swap `363601` (`KeepServerCooldown: true`), hủy/hết `4s`/chết swap `363301` (`PreserveCooldown: true`) giữ nguyên CD `20s` | Khớp |
| R (`363401`) | CD `6s`, gồng `100ms`, đạn `600px` tốc `750..800`, `2.67x`, chỉ trúng địch/quái & hết tầm tự hủy, `363402` + `363403 (Slow 75%)`, combo `363206` -> `363203 (Choáng 1s)` | Đủ gồng `100ms`, đạn `600px` `Speed: 750`, `2.67x`, `OnlyEnemyAndMonsters: true` + `SkipStructures: true`, `ExplodeOnExpire: false` (hết `600px` gửi `ExpiredIDs`/`m_overVec`), `363402` + `363403`, `RequireBuff: 363206` -> `363203 (Choáng 1s)`, `OnTick` ngắt CC | Khớp |
| Bot AI Kit | `bot_tank_kits.go` | Đã có `case 10000001` | Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/gangtiexia03..05.webp`, `l/tb/gangtiexia04.webp` | Ngoại hình gốc `10000001` (`nExternal=123`) | **Đã dùng** | Tank gốc |
| **Model Tank (Skin)** | `l/t/gangtiexia_pf01..pf05.webp`, `l/tb/gangtiexia_pf01..pf04.webp`, `e/face/gangtiexia_pf05` | Ngoại hình các skin Iron Man (`2900103->10123`, `2912311->10924`, `2912312->10925`) | **Đã dùng / Ngoại hình** | Map trong `skin_catalog.go` |
| **Bullet FX** | `e/bullet/bullet_gangtie01@4`, `bullet_gangtie02@6` + `_pf01@6` | Đạn thường `363100` & Đạn R `363401` | **Đã dùng** | `ironman.go` bắn `363100` & `363401` |
| **Blow / Use / Left FX** | `e/blow/blow_gangtie01`, `gangtiezhinu_blow`, `e/use/skill_gangtie01`, `e/left/iron001..003_break4` | Hiệu ứng nổ chiêu, tung chiêu & mảnh vỡ | **Đã dùng** | Client phát theo skill/tank |
| **SceneItem FX** | `e/item/si_gangtie02`, `e/remove/sceneItem_si_gangtie01` (+ `_pf01`) | Vùng mưa tên lửa E (`363201`/`363204`) & xóa vùng | **Đã dùng** | `ObjectEvent` `DestroyOnExpire: true` |
| **Buff FX** | `e/buff/buff_gangtie01..03`, `buff_gangtiezhiqu01..05` | Hiệu ứng khiên, E/R mark, tia hủy diệt | **Đã dùng** | `ironman.go` gắn/gỡ theo skill |
| **UI Icons** | `i/b/buff_gangtie1..3(.webp/_pf01)`, `buff_gangtiezhiqu01..15`, `i/s/skill_gangtiezhiqu.webp`, `i/s4/skill_gangtiezhiqu.webp` | Icon HUD buff & skill | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/ds_gangtie.webp`, `gangtieegg.webp`, `gangtiexia_pf01.webp`, `gangtiexia_pf_lock10.webp`, `upitem_gangtiexia_S.webp` | Mảnh, Trứng, Skin, Nguyên liệu S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/`)** | *(0 file mang tên `iron` / `gangtie` / `gtx`)* | Âm thanh riêng của Iron Man | **Không có file riêng** | Dùng âm thanh chung mặc định |
