package game

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

// User represents a login account.
type User struct {
	UserID   uint32
	Username string
	PassHash []byte // bcrypt hash
	Status   uint8  // 0: active, 1: banned
	Created  time.Time
}

// Character represents an in-game character profile (1 User can have multiple Characters).
type Character struct {
	CharID       uint32 // Acts as AcctID / ProfileID in Sixcube protocol
	UserID       uint32
	CharUuid     string
	Name         string
	Level        uint8
	Exp          int32
	Cash         int32 // xu vàng
	Golden       int32 // xu khóa
	Silver       int32 // bạc
	Thew         int32 // thể lực
	AvatarID     uint32
	DecorateID   uint32 // background template ID
	VipLevel     uint8
	VipPoints    uint32
	VipTime      uint32
	SuperVipTime uint32
	CardUntil    uint32
	CardPicked   uint32
	ExpTimes     [3]uint32
	ExpTanks     [9]uint32
	Elo          int32
	CharOption     string          // JSON key binding / smartcast settings (persisted in DB `data` JSONB)
	SettingFlag    uint32          // client setting flags (persisted in DB `data` JSONB)
	ProtectPwdHash string          // bcrypt hash of secondary password (persisted in DB `data` JSONB)
	DelPwdTicket   uint32          // unix timestamp when secondary password will be deleted (persisted in DB `data` JSONB)
	GmLevel        uint8             // GM moderation level (persisted in DB `data` JSONB)
	MutedUntil     int64             // unix timestamp until chat ban expires (persisted in DB `data` JSONB)
	BagCap         uint16            // expanded bag slot capacity for cont=2 (persisted in DB `data` JSONB)
	SkinChips      map[uint32]uint32 // skinID -> chip schedule
	Stats          *CharacterStats   // combat & profile stats (persisted in DB `data` JSONB)
	Tanks        []PlayerTank
	Items        []PlayerItem
	Created      time.Time
}

// PlayerTank represents a tank instance owned by a character.
type PlayerTank struct {
	TankUuid        string
	TankID          uint32
	TankLevel       uint8
	TankExp         uint32
	ExtFlag         uint32 // bit 2 = JOIN_BATTLE (chủ chiến)
	StthLevel       uint8  // Cấp cường hóa
	ExternalID      uint32 // Skin/ngoại trang
	WarCount        uint32
	WeekWarCount    uint32
	ContType        uint8
	CashHireCount   uint8
	CoinHireCount   uint8
	ExistTime       uint32
	HaloID          uint32
	SkinFrameType   uint8
	OwnTime         uint32
	StthCount       uint8
	ComSkillID      uint32
	CrystalSchemeID uint8
	TalPageUuid     string
	ProficiencyVal  uint32
	BattleGains     int32
}

// PlayerItem represents an item in a character's inventory/bag.
type PlayerItem struct {
	ItemUuid   string
	ContType   uint8  // 2: VP, 3: Nguyên liệu, 4: Thời trang, 6: Skin, 7: Trang trí...
	SlotNo     int16  // Vị trí ô trong rương
	TemplateID uint32 // ID vật phẩm
	Count      int32  // Số lượng
	Level      uint8
	UpLevel    uint8
	Exp        int32
	Rank       uint8
	UpCost     int32
	RankCost   int32
	LifeTime   uint32
	ExtFlag    uint32
	CreateTime uint32
}

// Session represents an active login session tied to a character.
type Session struct {
	SessionKey uint32
	UserID     uint32
	CharID     uint32
	Character  *Character
	ExpiresAt  time.Time
}

type resumeTokenRow struct {
	username  string
	expiresAt time.Time
}

// Store holds memory-cached accounts, characters, and sessions with PostgreSQL persistence.
type Store struct {
	mu           sync.RWMutex
	users        map[string]*User          // username -> User
	characters   map[uint32]*Character     // char_id -> Character
	userChars    map[uint32][]uint32       // user_id -> [char_id, ...]
	sessions     map[uint32]*Session       // session_key -> Session
	resumeTokens map[string]resumeTokenRow // fallback in-memory resume tickets
	dirtyChars   map[uint32]bool           // char_id -> touched/logged-in since startup
	nextUserID atomic.Uint32
	nextCharID atomic.Uint32
	nextSess   atomic.Uint32
	db         *sql.DB
}

const autoMigrateSQL = `
-- 1. Users
CREATE TABLE IF NOT EXISTS users (
    user_id BIGSERIAL PRIMARY KEY,
    username VARCHAR(64) UNIQUE NOT NULL,
    pass_hash BYTEA NOT NULL,
    status SMALLINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS resume_tokens (
    token VARCHAR(64) PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_resume_tokens_expires ON resume_tokens(expires_at);

CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);

-- 2. Characters
CREATE TABLE IF NOT EXISTS characters (
    char_id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    char_uuid VARCHAR(64) UNIQUE NOT NULL,
    name VARCHAR(64) NOT NULL,
    level SMALLINT NOT NULL DEFAULT 1,
    exp INT NOT NULL DEFAULT 0,
    cash INT NOT NULL DEFAULT 10000,
    golden INT NOT NULL DEFAULT 50000,
    silver INT NOT NULL DEFAULT 5000,
    thew INT NOT NULL DEFAULT 200,
    avatar_id INT NOT NULL DEFAULT 0,
    vip_level SMALLINT NOT NULL DEFAULT 0,
    elo INT NOT NULL DEFAULT 1000,
    data JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_characters_user_id ON characters(user_id);
CREATE INDEX IF NOT EXISTS idx_characters_char_uuid ON characters(char_uuid);

-- 3. Character Tanks
CREATE TABLE IF NOT EXISTS character_tanks (
    tank_uuid VARCHAR(64) PRIMARY KEY,
    char_id BIGINT NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
    tank_id INT NOT NULL,
    tank_level SMALLINT NOT NULL DEFAULT 1,
    tank_exp INT NOT NULL DEFAULT 0,
    stth_level SMALLINT NOT NULL DEFAULT 0,
    stth_count SMALLINT NOT NULL DEFAULT 0,
    ext_flag INT NOT NULL DEFAULT 0,
    external_id INT NOT NULL DEFAULT 0,
    halo_id INT NOT NULL DEFAULT 0,
    war_count INT NOT NULL DEFAULT 0,
    week_war_count INT NOT NULL DEFAULT 0,
    cont_type SMALLINT NOT NULL DEFAULT 0,
    exist_time INT NOT NULL DEFAULT 0,
    proficiency_val INT NOT NULL DEFAULT 0,
    battle_gains INT NOT NULL DEFAULT 0,
    tal_page_uuid VARCHAR(64) NOT NULL DEFAULT '',
    data JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_character_tanks_char_id ON character_tanks(char_id);

-- 4. Character Items (Inventory / Bags)
CREATE TABLE IF NOT EXISTS character_items (
    item_uuid VARCHAR(64) PRIMARY KEY,
    char_id BIGINT NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
    cont_type SMALLINT NOT NULL,
    slot_no SMALLINT NOT NULL,
    template_id INT NOT NULL,
    count INT NOT NULL DEFAULT 1,
    level SMALLINT NOT NULL DEFAULT 1,
    up_level SMALLINT NOT NULL DEFAULT 0,
    exp INT NOT NULL DEFAULT 0,
    rank SMALLINT NOT NULL DEFAULT 1,
    up_cost INT NOT NULL DEFAULT 0,
    rank_cost INT NOT NULL DEFAULT 0,
    ext_flag INT NOT NULL DEFAULT 0,
    life_time INT NOT NULL DEFAULT 0,
    create_time INT NOT NULL DEFAULT 0,
    data JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_char_item_slot UNIQUE (char_id, cont_type, slot_no)
);

CREATE INDEX IF NOT EXISTS idx_character_items_char_cont ON character_items(char_id, cont_type);
ALTER TABLE character_items ADD COLUMN IF NOT EXISTS up_cost INT NOT NULL DEFAULT 0;
ALTER TABLE character_items ADD COLUMN IF NOT EXISTS rank_cost INT NOT NULL DEFAULT 0;

-- 5. Guilds
CREATE TABLE IF NOT EXISTS guilds (
    guild_id BIGSERIAL PRIMARY KEY,
    name VARCHAR(64) UNIQUE NOT NULL,
    level SMALLINT NOT NULL DEFAULT 1,
    leader_char_id BIGINT NOT NULL REFERENCES characters(char_id),
    coin INT NOT NULL DEFAULT 0,
    glory INT NOT NULL DEFAULT 0,
    notice TEXT NOT NULL DEFAULT '',
    data JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. Guild Members
CREATE TABLE IF NOT EXISTS guild_members (
    char_id BIGINT PRIMARY KEY REFERENCES characters(char_id) ON DELETE CASCADE,
    guild_id BIGINT NOT NULL REFERENCES guilds(guild_id) ON DELETE CASCADE,
    role SMALLINT NOT NULL DEFAULT 0,
    merit INT NOT NULL DEFAULT 0,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_guild_members_guild_id ON guild_members(guild_id);

-- 7. Offline Mails
CREATE TABLE IF NOT EXISTS offline_mails (
    mail_id VARCHAR(64) PRIMARY KEY,
    recipient_char_id BIGINT NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
    sender_name VARCHAR(64) NOT NULL DEFAULT 'Hệ Thống',
    subject VARCHAR(128) NOT NULL,
    content TEXT NOT NULL DEFAULT '',
    rewards JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    is_claimed BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_offline_mails_recipient ON offline_mails(recipient_char_id);

-- 8. Rank Seasons & Entries
CREATE TABLE IF NOT EXISTS rank_seasons (
    season_id SERIAL PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS rank_entries (
    char_id BIGINT NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
    season_id INT NOT NULL REFERENCES rank_seasons(season_id) ON DELETE CASCADE,
    elo INT NOT NULL DEFAULT 1000,
    played INT NOT NULL DEFAULT 0,
    wins INT NOT NULL DEFAULT 0,
    losses INT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (char_id, season_id)
);

-- 9. Match History
CREATE TABLE IF NOT EXISTS match_history (
    match_uuid VARCHAR(64) PRIMARY KEY,
    room_id INT NOT NULL,
    map_id INT NOT NULL,
    mode SMALLINT NOT NULL DEFAULT 1,
    summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 10. World Boss
CREATE TABLE IF NOT EXISTS world_boss_rounds (
    round_id SERIAL PRIMARY KEY,
    boss_id INT NOT NULL,
    max_hp BIGINT NOT NULL,
    current_hp BIGINT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS world_boss_scores (
    round_id INT NOT NULL REFERENCES world_boss_rounds(round_id) ON DELETE CASCADE,
    char_id BIGINT NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
    damage BIGINT NOT NULL DEFAULT 0,
    attained_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (round_id, char_id)
);

-- 11. Data Migration from legacy players table (if exists)
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_name = 'players') THEN
        INSERT INTO users (user_id, username, pass_hash, created_at, updated_at)
        SELECT acct_id, username, pass_hash, created_at, updated_at FROM players
        ON CONFLICT (username) DO NOTHING;

        INSERT INTO characters (char_id, user_id, char_uuid, name, level, exp, cash, golden, silver, created_at, updated_at)
        SELECT acct_id, acct_id, char_uuid, name, level, exp, cash, golden, silver, created_at, updated_at FROM players
        ON CONFLICT (char_id) DO NOTHING;
    END IF;

    IF EXISTS (SELECT FROM information_schema.tables WHERE table_name = 'player_tanks') THEN
        INSERT INTO character_tanks (
            tank_uuid, char_id, tank_id, tank_level, tank_exp, stth_level, stth_count,
            ext_flag, external_id, halo_id, war_count, week_war_count, cont_type, exist_time,
            proficiency_val, battle_gains, tal_page_uuid, created_at, updated_at
        )
        SELECT 
            tank_uuid, acct_id, tank_id, tank_level, tank_exp, stth_level, stth_count,
            ext_flag, external_id, halo_id, war_count, week_war_count, cont_type, exist_time,
            proficiency_val, battle_gains, tal_page_uuid, created_at, updated_at
        FROM player_tanks
        ON CONFLICT (tank_uuid) DO NOTHING;
    END IF;

    IF EXISTS (SELECT FROM information_schema.tables WHERE table_name = 'player_items') THEN
        INSERT INTO character_items (
            item_uuid, char_id, cont_type, slot_no, template_id, count, level, up_level,
            exp, rank, ext_flag, life_time, create_time, created_at, updated_at
        )
        SELECT 
            item_uuid, acct_id, cont_type, slot_no, template_id, count, level, up_level,
            exp, rank, ext_flag, life_time, create_time, created_at, updated_at
        FROM player_items
        ON CONFLICT (item_uuid) DO NOTHING;
    END IF;
END $$;
`

// DB returns the underlying PostgreSQL handle (may be nil in in-memory mode).
func (s *Store) DB() *sql.DB {
	return s.db
}

// NewStore creates a new in-memory only Store.
func NewStore() *Store {
	s := &Store{
		users:      make(map[string]*User),
		characters: make(map[uint32]*Character),
		userChars:  make(map[uint32][]uint32),
		sessions:   make(map[uint32]*Session),
	}
	s.nextUserID.Store(10001)
	s.nextCharID.Store(10001)
	s.nextSess.Store(1)
	return s
}

// NewStoreWithDB creates a Store backed by PostgreSQL.
func NewStoreWithDB(databaseURL string) (*Store, error) {
	connStr := strings.TrimSpace(databaseURL)
	if !strings.Contains(connStr, "sslmode=") {
		if strings.Contains(connStr, "?") {
			connStr += "&sslmode=require"
		} else {
			connStr += "?sslmode=require"
		}
	}

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("open postgres connection: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	db.SetMaxOpenConns(64)
	db.SetMaxIdleConns(32)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)

	s := &Store{
		users:      make(map[string]*User),
		characters: make(map[uint32]*Character),
		userChars:  make(map[uint32][]uint32),
		sessions:   make(map[uint32]*Session),
		dirtyChars: make(map[uint32]bool),
		db:         db,
	}
	s.nextUserID.Store(10001)
	s.nextCharID.Store(10001)
	s.nextSess.Store(1)

	if err := s.autoMigrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("auto-migrate schema: %w", err)
	}

	// Fix permanent tanks previously saved with cont_type=1 (HIRE) instead of 0 (OWN)
	_, _ = s.db.Exec(`UPDATE character_tanks SET cont_type = 0 WHERE cont_type = 1 AND exist_time = 0`)

	if err := s.loadAllDataFromDB(); err != nil {
		db.Close()
		return nil, fmt.Errorf("load database: %w", err)
	}

	return s, nil
}

func (s *Store) autoMigrate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	_, err := s.db.ExecContext(ctx, autoMigrateSQL)
	if err != nil {
		return err
	}
	log.Println("[db] ✅ PostgreSQL comprehensive schema (users, characters, tanks, items, guilds, mails, ranks) migrated successfully.")
	return nil
}

