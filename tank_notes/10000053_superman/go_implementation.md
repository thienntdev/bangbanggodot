# Superman (`10000053` — `SupermanBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đối chiếu theo mô tả chiêu rework trong `server/public/godot/a/i/tips.json` [1753..1757], asset/FX client `a/e/index.json` + `a/s/index.json` + `battle_state.gd`, dữ liệu cũ `superman_actions.py`, triển khai Go [`superman.go`](../../server_game/game/superman.go) và dual-layer tests [`superman_test.go`](../../server_game/game/superman_test.go) & [`superman_dispatch_test.go`](../../server_game/handler/superman_dispatch_test.go)).

## 1. Thông tin chung
- **TankID / Behavior:** `10000053` / [`SupermanBehavior`](../../server_game/game/superman.go)
- **Hệ sát thương:** `physical` | **Tài nguyên:** Không dùng MP | **R:** `328401` (*Tia Nhiệt*)

## 2. Checklist 8 đầu mục & Sửa chuẩn (Rework `tips.json`)
- [x] **1. Chỉ số & Dữ liệu nền:**
  - `buff_data.go`: cập nhật `328101..328105` (`+5%/10%/15%/20%/25%` Công Vật Lý), `328111..328115` & `328121..328125` (`+15%/30%/50%/75%/100%` Giáp & Kháng Năng Lượng), `328222` (`750ms` stun), và thêm `328402` (`EffectType 27`, burn vật lý mỗi `1s` trong `3s`).
  - `skill_effect_data.go`: cập nhật `328221` (`1.75x`), `328302` (`1.50x`), `328305` (`3.20x`), và bổ sung `328401` (`Cooldown: 8000`, `Range: 480`, `DmgMult: 1.50`).
- [x] **2. Đánh thường (`328100`):** `336px`, `560 px/s`, `1.0x` physical.
- [x] **3. Nội tại (`328101` — *Thân Thể Thép* & *Năng Lượng Mặt Trời*):**
  - `OnSpawnResult` gắn `328131`; `OnTick` mỗi `1000ms` đếm tướng địch sống trong `408px` (tối đa `5`) để cấp/gỡ bộ buff động `328101..105`, `328111..115`, `328121..125`.
  - *Năng Lượng Mặt Trời:* mỗi lần E (`328201`), Space (`328301`), hoặc R (`328401`) đánh trúng ít nhất 1 tướng địch, hồi **4% HP tối đa** (`HealSelfMaxPct: 0.04`).
- [x] **4. Chiêu E (`328201` — *Bay Lao Tới*):**
  - `6000ms` CD; lướt `480px` (`600 px/s`, `MoveType: 3`), gây **1.75x Công Vật Lý**, làm choáng **0.75s** (`328222`), đẩy `72px`, nhận **15% giảm sát thương mỗi mục tiêu** trong `4s` (`328231..328234`, tối đa `60%`), và kích hoạt hồi `4%` MaxHP khi trúng địch.
- [x] **5. Chiêu Space (`328301` — *Ném Sức Mạnh*):**
  - *Bắt & Ném:* chọn tướng địch trong `240px` quanh Superman có khoảng cách tới con trỏ `(destX, destY)` gần nhất; gây **1.50x Công Vật Lý** + đánh dấu `328303` (`1100ms`), ném về hướng chỉ định tới `528px` trong `1000ms` qua gói `1578 NotifyObjThrow` (`PushUseThrowPacket`, `PushOverWalls: true`) và [`ClearThrowLanding`](../../server_game/game/actor_behavior.go#L1359) (`smMaxThrowWallSpan = 180px`).
  - *Xuyên tường mỏng / Dừng trước tường dày:* đường ném **bay xuyên** tường mỏng (`<= 180px`), vật cản/vật phẩm, nước và tank khác; nếu gặp tường rắn dày (`> 180px`), điểm đáp rơi vào trong tường rắn hoặc biên bản đồ, mục tiêu **dừng phía trước tường** (`wallSlam = true`).
  - *Đáp đất (+1000ms) & Va tường:* vùng nổ `120px` gây **3.20x Công Vật Lý** + choáng **1.0s** (`328306`); nếu nạn nhân bị ném va tường/biên (`wallSlam`), chịu **+50% sát thương đáp** (**4.80x**) và choáng **1.5s**.
  - *Rẽ nhánh Nhảy Đập (Fallback Self-Leap):* nếu không có tướng địch trong `240px` hoặc mục tiêu miễn khống chế (`CCImmune`), Superman tự nhảy (`1578`, `ThrowType: 1`, `MoveType: 4`, tốc độ `720`), khi đáp gây **2.50x Công Vật Lý** + hất tung/choáng **0.5s** (`328306`); bị ngắt giữa không bởi `OnControl` sẽ hủy đáp.
- [x] **6. Chiêu R (`328401` — *Tia Nhiệt*):**
  - `8000ms` CD (`SlotNo: 10`), gồng **0.25s** (`Ready: 1`, ngắt qua `1583 SkillStop` nếu chết/choáng/câm lặng/`OnControl`), bám vị trí sống của Superman để bắn tia laser `480px x 96px` (`FireEvent 328401` với `BlowOnEnd: true`, hiển thị `SPMTN1_BEAM`), **xuyên toàn bộ tướng & NPC nhưng dừng lại tại tường rắn và nước động**.
  - Gây **1.50x Công Vật Lý**, tăng **+50%** (`2.25x` via `StunnedOrThrownMult`) lên mục tiêu đang bị **Choáng (`BuffEffectStun`) hoặc đang bị Ném (`328303`)**, gây thiêu đốt **`328402`** (**15% Công Vật Lý / giây trong 3s** — DoT vật lý qua `CalculateDamage` tại `buff_system.go`) và làm chậm **`205`** (**30% trong 1.5s**), đồng thời dọn visual beam sau `+350ms` qua `ExpiredBullets` (`1564 m_overVec`).
- [x] **7. Đồng bộ Engine & Giao thức:** `MsgNotifyObjThrow` (`1578`), `EncodeNotifyObjThrow`, `EncodeSyncSceneExpiredBullets`, `PushOverWalls` / `StunnedOrThrownMult` tại [`battle_aoe.go`](../../server_game/game/battle_aoe.go), và đồng bộ tốc độ nội suy ném với `ThrowDurationMS` tại [`handler_battle.go`](../../server_game/handler/handler_battle.go).
- [x] **8. Dual-layer Test:** [`superman_test.go`](../../server_game/game/superman_test.go) (`TestSupermanRegistrationAndSkills`, `TestSupermanPassiveStatsAndBurnDot`) & [`superman_dispatch_test.go`](../../server_game/handler/superman_dispatch_test.go) (`TestSupermanDispatch_AuraEWallsThrowLeapAndRHeatVision`) PASS.
