---
name: client-backend-parity
description: >-
  Workflow kiểm tra tuần tự toàn bộ tính năng từ Client Godot (client_godot/) sang Backend Go (server_game/),
  chia theo Mục to -> Mục con, làm lần lượt từng task con và đánh dấu trạng thái vào file báo cáo đặt tên theo ngày và giờ.
---

# Client Godot vs Backend Go Feature Parity Workflow

Dùng skill này khi người dùng yêu cầu kiểm tra xem các tính năng ở **Client Godot (`client_godot/`)** đã được triển khai đầy đủ ở **Backend Go (`server_game/`)** chưa.

> [!IMPORTANT]
> **Nguyên tắc bắt buộc:**
> 1. **Ghi file báo cáo theo ngày & giờ:** Luôn tạo file tại `client_backend_audit/YYYY-MM-DD_HH-mm-ss.md` (lấy giờ hệ thống hiện tại bằng `Get-Date -Format "yyyy-MM-dd_HH-mm-ss"`).
> 2. **Làm tuần tự từng task con từ đầu đến cuối:** Chia **Mục to → Mục con → Feature con bên trong**, làm xong **từng task con** phải kiểm tra đủ toàn bộ feature con của mục đó, cập nhật dấu trạng thái và ghi chú đối chiếu ngay vào file báo cáo trước khi chuyển sang task con tiếp theo. Không gộp nhiều mục con thành một dòng chung chung.
> 3. **Chỉ kết luận dựa trên code đã đọc thực tế:** Mọi trạng thái `[x]` / `[~]` / `[!]` đều phải trích dẫn file & dòng/hàm cụ thể ở cả `client_godot/` và `server_game/`.
> 4. **Mặc định chỉ kiểm tra & lập báo cáo:** Không tự ý sửa code `server_game/` hoặc `client_godot/` trong lúc audit trừ khi người dùng yêu cầu sửa luôn.

---

## Bước 1: Khởi tạo file báo cáo theo ngày giờ

1. Lấy timestamp hiện tại (`YYYY-MM-DD_HH-mm-ss`) và tạo file:
   `client_backend_audit/<YYYY-MM-DD_HH-mm-ss>.md`
2. Ghi phần đầu file gồm:
   - **Thời gian bắt đầu:** `YYYY-MM-DD HH:mm:ss`
   - **Thời gian cập nhật cuối:** `YYYY-MM-DD HH:mm:ss`
   - **Phạm vi kiểm tra:** Toàn bộ (hoặc Mục to được chỉ định)
   - **Tiến độ tổng:** `0 / 35 task con`
   - Toàn bộ danh sách **Mục to → Mục con → Feature con** bên dưới ở trạng thái `[ ] Chưa kiểm tra`.

---

## Bước 2: Danh sách chuẩn 8 Mục to → 35 Mục con (kèm Feature con bên trong, bao phủ 100% `client_godot/`)

### Mục 1: Xác thực, Tài khoản, Bảo mật & Kết nối
- [ ] **1.1** HTTP Auth & Register (`net/auth_client.gd`, `net/register_client.gd`, `ui/gate.gd`, `ui/gate_register.gd` ↔ `auth_handler.go`, `register_handler.go`)
  - *Feature con:* Đăng nhập HTTP, Đăng ký tài khoản, Chọn server, Chọn/Tạo nhân vật.
- [ ] **1.2** WebSocket Login / Gate / Comm & Đồng bộ (`game_client.gd`, `net/device_wire_key.gd`, `net/websocket_transport.gd`, `net/tcp_transport.gd`, `net/net_check.gd`, `net/wifi4g.gd` ↔ `/ws/login`, `/ws/gate`, `/ws/comm`, `Msg 1003`)
  - *Feature con:* Handshake `/ws/login` → `/ws/gate` → `/ws/comm`, Wire Key, Ping & đồng bộ đồng hồ (`Msg 1003`).
- [ ] **1.3** Reconnect / Rejoin Battle (`game_client.gd` ↔ `ws_handler.go`, `handler_battle.go#rejoinBattle`)
  - *Feature con:* Tự kết nối lại khi rớt mạng ở sảnh/phòng, Rejoin giữa trận đấu, Đồng bộ lại vị trí/HP/CD/buff.
