package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gofrs/uuid"
)

func (db *appdbimpl) SendMessage(conversationID, senderID, content, photoURL string, replyToID *string) (Message, error) {
	newID, _ := uuid.NewV4()
	now := time.Now().UTC().Format(time.RFC3339)
	var replyVal interface{}
	if replyToID != nil {
		replyVal = *replyToID
	}
	_, err := db.c.Exec(`
		INSERT INTO messages (id, conversation_id, sender_id, content, photo_url, reply_to_id, created_at, deleted)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0)
	`, newID.String(), conversationID, senderID, content, photoURL, replyVal, now)
	if err != nil {
		return Message{}, fmt.Errorf("insert message: %w", err)
	}
	msg, err := db.getMessageByID(newID.String())
	if err != nil {
		return Message{}, err
	}
	msg.Reactions = []Reaction{}
	return *msg, nil
}

func (db *appdbimpl) DeleteMessage(messageID, senderID string) error {
	// Verify ownership
	var owner string
	err := db.c.QueryRow(`SELECT sender_id FROM messages WHERE id = ?`, messageID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("message not found")
	}
	if err != nil {
		return err
	}
	if owner != senderID {
		return fmt.Errorf("forbidden")
	}
	_, err = db.c.Exec(`UPDATE messages SET deleted = 1 WHERE id = ?`, messageID)
	return err
}

func (db *appdbimpl) ForwardMessage(srcMessageID, conversationID, senderID string) (Message, error) {
	// Get original message
	src, err := db.getMessageByID(srcMessageID)
	if err != nil {
		return Message{}, fmt.Errorf("source message not found: %w", err)
	}

	newID, _ := uuid.NewV4()
	now := time.Now().UTC().Format(time.RFC3339)

	// Forwarded messages copy content/photo, set forwarded_from to original sender name
	_, err = db.c.Exec(`
		INSERT INTO messages (id, conversation_id, sender_id, content, photo_url, forwarded_from, created_at, deleted)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0)
	`, newID.String(), conversationID, senderID, src.Content, src.PhotoURL, src.SenderName, now)
	if err != nil {
		return Message{}, fmt.Errorf("insert forwarded message: %w", err)
	}

	msg, err := db.getMessageByID(newID.String())
	if err != nil {
		return Message{}, err
	}
	msg.Reactions = []Reaction{}
	return *msg, nil
}

func (db *appdbimpl) AddReaction(messageID, userID, emoji string) error {
	_, err := db.c.Exec(`
		INSERT INTO message_reactions (message_id, user_id, emoji)
		VALUES (?, ?, ?)
		ON CONFLICT(message_id, user_id) DO UPDATE SET emoji = excluded.emoji
	`, messageID, userID, emoji)
	return err
}

func (db *appdbimpl) RemoveReaction(messageID, userID string) error {
	_, err := db.c.Exec(`
		DELETE FROM message_reactions WHERE message_id = ? AND user_id = ?
	`, messageID, userID)
	return err
}

// GetReactionsByMessageID returns all reactions for a given message.
func (db *appdbimpl) GetReactionsByMessageID(messageID string) ([]Reaction, error) {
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