func (s *Store) loadAllDataFromDB() error {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. Load users
	userRows, err := s.db.QueryContext(ctx, "SELECT user_id, username, pass_hash, status, created_at FROM users")
	if err != nil {
		return fmt.Errorf("query users: %w", err)
	}
	defer userRows.Close()

	var maxUserID uint32 = 10000
	for userRows.Next() {
		var uid int64
		var st int16
		u := &User{}
		if err := userRows.Scan(&uid, &u.Username, &u.PassHash, &st, &u.Created); err != nil {
			return fmt.Errorf("scan user: %w", err)
		}
		u.UserID = uint32(uid)
		u.Status = uint8(st)
		if u.UserID > maxUserID {
			maxUserID = u.UserID
		}
		s.users[u.Username] = u
	}

	// 2. Load characters
	charRows, err := s.db.QueryContext(ctx, `
		SELECT char_id, user_id, char_uuid, name, level, exp, cash, golden, silver, thew, avatar_id, vip_level, elo,
		       COALESCE(data->>'char_option', '') AS char_option,
		       COALESCE((data->>'setting_flag')::INT, 0) AS setting_flag,
		       COALESCE((data->>'decorate_id')::INT, 0) AS decorate_id,
		       COALESCE(data->>'stats', '') AS stats_json,
		       COALESCE((data->>'card_until')::BIGINT, 0) AS card_until,
		       COALESCE((data->>'card_picked')::BIGINT, 0) AS card_picked,
		       COALESCE(data->>'expedition', '') AS exp_json,
		       COALESCE(data->>'protect_pwd_hash', '') AS protect_pwd_hash,
		       COALESCE((data->>'del_pwd_ticket')::BIGINT, 0) AS del_pwd_ticket,
		       COALESCE((data->>'gm_level')::INT, 0) AS gm_level,
		       COALESCE((data->>'muted_until')::BIGINT, 0) AS muted_until,
		       COALESCE((data->>'bag_cap')::INT, 40) AS bag_cap,
		       created_at
		FROM characters
	`)
	if err != nil {
		return fmt.Errorf("query characters: %w", err)
	}
	defer charRows.Close()

	var maxCharID uint32 = 10000
	for charRows.Next() {
		var cid, uid, avatar, decorate int64
		var lvl, vip int16
		var settingFlag, cardUntil, cardPicked, delPwdTicket, gmLevel, mutedUntil, bagCap int64
		var statsJSON, expJSON, protectHash string
		c := &Character{}
		if err := charRows.Scan(
			&cid, &uid, &c.CharUuid, &c.Name, &lvl, &c.Exp, &c.Cash, &c.Golden, &c.Silver,
			&c.Thew, &avatar, &vip, &c.Elo, &c.CharOption, &settingFlag, &decorate, &statsJSON, &cardUntil, &cardPicked, &expJSON, &protectHash, &delPwdTicket, &gmLevel, &mutedUntil, &bagCap, &c.Created,
		); err != nil {
			return fmt.Errorf("scan character: %w", err)
		}
		c.CharID = uint32(cid)
		c.UserID = uint32(uid)
		c.Level = uint8(lvl)
		c.AvatarID = uint32(avatar)
		c.DecorateID = uint32(decorate)
		c.VipLevel = uint8(vip)
		c.SettingFlag = uint32(settingFlag)
		c.CardUntil = uint32(cardUntil)
		c.CardPicked = uint32(cardPicked)
		c.ProtectPwdHash = protectHash
		c.DelPwdTicket = uint32(delPwdTicket)
		c.GmLevel = uint8(gmLevel)
		c.MutedUntil = mutedUntil
		if bagCap < 40 {
			bagCap = 40
		}
		c.BagCap = uint16(bagCap)
		if expJSON != "" {
			var expState struct {
				Times [3]uint32 `json:"times"`
				Tanks [9]uint32 `json:"tanks"`
			}
			if json.Unmarshal([]byte(expJSON), &expState) == nil {
				c.ExpTimes = expState.Times
				c.ExpTanks = expState.Tanks
			}
		}
		if statsJSON != "" {
			st := newCharacterStats()
			if err := json.Unmarshal([]byte(statsJSON), st); err == nil {
				c.Stats = st
				c.VipPoints = st.VipPoints
				c.VipTime = st.VipTime
				c.SuperVipTime = st.SuperVipTime
			}
		}
		if c.CharID > maxCharID {
			maxCharID = c.CharID
		}
		s.characters[c.CharID] = c
		s.userChars[c.UserID] = append(s.userChars[c.UserID], c.CharID)
	}

	// 3. Load tanks
	tankRows, err := s.db.QueryContext(ctx, `
		SELECT tank_uuid, char_id, tank_id, tank_level, tank_exp, stth_level, stth_count,
		       ext_flag, external_id, halo_id, war_count, week_war_count, cont_type, exist_time,
		       proficiency_val, battle_gains, tal_page_uuid, EXTRACT(EPOCH FROM created_at)::BIGINT
		FROM character_tanks
	`)
	if err != nil {
		return fmt.Errorf("query tanks: %w", err)
	}
	defer tankRows.Close()

	tankCount := 0
	for tankRows.Next() {
		var tankUuid, talPageUuid string
		var cid, tid, extFlag, extID, haloID, warCount, weekWarCount, existTime, profVal, ownTime int64
		var lvl, stthLvl, stthCnt, contType int16
		var exp uint32
		var gains int32

		if err := tankRows.Scan(
			&tankUuid, &cid, &tid, &lvl, &exp, &stthLvl, &stthCnt,
			&extFlag, &extID, &haloID, &warCount, &weekWarCount, &contType, &existTime,
			&profVal, &gains, &talPageUuid, &ownTime,
		); err != nil {
			return fmt.Errorf("scan tank: %w", err)
		}

		if c, ok := s.characters[uint32(cid)]; ok {
			c.Tanks = append(c.Tanks, PlayerTank{
				TankUuid:       tankUuid,
				TankID:         uint32(tid),
				TankLevel:      uint8(lvl),
				TankExp:        exp,
				ExtFlag:        uint32(extFlag),
				StthLevel:      uint8(stthLvl),
				ExternalID:     uint32(extID),
				WarCount:       uint32(warCount),
				WeekWarCount:   uint32(weekWarCount),
				ContType:       uint8(contType),
				ExistTime:      uint32(existTime),
				HaloID:         uint32(haloID),
				OwnTime:        uint32(ownTime),
				StthCount:      uint8(stthCnt),
				TalPageUuid:    talPageUuid,
				ProficiencyVal: uint32(profVal),
				BattleGains:    gains,
			})
			tankCount++
		}
	}

	// 4. Load items
	itemRows, err := s.db.QueryContext(ctx, `
		SELECT item_uuid, char_id, cont_type, slot_no, template_id, count, level, up_level,
		       exp, rank, up_cost, rank_cost, ext_flag, life_time, create_time
		FROM character_items
	`)
	if err != nil {
		return fmt.Errorf("query items: %w", err)
	}
	defer itemRows.Close()

	itemCount := 0
	for itemRows.Next() {
		var itemUuid string
		var cid, tpltID, extFlag, lifeTime, createTime int64
		var contType, slotNo, level, upLevel, rank int16
		var count, exp, upCost, rankCost int32

		if err := itemRows.Scan(
			&itemUuid, &cid, &contType, &slotNo, &tpltID, &count, &level, &upLevel,
			&exp, &rank, &upCost, &rankCost, &extFlag, &lifeTime, &createTime,
		); err != nil {
			return fmt.Errorf("scan item: %w", err)
		}

		if c, ok := s.characters[uint32(cid)]; ok {
			c.Items = append(c.Items, PlayerItem{
				ItemUuid:   itemUuid,
				ContType:   uint8(contType),
				SlotNo:     slotNo,
				TemplateID: uint32(tpltID),
				Count:      count,
				Level:      uint8(level),
				UpLevel:    uint8(upLevel),
				Exp:        exp,
				Rank:       uint8(rank),
				UpCost:     upCost,
				RankCost:   rankCost,
				ExtFlag:    uint32(extFlag),
				LifeTime:   uint32(lifeTime),
				CreateTime: uint32(createTime),
			})
			itemCount++
		}
	}

	s.nextUserID.Store(maxUserID + 1)
	s.nextCharID.Store(maxCharID + 1)
	log.Printf("[db] 👥 Loaded %d user(s), %d character(s), %d tank(s), %d item(s) from PostgreSQL (next userID=%d, charID=%d)",
		len(s.users), len(s.characters), tankCount, itemCount, maxUserID+1, maxCharID+1)
	return nil
}

// Register creates a new user account if not existing, plus a default starter character.
func (s *Store) Register(username, password string) (*Character, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. Check user in memory
	u, exists := s.users[username]
	if exists {
		if err := bcrypt.CompareHashAndPassword(u.PassHash, []byte(password)); err != nil {
			return nil, fmt.Errorf("sai mật khẩu")
		}
		// Return active character
		return s.getActiveCharLocked(u.UserID), nil
	}

	// 2. If not in memory and DB available, check DB
	if s.db != nil {
		u = s.fetchUserFromDB(username)
		if u != nil {
			if err := bcrypt.CompareHashAndPassword(u.PassHash, []byte(password)); err != nil {
				return nil, fmt.Errorf("sai mật khẩu")
			}
			s.users[username] = u
			return s.getActiveCharLocked(u.UserID), nil
		}
	}

	// 3. Create new user
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	userID := s.nextUserID.Add(1) - 1
	charID := s.nextCharID.Add(1) - 1
	charUuid := generateUUID()
	nowSec := uint32(time.Now().Unix())

	newUser := &User{
		UserID:   userID,
		Username: username,
		PassHash: hash,
		Status:   0,
		Created:  time.Now(),
	}

	// 5 Starter tanks chuẩn của BangBang (Gundam, Thép, Panda, Spider, Hulk)
	// Tank 10000019 (Gundam) là tank chủ chiến mặc định (ext_flag = 2)
	starterTanks := []uint32{10000019, 10000001, 10000003, 10000008, 10000002}
	var tanks []PlayerTank
	for i, tid := range starterTanks {
		extFlag := uint32(0)
		if i == 0 {
			extFlag = 2 // bit 2 = JOIN_BATTLE (Xe xuất trận mặc định)
		}
		tanks = append(tanks, PlayerTank{
			TankUuid:       generateUUID(),
			TankID:         tid,
			TankLevel:      1,
			TankExp:        0,
			StthLevel:      0,
			StthCount:      0,
			ExtFlag:        extFlag,
			ExternalID:     0,
			HaloID:         0,
			ContType:       0,
			OwnTime:        nowSec,
			ProficiencyVal: 0,
		})
	}

	// 11 Starter items
	starterItems := []struct {
		cont  uint8
		slot  int16
		tplt  uint32
		count int32
	}{
		{2, 0, 8000111, 2},  // Rương tank ngẫu nhiên
		{2, 1, 2004393, 50}, // 10 xu khóa
		{2, 2, 2320004, 5},  // Thẻ tăng Vàng 20 lần
		{2, 3, 2001016, 20}, // Pháo hoa
		{2, 4, 2100001, 50}, // Loa nhỏ
		{2, 5, 2600001, 10}, // Bình phun

		{3, 0, 4050011, 100}, // Lõi nguyên năng
		{3, 1, 4700001, 200}, // Khối huyền thiết
		{3, 2, 4700011, 200}, // Pin cao năng
		{3, 3, 4050013, 50},  // Hợp kim nano
		{3, 4, 8000005, 500}, // Vàng xu
	}

	var items []PlayerItem
	for _, it := range starterItems {
		items = append(items, PlayerItem{
			ItemUuid:   generateUUID(),
			ContType:   it.cont,
			SlotNo:     it.slot,
			TemplateID: it.tplt,
			Count:      it.count,
			Level:      1,
			UpLevel:    0,
			Rank:       1,
			LifeTime:   0,
			CreateTime: nowSec,
		})
	}

	newChar := &Character{
		CharID:   charID,
		UserID:   userID,
		CharUuid: charUuid,
		Name:     username,
		Level:    1,
		Exp:      0,
		Cash:     10000, // xu vàng
		Golden:   50000, // xu khóa
		Silver:   5000,  // bạc
		Thew:     200,
		AvatarID: 0,
		VipLevel: 0,
		Elo:      1000,
		Tanks:    tanks,
		Items:    items,
		Created:  time.Now(),
	}

	if s.db != nil {
		if err := s.saveNewUserAndCharToDB(newUser, newChar); err != nil {
			return nil, fmt.Errorf("lưu database thất bại: %w", err)
		}
		log.Printf("[db] 💾 Tạo User %s (ID=%d) & Character %s (CharID=%d) lưu vào PostgreSQL", username, userID, newChar.Name, charID)
	}

	s.users[username] = newUser
	s.characters[charID] = newChar
	s.userChars[userID] = append(s.userChars[userID], charID)

	return newChar, nil
}

func (s *Store) getActiveCharLocked(userID uint32) *Character {
	cids := s.userChars[userID]
	if len(cids) > 0 {
		return s.characters[cids[0]]
	}
	return nil
}

func (s *Store) fetchUserFromDB(username string) *User {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var uid int64
	var st int16
	u := &User{}
	err := s.db.QueryRowContext(ctx, "SELECT user_id, pass_hash, status, created_at FROM users WHERE username = $1", username).
		Scan(&uid, &u.PassHash, &st, &u.Created)
	if err != nil {
		return nil
	}
	u.UserID = uint32(uid)
	u.Username = username
	u.Status = uint8(st)
	return u
}

func (s *Store) saveNewUserAndCharToDB(u *User, c *Character) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO users (user_id, username, pass_hash, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
	`, u.UserID, u.Username, u.PassHash, u.Status, u.Created)
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO characters (char_id, user_id, char_uuid, name, level, exp, cash, golden, silver, thew, avatar_id, vip_level, elo, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW())
	`, c.CharID, c.UserID, c.CharUuid, c.Name, c.Level, c.Exp, c.Cash, c.Golden, c.Silver, c.Thew, c.AvatarID, c.VipLevel, c.Elo, c.Created)
	if err != nil {
		return fmt.Errorf("insert character: %w", err)
	}

	for _, t := range c.Tanks {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO character_tanks (
				tank_uuid, char_id, tank_id, tank_level, tank_exp, stth_level, stth_count,
				ext_flag, external_id, halo_id, war_count, week_war_count, cont_type, exist_time,
				proficiency_val, battle_gains, tal_page_uuid, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, NOW(), NOW())
		`, t.TankUuid, c.CharID, t.TankID, t.TankLevel, t.TankExp, t.StthLevel, t.StthCount,
			t.ExtFlag, t.ExternalID, t.HaloID, t.WarCount, t.WeekWarCount, t.ContType, t.ExistTime,
			t.ProficiencyVal, t.BattleGains, t.TalPageUuid)
		if err != nil {
			return fmt.Errorf("insert character tank: %w", err)
		}
	}

	for _, it := range c.Items {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO character_items (
				item_uuid, char_id, cont_type, slot_no, template_id, count, level, up_level,
				exp, rank, ext_flag, life_time, create_time, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW(), NOW())
		`, it.ItemUuid, c.CharID, it.ContType, it.SlotNo, it.TemplateID, it.Count, it.Level, it.UpLevel,
			it.Exp, it.Rank, it.ExtFlag, it.LifeTime, it.CreateTime)
		if err != nil {
			return fmt.Errorf("insert character item: %w", err)
		}
	}

	return tx.Commit()
}