- [ ] **1.4** Bảo mật & Hệ thống (`ui/second_pwd.gd`, `net/crash_report.gd`, `ui/gm_option.gd`, `ui/android_update.gd` ↔ `ws_handler.go`)
  - *Feature con:* Mật khẩu cấp 2 (đặt/xác minh/đổi/xóa), Báo cáo lỗi Crash Report, GM Option, Kiểm tra cập nhật phiên bản.
- [ ] **1.5** Download, Cache & Preload Assets (`battle/asset_pack.gd`, `ui/lobby_preload.gd`, `net/pc_fetch.gd`, `client_config.gd` ↔ `main.go#/godot/`)
  - *Feature con:* Phục vụ static `/godot/a/` & fallback `/godot/av/<hash>/`, CORS/Headers khi chạy Web/PC/Mobile, Pool tải & retry/timeout, Cache & giải phóng RAM (`pc_fit`/`ios_fit_fx`), Preload sảnh & trận.

### Mục 2: Sảnh, Phòng, Ghép trận & Các chế độ chơi
- [ ] **2.1** Sảnh chính Lobby (`ui/lobby.gd`, `ui/lobby_bar.gd`, `ui/lobby_themes.gd`, `ui/lobby_skins.gd`, `ui/pop_queue.gd`, `ui/open_ui_note.gd`, `/hall-theme.xml` ↔ `ws_handler.go`)
  - *Feature con:* Đảo sảnh (ngày/đêm/mùa) & `/hall-theme.xml`, Thanh bar dưới (8 nút chính + menu mở rộng), Hàng đợi popup khi vào sảnh, Nút mua nhanh trên HUD (thể lực/EXP/bạc), Tặng tank (`present:tank`), Điều hướng thẻ chế độ & dãy sự kiện.
- [ ] **2.2** Sảnh Đấu trường & Phòng chờ vào trận (`ui/arena.gd`, `ui/room.gd`, `ui/room_invite.gd`, `ui/exit_ask.gd`, `ui/pair_confirm.gd` ↔ `room.go`, `ws_handler.go`)
  - *Feature con:* Tab chế độ (Vui vẻ / Rank / Giải), Danh sách phòng & phân trang, Tạo phòng (thường/ngẫu nhiên/mật khẩu), Tìm & vào nhanh, Đổi phe Xanh/Đỏ, Chọn Map, Sẵn sàng / Bắt đầu, Kick / Chuyển chủ phòng, Mời bạn bè vào phòng, Tặng quà trong phòng.
- [ ] **2.3** Ghép trận tự động & Chọn/Khóa Tank + Skin (`ui/act_hall.gd`, `ui/act_start_ask.gd`, `ui/select_tank.gd`, `ui/select_skin.gd`, `ui/st2_skin.gd` ↔ `matchmaker_runner.go`, `ws_handler.go`)
  - *Feature con:* Đếm ngược mở sảnh ghép trận, Hàng đợi matchmaker, Xác nhận ghép trận, Chọn tank, Khóa tank, Đổi skin/halo/spray/ngọc/bổ trợ ngay tại màn chọn tướng.
- [ ] **2.4** Đấu PvP thường & Đấu Rank / Ladder (`ui/ladder_hall.gd`, `ui/ladder_room.gd`, `ui/ladder_up.gd` ↔ `battle_modes.go`, `ranked`)
  - *Feature con:* Sảnh Rank, Phòng Rank (solo/team), Ghép trận Rank, Tính điểm/thăng hạng (`ladder_up`), BXH & thưởng mùa Rank.
- [ ] **2.5** Giải đấu (League), Lãnh địa chiến & PK2 / Thách đấu (`ui/league*.gd`, `ui/territory_map.gd`, `ui/pk2.gd`, `ui/challenge.gd`)
  - *Feature con:* Đăng ký/lịch đấu/BXH/thưởng League, Bản đồ & chiếm đóng Lãnh địa chiến, PK2, Thách đấu bảng xếp hạng (`challenge`).
