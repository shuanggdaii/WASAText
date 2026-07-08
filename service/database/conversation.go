// conversation.go defines the Conversation, Message, and Reaction data models
// and implements the conversation-related methods of AppDatabase.
package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gofrs/uuid"
)

// Conversation represents either a direct (1-on-1) or group chat.
type Conversation struct {
	ID          string   `json:"id"`
	IsGroup     bool     `json:"isGroup"`
	GroupName   string   `json:"groupName,omitempty"`
	GroupPhoto  string   `json:"groupPhoto,omitempty"`
	OtherUser   *User    `json:"otherUser,omitempty"`
	LastMessage *Message `json:"lastMessage,omitempty"`
	CreatedAt   string   `json:"createdAt"`
}

// Message represents a single chat message.
// Status: 0=sent, 1=delivered to all recipients, 2=read by all recipients.
type Message struct {
	ID             string     `json:"id"`
	ConversationID string     `json:"conversationId"`
	SenderID       string     `json:"senderId"`
	SenderName     string     `json:"senderName"`
	Content        string     `json:"content"`
	PhotoURL       string     `json:"photoUrl,omitempty"`
	ReplyToID      *string    `json:"replyToId,omitempty"`
	ReplyTo        *Message   `json:"replyTo,omitempty"`
	ForwardedFrom  *string    `json:"forwardedFrom,omitempty"`
	CreatedAt      string     `json:"createdAt"`
	Deleted        bool       `json:"deleted"`
	Reactions      []Reaction `json:"reactions"`
	Status         int        `json:"status"`
}

// Reaction represents one user's emoji reaction to a message.
type Reaction struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Emoji    string `json:"emoji"`
}

// GetOrCreateDirectConversation returns the existing direct conversation between
// userA and userB, or creates a new one. Idempotent.
func (db *appdbimpl) GetOrCreateDirectConversation(userA, userB string) (string, error) {
	row := db.c.QueryRow(`
		SELECT cm1.conversation_id
		FROM conversation_members cm1
		JOIN conversation_members cm2 ON cm1.conversation_id = cm2.conversation_id
		JOIN conversations c ON c.id = cm1.conversation_id
		WHERE cm1.user_id = ? AND cm2.user_id = ? AND c.is_group = 0
		LIMIT 1
	`, userA, userB)

	var convID string
	err := row.Scan(&convID)
	if err == nil {
		return convID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("query error: %w", err)
	}

	newID, _ := uuid.NewV4()
	convID = newID.String()
	now := time.Now().UTC().Format(time.RFC3339)

	_, err = db.c.Exec(
		`INSERT INTO conversations (id, is_group, created_at) VALUES (?, 0, ?)`,
		convID, now,
	)
	if err != nil {
		return "", fmt.Errorf("create conversation: %w", err)
	}
	_, err = db.c.Exec(
		`INSERT INTO conversation_members (conversation_id, user_id) VALUES (?, ?), (?, ?)`,
		convID, userA, convID, userB,
	)
	if err != nil {
		return "", fmt.Errorf("add members: %w", err)
	}
	return convID, nil
}