// GetUser retrieves User by username.
func (s *Store) GetUser(username string) *User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.users[username]
}

// GetActiveCharacterByUsername retrieves active character for a user.
func (s *Store) GetActiveCharacterByUsername(username string) *Character {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[username]
	if !ok {
		return nil
	}
	return s.getActiveCharLocked(u.UserID)
}

// ListAllCharacters returns a snapshot slice of all characters in the store.
func (s *Store) ListAllCharacters() []*Character {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Character, 0, len(s.characters))
	for _, ch := range s.characters {
		if ch != nil {
			out = append(out, ch)
		}
	}
	return out
}

// HireTank grants or extends a rented tank (ContType=1) for a character and persists to DB.
func (s *Store) HireTank(charID, tankID, level, hours uint32) (PlayerTank, bool) {
	if level < 1 {
		level = 1
	}
	if level > 6 {
		level = 6
	}
	if hours == 0 {
		hours = 24
	}
	now := uint32(time.Now().Unix())
	addSec := hours * 3600

	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return PlayerTank{}, false
	}

	for i := range c.Tanks {
		if c.Tanks[i].TankID == tankID && c.Tanks[i].ContType == 1 {
			base := c.Tanks[i].ExistTime
			if base < now {
				base = now
			}
			c.Tanks[i].ExistTime = base + addSec
			if uint8(level) > c.Tanks[i].TankLevel {
				c.Tanks[i].TankLevel = uint8(level)
			}
			updated := c.Tanks[i]
			if s.db != nil {
				go func(t PlayerTank) {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					s.db.ExecContext(ctx, `UPDATE character_tanks SET tank_level = $1, exist_time = $2, updated_at = NOW() WHERE tank_uuid = $3`,
						t.TankLevel, t.ExistTime, t.TankUuid)
				}(updated)
			}
			return updated, true
		}
	}

	newTank := PlayerTank{
		TankUuid:   generateUUID(),
		TankID:     tankID,
		TankLevel:  uint8(level),
		ContType:   1, // GarageModel.HIRE
		ExistTime:  now + addSec,
		OwnTime:    now,
		ExternalID: tankID*100 + 1,
	}
	c.Tanks = append(c.Tanks, newTank)
	if s.db != nil {
		go func(cid uint32, t PlayerTank) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			s.db.ExecContext(ctx, `
				INSERT INTO character_tanks (
					tank_uuid, char_id, tank_id, tank_level, tank_exp, stth_level, stth_count,
					ext_flag, external_id, halo_id, war_count, week_war_count, cont_type, exist_time,
					proficiency_val, battle_gains, tal_page_uuid, created_at, updated_at
				) VALUES ($1, $2, $3, $4, 0, 0, 0, 0, $5, 0, 0, 0, $6, $7, 0, 0, '', NOW(), NOW())
			`, t.TankUuid, cid, t.TankID, t.TankLevel, t.ExternalID, t.ContType, t.ExistTime)
		}(charID, newTank)
	}
	return newTank, true
}

// AddSkinChip increments a character's skin chip progress and returns the new schedule.
func (s *Store) AddSkinChip(charID, skinID, amount uint32) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || skinID == 0 {
		return 0
	}
	if c.SkinChips == nil {
		c.SkinChips = make(map[uint32]uint32)
	}
	c.SkinChips[skinID] += amount
	return c.SkinChips[skinID]
}

// ConsumeSkinChip checks and consumes accumulated chips for skinID (at least 1 chip).
func (s *Store) ConsumeSkinChip(charID, skinID uint32) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || skinID == 0 {
		return false
	}
	if c.SkinChips == nil || c.SkinChips[skinID] == 0 {
		return false
	}
	delete(c.SkinChips, skinID)
	return true
}

// ExpandBag expands the character's main bag capacity (+10 slots up to 120) and deducts Silver.
func (s *Store) ExpandBag(charID uint32, cost int32) (uint16, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0, fmt.Errorf("character not found")
	}
	if c.BagCap < 40 {
		c.BagCap = 40
	}
	if c.BagCap >= 120 {
		return c.BagCap, fmt.Errorf("Túi đồ đã đạt giới hạn tối đa (120 ô)!")
	}
	if c.Silver < cost {
		return c.BagCap, fmt.Errorf("Không đủ Bạc (cần %d)!", cost)
	}
	c.Silver -= cost
	c.BagCap += 10
	newCap := c.BagCap
	if s.db != nil {
		go func(cid uint32, capVal uint16, silver int32) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			capJSON, _ := json.Marshal(capVal)
			s.db.ExecContext(ctx, `
				UPDATE characters
				SET silver = $1, data = jsonb_set(COALESCE(data, '{}'::jsonb), '{bag_cap}', $2::jsonb), updated_at = NOW()
				WHERE char_id = $3
			`, silver, string(capJSON), cid)
		}(charID, newCap, c.Silver)
	}
	return newCap, nil
}

// RemoveOneItemByTemplate removes 1 unit of templateID from cont 2 or 3 and persists to DB.
func (s *Store) RemoveOneItemByTemplate(charID, templateID uint32) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || templateID == 0 {
		return false
	}
	for i := range c.Items {
		it := &c.Items[i]
		if (it.ContType == 2 || it.ContType == 3) && it.TemplateID == templateID && it.Count > 0 {
			it.Count--
			rem := it.Count
			uid := it.ItemUuid
			if rem <= 0 {
				c.Items = append(c.Items[:i], c.Items[i+1:]...)
			}
			if s.db != nil {
				go func(itemUUID string, newCnt int32) {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					if newCnt <= 0 {
						s.db.ExecContext(ctx, `DELETE FROM character_items WHERE item_uuid = $1`, itemUUID)
					} else {
						s.db.ExecContext(ctx, `UPDATE character_items SET count = $1, updated_at = NOW() WHERE item_uuid = $2`, newCnt, itemUUID)
					}
				}(uid, rem)
			}
			return true
		}
	}
	return false
}

// GetCharacter retrieves character by charID.
func (s *Store) GetCharacter(charID uint32) *Character {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.characters[charID]
}

// GetUserCharacters retrieves all characters for a user.
func (s *Store) GetUserCharacters(userID uint32) []*Character {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var list []*Character
	for _, cid := range s.userChars[userID] {
		if c, ok := s.characters[cid]; ok {
			list = append(list, c)
		}
	}
	return list
}

// GetCharacterByUUIDForUser returns the character matching charUUID owned by userID.
func (s *Store) GetCharacterByUUIDForUser(userID uint32, charUUID string) *Character {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, cid := range s.userChars[userID] {
		if c, ok := s.characters[cid]; ok && c.CharUuid == charUUID {
			return c
		}
	}
	return nil
}

// GetCharacterByName returns the first character matching name.
func (s *Store) GetCharacterByName(name string) *Character {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.characters {
		if strings.EqualFold(c.Name, name) {
			return c
		}
	}
	return nil
}

// GetCharacterByUUID returns the character matching charUUID.
func (s *Store) GetCharacterByUUID(charUUID string) *Character {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.characters {
		if c.CharUuid == charUUID {
			return c
		}
	}
	return nil
}

