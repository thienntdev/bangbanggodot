package game

import (
	"database/sql"
	"encoding/json"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ============================================================================
// Mail System — built from scratch based on Godot client protocol.
// Client expects:
//   C→S 270: send mail (utf8 receiver, utf8 title, utf8 body, zeros)
//   C→S 271: mail operate (utf8 uuid, i32 opType)
//   C→S 272: claim mail item (utf8 mailUuid, utf8 itemUuid)
//   S→C 1230: unread mail count (i32 count)
//   S→C 1231: mail list (u16 count, [MAIL_BRIEF_INFO])
//   S→C 1232: mail inside info (MAIL_INSIDE_INFO)
//   S→C 1233: mail operate result (i32 result, i32 opType, utf8 mailUuid)
//   S→C 1234: update mail brief info (MAIL_BRIEF_INFO)
// ============================================================================

const (
	MailOpNone       int32 = 0
	MailOpOpenBox    int32 = 1
	MailOpCloseBox   int32 = 2
	MailOpSend       int32 = 3
	MailOpRead       int32 = 4
	MailOpDelete     int32 = 5
	MailOpBack       int32 = 6
	MailOpPayCash    int32 = 7
	MailOpPickupItem int32 = 8
	MailOpPickupCash int32 = 9
	MailOpPickupTank int32 = 10

	MailStateUnread uint32 = 0
	MailStateRead   uint32 = 1
	MailStateNoPay  uint32 = 2

	MailCapacity = 30
)

// MailAttachmentItem represents an item attachment displayed inside a mail.
type MailAttachmentItem struct {
	UUID       string `json:"uuid"`
	TemplateID uint32 `json:"template_id"`
	Count      int32  `json:"count"`
}

// MailBrief represents one mail entry in the inbox list.
type MailBrief struct {
	UUID            string
	SenderUUID      string
	Sender          string
	Title           string
	Text            string
	ArriveTime      uint32
	MailType        uint32
	MailState       uint32
	SendMode        uint32 // nonzero = has unclaimed gift
	AffixSign       uint32
	CreateTime      uint32
	CashNum         int32
	Rewards         []GrantedReward
	AttachmentItems []MailAttachmentItem
}

// PlayerMailData stores all mail data for one player.
type PlayerMailData struct {
	Inbox []*MailBrief
}

// MailManager manages mail data for all players, optionally backed by PostgreSQL.
type MailManager struct {
	mu      sync.RWMutex
	players map[uint32]*PlayerMailData
	db      *sql.DB
}

// NewMailManager creates a new MailManager.
func NewMailManager() *MailManager {
	return &MailManager{
		players: make(map[uint32]*PlayerMailData),
	}
}

// SetDB attaches a PostgreSQL connection and ensures character_mails exists.
func (m *MailManager) SetDB(db *sql.DB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.db = db
	if db != nil {
		_, _ = db.Exec(`
			CREATE TABLE IF NOT EXISTS character_mails (
				mail_uuid TEXT PRIMARY KEY,
				char_id BIGINT NOT NULL,
				sender_uuid TEXT NOT NULL DEFAULT '',
				sender TEXT NOT NULL DEFAULT '',
				title TEXT NOT NULL DEFAULT '',
				body TEXT NOT NULL DEFAULT '',
				arrive_time BIGINT NOT NULL DEFAULT 0,
				mail_type INT NOT NULL DEFAULT 0,
				mail_state INT NOT NULL DEFAULT 0,
				send_mode INT NOT NULL DEFAULT 0,
				affix_sign INT NOT NULL DEFAULT 0,
				create_time BIGINT NOT NULL DEFAULT 0,
				cash_num INT NOT NULL DEFAULT 0,
				rewards_json TEXT NOT NULL DEFAULT '[]',
				attachments_json TEXT NOT NULL DEFAULT '[]'
			);
			CREATE INDEX IF NOT EXISTS idx_character_mails_char_id ON character_mails(char_id);
		`)
	}
}

func (m *MailManager) getOrCreate(charID uint32) *PlayerMailData {
	data, ok := m.players[charID]
	if ok {
		return data
	}
	data = &PlayerMailData{
		Inbox: make([]*MailBrief, 0),
	}
	if m.db != nil {
		rows, err := m.db.Query(`
			SELECT mail_uuid, sender_uuid, sender, title, body, arrive_time, mail_type, mail_state,
			       send_mode, affix_sign, create_time, cash_num, rewards_json, attachments_json
			FROM character_mails
			WHERE char_id = $1
			ORDER BY create_time DESC
		`, charID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var mb MailBrief
				var arriveTime, createTime int64
				var rewardsJSON, attachJSON string
				if scanErr := rows.Scan(
					&mb.UUID, &mb.SenderUUID, &mb.Sender, &mb.Title, &mb.Text,
					&arriveTime, &mb.MailType, &mb.MailState, &mb.SendMode, &mb.AffixSign,
					&createTime, &mb.CashNum, &rewardsJSON, &attachJSON,
				); scanErr == nil {
					mb.ArriveTime = uint32(arriveTime)
					mb.CreateTime = uint32(createTime)
					_ = json.Unmarshal([]byte(rewardsJSON), &mb.Rewards)
					_ = json.Unmarshal([]byte(attachJSON), &mb.AttachmentItems)
					data.Inbox = append(data.Inbox, &mb)
				}
			}
		}
	}
	m.players[charID] = data
	return data
}