- [ ] **2.6** PvE Chương/Ải, Viễn chinh, Boss Thế Giới & Phòng Tập (`ui/pve_hall.gd`, `ui/pve_room.gd`, `ui/pve_reset_ask.gd`, `ui/expedition.gd`, `ui/world_boss.gd`, `ui/training.gd` ↔ `pve_*.go`, `world_boss`)
  - *Feature con:* Chọn chương/ải PvE, Reset lượt PvE, Phòng PvE, Viễn chinh (gửi đội/nhận thưởng theo giờ), Boss Thế Giới (xếp hạng sát thương/hồi sinh/thưởng), Phòng Tập.

### Mục 3: Garage, Tank, Skin, Ghép mảnh, Cường hóa & Quân hàm
- [ ] **3.1** Danh sách Tank, Chọn Tank, Thuê Tank & Skin/Trang trí (`ui/garage.gd`, `ui/tank_rent.gd`, `ui/open_skin.gd` ↔ `ws_handler.go`, `store.go`)
  - *Feature con:* Danh sách tank sở hữu/chưa sở hữu, Đặt tank ra trận, Thuê tank theo giờ/ngày, Mở & trang bị Skin / Halo / Spray.
- [ ] **3.2** Nâng cấp, Cường hóa, Thông thạo & Quân hàm (`ui/tank_up_fx.gd`, `ui/proficiency.gd`, `ui/rank.gd`, `ui/rank_up.gd` ↔ `tank_upgrade.go`, `battle_build.go`)
  - *Feature con:* Nâng cấp `TankLevel`, Cường hóa `StthLevel`, Điểm/cấp Thông thạo tank, Thăng cấp & nhận thưởng Quân hàm.
- [ ] **3.3** Ghép / Đổi mảnh Tank & Skin (`ui/tank_convert.gd`, `ui/tank_convert_ask.gd`, `ui/tank_fast_convert.gd`, `ui/skin_convert_confirm.gd` ↔ `convert_catalog.go`)
  - *Feature con:* Đổi mảnh thường/mảnh vạn năng sang Tank, Ghép nhanh, Đổi mảnh sang Skin.
- [ ] **3.4** Đồng bộ chỉ số & Hiệu ứng Skin vào trận (`skin_catalog.go`, `TranslateSkinSkill`/`Buff`/`Object`/`NPC`)
  - *Feature con:* Cộng chỉ số Skin/Level/Cường hóa/Quân hàm vào chỉ số trận, Đổi ID skill/buff/object/NPC theo Skin.

### Mục 4: Túi đồ, Shop, Nạp/Tiền tệ, Sự kiện & Giftcode
- [ ] **4.1** Túi đồ & Thao tác vật phẩm (`ui/bag*.gd`, `ui/item_guide.gd` ↔ `item_catalog.go`, `ws_handler.go`)
  - *Feature con:* Tab phân loại túi đồ, Dùng vật phẩm / Mở rương / Chọn quà (`bag_sel_award`), Tách/ghép (`bag_split`), Đập trứng (`bag_broke_egg`), Đổi tên (`bag_rename`), Hướng dẫn nguồn rơi (`item_guide`).
- [ ] **4.2** Cửa hàng chính, Mua nhanh, Chợ/Shop Thần Bí & Thử đồ (`ui/shop*.gd`, `ui/quick_buy.gd`, `ui/mysterious_store.gd`, `ui/mystical_shop.gd`, `ui/approach_tank.gd` ↔ `shop_handler.go`)
  - *Feature con:* Mua bằng Vàng/Xu khóa/Bạc, Gợi ý mua (`shop_recommend`), Tặng quà từ Shop, Mua nhanh (`quick_buy`), Chợ Thần Bí (`mysterious_store`), Cửa hàng Thần Bí (`mystical_shop`), Thử đồ/xe (`shop_try`, `approach_tank`).