// CreateCharacterForUser creates an additional character for an existing user.
func (s *Store) CreateCharacterForUser(userID uint32, name string, sex uint32) (*Character, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "" {
		return nil, fmt.Errorf("empty name")
	}
	for _, c := range s.characters {
		if c.Name == name {
			return nil, fmt.Errorf("name already taken")
		}
	}
	charID := s.nextCharID.Add(1)
	charUuid := generateUUID()
	nowSec := uint32(time.Now().Unix())
	avatarID := uint32(2801001)
	if sex == 2 {
		avatarID = 2802001
	}
	tanks := []PlayerTank{
		{
			TankUuid:  generateUUID(),
			TankID:    10000001, // Iron Man
			TankLevel: 1,
			ExtFlag:   2, // JOIN_BATTLE
			ContType:  1,
			OwnTime:   nowSec,
		},
	}
	newChar := &Character{
		CharID:   charID,
		UserID:   userID,
		CharUuid: charUuid,
		Name:     name,
		Level:    1,
		Cash:     10000,
		Golden:   50000,
		Silver:   5000,
		Thew:     200,
		AvatarID: avatarID,
		Elo:      1000,
		Tanks:    tanks,
		Created:  time.Now(),
	}
	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO characters (char_id, user_id, char_uuid, name, level, exp, cash, golden, silver, thew, avatar_id, vip_level, elo, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NOW(),NOW())
		`, newChar.CharID, newChar.UserID, newChar.CharUuid, newChar.Name, newChar.Level, newChar.Exp, newChar.Cash, newChar.Golden, newChar.Silver, newChar.Thew, newChar.AvatarID, newChar.VipLevel, newChar.Elo); err != nil {
			return nil, err
		}
		for _, t := range newChar.Tanks {
			_, _ = s.db.ExecContext(ctx, `
				INSERT INTO character_tanks (tank_uuid, char_id, tank_id, tank_level, ext_flag, cont_type, own_time, created_at, updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,NOW(),NOW())
			`, t.TankUuid, newChar.CharID, t.TankID, t.TankLevel, t.ExtFlag, t.ContType, t.OwnTime)
		}
	}
	s.characters[charID] = newChar
	s.userChars[userID] = append(s.userChars[userID], charID)
	return newChar, nil
}

// FindCharacterByIdentity finds a character by UUID, numeric ID, or name.
func (s *Store) FindCharacterByIdentity(identity string) *Character {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if identity == "" {
		return nil
	}
	// Try parsing as uint32 charID
	if cid, err := strconv.ParseUint(identity, 10, 32); err == nil {
		if c, ok := s.characters[uint32(cid)]; ok {
			return c
		}
	}
	// Try matching CharUuid, Name, or string form of CharID
	for _, c := range s.characters {
		if c.CharUuid == identity || strconv.FormatUint(uint64(c.CharID), 10) == identity || c.Name == identity {
			return c
		}
	}
	// Try extracting digits if identity has a prefix like "char-10001"
	digits := ""
	for _, ch := range identity {
		if ch >= '0' && ch <= '9' {
			digits += string(ch)
		}
	}
	if digits != "" {
		if cid, err := strconv.ParseUint(digits, 10, 32); err == nil {
			if c, ok := s.characters[uint32(cid)]; ok {
				return c
			}
		}
	}
	// If only 1 character exists in entire store, fallback to it
	if len(s.characters) == 1 {
		for _, c := range s.characters {
			return c
		}
	}
	return nil
}

// consumeItemsLocked checks and deducts all required item costs from c.Items and persists to DB.
// Caller must hold s.mu.Lock().
func (s *Store) consumeItemsLocked(c *Character, costs []ItemCost) error {
	if len(costs) == 0 {
		return nil
	}
	// 1. Verify availability across all containers
	for _, cost := range costs {
		if cost.Count <= 0 {
			continue
		}
		var have int32
		for _, it := range c.Items {
			if it.TemplateID == cost.ItemID {
				have += it.Count
			}
		}
		if have < cost.Count {
			return fmt.Errorf("thiếu vật phẩm %d (cần %d, có %d)", cost.ItemID, cost.Count, have)
		}
	}

	// 2. Deduct and persist
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for _, cost := range costs {
		rem := cost.Count
		for i := 0; i < len(c.Items) && rem > 0; {
			if c.Items[i].TemplateID != cost.ItemID {
				i++
				continue
			}
			if c.Items[i].Count <= rem {
				rem -= c.Items[i].Count
				uuid := c.Items[i].ItemUuid
				c.Items = append(c.Items[:i], c.Items[i+1:]...)
				if s.db != nil {
					_, _ = s.db.ExecContext(ctx, `DELETE FROM character_items WHERE item_uuid = $1`, uuid)
				}
			} else {
				c.Items[i].Count -= rem
				rem = 0
				if s.db != nil {
					_, _ = s.db.ExecContext(ctx, `UPDATE character_items SET count = $1, updated_at = NOW() WHERE item_uuid = $2`,
						c.Items[i].Count, c.Items[i].ItemUuid)
				}
				i++
			}
		}
	}
	return nil
}

// LevelUpTank increases tank level (1 -> 6) after all strengthen steps at the current level are done.
func (s *Store) LevelUpTank(charID uint32, tankUUID string) (*PlayerTank, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, fmt.Errorf("character %d not found", charID)
	}

	var target *PlayerTank
	for i := range c.Tanks {
		if c.Tanks[i].TankUuid == tankUUID {
			target = &c.Tanks[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("tank %s not found", tankUUID)
	}

	if target.TankLevel >= 6 {
		return nil, fmt.Errorf("tank đã đạt cấp tối đa (Level 6)")
	}

	maxSteps := GetStrengthenStepCount(target.TankID, target.TankLevel)
	if maxSteps > 0 && target.StthLevel < maxSteps {
		return nil, fmt.Errorf("cần cường hoá đủ %d/%d bước trước khi tăng cấp", target.StthLevel, maxSteps)
	}

	curUp := GetTankUpEntry(target.TankID, target.TankLevel)
	nextUp := GetTankUpEntry(target.TankID, target.TankLevel+1)
	if curUp != nil {
		if err := s.consumeItemsLocked(c, curUp.Costs); err != nil {
			return nil, err
		}
	}

	target.TankLevel++
	target.StthLevel = 0
	if nextUp != nil && nextUp.ExternalID > 0 {
		if target.ExternalID == 0 || (curUp != nil && target.ExternalID == curUp.ExternalID) {
			target.ExternalID = nextUp.ExternalID
		}
	}
	s.grantTankLevelSkinsLocked(c, target.TankID, target.TankLevel)

	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(ctx, `
			UPDATE character_tanks 
			SET tank_level = $1, stth_level = $2, external_id = $3, updated_at = NOW() 
			WHERE tank_uuid = $4
		`, target.TankLevel, target.StthLevel, target.ExternalID, target.TankUuid)
	}

	cp := *target
	return &cp, nil
}

// grantTankLevelSkinsLocked awards any permanent skin items unlocked up to tankLevel (ContType 6) without duplicating existing ones.
func (s *Store) grantTankLevelSkinsLocked(c *Character, tankID uint32, tankLevel uint8) bool {
	if c == nil || tankID == 0 || tankLevel == 0 {
		return false
	}
	added := false
	for lvl := uint8(2); lvl <= tankLevel; lvl++ {
		up := GetTankUpEntry(tankID, lvl)
		if up == nil || up.AwardType != 2 || up.AwardParam < 2900000 || up.AwardParam >= 3000000 {
			continue
		}
		owned := false
		for _, it := range c.Items {
			if it.ContType == 6 && it.TemplateID == up.AwardParam && it.Count > 0 {
				owned = true
				break
			}
		}
		if !owned {
			s.addItemSingleSlotLocked(c, 6, up.AwardParam, 1)
			added = true
		}
	}
	return added
}

// EnsureTankLevelSkins ensures all owned permanent tanks already at Lv4/Lv5+ have their unlocked level skins in container 6.
func (s *Store) EnsureTankLevelSkins(charID uint32) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return false
	}
	added := false
	for i := range c.Tanks {
		if c.Tanks[i].ContType == 3 {
			continue
		}
		if s.grantTankLevelSkinsLocked(c, c.Tanks[i].TankID, c.Tanks[i].TankLevel) {
			added = true
		}
	}
	return added
}

// StrengthenTank increases strengthen level using TankStrengthenTemplate_table.xml costs.
func (s *Store) StrengthenTank(charID uint32, tankUUID string) (*PlayerTank, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, fmt.Errorf("character %d not found", charID)
	}

	var target *PlayerTank
	for i := range c.Tanks {
		if c.Tanks[i].TankUuid == tankUUID {
			target = &c.Tanks[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("tank %s not found", tankUUID)
	}

	nextStep := target.StthLevel + 1
	stepCfg := GetStrengthenStep(target.TankID, target.TankLevel, nextStep)
	maxSteps := GetStrengthenStepCount(target.TankID, target.TankLevel)
	if maxSteps > 0 && stepCfg == nil {
		return nil, fmt.Errorf("tank đã cường hoá tối đa ở cấp %d", target.TankLevel)
	}
	if stepCfg != nil {
		if err := s.consumeItemsLocked(c, stepCfg.Costs); err != nil {
			return nil, err
		}
	}

	target.StthLevel++
	target.StthCount++

	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(ctx, `
			UPDATE character_tanks 
			SET stth_level = $1, stth_count = $2, updated_at = NOW() 
			WHERE tank_uuid = $3
		`, target.StthLevel, target.StthCount, target.TankUuid)
	}

	cp := *target
	return &cp, nil
}

// GetPlayerItems retrieves items in a container for a character.
func (s *Store) GetPlayerItems(charID uint32, contType uint8) []PlayerItem {
	s.mu.RLock()
	defer s.mu.RUnlock()

	c := s.characters[charID]
	if c == nil {
		return nil
	}

	var result []PlayerItem
	for _, it := range c.Items {
		if contType == 0 || it.ContType == contType {
			result = append(result, it)
		}
	}
	return result
}

// UseItem consumes an item from inventory.
func (s *Store) UseItem(charID uint32, contType uint8, slotNo int16, count int32) (*PlayerItem, *Character, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, nil, fmt.Errorf("character %d not found", charID)
	}

	var itemIdx = -1
	for i := range c.Items {
		if c.Items[i].ContType == contType && c.Items[i].SlotNo == slotNo {
			itemIdx = i
			break
		}
	}

	if itemIdx < 0 {
		return nil, nil, fmt.Errorf("vật phẩm không tồn tại ở ô %d", slotNo)
	}

	it := &c.Items[itemIdx]
	if it.Count < count {
		count = it.Count
	}
	it.Count -= count

	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if it.Count <= 0 {
			s.db.ExecContext(ctx, "DELETE FROM character_items WHERE char_id = $1 AND cont_type = $2 AND slot_no = $3",
				charID, contType, slotNo)
			c.Items = append(c.Items[:itemIdx], c.Items[itemIdx+1:]...)
			it = nil
		} else {
			s.db.ExecContext(ctx, "UPDATE character_items SET count = $1, updated_at = NOW() WHERE item_uuid = $2",
				it.Count, it.ItemUuid)
		}
		s.db.ExecContext(ctx, "UPDATE characters SET cash = $1, golden = $2, silver = $3, updated_at = NOW() WHERE char_id = $4",
			c.Cash, c.Golden, c.Silver, c.CharID)
	} else {
		if it.Count <= 0 {
			c.Items = append(c.Items[:itemIdx], c.Items[itemIdx+1:]...)
			it = nil
		}
	}

	return it, c, nil
}

// CleanUpCont merges stackable items, sorts by TemplateID, defragments slots, and persists to DB.
func (s *Store) CleanUpCont(charID uint32, contType uint8, stackLimits map[uint32]int32) []PlayerItem {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil
	}

	var kept []PlayerItem
	var others []PlayerItem
	var deletedUUIDs []string

	// Group items in target container, merging stacks of identical TemplateID up to stackMax.
	for _, it := range c.Items {
		if it.ContType != contType {
			others = append(others, it)
			continue
		}
		maxStack := int32(9999)
		if stackLimits != nil {
			if lm, ok := stackLimits[it.TemplateID]; ok && lm > 0 {
				maxStack = lm
			}
		}
		rem := it.Count
		if maxStack > 1 {
			for j := range kept {
				if kept[j].TemplateID == it.TemplateID && kept[j].Count < maxStack {
					space := maxStack - kept[j].Count
					add := rem
					if add > space {
						add = space
					}
					kept[j].Count += add
					rem -= add
					if rem <= 0 {
						break
					}
				}
			}
		}
		if rem <= 0 {
			deletedUUIDs = append(deletedUUIDs, it.ItemUuid)
		} else {
			it.Count = rem
			kept = append(kept, it)
		}
	}

	// Simple insertion sort by TemplateID for tidy bag order
	for i := 1; i < len(kept); i++ {
		cur := kept[i]
		j := i - 1
		for j >= 0 && kept[j].TemplateID > cur.TemplateID {
			kept[j+1] = kept[j]
			j--
		}
		kept[j+1] = cur
	}

	for i := range kept {
		kept[i].SlotNo = int16(i)
	}

	c.Items = append(others, kept...)

	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, uuid := range deletedUUIDs {
			_, _ = s.db.ExecContext(ctx, "DELETE FROM character_items WHERE item_uuid = $1", uuid)
		}
		for _, it := range kept {
			_, _ = s.db.ExecContext(ctx, "UPDATE character_items SET slot_no = $1, count = $2, updated_at = NOW() WHERE item_uuid = $3",
				it.SlotNo, it.Count, it.ItemUuid)
		}
	}

	return kept
}

// CreateSession creates a session for a character.
func (s *Store) CreateSession(c *Character) *Session {
	sessKey := s.nextSess.Add(1) - 1
	sess := &Session{
		SessionKey: sessKey,
		UserID:     c.UserID,
		CharID:     c.CharID,
		Character:  c,
		ExpiresAt:  time.Now().Add(24 * time.Hour),
	}
	s.mu.Lock()
	if s.dirtyChars == nil {
		s.dirtyChars = make(map[uint32]bool)
	}
	s.dirtyChars[c.CharID] = true
	// Invalidate any older sessions for this character
	for k, oldSess := range s.sessions {
		if oldSess.CharID == c.CharID {
			delete(s.sessions, k)
		}
	}
	s.sessions[sessKey] = sess
	s.mu.Unlock()
	return sess
}

// GetSession retrieves a session by key.
func (s *Store) GetSession(key uint32) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[key]
	if !ok || time.Now().After(sess.ExpiresAt) {
		return nil
	}
	return sess
}

// SaveCharacter persists a character's core state, tanks, and items to PostgreSQL
// inside a single transaction using batch UNNEST updates (3 queries instead of N+1).
func (s *Store) SaveCharacter(charID uint32) {
	s.mu.RLock()
	c := s.characters[charID]
	if c == nil || s.db == nil {
		s.mu.RUnlock()
		return
	}
	cash, golden, silver := c.Cash, c.Golden, c.Silver
	level, exp, thew := c.Level, c.Exp, c.Thew
	avatarID, vipLevel, elo := c.AvatarID, c.VipLevel, c.Elo
	decorateID, settingFlag, charOption := c.DecorateID, c.SettingFlag, c.CharOption
	var statsBytes []byte
	if c.Stats != nil {
		statsBytes, _ = json.Marshal(c.Stats)
	}
	tanks := make([]PlayerTank, len(c.Tanks))
	copy(tanks, c.Tanks)
	items := make([]PlayerItem, len(c.Items))
	copy(items, c.Items)
	s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		log.Printf("[db] SaveCharacter(%d) begin tx error: %v", charID, err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	if len(statsBytes) > 0 {
		_, _ = tx.ExecContext(ctx, `
			UPDATE characters SET
				level = $1, exp = $2, cash = $3, golden = $4, silver = $5,
				thew = $6, avatar_id = $7, vip_level = $8, elo = $9,
				data = jsonb_set(
					jsonb_set(
						jsonb_set(
							jsonb_set(COALESCE(data, '{}'), '{decorate_id}', to_jsonb($10::int)),
							'{setting_flag}', to_jsonb($11::int)
						),
						'{char_option}', to_jsonb($12::text)
					),
					'{stats}', to_jsonb($13::text)
				),
				updated_at = NOW()
			WHERE char_id = $14`,
			level, exp, cash, golden, silver,
			thew, avatarID, vipLevel, elo,
			decorateID, settingFlag, charOption, string(statsBytes),
			charID,
		)
	} else {
		_, _ = tx.ExecContext(ctx, `
			UPDATE characters SET
				level = $1, exp = $2, cash = $3, golden = $4, silver = $5,
				thew = $6, avatar_id = $7, vip_level = $8, elo = $9,
				data = jsonb_set(
					jsonb_set(
						jsonb_set(COALESCE(data, '{}'), '{decorate_id}', to_jsonb($10::int)),
						'{setting_flag}', to_jsonb($11::int)
					),
					'{char_option}', to_jsonb($12::text)
				),
				updated_at = NOW()
			WHERE char_id = $13`,
			level, exp, cash, golden, silver,
			thew, avatarID, vipLevel, elo,
			decorateID, settingFlag, charOption,
			charID,
		)
	}

	if len(tanks) > 0 {
		uuids := make([]string, len(tanks))
		lvls := make([]int32, len(tanks))
		exps := make([]int64, len(tanks))
		stLvls := make([]int32, len(tanks))
		stCnts := make([]int32, len(tanks))
		extFlags := make([]int64, len(tanks))
		extIDs := make([]int64, len(tanks))
		haloIDs := make([]int64, len(tanks))
		wars := make([]int32, len(tanks))
		weekWars := make([]int32, len(tanks))
		profs := make([]int32, len(tanks))
		gains := make([]int32, len(tanks))
		talUUIDs := make([]string, len(tanks))
		for i, t := range tanks {
			uuids[i] = t.TankUuid
			lvls[i] = int32(t.TankLevel)
			exps[i] = int64(t.TankExp)
			stLvls[i] = int32(t.StthLevel)
			stCnts[i] = int32(t.StthCount)
			extFlags[i] = int64(t.ExtFlag)
			extIDs[i] = int64(t.ExternalID)
			haloIDs[i] = int64(t.HaloID)
			wars[i] = int32(t.WarCount)
			weekWars[i] = int32(t.WeekWarCount)
			profs[i] = int32(t.ProficiencyVal)
			gains[i] = t.BattleGains
			talUUIDs[i] = t.TalPageUuid
		}
		_, _ = tx.ExecContext(ctx, `
			UPDATE character_tanks AS ct SET
				tank_level = v.tank_level,
				tank_exp = v.tank_exp,
				stth_level = v.stth_level,
				stth_count = v.stth_count,
				ext_flag = v.ext_flag,
				external_id = v.external_id,
				halo_id = v.halo_id,
				war_count = v.war_count,
				week_war_count = v.week_war_count,
				proficiency_val = v.proficiency_val,
				battle_gains = v.battle_gains,
				tal_page_uuid = v.tal_page_uuid,
				updated_at = NOW()
			FROM UNNEST(
				$1::text[], $2::int[], $3::bigint[], $4::int[], $5::int[],
				$6::bigint[], $7::bigint[], $8::bigint[], $9::int[], $10::int[],
				$11::int[], $12::int[], $13::text[]
			) AS v(
				tank_uuid, tank_level, tank_exp, stth_level, stth_count,
				ext_flag, external_id, halo_id, war_count, week_war_count,
				proficiency_val, battle_gains, tal_page_uuid
			)
			WHERE ct.tank_uuid = v.tank_uuid`,
			pq.Array(uuids), pq.Array(lvls), pq.Array(exps), pq.Array(stLvls), pq.Array(stCnts),
			pq.Array(extFlags), pq.Array(extIDs), pq.Array(haloIDs), pq.Array(wars), pq.Array(weekWars),
			pq.Array(profs), pq.Array(gains), pq.Array(talUUIDs),
		)
	}

	if len(items) > 0 {
		uuids := make([]string, len(items))
		slots := make([]int32, len(items))
		counts := make([]int32, len(items))
		extFlags := make([]int64, len(items))
		for i, it := range items {
			uuids[i] = it.ItemUuid
			slots[i] = int32(it.SlotNo)
			counts[i] = it.Count
			extFlags[i] = int64(it.ExtFlag)
		}
		_, _ = tx.ExecContext(ctx, `
			UPDATE character_items AS ci SET
				slot_no = v.slot_no,
				count = v.count,
				ext_flag = v.ext_flag,
				updated_at = NOW()
			FROM UNNEST($1::text[], $2::int[], $3::int[], $4::bigint[])
			AS v(item_uuid, slot_no, count, ext_flag)
			WHERE ci.item_uuid = v.item_uuid`,
			pq.Array(uuids), pq.Array(slots), pq.Array(counts), pq.Array(extFlags),
		)
	}

	if err := tx.Commit(); err != nil {
		log.Printf("[db] SaveCharacter(%d) commit error: %v", charID, err)
	}
}

// SaveAll persists all touched/active in-memory characters to PostgreSQL in parallel (used before server shutdown).
func (s *Store) SaveAll() {
	if s.db == nil {
		return
	}
	s.mu.RLock()
	var ids []uint32
	if len(s.dirtyChars) > 0 {
		ids = make([]uint32, 0, len(s.dirtyChars))
		for cid := range s.dirtyChars {
			if s.characters[cid] != nil {
				ids = append(ids, cid)
			}
		}
	}
	s.mu.RUnlock()
	if len(ids) == 0 {
		log.Println("[db] No active characters to save on shutdown.")
		return
	}

	const workers = 8
	ch := make(chan uint32, len(ids))
	for _, cid := range ids {
		ch <- cid
	}
	close(ch)

	var wg sync.WaitGroup
	n := workers
	if len(ids) < n {
		n = len(ids)
	}
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			for cid := range ch {
				s.SaveCharacter(cid)
			}
		}()
	}
	wg.Wait()
	log.Printf("[db] Saved %d active characters to PostgreSQL.", len(ids))
}

// CleanExpiredSessions removes expired login sessions to prevent memory growth under high load.
func (s *Store) CleanExpiredSessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	removed := 0
	for k, sess := range s.sessions {
		if now.After(sess.ExpiresAt) {
			delete(s.sessions, k)
			removed++
		}
	}
	return removed
}

// AddGoldDoubleUse adds charges of the +150% PvP Gold card (2320004) and persists to DB.
func (s *Store) AddGoldDoubleUse(charID uint32, uses int32) int32 {
	if uses <= 0 {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0
	}
	if c.Stats == nil {
		c.Stats = newCharacterStats()
	}
	c.Stats.GoldDoubleUse += uses
	if s.db != nil {
		if statsBytes, err := json.Marshal(c.Stats); err == nil {
			_, _ = s.db.Exec(
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{stats}', to_jsonb($1::text)) WHERE char_id = $2`,
				string(statsBytes), charID,
			)
		}
	}
	return c.Stats.GoldDoubleUse
}

