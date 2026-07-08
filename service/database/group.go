// group.go implements the group-conversation methods of AppDatabase.
package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gofrs/uuid"
)

// CreateGroup creates a new group conversation with the given name and returns
// its UUID. The creator is always added as a member; memberIDs are de-duplicated
// before insertion so passing the creator's ID in memberIDs is safe.
func (db *appdbimpl) CreateGroup(creatorID string, memberIDs []string, groupName string) (string, error) {
	newID, _ := uuid.NewV4()
	convID := newID.String()
	now := time.Now().UTC().Format(time.RFC3339)

	// Insert the conversation row with is_group=1.
	_, err := db.c.Exec(
		`INSERT INTO conversations (id, is_group, group_name, group_photo, created_at) VALUES (?, 1, ?, '', ?)`,
		convID, groupName, now,
	)
	if err != nil {
		return "", fmt.Errorf("create group: %w", err)
	}

	// Build a de-duplicated member list, ensuring the creator is always present.
	seen := map[string]bool{creatorID: true}
	allMembers := []string{creatorID}
	for _, m := range memberIDs {
		if !seen[m] {
			seen[m] = true
			allMembers = append(allMembers, m)
		}
	}

	for _, uid := range allMembers {
		_, err = db.c.Exec(
			`INSERT INTO conversation_members (conversation_id, user_id) VALUES (?, ?)`,
			convID, uid,
		)
		if err != nil {
			return "", fmt.Errorf("add member %s: %w", uid, err)
		}
	}
	return convID, nil
}

// AddToGroup adds newUserID to the group. The requesterID must already be a
// member (any member can add others; users cannot self-join per spec).
// INSERT OR IGNORE prevents errors when newUserID is already a member.
func (db *appdbimpl) AddToGroup(conversationID, requesterID, newUserID string) error {
	ok, err := db.IsMember(conversationID, requesterID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("forbidden")
	}

	// Verify the target conversation is actually a group (not a direct chat).
	var isGroup int
	err = db.c.QueryRow(`SELECT is_group FROM conversations WHERE id = ?`, conversationID).Scan(&isGroup)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("conversation not found")
	}
	if err != nil {
		return err
	}
	if isGroup != 1 {
		return fmt.Errorf("not a group")
	}

	_, err = db.c.Exec(
		`INSERT OR IGNORE INTO conversation_members (conversation_id, user_id) VALUES (?, ?)`,
		conversationID, newUserID,
	)
	return err
}

// LeaveGroup removes the user from conversation_members.
// After leaving, IsMember returns false for this user so all guarded API calls
// will return 403 – effectively locking them out of the group's history.
func (db *appdbimpl) LeaveGroup(conversationID, userID string) error {
	ok, err := db.IsMember(conversationID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("not a member")
	}
	_, err = db.c.Exec(
		`DELETE FROM conversation_members WHERE conversation_id = ? AND user_id = ?`,
		conversationID, userID,
	)
	return err
}

// SetGroupName updates the group's display name.
// Any current member may rename the group (no admin role in this project).
func (db *appdbimpl) SetGroupName(conversationID, userID, name string) error {
	ok, err := db.IsMember(conversationID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("forbidden")
	}
	_, err = db.c.Exec(
		`UPDATE conversations SET group_name = ? WHERE id = ? AND is_group = 1`,
		name, conversationID,
	)
	return err
}

// SetGroupPhoto stores a base64 data URL as the group's avatar.
// The data URL is produced by the API layer from an uploaded image file.
// Any current member may change the group photo.
func (db *appdbimpl) SetGroupPhoto(conversationID, userID, photoURL string) error {
	ok, err := db.IsMember(conversationID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("forbidden")
	}
	_, err = db.c.Exec(
		`UPDATE conversations SET group_photo = ? WHERE id = ? AND is_group = 1`,
		photoURL, conversationID,
	)
	return err
}

// GetConversationByID fetches a conversation row by its primary key.
// Used after a SetGroupName update to return the refreshed conversation to the client.
func (db *appdbimpl) GetConversationByID(conversationID string) (Conversation, error) {
	var c Conversation
	var isGroup int
	err := db.c.QueryRow(
		`SELECT id, is_group, group_name, group_photo, created_at FROM conversations WHERE id = ?`,
		conversationID,
	).Scan(&c.ID, &isGroup, &c.GroupName, &c.GroupPhoto, &c.CreatedAt)
	if err != nil {
		return Conversation{}, err
	}
	c.IsGroup = isGroup == 1
	return c, nil
}