func (m *MailManager) persistMailLocked(charID uint32, mail *MailBrief) {
	if m.db == nil || mail == nil {
		return
	}
	rBytes, _ := json.Marshal(mail.Rewards)
	aBytes, _ := json.Marshal(mail.AttachmentItems)
	_, _ = m.db.Exec(`
		INSERT INTO character_mails (
			mail_uuid, char_id, sender_uuid, sender, title, body, arrive_time, mail_type, mail_state,
			send_mode, affix_sign, create_time, cash_num, rewards_json, attachments_json
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (mail_uuid) DO UPDATE SET
			mail_state = EXCLUDED.mail_state,
			send_mode = EXCLUDED.send_mode,
			affix_sign = EXCLUDED.affix_sign,
			cash_num = EXCLUDED.cash_num,
			rewards_json = EXCLUDED.rewards_json,
			attachments_json = EXCLUDED.attachments_json
	`, mail.UUID, charID, mail.SenderUUID, mail.Sender, mail.Title, mail.Text,
		int64(mail.ArriveTime), mail.MailType, mail.MailState, mail.SendMode, mail.AffixSign,
		int64(mail.CreateTime), mail.CashNum, string(rBytes), string(aBytes))
}

func (m *MailManager) deleteMailDBLocked(mailUUID string) {
	if m.db == nil {
		return
	}
	_, _ = m.db.Exec(`DELETE FROM character_mails WHERE mail_uuid = $1`, mailUUID)
}

// GetUnreadCount returns the count of unread mails.
func (m *MailManager) GetUnreadCount(charID uint32) int32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	count := int32(0)
	for _, mail := range data.Inbox {
		if mail.MailState == MailStateUnread {
			count++
		}
	}
	return count
}

// GetMailList returns all mails for a player.
func (m *MailManager) GetMailList(charID uint32) []*MailBrief {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	return data.Inbox
}

// ReadMail marks a mail as read and returns the mail.
func (m *MailManager) ReadMail(charID uint32, mailUUID string) *MailBrief {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	for _, mail := range data.Inbox {
		if mail.UUID == mailUUID {
			if mail.MailState == MailStateUnread {
				mail.MailState = MailStateRead
				m.persistMailLocked(charID, mail)
			}
			return mail
		}
	}
	return nil
}

// DeleteMail deletes a mail by UUID.
func (m *MailManager) DeleteMail(charID uint32, mailUUID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	for i, mail := range data.Inbox {
		if mail.UUID == mailUUID {
			data.Inbox = append(data.Inbox[:i], data.Inbox[i+1:]...)
			m.deleteMailDBLocked(mailUUID)
			return true
		}
	}
	return false
}

// DeleteReadMails deletes all read mails without gifts.
func (m *MailManager) DeleteReadMails(charID uint32) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	remaining := make([]*MailBrief, 0, len(data.Inbox))
	deleted := 0
	for _, mail := range data.Inbox {
		if mail.MailState == MailStateRead && mail.SendMode == 0 {
			deleted++
			m.deleteMailDBLocked(mail.UUID)
		} else {
			remaining = append(remaining, mail)
		}
	}
	data.Inbox = remaining
	return deleted
}