// ConsumeGoldDoubleOnWin consumes 1 charge of the +150% Gold card if active.
func (s *Store) ConsumeGoldDoubleOnWin(charID uint32) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || c.Stats == nil || c.Stats.GoldDoubleUse <= 0 {
		return false
	}
	c.Stats.GoldDoubleUse--
	if s.db != nil {
		if statsBytes, err := json.Marshal(c.Stats); err == nil {
			_, _ = s.db.Exec(
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{stats}', to_jsonb($1::text)) WHERE char_id = $2`,
				string(statsBytes), charID,
			)
		}
	}
	return true
}

// Close closes DB connection.
func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// GetDB returns the underlying *sql.DB (may be nil for in-memory store).
func (s *Store) GetDB() *sql.DB {
	return s.db
}

// ChangeBattleTank sets active battle tank (ext_flag = 2) and clears it from all other tanks.
func (s *Store) ChangeBattleTank(charID uint32, tankUUID string) (oldTank *PlayerTank, newTank *PlayerTank, err error) {
	return s.changeBattleTank(charID, fmt.Sprintf("tank %s not found", tankUUID), func(t *PlayerTank) bool {
		return t.TankUuid == tankUUID
	})
}

// ChangeBattleTankByID sets active battle tank (ext_flag = 2) by template TankID and clears it from all other tanks.
// Prefers owned garage tanks (ContType == 0) when multiple entries share the same TankID.
func (s *Store) ChangeBattleTankByID(charID uint32, tankID uint32) (oldTank *PlayerTank, newTank *PlayerTank, err error) {
	return s.changeBattleTank(
		charID,
		fmt.Sprintf("tank %d not found", tankID),
		func(t *PlayerTank) bool { return t.TankID == tankID && t.ContType == 0 },
		func(t *PlayerTank) bool { return t.TankID == tankID },
	)
}

func (s *Store) changeBattleTank(charID uint32, notFoundMsg string, matchers ...func(*PlayerTank) bool) (oldTank *PlayerTank, newTank *PlayerTank, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, nil, fmt.Errorf("character %d not found", charID)
	}

	var foundNew *PlayerTank
	for _, match := range matchers {
		for i := range c.Tanks {
			if match(&c.Tanks[i]) {
				foundNew = &c.Tanks[i]
				break
			}
		}
		if foundNew != nil {
			break
		}
	}
	if foundNew == nil {
		return nil, nil, fmt.Errorf("%s", notFoundMsg)
	}

	for i := range c.Tanks {
		if &c.Tanks[i] != foundNew && (c.Tanks[i].ExtFlag&2) != 0 {
			c.Tanks[i].ExtFlag &= ^uint32(2)
			copied := c.Tanks[i]
			oldTank = &copied
		}
	}

	foundNew.ExtFlag |= 2
	copiedNew := *foundNew
	newTank = &copiedNew

	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.db.ExecContext(ctx, `UPDATE character_tanks SET ext_flag = ext_flag & ~2, updated_at = NOW() WHERE char_id = $1 AND (ext_flag & 2) != 0`, charID)
		s.db.ExecContext(ctx, `UPDATE character_tanks SET ext_flag = ext_flag | 2, updated_at = NOW() WHERE char_id = $1 AND tank_uuid = $2`, charID, foundNew.TankUuid)
	}

	return oldTank, newTank, nil
}

type ShopOfferInfo struct {
	IsTank        bool
	ItemID        uint32
	ContainerType uint8
	BuyType       int32
	MaxCount      int32
	Prices        [3]int32
}

// DeductCurrency deducts cash, gift (Xu Khóa), or silver (Bạc) from charID.
func (s *Store) DeductCurrency(charID uint32, currName string, amount int32) error {
	if amount <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return fmt.Errorf("không tìm thấy nhân vật")
	}
	switch currName {
	case "cash":
		if c.Cash < amount {
			return fmt.Errorf("không đủ Vàng")
		}
		c.Cash -= amount
	case "gift":
		if c.Golden < amount {
			return fmt.Errorf("không đủ Xu Khóa")
		}
		c.Golden -= amount
	default:
		if c.Silver < amount {
			return fmt.Errorf("không đủ Bạc")
		}
		c.Silver -= amount
	}
	if s.db != nil {
		_, _ = s.db.Exec("UPDATE characters SET cash = $1, golden = $2, silver = $3, updated_at = NOW() WHERE char_id = $4",
			c.Cash, c.Golden, c.Silver, c.CharID)
	}
	return nil
}

// BuyGoods processes purchases from the shop, deducts coins, and adds tanks or items.
func (s *Store) BuyGoods(charID uint32, goodsID uint32, coinType uint32, price int32, count int32, offer *ShopOfferInfo) (*Character, *PlayerTank, *PlayerItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, nil, nil, fmt.Errorf("character %d not found", charID)
	}

	if count <= 0 {
		count = 1
	}
	totalCost := price * count

	// 1. Kiểm tra và trừ tiền (CoinType: 1: Xu, 2: Bạc, 3: Xu Khóa)
	// Quy tắc: Nếu dùng Xu Khóa (3) → ưu tiên trừ Xu Khóa trước, thiếu trừ tiếp Xu.
	//          Nếu dùng Xu (1) → ưu tiên trừ Xu Khóa trước, thiếu trừ tiếp Xu.
	//          Bạc (2) trừ riêng, không phối hợp.
	switch coinType {
	case 1, 3:
		// Xu và Xu Khóa có thể hoán đổi — ưu tiên trừ Xu Khóa trước
		combined := c.Golden + c.Cash
		if combined < totalCost {
			return nil, nil, nil, fmt.Errorf("không đủ Xu/Xu Khóa (cần %d, có %d Xu Khóa + %d Xu)", totalCost, c.Golden, c.Cash)
		}
		// Trừ Xu Khóa trước
		fromGolden := totalCost
		if fromGolden > c.Golden {
			fromGolden = c.Golden
		}
		fromCash := totalCost - fromGolden
		c.Golden -= fromGolden
		c.Cash -= fromCash
		log.Printf("[shop] 💰 Trừ %d Xu Khóa + %d Xu (tổng %d) cho goods %d", fromGolden, fromCash, totalCost, goodsID)
	case 2:
		if c.Silver < totalCost {
			return nil, nil, nil, fmt.Errorf("không đủ Bạc (cần %d, có %d)", totalCost, c.Silver)
		}
		c.Silver -= totalCost
		log.Printf("[shop] 💰 Trừ %d Bạc cho goods %d", totalCost, goodsID)
	default:
		// Fallback: thử Xu Khóa + Xu trước, rồi Bạc
		combined := c.Golden + c.Cash
		if combined >= totalCost {
			fromGolden := totalCost
			if fromGolden > c.Golden {
				fromGolden = c.Golden
			}
			fromCash := totalCost - fromGolden
			c.Golden -= fromGolden
			c.Cash -= fromCash
		} else if c.Silver >= totalCost {
			c.Silver -= totalCost
		} else {
			return nil, nil, nil, fmt.Errorf("không đủ tiền (cần %d)", totalCost)
		}
	}

	var addedTank *PlayerTank
	var addedItem *PlayerItem
	nowSec := uint32(time.Now().Unix())

	isTank := false
	if offer != nil && offer.IsTank {
		isTank = true
	} else if goodsID >= 902000000 && goodsID <= 902002000 {
		isTank = true
	}

	if isTank {
		tankID := uint32(0)
		if offer != nil && offer.ItemID > 0 {
			tankID = offer.ItemID
		} else {
			tankID = 10000019
		}

		// Kiểm tra nếu đã có tank này
		for _, t := range c.Tanks {
			if t.TankID == tankID {
				return nil, nil, nil, fmt.Errorf("bạn đã sở hữu xe tank này")
			}
		}

		newTank := PlayerTank{
			TankUuid:  generateUUID(),
			TankID:    tankID,
			TankLevel: 1,
			ExtFlag:   0,
			OwnTime:   nowSec,
		}
		c.Tanks = append(c.Tanks, newTank)
		addedTank = &newTank

		if s.db != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			s.db.ExecContext(ctx, `
				INSERT INTO character_tanks (
					tank_uuid, char_id, tank_id, tank_level, tank_exp, stth_level, stth_count,
					ext_flag, external_id, halo_id, war_count, week_war_count, cont_type, exist_time,
					proficiency_val, battle_gains, tal_page_uuid, created_at, updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, NOW(), NOW())
			`, newTank.TankUuid, c.CharID, newTank.TankID, newTank.TankLevel, newTank.TankExp, newTank.StthLevel, newTank.StthCount,
				newTank.ExtFlag, newTank.ExternalID, newTank.HaloID, newTank.WarCount, newTank.WeekWarCount, newTank.ContType, newTank.ExistTime,
				newTank.ProficiencyVal, newTank.BattleGains, newTank.TalPageUuid)
		}
	} else {
		itemID := uint32(0)
		contType := uint8(2)
		if offer != nil && offer.ItemID > 0 {
			itemID = offer.ItemID
			if offer.ContainerType > 0 {
				contType = offer.ContainerType
			}
		}

		isTimedCosmetic := contType == 4 || contType == 7
		days := uint32(30)
		if isTimedCosmetic && offer != nil {
			if offer.Prices[1] > 0 && price == offer.Prices[1] {
				days = 90
			} else if offer.Prices[2] > 0 && price == offer.Prices[2] {
				days = 365
			}
		}

		const timeStart = uint32(4)
		// Gia hạn thời trang (BuyType=7) hoặc trang trí (BuyType=14)
		if isTimedCosmetic && offer != nil && (offer.BuyType == 7 || offer.BuyType == 14) {
			for i := range c.Items {
				if c.Items[i].ContType == contType && c.Items[i].TemplateID == itemID {
					if (c.Items[i].ExtFlag & timeStart) != 0 {
						base := nowSec
						if c.Items[i].LifeTime > base {
							base = c.Items[i].LifeTime
						}
						c.Items[i].LifeTime = base + days*86400
					} else {
						c.Items[i].LifeTime += days
					}
					if s.db != nil {
						ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						defer cancel()
						s.db.ExecContext(ctx, "UPDATE character_items SET life_time = $1, updated_at = NOW() WHERE item_uuid = $2",
							c.Items[i].LifeTime, c.Items[i].ItemUuid)
					}
					copyItem := c.Items[i]
					addedItem = &copyItem
					break
				}
			}
		}

		if addedItem == nil {
			rem := count
			// Tự động cộng vào stack nếu là VP (2) hoặc Nguyên liệu (3) có thể xếp chồng
			if (contType == 2 || contType == 3) && (offer == nil || offer.MaxCount != 1) {
				maxStack := int32(9999)
				if offer != nil && offer.MaxCount > 1 {
					maxStack = offer.MaxCount
				}
				for i := range c.Items {
					if rem <= 0 {
						break
					}
					if c.Items[i].ContType == contType && c.Items[i].TemplateID == itemID && c.Items[i].LifeTime == 0 && c.Items[i].Count < maxStack {
						add := rem
						if c.Items[i].Count+add > maxStack {
							add = maxStack - c.Items[i].Count
						}
						c.Items[i].Count += add
						rem -= add
						if s.db != nil {
							ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
							defer cancel()
							s.db.ExecContext(ctx, "UPDATE character_items SET count = $1, updated_at = NOW() WHERE item_uuid = $2",
								c.Items[i].Count, c.Items[i].ItemUuid)
						}
						copyItem := c.Items[i]
						addedItem = &copyItem
					}
				}
			}

			for rem > 0 {
				add := rem
				maxStack := int32(9999)
				if offer != nil && offer.MaxCount > 0 {
					maxStack = offer.MaxCount
				}
				if add > maxStack {
					add = maxStack
				}
				rem -= add

				usedSlots := make(map[int16]bool)
				for _, it := range c.Items {
					if it.ContType == contType {
						usedSlots[it.SlotNo] = true
					}
				}
				slotNo := int16(0)
				for s := int16(0); s < 200; s++ {
					if !usedSlots[s] {
						slotNo = s
						break
					}
				}

				var lifeTime uint32
				if isTimedCosmetic {
					lifeTime = days
				}
				newItem := PlayerItem{
					ItemUuid:   generateUUID(),
					ContType:   contType,
					SlotNo:     slotNo,
					TemplateID: itemID,
					Count:      add,
					Level:      1,
					Rank:       1,
					LifeTime:   lifeTime,
					CreateTime: nowSec,
				}
				c.Items = append(c.Items, newItem)
				addedItem = &newItem

				if s.db != nil {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					s.db.ExecContext(ctx, `
						INSERT INTO character_items (
							item_uuid, char_id, cont_type, slot_no, template_id, count, level, up_level,
							exp, rank, ext_flag, life_time, create_time, created_at, updated_at
						) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW(), NOW())
					`, newItem.ItemUuid, c.CharID, newItem.ContType, newItem.SlotNo, newItem.TemplateID, newItem.Count, newItem.Level, newItem.UpLevel,
						newItem.Exp, newItem.Rank, newItem.ExtFlag, newItem.LifeTime, newItem.CreateTime)
				}
			}
		}
	}

	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.db.ExecContext(ctx, `
			UPDATE characters 
			SET cash = $1, golden = $2, silver = $3, updated_at = NOW() 
			WHERE char_id = $4
		`, c.Cash, c.Golden, c.Silver, c.CharID)
	}

	return c, addedTank, addedItem, nil
}

// DefaultCharOption is the default key binding JSON sent on first login.
const DefaultCharOption = `{"skillSlot":[10,1,2,4],"keyBoardSet":[]}`

// GetCharOption returns the char option JSON (key bindings), falling back to default.
func (s *Store) GetCharOption(charID uint32) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil || c.CharOption == "" {
		return DefaultCharOption
	}
	return c.CharOption
}