- [ ] **4.3** Tiền tệ, Nạp, Mua Thể lực / Hồi sinh & Tặng Tank (`ui/recharge.gd`, `ui/gold_access.gd`, `ui/pay_power.gd`, `ui/pay_life.gd`, `ui/present_tank*.gd`)
  - *Feature con:* Giao diện nạp, Đổi tiền/vào vàng, Mua thể lực, Mua hồi sinh trong trận/PvE, Tặng tank cho bạn/tân thủ.
- [ ] **4.4** Sự kiện cốt lõi, Vòng quay, Quà VIP / Tân thủ / Trở lại / Thẻ tháng / Lì xì & Giftcode (`ui/fair*.gd`, `ui/events.gd`, `ui/tev_wheel.gd`, `ui/bag_luck.gd`, `ui/acc_cards.gd`, `ui/vip_level_gift.gd`, `ui/newbie_login.gd`, `ui/return_gift.gd`, `ui/red_envelope.gd`, `ui/act_prize.gd`, `ui/gift_movie.gd` ↔ `award_handler.go`)
  - *Feature con:* Đổi Giftcode (`fair:prize`), Đổi tiền (`fair:convert`), Trung tâm sự kiện (`fair:center`), Vòng quay (`fair:wheel`), Sự kiện May Mắn (`event:luck`), Quà trưởng thành (`events:growth`), Tích nạp (`events:accum`), Nạp đầu (`events:first`), Thẻ tháng (`acc_cards`), Quà VIP (`vip_level_gift`), Quà tân thủ (`newbie_login`), Quà trở lại (`return_gift`), Lì xì (`red_envelope`).
- [ ] **4.5** Chuỗi sự kiện đặc biệt / Mini-events trên Lobby (`ui/test_events.gd`, `ui/tev_window.gd`, `ui/mb.gd`, `ui/db.gd`, `ui/on.gd`, `ui/bk.gd`, `ui/pn.gd`, `ui/ta.gd`, `ui/zp.gd`, `ui/fm.gd`, `ui/nv.gd`, `ui/tp.gd`, `ui/kd.gd`, `ui/pt.gd`, `ui/fp.gd`, `ui/dr.gd`)
  - *Feature con:* Vòng Quay Thần Tài (`fw`) & từng module mini-event (`mb`, `db`, `on`, `bk`, `pn`, `ta`, `zp`, `fm`, `nv`, `tp`, `kd`, `pt`, `fp`, `dr`) xem cái nào có backend thực và cái nào đang stub/client-only.

### Mục 5: Ngọc, Bổ trợ, Pet / Trợ thủ & Đống lửa
- [ ] **5.1** Hệ thống Ngọc (`ui/crystal*.gd` ↔ `crystal_system.go`, `battle_build.go`)
  - *Feature con:* Khảm/tháo ngọc, Nâng cấp/ghép ngọc, Lưu trang ngọc, Cộng chỉ số ngọc vào trận.
- [ ] **5.2** Bảng Bổ trợ / Thiên phú & Mã bổ trợ (`ui/talent.gd`, `ui/talent_code.gd` ↔ `talent_system.go`, `battle_build.go`)
  - *Feature con:* Cộng/tẩy điểm 3 nhánh bổ trợ theo từng tank, Lưu bảng, Nhập/xuất mã bổ trợ, Áp dụng vào trận.
- [ ] **5.3** Pet / Trợ thủ & Đống lửa (`ui/helper*.gd` ↔ `helper.json`, `battle_build.go`; `ui/bonfire*.gd` ↔ `ws_handler.go`)
  - *Feature con:* Sở hữu/triệu hồi/nâng cấp/trang bị Trợ thủ, Áp dụng skill/chỉ số trợ thủ vào trận, Đống lửa hàng ngày (`bonfire` đốt lửa/nhận thưởng).

### Mục 6: Xã hội, Sư đồ, Kết hôn, Quân đoàn & Bảng xếp hạng
- [ ] **6.1** Chat Thế giới / Phòng / Team / Guild / Riêng / Loa / Emote / TTS / Media (`ui/chat*.gd`, `ui/private_chat_select.gd`, `ui/scroll_bulletin.gd` ↔ `ws_handler.go`)
  - *Feature con:* Gửi/nhận các kênh chat, Loa thế giới (`chat_bugle`), Emote/GIF, Chat TTS, Media, Thông báo chạy chữ (`scroll_bulletin`).
