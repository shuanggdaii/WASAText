package database

import (
	"database/sql"
	"errors"
	"fmt"
)

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	PhotoURL string `json:"photoUrl"`
}

type AppDatabase interface {
	// User
	CreateOrGetUser(username string) (string, bool, error)
	GetUserByID(userID string) (User, error)
	GetUserByUsername(username string) (User, error)
	UpdateUsername(userID string, newUsername string) error
	UpdateUserPhoto(userID string, photoURL string) error
	ListUsers() ([]User, error)

	// Conversation
	GetOrCreateDirectConversation(userA, userB string) (string, error)
	GetUserConversations(userID string) ([]Conversation, error)
	GetConversationMessages(conversationID, userID string) ([]Message, error)
	IsMember(conversationID, userID string) (bool, error)
	MarkMessagesRead(conversationID, userID string) error

	// Message
	SendMessage(conversationID, senderID, content, photoURL string, replyToID *string) (Message, error)
	DeleteMessage(messageID, senderID string) error
	ForwardMessage(srcMessageID, conversationID, senderID string) (Message, error)

	// Reactions
	AddReaction(messageID, userID, emoji string) error
	RemoveReaction(messageID, userID string) error
	GetReactionsByMessageID(messageID string) ([]Reaction, error)

	// Group
	CreateGroup(creatorID string, memberIDs []string, groupName string) (string, error)
	AddToGroup(conversationID, requesterID, newUserID string) error
	LeaveGroup(conversationID, userID string) error
	SetGroupName(conversationID, userID, name string) error
	SetGroupPhoto(conversationID, userID, photoURL string) error
	GetConversationByID(conversationID string) (Conversation, error)

	Ping() error
}

type appdbimpl struct {
	c *sql.DB
}

func New(db *sql.DB) (AppDatabase, error) {
	if db == nil {
		return nil, errors.New("database is required when building a AppDatabase")
	}
	if err := createSchema(db); err != nil {
		return nil, fmt.Errorf("error creating database schema: %w", err)
	}
	return &appdbimpl{c: db}, nil
}

func createSchema(db *sql.DB) error {
	_, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS users (
		id        TEXT NOT NULL PRIMARY KEY,
		username  TEXT NOT NULL UNIQUE,
		photo_url TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE IF NOT EXISTS conversations (
		id          TEXT NOT NULL PRIMARY KEY,
		is_group    INTEGER NOT NULL DEFAULT 0,
		group_name  TEXT NOT NULL DEFAULT '',
		group_photo TEXT NOT NULL DEFAULT '',
		created_at  TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS conversation_members (
		conversation_id TEXT NOT NULL,
		user_id         TEXT NOT NULL,
		PRIMARY KEY (conversation_id, user_id)
	);
	CREATE TABLE IF NOT EXISTS messages (
		id              TEXT NOT NULL PRIMARY KEY,
		conversation_id TEXT NOT NULL,
		sender_id       TEXT NOT NULL,
		content         TEXT NOT NULL DEFAULT '',
		photo_url       TEXT NOT NULL DEFAULT '',
		reply_to_id     TEXT,
		forwarded_from  TEXT,
		created_at      TEXT NOT NULL,
		deleted         INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS message_reads (
		message_id TEXT NOT NULL,
		user_id    TEXT NOT NULL,
		read_at    TEXT NOT NULL,
		PRIMARY KEY (message_id, user_id)
	);
	CREATE TABLE IF NOT EXISTS message_reactions (
		message_id TEXT NOT NULL,
		user_id    TEXT NOT NULL,
		emoji      TEXT NOT NULL,
		PRIMARY KEY (message_id, user_id)
	);
	`)
	return err
}

func (db *appdbimpl) Ping() error {
	return db.c.Ping()
}