// SetCharOption saves key binding / smartcast options for a character.
func (s *Store) SetCharOption(charID uint32, optionJSON string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return
	}
	c.CharOption = optionJSON
	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := s.db.ExecContext(ctx, `
			UPDATE characters 
			SET data = jsonb_set(COALESCE(data, '{}'::jsonb), '{char_option}', to_jsonb($1::text)), updated_at = NOW()
			WHERE char_id = $2
		`, optionJSON, charID); err != nil {
			log.Printf("[db] ⚠️ SetCharOption failed for char %d: %v", charID, err)
		}
	}
}

// GetSettingFlag returns the setting flags for a character.
func (s *Store) GetSettingFlag(charID uint32) uint32 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return 0
	}
	return c.SettingFlag
}

// SetSettingFlag saves setting flags for a character.
func (s *Store) SetSettingFlag(charID uint32, flags uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return
	}
	c.SettingFlag = flags
	if s.db != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			flagStr, _ := json.Marshal(flags)
			s.db.ExecContext(ctx, `
				UPDATE characters 
				SET data = jsonb_set(COALESCE(data, '{}'::jsonb), '{setting_flag}', $1::jsonb), updated_at = NOW()
				WHERE char_id = $2
			`, string(flagStr), charID)
		}()
	}
}

const protectPwdDeleteDelaySec uint32 = 7 * 86400

func (s *Store) saveProtectPwdToDB(charID uint32, hash string, ticket uint32) {
	if s.db == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hashJSON, _ := json.Marshal(hash)
		ticketJSON, _ := json.Marshal(ticket)
		s.db.ExecContext(ctx, `
			UPDATE characters
			SET data = jsonb_set(
				jsonb_set(COALESCE(data, '{}'::jsonb), '{protect_pwd_hash}', $1::jsonb),
				'{del_pwd_ticket}', $2::jsonb
			), updated_at = NOW()
			WHERE char_id = $3
		`, string(hashJSON), string(ticketJSON), charID)
	}()
}

// GetProtectPwdInfo returns (hasPwd 0/1, delPwdTicket). Auto-clears expired deletion tickets.
func (s *Store) GetProtectPwdInfo(charID uint32) (uint8, uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || c.ProtectPwdHash == "" {
		return 0, 0
	}
	now := uint32(time.Now().Unix())
	if c.DelPwdTicket > 0 && now >= c.DelPwdTicket {
		c.ProtectPwdHash = ""
		c.DelPwdTicket = 0
		s.saveProtectPwdToDB(charID, "", 0)
		return 0, 0
	}
	return 1, c.DelPwdTicket
}

// SetProtectPwd sets a secondary password if none is currently set.
func (s *Store) SetProtectPwd(charID uint32, pwd string) bool {
	if len(pwd) < 6 {
		return false
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || c.ProtectPwdHash != "" {
		return false
	}
	c.ProtectPwdHash = string(hash)
	c.DelPwdTicket = 0
	s.saveProtectPwdToDB(charID, c.ProtectPwdHash, 0)
	return true
}

// VerifyProtectPwd checks whether pwd matches the character's secondary password.
func (s *Store) VerifyProtectPwd(charID uint32, pwd string) bool {
	s.mu.RLock()
	c := s.characters[charID]
	var hash string
	if c != nil {
		hash = c.ProtectPwdHash
	}
	s.mu.RUnlock()
	if hash == "" || pwd == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pwd)) == nil
}

// ChangeProtectPwd verifies oldPwd and updates to newPwd.
func (s *Store) ChangeProtectPwd(charID uint32, oldPwd, newPwd string) bool {
	if len(newPwd) < 6 || oldPwd == newPwd {
		return false
	}
	if !s.VerifyProtectPwd(charID, oldPwd) {
		return false
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPwd), bcrypt.DefaultCost)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return false
	}
	c.ProtectPwdHash = string(hash)
	c.DelPwdTicket = 0
	s.saveProtectPwdToDB(charID, c.ProtectPwdHash, 0)
	return true
}

// RequestDeleteProtectPwd schedules deletion of the secondary password in 7 days.
func (s *Store) RequestDeleteProtectPwd(charID uint32) (uint32, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || c.ProtectPwdHash == "" {
		return 0, false
	}
	ticket := uint32(time.Now().Unix()) + protectPwdDeleteDelaySec
	c.DelPwdTicket = ticket
	s.saveProtectPwdToDB(charID, c.ProtectPwdHash, ticket)
	return ticket, true
}

// CancelDeleteProtectPwd cancels a pending deletion request.
func (s *Store) CancelDeleteProtectPwd(charID uint32) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || c.ProtectPwdHash == "" {
		return false
	}
	c.DelPwdTicket = 0
	s.saveProtectPwdToDB(charID, c.ProtectPwdHash, 0)
	return true
}

// IsMuted reports whether a character currently has an active chat ban.
func (s *Store) IsMuted(charID uint32) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	return c != nil && c.MutedUntil > time.Now().Unix()
}

// ApplyGMCommand parses and executes a GM moderation command (`banchat`/`banaccount`).
func (s *Store) ApplyGMCommand(gmCharID uint32, cmd string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gm := s.characters[gmCharID]
	if gm == nil || gm.GmLevel == 0 {
		return "Bạn không có quyền GM.", false
	}
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return "Lệnh GM trống.", false
	}
	action := strings.ToLower(parts[0])
	var targetName string
	var days int
	for i := 1; i+1 < len(parts); i += 2 {
		switch parts[i] {
		case "-n":
			targetName = parts[i+1]
		case "-t":
			days, _ = strconv.Atoi(parts[i+1])
		}
	}
	if targetName == "" || days <= 0 {
		return "Cú pháp lệnh GM không hợp lệ.", false
	}
	var target *Character
	for _, ch := range s.characters {
		if ch != nil && ch.Name == targetName {
			target = ch
			break
		}
	}
	if target == nil {
		return fmt.Sprintf("Không tìm thấy người chơi %s.", targetName), false
	}
	switch action {
	case "banchat":
		until := time.Now().Add(time.Duration(days) * 24 * time.Hour).Unix()
		target.MutedUntil = until
		if s.db != nil {
			cid := target.CharID
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				val, _ := json.Marshal(until)
				s.db.ExecContext(ctx, `
					UPDATE characters
					SET data = jsonb_set(COALESCE(data, '{}'::jsonb), '{muted_until}', $1::jsonb), updated_at = NOW()
					WHERE char_id = $2
				`, string(val), cid)
			}()
		}
		return fmt.Sprintf("Đã cấm chat %s trong %d ngày.", targetName, days), true
	case "banaccount":
		for _, u := range s.users {
			if u != nil && u.UserID == target.UserID {
				u.Status = 1
				if s.db != nil {
					uid := u.UserID
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						defer cancel()
						s.db.ExecContext(ctx, `UPDATE users SET status = 1 WHERE user_id = $1`, uid)
					}()
				}
				break
			}
		}
		return fmt.Sprintf("Đã khóa tài khoản %s (%d ngày).", targetName, days), true
	default:
		return "Lệnh GM không được hỗ trợ.", false
	}
}

// HelperOp performs level-up (op=1), strengthen (op=2), or rank-up (op=3) on a Pet in cont=5.
func (s *Store) HelperOp(charID uint32, slot int16, op int, matSlots []int16) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return false
	}
	var pet *PlayerItem
	for i := range c.Items {
		if c.Items[i].ContType == 5 && c.Items[i].SlotNo == slot {
			pet = &c.Items[i]
			break
		}
	}
	if pet == nil {
		return false
	}
	for _, ms := range matSlots {
		if ms >= 0 {
			for i := range c.Items {
				if c.Items[i].ContType == 3 && c.Items[i].SlotNo == ms && c.Items[i].Count > 0 {
					c.Items[i].Count--
					it := c.Items[i]
					if it.Count <= 0 {
						c.Items = append(c.Items[:i], c.Items[i+1:]...)
						if s.db != nil {
							_, _ = s.db.Exec(`DELETE FROM character_items WHERE item_uuid = $1`, it.ItemUuid)
						}
					} else if s.db != nil {
						_, _ = s.db.Exec(`UPDATE character_items SET count = $1 WHERE item_uuid = $2`, it.Count, it.ItemUuid)
					}
					break
				}
			}
		}
	}
	switch op {
	case 1: // Level up
		pet.Exp += 1000
		for pet.Exp >= 1000 && pet.Level < 90 {
			pet.Exp -= 1000
			pet.Level++
		}
	case 2: // Strengthen
		pet.UpLevel++
	case 3: // Rank up
		pet.Rank++
	}
	if s.db != nil {
		_, _ = s.db.Exec(`UPDATE character_items SET level=$1, up_level=$2, exp=$3, rank=$4, up_cost=$5, rank_cost=$6 WHERE item_uuid=$7`,
			pet.Level, pet.UpLevel, pet.Exp, pet.Rank, pet.UpCost, pet.RankCost, pet.ItemUuid)
	}
	return true
}

// HelperUpgrade performs strengthen (op=2) or star-up (op=3) using helper.json cost rules,
// base luck + nano bonus, and 10-step completion bar (UpCost/RankCost).
func (s *Store) HelperUpgrade(charID uint32, slot int16, op int, matSlots []int16, catalog *ItemCatalog) bool {
	if op != 2 && op != 3 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return false
	}
	var pet *PlayerItem
	for i := range c.Items {
		if c.Items[i].ContType == 5 && c.Items[i].SlotNo == slot {
			pet = &c.Items[i]
			break
		}
	}
	if pet == nil {
		return false
	}
	if catalog != nil {
		if lim, ok := catalog.HelperLimits[pet.TemplateID]; ok {
			if (op == 2 && lim.UpMax > 0 && pet.UpLevel >= lim.UpMax) || (op == 3 && lim.RankMax > 0 && pet.Rank >= lim.RankMax) {
				return false
			}
		}
	}

	targetLv := int(pet.UpLevel) + 1
	if op == 3 {
		targetLv = int(pet.Rank) + 1
	}
	costKind := 1
	if op == 3 {
		costKind = 2
	}

	var rule HelperCostRule
	var hasRule bool
	if catalog != nil && catalog.HelperCosts[costKind] != nil {
		rule, hasRule = catalog.HelperCosts[costKind][targetLv]
	}

	if hasRule {
		if c.Silver < rule.GoldenCost {
			return false
		}
		if rule.MatItemID > 0 && rule.MatCount > 0 {
			have := int32(0)
			for i := range c.Items {
				if c.Items[i].ContType == 3 && c.Items[i].TemplateID == rule.MatItemID && c.Items[i].Count > 0 {
					have += c.Items[i].Count
				}
			}
			if have < rule.MatCount {
				return false
			}
		}

		// Calculate optional nano chip bonus for star-up (op=3)
		var nanoBonus int64
		var validNanoSlots []int16
		if op == 3 && catalog != nil {
			needTier := int(pet.Rank) / 2
			matched := 0
			seenSlot := make(map[int16]bool)
			for _, ms := range matSlots {
				if ms < 0 || seenSlot[ms] {
					continue
				}
				seenSlot[ms] = true
				for i := range c.Items {
					if c.Items[i].ContType == 3 && c.Items[i].SlotNo == ms && c.Items[i].Count > 0 {
						if matRule, ok := catalog.HelperMats[c.Items[i].TemplateID]; ok && matRule.Kind == 39 {
							validNanoSlots = append(validNanoSlots, ms)
							if matRule.Tier >= needTier {
								nanoBonus += matRule.Gain
								matched++
							} else {
								shift := uint(needTier - matRule.Tier)
								nanoBonus += matRule.Gain >> shift
							}
						}
						break
					}
				}
			}
			if matched == 2 {
				nanoBonus += 2000000
			} else if matched >= 3 {
				nanoBonus += 6000000
			}
		}

		// Deduct silver (client "Bạc" = m_iGolden = server c.Silver)
		c.Silver -= rule.GoldenCost
		if s.db != nil {
			_, _ = s.db.Exec(`UPDATE characters SET silver = $1 WHERE char_id = $2`, c.Silver, charID)
		}

		// Deduct required main material
		if rule.MatItemID > 0 && rule.MatCount > 0 {
			rem := rule.MatCount
			for i := 0; i < len(c.Items) && rem > 0; {
				if c.Items[i].ContType == 3 && c.Items[i].TemplateID == rule.MatItemID && c.Items[i].Count > 0 {
					take := rem
					if c.Items[i].Count < take {
						take = c.Items[i].Count
					}
					c.Items[i].Count -= take
					rem -= take
					it := c.Items[i]
					if it.Count <= 0 {
						c.Items = append(c.Items[:i], c.Items[i+1:]...)
						if s.db != nil {
							_, _ = s.db.Exec(`DELETE FROM character_items WHERE item_uuid = $1`, it.ItemUuid)
						}
						continue
					} else if s.db != nil {
						_, _ = s.db.Exec(`UPDATE character_items SET count = $1 WHERE item_uuid = $2`, it.Count, it.ItemUuid)
					}
				}
				i++
			}
		}

		// Deduct used nano chips
		for _, ms := range validNanoSlots {
			for i := range c.Items {
				if c.Items[i].ContType == 3 && c.Items[i].SlotNo == ms && c.Items[i].Count > 0 {
					c.Items[i].Count--
					it := c.Items[i]
					if it.Count <= 0 {
						c.Items = append(c.Items[:i], c.Items[i+1:]...)
						if s.db != nil {
							_, _ = s.db.Exec(`DELETE FROM character_items WHERE item_uuid = $1`, it.ItemUuid)
						}
					} else if s.db != nil {
						_, _ = s.db.Exec(`UPDATE character_items SET count = $1 WHERE item_uuid = $2`, it.Count, it.ItemUuid)
					}
					break
				}
			}
		}

		const maxRate int64 = 10000000
		totalRate := rule.BaseRate + nanoBonus
		if totalRate > maxRate {
			totalRate = maxRate
		}
		if totalRate < 0 {
			totalRate = 0
		}

		roll := int64(0)
		if totalRate < maxRate {
			n, err := rand.Int(rand.Reader, big.NewInt(maxRate))
			if err == nil {
				roll = n.Int64()
			}
		}

		// Ensure at most 10 failed attempts fill the completion bar to 100%
		failGain := rule.PerFailGain
		tenStep := (rule.MaxCostTop + 9) / 10
		if failGain < tenStep {
			failGain = tenStep
		}
		if failGain <= 0 {
			failGain = 1
		}

		succeeded := totalRate >= maxRate || roll < totalRate
		if succeeded {
			if op == 2 {
				pet.UpLevel++
				pet.UpCost = 0
			} else {
				pet.Rank++
				pet.RankCost = 0
			}
		} else {
			if op == 2 {
				pet.UpCost += failGain
				if rule.MaxCostTop > 0 && pet.UpCost >= rule.MaxCostTop {
					pet.UpLevel++
					pet.UpCost = 0
				}
			} else {
				pet.RankCost += failGain
				if rule.MaxCostTop > 0 && pet.RankCost >= rule.MaxCostTop {
					pet.Rank++
					pet.RankCost = 0
				}
			}
		}
	} else {
		if op == 2 {
			pet.UpLevel++
			pet.UpCost = 0
		} else {
			pet.Rank++
			pet.RankCost = 0
		}
	}

	if s.db != nil {
		_, _ = s.db.Exec(`UPDATE character_items SET level=$1, up_level=$2, exp=$3, rank=$4, up_cost=$5, rank_cost=$6 WHERE item_uuid=$7`,
			pet.Level, pet.UpLevel, pet.Exp, pet.Rank, pet.UpCost, pet.RankCost, pet.ItemUuid)
	}
	return true
}