- [ ] **6.2** Voice Chat trong phòng / trận (`ui/voice_client.gd`, `ui/voice_ui.gd`, `net/pc_voice.gd`, `net/android_voice.gd` ↔ `ws_handler.go`)
  - *Feature con:* Bật/tắt mic, Push-to-talk, Truyền/nhận gói voice trong phòng & trong trận.
- [ ] **6.3** Bạn bè, Hồ sơ, Lịch sử đấu, BXH, Uy tín, Danh hiệu & Forum (`ui/friends.gd`, `ui/friend_pick.gd`, `ui/player_info.gd`, `ui/match_history.gd`, `ui/leaderboard.gd`, `ui/reputation.gd`, `ui/honor_view.gd`, `ui/forum.gd` ↔ `observe_handler.go`, `ws_handler.go`)
  - *Feature con:* Kết bạn/xóa bạn/chặn, Xem hồ sơ người chơi, Lịch sử đấu, BXH nhiều tab, Điểm uy tín, Danh hiệu, Forum/cộng đồng.
- [ ] **6.4** Quân đoàn / Guild (`ui/guild*.gd`, `ui/corps*.gd` ↔ `guild_system.go`)
  - *Feature con:* Tạo/tìm/xin vào Guild, Duyệt thành viên & bổ nhiệm (`guild_appoint`), Tuyển mộ (`guild_recruit`), Cống hiến (`guild_donate`), Guild Boss (`guild_boss`), Tổ đội Guild (`guild_create_team`, `guild_team_invite`), Xếp hạng & thưởng Quân đoàn (`corps_rank`, `corps_reward`, `corps_watch`).
- [ ] **6.5** Sư đồ, Kết hôn & Phòng trà (`ui/master*.gd`, `ui/love*.gd`, `ui/tea_room.gd`)
  - *Feature con:* Bái sư/nhận đệ tử/nhiệm vụ & thưởng sư đồ, Cầu hôn/kết hôn/lễ cưới/ly hôn (`love`, `love_ask`, `love_wed`), Phòng trà (`tea_room`).

### Mục 7: Thư, Điểm danh, Nhiệm vụ & Thành tựu
- [ ] **7.1** Hòm thư (Mail) (`ui/mail*.gd` ↔ `mail_system.go`)
  - *Feature con:* Danh sách thư, Đọc thư, Nhận đính kèm (1 thư / nhận tất cả), Xóa thư, Chấm đỏ thư mới.
- [ ] **7.2** Điểm danh, Năng động & Nhiệm vụ (`events.json`, `ui/active.gd`, `ui/quest.gd`, `ui/rand_quest*.gd` ↔ `signin_system.go`, `quest_system.go`)
  - *Feature con:* Điểm danh hàng ngày/bù, Điểm năng động & mở rương mốc, Nhiệm vụ chính/ngày/tuần, Nhiệm vụ ngẫu nhiên (`rand_quest`).
- [ ] **7.3** Thành tựu & Thăng cấp (`ui/achieve_mv.gd`, `ui/achieve_film.gd`, `ui/level_up.gd`, `ui/level_up_film.gd`)
  - *Feature con:* Mở khóa/hiển thị thành tựu, Popup & thưởng lên cấp nhân vật.

### Mục 8: Chiến đấu Core & Đồng bộ Client–Server
- [ ] **8.1** Di chuyển, Bản đồ, Va chạm & Khóa di chuyển (`battle/battle_state.gd`, `battle/map_data.gd`, `battle/self_move_rule.gd`, `battle/battle_loading.gd` ↔ `ws_handler.go`, `battle_tick.go`)
  - *Feature con:* Load map/màn hình chờ vào trận, Đồng bộ vị trí/hướng, Va chạm tường/nước/vật cản/NPC, Khóa di chuyển khi gồng/CC.