// SendMail creates a mail in receiver's inbox. Returns the mail UUID.
func (m *MailManager) SendMail(senderID uint32, senderName string, receiverID uint32, title, body string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(receiverID)

	now := uint32(time.Now().Unix())
	mail := &MailBrief{
		UUID:       "mail-" + uuid.New().String()[:32],
		SenderUUID: "",
		Sender:     senderName,
		Title:      title,
		Text:       body,
		ArriveTime: now + 30*86400,
		MailType:   0,
		MailState:  MailStateUnread,
		SendMode:   0,
		AffixSign:  0,
		CreateTime: now,
	}

	if len(data.Inbox) >= MailCapacity {
		oldest := data.Inbox[len(data.Inbox)-1]
		data.Inbox = data.Inbox[:len(data.Inbox)-1]
		m.deleteMailDBLocked(oldest.UUID)
	}
	data.Inbox = append([]*MailBrief{mail}, data.Inbox...)
	m.persistMailLocked(receiverID, mail)
	return mail.UUID
}

// SendSystemMail sends a system mail without attachments.
func (m *MailManager) SendSystemMail(charID uint32, title, body string) *MailBrief {
	return m.SendGiftMail(charID, title, body, nil)
}

// SendGiftMail sends a system mail with optional item/currency rewards.
func (m *MailManager) SendGiftMail(charID uint32, title, body string, rewards []GrantedReward) *MailBrief {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)

	now := uint32(time.Now().Unix())
	var cashNum int32
	var attach []MailAttachmentItem
	for _, rw := range rewards {
		if rw.Kind == "currency" && rw.CurrName == "cash" {
			cashNum += rw.Quantity
		} else if rw.Kind == "item" && rw.ID > 0 {
			attach = append(attach, MailAttachmentItem{
				UUID:       "att-" + uuid.New().String()[:30],
				TemplateID: rw.ID,
				Count:      rw.Quantity,
			})
		}
	}
	var sendMode, affix uint32
	if len(rewards) > 0 {
		sendMode = 1
		affix = 1
	}

	mail := &MailBrief{
		UUID:            "mail-" + uuid.New().String()[:32],
		SenderUUID:      "",
		Sender:          "Hệ thống",
		Title:           title,
		Text:            body,
		ArriveTime:      now + 30*86400,
		MailType:        1,
		MailState:       MailStateUnread,
		SendMode:        sendMode,
		AffixSign:       affix,
		CreateTime:      now,
		CashNum:         cashNum,
		Rewards:         append([]GrantedReward(nil), rewards...),
		AttachmentItems: attach,
	}
	if len(data.Inbox) >= MailCapacity {
		oldest := data.Inbox[len(data.Inbox)-1]
		data.Inbox = data.Inbox[:len(data.Inbox)-1]
		m.deleteMailDBLocked(oldest.UUID)
	}
	data.Inbox = append([]*MailBrief{mail}, data.Inbox...)
	m.persistMailLocked(charID, mail)
	return mail
}

// ClaimMailRewards claims and clears all unclaimed rewards on a mail.
func (m *MailManager) ClaimMailRewards(charID uint32, mailUUID string) ([]GrantedReward, *MailBrief) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	for _, mail := range data.Inbox {
		if mail.UUID == mailUUID {
			if mail.SendMode == 0 && len(mail.Rewards) == 0 {
				return nil, mail
			}
			rewards := append([]GrantedReward(nil), mail.Rewards...)
			mail.Rewards = nil
			mail.AttachmentItems = nil
			mail.CashNum = 0
			mail.SendMode = 0
			mail.AffixSign = 0
			mail.MailState = MailStateRead
			m.persistMailLocked(charID, mail)
			return rewards, mail
		}
	}
	return nil, nil
}

// ClaimAllMailRewards claims all unclaimed gift mails for charID.
func (m *MailManager) ClaimAllMailRewards(charID uint32) []GrantedReward {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	var all []GrantedReward
	for _, mail := range data.Inbox {
		if mail.SendMode == 0 && len(mail.Rewards) == 0 {
			continue
		}
		all = append(all, mail.Rewards...)
		mail.Rewards = nil
		mail.AttachmentItems = nil
		mail.CashNum = 0
		mail.SendMode = 0
		mail.AffixSign = 0
		mail.MailState = MailStateRead
		m.persistMailLocked(charID, mail)
	}
	return all
}