// IsMember checks whether a given user is currently a member of a conversation.
func (db *appdbimpl) IsMember(conversationID, userID string) (bool, error) {
	var count int
	err := db.c.QueryRow(
		`SELECT COUNT(*) FROM conversation_members WHERE conversation_id=? AND user_id=?`,
		conversationID, userID,
	).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// GetUserConversations returns all conversations for a user, sorted by most recent message.
func (db *appdbimpl) GetUserConversations(userID string) ([]Conversation, error) {
	rows, err := db.c.Query(`
		SELECT c.id, c.is_group, c.group_name, c.group_photo, c.created_at
		FROM conversations c
		JOIN conversation_members cm ON c.id = cm.conversation_id
		WHERE cm.user_id = ?
		ORDER BY (
			SELECT MAX(created_at) FROM messages WHERE conversation_id = c.id AND deleted = 0
		) DESC NULLS LAST
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var convs []Conversation
	for rows.Next() {
		var c Conversation
		var isGroup int
		if err := rows.Scan(&c.ID, &isGroup, &c.GroupName, &c.GroupPhoto, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.IsGroup = isGroup == 1

		if !c.IsGroup {
			var other User
			// Use errors.Is for proper wrapped error comparison
			scanErr := db.c.QueryRow(`
				SELECT u.id, u.username, u.photo_url
				FROM conversation_members cm
				JOIN users u ON u.id = cm.user_id
				WHERE cm.conversation_id = ? AND cm.user_id != ?
				LIMIT 1
			`, c.ID, userID).Scan(&other.ID, &other.Username, &other.PhotoURL)
			if scanErr == nil {
				c.OtherUser = &other
			} else if !errors.Is(scanErr, sql.ErrNoRows) {
				return nil, fmt.Errorf("fetch other user: %w", scanErr)
			}
		}

		if last, err := db.getLastMessage(c.ID); err == nil {
			c.LastMessage = last
		}

		convs = append(convs, c)
	}
	if convs == nil {
		convs = []Conversation{}
	}
	return convs, rows.Err()
}

func (db *appdbimpl) getLastMessage(convID string) (*Message, error) {
	var m Message
	var replyToID, fwdFrom sql.NullString
	err := db.c.QueryRow(`
		SELECT m.id, m.conversation_id, m.sender_id, u.username,
		       m.content, m.photo_url, m.reply_to_id, m.forwarded_from, m.created_at, m.deleted
		FROM messages m
		JOIN users u ON u.id = m.sender_id
		WHERE m.conversation_id = ? AND m.deleted = 0
		ORDER BY m.created_at DESC
		LIMIT 1
	`, convID).Scan(
		&m.ID, &m.ConversationID, &m.SenderID, &m.SenderName,
		&m.Content, &m.PhotoURL, &replyToID, &fwdFrom, &m.CreatedAt, &m.Deleted,
	)
	if err != nil {
		return nil, err
	}
	if replyToID.Valid {
		m.ReplyToID = &replyToID.String
	}
	if fwdFrom.Valid {
		m.ForwardedFrom = &fwdFrom.String
	}
	return &m, nil
}

// GetConversationMessages returns all messages and marks them as read.
func (db *appdbimpl) GetConversationMessages(conversationID, userID string) ([]Message, error) {
	_ = db.MarkMessagesRead(conversationID, userID)

	rows, err := db.c.Query(`
		SELECT m.id, m.conversation_id, m.sender_id, u.username,
		       m.content, m.photo_url, m.reply_to_id, m.forwarded_from, m.created_at, m.deleted
		FROM messages m
		JOIN users u ON u.id = m.sender_id
		WHERE m.conversation_id = ?
		ORDER BY m.created_at ASC
	`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []Message
	for rows.Next() {
		var m Message
		var replyToID, fwdFrom sql.NullString
		if err := rows.Scan(
			&m.ID, &m.ConversationID, &m.SenderID, &m.SenderName,
			&m.Content, &m.PhotoURL, &replyToID, &fwdFrom, &m.CreatedAt, &m.Deleted,
		); err != nil {
			return nil, err
		}
		if replyToID.Valid {
			m.ReplyToID = &replyToID.String
		}
		if fwdFrom.Valid {
			m.ForwardedFrom = &fwdFrom.String
		}

		m.Status = db.computeStatus(m.ID, conversationID, userID)
		m.Reactions, _ = db.getReactions(m.ID)

		if m.ReplyToID != nil {
			if reply, err := db.getMessageByID(*m.ReplyToID); err == nil {
				m.ReplyTo = reply
			}
		}

		msgs = append(msgs, m)
	}
	if msgs == nil {
		msgs = []Message{}
	}
	return msgs, rows.Err()
}

// computeStatus calculates the delivery/read status for a single sent message.
// Returns 0=sent, 1=delivered, 2=read by all.
func (db *appdbimpl) computeStatus(messageID, conversationID, senderID string) int {
	var totalRecipients int
	// Ignore error: default 0 means "not delivered" which is safe
	_ = db.c.QueryRow(`
		SELECT COUNT(*) FROM conversation_members
		WHERE conversation_id = ? AND user_id != ?
	`, conversationID, senderID).Scan(&totalRecipients)

	if totalRecipients == 0 {
		return 0
	}

	var readCount int
	_ = db.c.QueryRow(`
		SELECT COUNT(*) FROM message_reads
		WHERE message_id = ? AND user_id != ?
	`, messageID, senderID).Scan(&readCount)

	if readCount >= totalRecipients {
		return 2
	}
	return 1
}

func (db *appdbimpl) getReactions(messageID string) ([]Reaction, error) {
	rows, err := db.c.Query(`
		SELECT mr.user_id, u.username, mr.emoji
		FROM message_reactions mr
		JOIN users u ON u.id = mr.user_id
		WHERE mr.message_id = ?
	`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var reactions []Reaction
	for rows.Next() {
		var r Reaction
		if err := rows.Scan(&r.UserID, &r.Username, &r.Emoji); err != nil {
			return nil, err
		}
		reactions = append(reactions, r)
	}
	if reactions == nil {
		reactions = []Reaction{}
	}
	return reactions, rows.Err()
}

func (db *appdbimpl) getMessageByID(messageID string) (*Message, error) {
	var m Message
	var replyToID, fwdFrom sql.NullString
	err := db.c.QueryRow(`
		SELECT m.id, m.conversation_id, m.sender_id, u.username,
		       m.content, m.photo_url, m.reply_to_id, m.forwarded_from, m.created_at, m.deleted
		FROM messages m
		JOIN users u ON u.id = m.sender_id
		WHERE m.id = ?
	`, messageID).Scan(
		&m.ID, &m.ConversationID, &m.SenderID, &m.SenderName,
		&m.Content, &m.PhotoURL, &replyToID, &fwdFrom, &m.CreatedAt, &m.Deleted,
	)
	if err != nil {
		return nil, err
	}
	if replyToID.Valid {
		m.ReplyToID = &replyToID.String
	}
	if fwdFrom.Valid {
		m.ForwardedFrom = &fwdFrom.String
	}
	return &m, nil
}

// MarkMessagesRead marks all messages in a conversation as read by userID.
func (db *appdbimpl) MarkMessagesRead(conversationID, userID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.c.Exec(`
		INSERT OR IGNORE INTO message_reads (message_id, user_id, read_at)
		SELECT m.id, ?, ?
		FROM messages m
		WHERE m.conversation_id = ? AND m.sender_id != ? AND m.deleted = 0
	`, userID, now, conversationID, userID)
	return err
}