- [ ] **8.2** Thi triển kỹ năng, Đạn bay, Cooldown & Ngắt chiêu (`battle/skill_cast.gd`, `battle/battle_hud.gd`, `battle/mp_use.gd`, `battle/battle_fx.gd` ↔ `handler_battle.go`)
  - *Feature con:* Bắn thường & 3 chiêu + Space/Bổ trợ, Đạn bay/va chạm/nổ, Cooldown (`1572`), Đổi slot chiêu (`1579`), Dừng chiêu (`1583`).
- [ ] **8.3** Buff/Debuff, Khiên, Hồi sinh & Giao tiếp trong trận (`battle/battle_chat.gd`, `battle/battle_emote_talk.gd`, `battle/quick_ping.gd`, `battle/chat_mute.gd`, `battle/battle_settings*.gd` ↔ `battle_tick.go`, `buff_system.go`)
  - *Feature con:* Đồng bộ Buff/Debuff (`1558`/`1559`), Khiên & thanh khiên, Chết & hồi sinh + vòng bảo hộ, Chat/Ping/Emote trong trận, Mute & cài đặt trong trận.
- [ ] **8.4** Kết toán từng chế độ & Lưu DB (`battle/pvp_result.gd`, `battle/pve_result.gd`, `battle/happy_result.gd`, `battle/event_clan_result.gd`, `battle/battle_mirror.gd`, `battle/result_mv.gd`, `battle/score_board.gd` ↔ `RecordBattleResult`, `sendSettlement`)
  - *Feature con:* Bảng điểm (`TAB`), Kết toán PvP/PvE/Happy/Clan/WorldBoss, Phát thưởng EXP/Vàng/Mảnh/Nhiệm vụ & Lưu PostgreSQL.

---

## Bước 3: Quy trình thực hiện lần lượt từng Task con

Với **mỗi task con** theo thứ tự `1.1 → 1.2 → ... → 8.4`:

1. **Quét phía Client (`client_godot/`):**
   - Đọc các file `.gd` tương ứng để lấy toàn bộ HTTP endpoint (`*.php`, `/api/*`), `MsgID` WebSocket (gửi & nhận), và các hành vi UI kỳ vọng.
2. **Quét phía Backend (`server_game/`):**
   - Kiểm tra xem route/MsgID đã được đăng ký chưa, wire format (`Put*` / `Get*`) có khớp client không, logic & lưu DB PostgreSQL (`store.go`) đã xử lý thật chưa hay đang stub/trả rỗng.
3. **Đánh dấu kết quả ngay vào file báo cáo `client_backend_audit/<YYYY-MM-DD_HH-mm-ss>.md`:**
   - `[x]` **Đã triển khai đủ:** Khớp cả route/MsgID, wire format, logic và lưu DB (ghi link `file://` 2 phía).
   - `[~]` **Triển khai một phần / Stub:** Đã có route/MsgID nhưng thiếu nhánh phụ, hardcode giá trị, hoặc chưa lưu DB.
   - `[!]` **Chưa triển khai / Lệch:** Client có gọi nhưng Backend chưa xử lý, sai wire format, hoặc thiếu handler.
4. **Cập nhật tiến độ & timestamp** ở đầu file báo cáo sau mỗi task con (hoặc mỗi nhóm nhỏ) để không mất dấu nếu phiên làm việc dài.

---

## Bước 4: Tổng kết cuối file báo cáo

Sau khi đánh dấu xong toàn bộ tới task cuối (`8.4`), thêm mục **Tổng kết & Danh sách ưu tiên sửa** ở cuối file:
- Thống kê: `Số mục Đạt / Một phần / Chưa triển khai` và `% hoàn thiện Backend so với Client`.
- Phân loại các mục `[!]` và `[~]` theo 3 mức:
  - **P0 (Blocker):** Lỗi đăng nhập, vào trận, đánh nhau, kết toán.
  - **P1 (Quan trọng):** Shop, túi đồ, nâng cấp, nhiệm vụ, quân đoàn, sự kiện, chế độ chơi.
  - **P2 (Phụ / Mở rộng):** Sư đồ, kết hôn, phòng trà, voice, emote, trang trí.