// TransferHelperSlots transfers level, up_level, exp, and rank from slotA to slotB in cont=5.
func (s *Store) TransferHelperSlots(charID uint32, slotA, slotB int16) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || slotA == slotB {
		return false
	}
	var a, b *PlayerItem
	for i := range c.Items {
		if c.Items[i].ContType == 5 {
			if c.Items[i].SlotNo == slotA {
				a = &c.Items[i]
			} else if c.Items[i].SlotNo == slotB {
				b = &c.Items[i]
			}
		}
	}
	if a == nil || b == nil {
		return false
	}
	b.Level, a.Level = a.Level, 1
	b.UpLevel, a.UpLevel = a.UpLevel, 0
	b.Exp, a.Exp = a.Exp, 0
	b.Rank, a.Rank = a.Rank, 0
	b.UpCost, a.UpCost = a.UpCost, 0
	b.RankCost, a.RankCost = a.RankCost, 0
	if s.db != nil {
		_, _ = s.db.Exec(`UPDATE character_items SET level=$1, up_level=$2, exp=$3, rank=$4, up_cost=$5, rank_cost=$6 WHERE item_uuid=$7`, a.Level, a.UpLevel, a.Exp, a.Rank, a.UpCost, a.RankCost, a.ItemUuid)
		_, _ = s.db.Exec(`UPDATE character_items SET level=$1, up_level=$2, exp=$3, rank=$4, up_cost=$5, rank_cost=$6 WHERE item_uuid=$7`, b.Level, b.UpLevel, b.Exp, b.Rank, b.UpCost, b.RankCost, b.ItemUuid)
	}
	return true
}

// DismantleHelperSlots removes the specified pet slots in cont=5 and returns the dismantled pets.
func (s *Store) DismantleHelperSlots(charID uint32, slots []int16) []PlayerItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return nil
	}
	want := make(map[int16]bool, len(slots))
	for _, sl := range slots {
		want[sl] = true
	}
	var kept []PlayerItem
	var removed []PlayerItem
	for _, it := range c.Items {
		if it.ContType == 5 && want[it.SlotNo] {
			removed = append(removed, it)
			if s.db != nil {
				_, _ = s.db.Exec(`DELETE FROM character_items WHERE item_uuid = $1`, it.ItemUuid)
			}
			continue
		}
		kept = append(kept, it)
	}
	c.Items = kept
	return removed
}

// ChangeTankSkinOrHalo updates ExternalID or HaloID on a tank owned by charID.
func (s *Store) ChangeTankSkinOrHalo(charID uint32, tankUUID string, skinID, haloID *uint32) *PlayerTank {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return nil
	}
	for i := range c.Tanks {
		if c.Tanks[i].TankUuid == tankUUID {
			if skinID != nil {
				c.Tanks[i].ExternalID = *skinID
			}
			if haloID != nil {
				c.Tanks[i].HaloID = *haloID
			}
			if s.db != nil {
				_, _ = s.db.Exec(`UPDATE character_tanks SET external_id=$1, halo_id=$2 WHERE tank_uuid=$3`,
					c.Tanks[i].ExternalID, c.Tanks[i].HaloID, c.Tanks[i].TankUuid)
			}
			t := c.Tanks[i]
			return &t
		}
	}
	return nil
}

// RenameCharacter updates character name if not taken.
func (s *Store) RenameCharacter(charID uint32, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("tên không hợp lệ")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.characters {
		if ch.CharID != charID && strings.EqualFold(ch.Name, newName) {
			return fmt.Errorf("tên đã có người sử dụng")
		}
	}
	c := s.characters[charID]
	if c == nil {
		return fmt.Errorf("không tìm thấy nhân vật")
	}
	c.Name = newName
	if s.db != nil {
		_, _ = s.db.Exec(`UPDATE characters SET name=$1, updated_at=NOW() WHERE char_id=$2`, newName, charID)
	}
	return nil
}

// AddThew adds stamina to a character.
func (s *Store) AddThew(charID uint32, add int32) int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0
	}
	c.Thew += add
	if s.db != nil {
		_, _ = s.db.Exec(`UPDATE characters SET thew=$1, updated_at=NOW() WHERE char_id=$2`, c.Thew, charID)
	}
	return c.Thew
}

var thewBuyCostTable = []int32{30, 30, 60, 60, 100, 100, 150, 150, 150, 200}

const thewBuyAddAmount int32 = 200

// GetThewBuyToday returns today's stamina purchase count (auto-resetting on a new day).
func (s *Store) GetThewBuyToday(charID uint32) int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || c.Stats == nil {
		return 0
	}
	today := time.Now().Format("2006-01-02")
	if c.Stats.ThewBuyDay != today {
		c.Stats.ThewBuy = 0
		c.Stats.ThewBuyDay = today
	}
	return c.Stats.ThewBuy
}

// BuyThew purchases +200 stamina using Silver (Xu Khóa) first and Cash (Xu) for any remainder,
// matching client paypower_atlas.gd COST table and increment rules.
func (s *Store) BuyThew(charID uint32) (int32, int32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0, 0, fmt.Errorf("không tìm thấy nhân vật")
	}
	if c.Stats == nil {
		c.Stats = newCharacterStats()
	}
	today := time.Now().Format("2006-01-02")
	if c.Stats.ThewBuyDay != today {
		c.Stats.ThewBuy = 0
		c.Stats.ThewBuyDay = today
	}
	idx := int(c.Stats.ThewBuy)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(thewBuyCostTable) {
		idx = len(thewBuyCostTable) - 1
	}
	cost := thewBuyCostTable[idx]
	availSilver := c.Silver
	if availSilver < 0 {
		availSilver = 0
	}
	availCash := c.Cash
	if availCash < 0 {
		availCash = 0
	}
	if availSilver+availCash < cost {
		return c.Thew, c.Stats.ThewBuy, fmt.Errorf("không đủ Xu để mua thể lực")
	}
	if availSilver >= cost {
		c.Silver -= cost
	} else {
		rem := cost - availSilver
		c.Silver -= availSilver
		c.Cash -= rem
	}
	c.Thew += thewBuyAddAmount
	c.Stats.ThewBuy++
	if s.db != nil {
		_, _ = s.db.Exec(
			`UPDATE characters SET cash=$1, silver=$2, thew=$3, updated_at=NOW() WHERE char_id=$4`,
			c.Cash, c.Silver, c.Thew, charID,
		)
		if statsBytes, err := json.Marshal(c.Stats); err == nil {
			_, _ = s.db.Exec(
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{stats}', to_jsonb($1::text)) WHERE char_id = $2`,
				string(statsBytes), charID,
			)
		}
	}
	return c.Thew, c.Stats.ThewBuy, nil
}

// AddExpDoubleTime extends the character's 2x EXP expiration timestamp by addSeconds.
func (s *Store) AddExpDoubleTime(charID uint32, addSeconds uint32) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0
	}
	if c.Stats == nil {
		c.Stats = newCharacterStats()
	}
	now := uint32(time.Now().Unix())
	base := c.Stats.ExpDoubleTime
	if base < now {
		base = now
	}
	c.Stats.ExpDoubleTime = base + addSeconds
	if s.db != nil {
		if statsBytes, err := json.Marshal(c.Stats); err == nil {
			_, _ = s.db.Exec(
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{stats}', to_jsonb($1::text)) WHERE char_id = $2`,
				string(statsBytes), charID,
			)
		}
	}
	return c.Stats.ExpDoubleTime
}

var vipExpBonusPctTable = [12]int32{50, 51, 52, 53, 54, 55, 56, 57, 58, 60, 62, 64}

// ApplyBattleExpBonuses applies active 2x EXP card and active VIP EXP% bonus (from events.json)
// to a base match EXP reward.
func (s *Store) ApplyBattleExpBonuses(charID uint32, baseExp int32) int32 {
	if baseExp <= 0 {
		return baseExp
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return baseExp
	}
	now := uint32(time.Now().Unix())
	mult := int32(100)
	if c.Stats != nil && c.Stats.ExpDoubleTime > now {
		mult += 100 // +100% (x2 EXP card)
	}
	var vipTime uint32
	var vipPts uint32
	if c.Stats != nil {
		vipTime = c.Stats.VipTime
		vipPts = c.Stats.VipPoints
	}
	if c.VipTime > vipTime {
		vipTime = c.VipTime
	}
	if c.VipPoints > vipPts {
		vipPts = c.VipPoints
	}
	if vipTime > now {
		lv := 0
		for i, req := range vipThresholds {
			if vipPts >= req {
				lv = i + 1
			}
		}
		if lv == 0 && c.VipLevel > 0 {
			lv = int(c.VipLevel)
		}
		if lv >= 1 {
			if lv > len(vipExpBonusPctTable) {
				lv = len(vipExpBonusPctTable)
			}
			mult += vipExpBonusPctTable[lv-1]
		}
	}
	return baseExp * mult / 100
}

// CanClaimPvpDropToday checks and increments today's PvP item drop counter up to maxPerDay.
func (s *Store) CanClaimPvpDropToday(charID uint32, maxPerDay int32) bool {
	if maxPerDay <= 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return false
	}
	if c.Stats == nil {
		c.Stats = newCharacterStats()
	}
	today := time.Now().Format("2006-01-02")
	if c.Stats.PvpDropDay != today {
		c.Stats.PvpDropDay = today
		c.Stats.PvpDropCount = 0
	}
	if c.Stats.PvpDropCount >= maxPerDay {
		return false
	}
	c.Stats.PvpDropCount++
	if s.db != nil {
		if statsBytes, err := json.Marshal(c.Stats); err == nil {
			_, _ = s.db.Exec(
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{stats}', to_jsonb($1::text)) WHERE char_id = $2`,
				string(statsBytes), charID,
			)
		}
	}
	return true
}

// AddTankExp adds experience to an owned tank and persists it to PostgreSQL.
func (s *Store) AddTankExp(charID uint32, tankID uint32, addExp uint32) uint32 {
	if addExp == 0 || tankID == 0 {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0
	}
	for i := range c.Tanks {
		if c.Tanks[i].TankID == tankID {
			c.Tanks[i].TankExp += addExp
			if s.db != nil {
				_, _ = s.db.Exec(
					`UPDATE character_tanks SET tank_exp = $1, updated_at = NOW() WHERE tank_uuid = $2`,
					c.Tanks[i].TankExp, c.Tanks[i].TankUuid,
				)
			}
			return c.Tanks[i].TankExp
		}
	}
	return 0
}

var luckStageNeed = map[uint32]uint32{
	1000: 20,
	1001: 50,
	1002: 80,
	1003: 120,
	1004: 180,
}

func luckStageRewardFlag(stage, spins uint32) uint32 {
	if need, ok := luckStageNeed[stage]; ok && spins >= need {
		return 1
	}
	return 0
}

// GetLuckStageState returns current roulette milestone stage (1000..1004), spin count, and claimable flag.
func (s *Store) GetLuckStageState(charID uint32) (stage, spins, reward uint32) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil || c.Stats == nil || c.Stats.LuckStage < 1000 || c.Stats.LuckStage > 1004 {
		return 1000, 0, 0
	}
	return c.Stats.LuckStage, c.Stats.LuckSpins, luckStageRewardFlag(c.Stats.LuckStage, c.Stats.LuckSpins)
}

// AddLuckSpins increments the roulette spin counter and persists to DB.
func (s *Store) AddLuckSpins(charID uint32, add uint32) (stage, spins, reward uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 1000, 0, 0
	}
	if c.Stats == nil {
		c.Stats = newCharacterStats()
	}
	if c.Stats.LuckStage < 1000 || c.Stats.LuckStage > 1004 {
		c.Stats.LuckStage = 1000
	}
	c.Stats.LuckSpins += add
	if s.db != nil {
		if statsBytes, err := json.Marshal(c.Stats); err == nil {
			_, _ = s.db.Exec(
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{stats}', to_jsonb($1::text)) WHERE char_id = $2`,
				string(statsBytes), charID,
			)
		}
	}
	return c.Stats.LuckStage, c.Stats.LuckSpins, luckStageRewardFlag(c.Stats.LuckStage, c.Stats.LuckSpins)
}

// ReapLuckStage claims a roulette milestone chest (1000..1004).
// After claiming the final chest (1004), it resets back to stage 1000 with 0 spins so all chests are unclaimed again.
func (s *Store) ReapLuckStage(charID uint32, stageID uint32) (result uint32, nextStage, nextSpins, nextReward uint32, rewards []GrantedReward) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 2, 1000, 0, 0, nil
	}
	if c.Stats == nil {
		c.Stats = newCharacterStats()
	}
	if c.Stats.LuckStage < 1000 || c.Stats.LuckStage > 1004 {
		c.Stats.LuckStage = 1000
	}
	cur := c.Stats.LuckStage
	if stageID < cur {
		return 1, cur, c.Stats.LuckSpins, luckStageRewardFlag(cur, c.Stats.LuckSpins), nil // already claimed
	}
	need, ok := luckStageNeed[stageID]
	if !ok || stageID > cur || c.Stats.LuckSpins < need {
		return 2, cur, c.Stats.LuckSpins, luckStageRewardFlag(cur, c.Stats.LuckSpins), nil // not enough spins
	}

	switch stageID {
	case 1000:
		rewards = []GrantedReward{
			{Kind: "silver", Quantity: 10000},
			{Kind: "cash", Quantity: 10},
			{Kind: "item", ID: 3000051, Quantity: 20},
			{Kind: "item", ID: 3000001, Quantity: 20},
		}
	case 1001:
		rewards = []GrantedReward{
			{Kind: "silver", Quantity: 20000},
			{Kind: "cash", Quantity: 20},
			{Kind: "item", ID: 3700002, Quantity: 20},
		}
	case 1002:
		rewards = []GrantedReward{
			{Kind: "silver", Quantity: 30000},
			{Kind: "cash", Quantity: 30},
			{Kind: "item", ID: 3000052, Quantity: 20},
			{Kind: "item", ID: 3000001, Quantity: 20},
		}
	case 1003:
		rewards = []GrantedReward{
			{Kind: "silver", Quantity: 50000},
			{Kind: "cash", Quantity: 60},
			{Kind: "item", ID: 3700003, Quantity: 20},
		}
	case 1004:
		rewards = []GrantedReward{
			{Kind: "silver", Quantity: 100000},
			{Kind: "cash", Quantity: 80},
			{Kind: "item", ID: 3000053, Quantity: 20},
			{Kind: "item", ID: 3000001, Quantity: 40},
		}
	}

	if stageID >= 1004 {
		// All 5 chests claimed: loop back to the beginning and mark all chests unclaimed
		c.Stats.LuckStage = 1000
		c.Stats.LuckSpins = 0
	} else {
		c.Stats.LuckStage = stageID + 1
	}
	if s.db != nil {
		if statsBytes, err := json.Marshal(c.Stats); err == nil {
			_, _ = s.db.Exec(
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{stats}', to_jsonb($1::text)) WHERE char_id = $2`,
				string(statsBytes), charID,
			)
		}
	}
	return 0, c.Stats.LuckStage, c.Stats.LuckSpins, luckStageRewardFlag(c.Stats.LuckStage, c.Stats.LuckSpins), rewards
}

// SetEquippedHonor updates EquippedHonorID for charID.
func (s *Store) SetEquippedHonor(charID uint32, honorID uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.characters[charID]; c != nil {
		if c.Stats == nil {
			c.Stats = newCharacterStats()
		}
		c.Stats.EquippedHonorID = honorID
	}
}

// GetMilitaryStar returns total military stars earned from tank levels (sum of TankLevel - 1 across owned tanks).
func (s *Store) GetMilitaryStar(charID uint32) uint32 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return 0
	}
	var stars uint32
	for _, t := range c.Tanks {
		if t.TankLevel > 1 {
			stars += uint32(t.TankLevel - 1)
		}
	}
	return stars
}

// CharRankRow represents one row for /crankquery.php & /cchallengerankquery.php.
type CharRankRow struct {
	CharRank         int    `json:"char_rank"`
	CharOid          uint32 `json:"char_oid"`
	CharUuid         string `json:"char_uuid"`
	CharName         string `json:"char_name"`
	CharLevel        uint8  `json:"char_level"`
	CharAvatar       uint32 `json:"char_avatar"`
	CharVipPoint     uint32 `json:"char_vippoint"`
	CharVipTime      uint32 `json:"char_vip_time"`
	CharSuperVipTime uint32 `json:"char_super_vip_time"`
	CharHonor        uint32 `json:"char_honor"`
	EloSectionID     int    `json:"elo_section_id"`
	CharPoint        int32  `json:"char_point"`
	CharMainTank     uint32 `json:"char_maintank"`
	CharMainTankLv   uint8  `json:"char_maintank_l"`
	CharMainTankExt  uint32 `json:"char_maintank_e"`
	HaloID           uint32 `json:"halo_id"`
	TankLv           uint8  `json:"tank_lv"`
	TankHpLv         uint8  `json:"tank_hplv"`
	BoosterID        uint32 `json:"char_booster_id"`
	BoosterLevel     uint8  `json:"char_booster_l"`
	BoosterRank      uint8  `json:"char_booster_r"`
	BoosterUp        uint8  `json:"char_booster_ul"`
}

// ListRankRows builds sorted leaderboard rows for rt (4=elo, 6=pet, 7=charm, 8=romantic, 10=tank, 11=military).
func (s *Store) ListRankRows(rt int, tid uint32) []CharRankRow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows := make([]CharRankRow, 0, len(s.characters))
	for _, c := range s.characters {
		mainTank := uint32(10000001)
		var tankLv, tankStth uint8
		var mainExt, mainHalo uint32
		var hasEquipped bool
		var stars int32
		for _, t := range c.Tanks {
			if t.TankLevel > 1 {
				stars += int32(t.TankLevel - 1)
			}
			if tid > 0 {
				if t.TankID == tid {
					mainTank = t.TankID
					tankLv = t.TankLevel
					tankStth = t.StthLevel
					mainExt = t.ExternalID
					mainHalo = t.HaloID
				}
			} else if t.ExtFlag == 2 {
				hasEquipped = true
				mainTank = t.TankID
				tankLv = t.TankLevel
				tankStth = t.StthLevel
				mainExt = t.ExternalID
				mainHalo = t.HaloID
			} else if !hasEquipped && t.TankLevel >= tankLv {
				mainTank = t.TankID
				tankLv = t.TankLevel
				tankStth = t.StthLevel
				mainExt = t.ExternalID
				mainHalo = t.HaloID
			}
		}
		if tid > 0 && tankLv == 0 {
			continue
		}
		var boosterID uint32
		var boosterLv, boosterRank, boosterUp uint8
		var petScore int32
		for _, it := range c.Items {
			if it.ContType == 5 {
				sc := int32(it.Level)*100 + int32(it.Rank)*500 + int32(it.UpLevel)*50
				if boosterID == 0 || sc > petScore {
					petScore = sc
					boosterID = it.TemplateID
					boosterLv = it.Level
					boosterRank = it.Rank
					boosterUp = it.UpLevel
				}
			}
		}
		var vipPts, vipTime, superVipTime, honor uint32
		var charm, romantic int32
		if c.Stats != nil {
			vipPts = c.Stats.VipPoints
			vipTime = c.Stats.VipTime
			superVipTime = c.Stats.SuperVipTime
			honor = c.Stats.EquippedHonorID
			charm = c.Stats.Charm
			romantic = c.Stats.Romantic
		}
		if vipPts == 0 {
			vipPts = c.VipPoints
		}
		if vipTime == 0 {
			vipTime = c.VipTime
		}
		if superVipTime == 0 {
			superVipTime = c.SuperVipTime
		}

		pt := c.Elo
		switch rt {
		case 11: // military
			pt = stars
		case 10: // tank
			pt = int32(tankLv)*1000 + int32(tankStth)*100
		case 6: // pet
			pt = petScore
		case 7: // glamour / charm
			pt = charm
		case 8: // romantic
			pt = romantic
		}
		rows = append(rows, CharRankRow{
			CharOid:          c.CharID,
			CharUuid:         c.CharUuid,
			CharName:         c.Name,
			CharLevel:        c.Level,
			CharAvatar:       c.AvatarID,
			CharVipPoint:     vipPts,
			CharVipTime:      vipTime,
			CharSuperVipTime: superVipTime,
			CharHonor:        honor,
			EloSectionID:     EloSectionID(c.Elo),
			CharPoint:        pt,
			CharMainTank:     mainTank,
			CharMainTankLv:   tankLv,
			CharMainTankExt:  mainExt,
			HaloID:           mainHalo,
			TankLv:           tankLv,
			TankHpLv:         tankStth,
			BoosterID:        boosterID,
			BoosterLevel:     boosterLv,
			BoosterRank:      boosterRank,
			BoosterUp:        boosterUp,
		})
	}
	// Insertion sort descending by CharPoint
	for i := 1; i < len(rows); i++ {
		cur := rows[i]
		j := i - 1
		for j >= 0 && rows[j].CharPoint < cur.CharPoint {
			rows[j+1] = rows[j]
			j--
		}
		rows[j+1] = cur
	}
	for i := range rows {
		rows[i].CharRank = i + 1
	}
	return rows
}

// ListTopPowerTanks returns one top-owner entry per owned tank template for /ctoppowertanklist.php.
func (s *Store) ListTopPowerTanks() []map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	type bestEntry struct {
		score int32
		row   map[string]any
	}
	bestByTank := make(map[uint32]bestEntry)
	for _, c := range s.characters {
		var vipPts, vipTime, superVipTime uint32
		if c.Stats != nil {
			vipPts = c.Stats.VipPoints
			vipTime = c.Stats.VipTime
			superVipTime = c.Stats.SuperVipTime
		}
		if vipPts == 0 {
			vipPts = c.VipPoints
		}
		if vipTime == 0 {
			vipTime = c.VipTime
		}
		if superVipTime == 0 {
			superVipTime = c.SuperVipTime
		}
		for _, t := range c.Tanks {
			sc := int32(t.TankLevel)*1000 + int32(t.StthLevel)*100
			cur, exists := bestByTank[t.TankID]
			if !exists || sc > cur.score {
				bestByTank[t.TankID] = bestEntry{
					score: sc,
					row: map[string]any{
						"char_maintank":     t.TankID,
						"char_maintank_l":   t.TankLevel,
						"external_id":       t.ExternalID,
						"halo_id":           t.HaloID,
						"char_name":         c.Name,
						"char_uuid":         c.CharUuid,
						"char_oid":          c.CharID,
						"char_vippoints":    vipPts,
						"char_viptime":      vipTime,
						"char_superviptime": superVipTime,
					},
				}
			}
		}
	}
	out := make([]map[string]any, 0, len(bestByTank))
	for _, e := range bestByTank {
		out = append(out, e.row)
	}
	return out
}

// AddGiftRomanticCharm adds romantic points to the giver and charm points to the target (if any).
func (s *Store) AddGiftRomanticCharm(giverID uint32, targetUUID string, amount int32) (giverUUID, giverName, targetName string, ok bool) {
	if amount <= 0 {
		return "", "", "", false
	}
	s.mu.Lock()
	giver := s.characters[giverID]
	if giver == nil {
		s.mu.Unlock()
		return "", "", "", false
	}
	giver.ensureStats().Romantic += amount
	giverUUID = giver.CharUuid
	giverName = giver.Name
	var targetID uint32
	if targetUUID != "" {
		for _, ch := range s.characters {
			if ch.CharUuid == targetUUID {
				ch.ensureStats().Charm += amount
				targetID = ch.CharID
				targetName = ch.Name
				break
			}
		}
	}
	s.mu.Unlock()
	go s.SaveCharacter(giverID)
	if targetID != 0 && targetID != giverID {
		go s.SaveCharacter(targetID)
	}
	return giverUUID, giverName, targetName, true
}

func generateUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// GetSprayState returns the character's equipped spray ID and owned spray list (defaulting to [1]).
func (s *Store) GetSprayState(charID uint32) (uint32, []uint32) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return 1, []uint32{1}
	}
	st := c.Stats
	if st == nil {
		return 1, []uint32{1}
	}
	sprays := make([]uint32, len(st.Sprays))
	copy(sprays, st.Sprays)
	if len(sprays) == 0 {
		sprays = []uint32{1}
	}
	sprayID := st.SprayID
	if sprayID == 0 {
		sprayID = sprays[0]
	}
	return sprayID, sprays
}

// SetSpray equips sprayID if owned (sprayID == 1 is always owned).
func (s *Store) SetSpray(charID, sprayID uint32) bool {
	s.mu.Lock()
	c := s.characters[charID]
	if c == nil {
		s.mu.Unlock()
		return false
	}
	st := c.ensureStats()
	if len(st.Sprays) == 0 {
		st.Sprays = []uint32{1}
	}
	owned := sprayID == 1
	for _, id := range st.Sprays {
		if id == sprayID {
			owned = true
			break
		}
	}
	if !owned {
		s.mu.Unlock()
		return false
	}
	st.SprayID = sprayID
	s.mu.Unlock()
	go s.SaveCharacter(charID)
	return true
}

// SetEquippedPet persists the character's equipped Pet/Helper UUID (cont=5).
func (s *Store) SetEquippedPet(charID uint32, uuid string) {
	s.mu.Lock()
	c := s.characters[charID]
	if c == nil {
		s.mu.Unlock()
		return
	}
	st := c.ensureStats()
	st.EquippedPetUUID = uuid
	s.mu.Unlock()
	go s.SaveCharacter(charID)
}

// GetEquippedPet returns the character's equipped Pet/Helper UUID.
func (s *Store) GetEquippedPet(charID uint32) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil || c.Stats == nil {
		return ""
	}
	return c.Stats.EquippedPetUUID
}

// ConsumeItemByTemplate consumes count of templateID from contType if available.
func (s *Store) ConsumeItemByTemplate(charID uint32, contType uint8, templateID uint32, count int32) (int32, string, int32, bool) {
	s.mu.Lock()
	c := s.characters[charID]
	if c == nil || count <= 0 {
		s.mu.Unlock()
		return 0, "", 0, false
	}
	for i := range c.Items {
		it := &c.Items[i]
		if it.ContType == contType && it.TemplateID == templateID && it.Count >= count {
			slot := it.SlotNo
			uuid := it.ItemUuid
			it.Count -= count
			rem := it.Count
			if rem <= 0 {
				c.Items = append(c.Items[:i], c.Items[i+1:]...)
			}
			s.mu.Unlock()
			go s.SaveCharacter(charID)
			return int32(slot), uuid, rem, true
		}
	}
	s.mu.Unlock()
	return 0, "", 0, false
}

// SaveResumeToken persists an HTTP auto-reconnect ticket to PostgreSQL when available.
func (s *Store) SaveResumeToken(token, username string, expiresAt time.Time) {
	if s == nil || token == "" || username == "" {
		return
	}
	s.mu.Lock()
	if s.resumeTokens == nil {
		s.resumeTokens = make(map[string]resumeTokenRow)
	}
	s.resumeTokens[token] = resumeTokenRow{username: username, expiresAt: expiresAt}
	db := s.db
	s.mu.Unlock()

	if db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, `
		INSERT INTO resume_tokens (token, username, expires_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (token) DO UPDATE SET username = EXCLUDED.username, expires_at = EXCLUDED.expires_at
	`, token, username, expiresAt)
	if err != nil {
		log.Printf("[db] save resume token failed: %v", err)
	}
	_, _ = db.ExecContext(ctx, `DELETE FROM resume_tokens WHERE expires_at <= NOW()`)
}

// LookupResumeToken resolves a persisted resume ticket from PostgreSQL when available.
func (s *Store) LookupResumeToken(token string) (string, time.Time, bool) {
	if s == nil || token == "" {
		return "", time.Time{}, false
	}
	now := time.Now()
	s.mu.RLock()
	row, ok := s.resumeTokens[token]
	db := s.db
	s.mu.RUnlock()
	if ok {
		if now.After(row.expiresAt) {
			s.mu.Lock()
			delete(s.resumeTokens, token)
			s.mu.Unlock()
			return "", time.Time{}, false
		}
		return row.username, row.expiresAt, true
	}
	if db == nil {
		return "", time.Time{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var username string
	var expiresAt time.Time
	err := db.QueryRowContext(ctx, `
		SELECT username, expires_at FROM resume_tokens WHERE token = $1
	`, token).Scan(&username, &expiresAt)
	if err != nil {
		return "", time.Time{}, false
	}
	if time.Now().After(expiresAt) {
		_, _ = db.ExecContext(ctx, `DELETE FROM resume_tokens WHERE token = $1`, token)
		return "", time.Time{}, false
	}
	s.mu.Lock()
	if s.resumeTokens == nil {
		s.resumeTokens = make(map[string]resumeTokenRow)
	}
	s.resumeTokens[token] = resumeTokenRow{username: username, expiresAt: expiresAt}
	s.mu.Unlock()
	return username, expiresAt, true
}
