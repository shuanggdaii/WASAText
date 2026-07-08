// conversation.go implements conversation endpoints matching doc/api.yaml paths.
package api

import (
	"encoding/json"
	"net/http"
	"wasatext/service/api/reqcontext"
	"wasatext/service/database"

	"github.com/julienschmidt/httprouter"
)

// createConversation handles POST /users/:userID/conversations.
// Body: {"members":["username1","username2",...], "name":"optional group name"}
// Creates a direct chat (2 members) or group chat (>2 members).
func (rt *_router) createConversation(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		Name    string   `json:"name"`
		Members []string `json:"members"` // usernames
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Members) < 2 {
		http.Error(w, "bad request: members array with at least 2 usernames required", http.StatusBadRequest)
		return
	}

	// Resolve usernames to IDs
	memberIDs := make([]string, 0, len(req.Members))
	for _, name := range req.Members {
		u, err := rt.db.GetUserByUsername(name)
		if err != nil {
			http.Error(w, "user not found: "+name, http.StatusNotFound)
			return
		}
		memberIDs = append(memberIDs, u.ID)
	}

	// Direct conversation: exactly 2 members.
	// Determine the "other" user (the one that is not the caller).
	// If neither member matches the caller (edge case), default to the first member.
	if len(memberIDs) == 2 {
		var targetID string
		switch {
		case memberIDs[0] == callerID:
			targetID = memberIDs[1]
		case memberIDs[1] == callerID:
			targetID = memberIDs[0]
		default:
			targetID = memberIDs[0]
		}

		convID, err := rt.db.GetOrCreateDirectConversation(callerID, targetID)
		if err != nil {
			ctx.Logger.WithError(err).Error("createConversation direct")
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		// Return full conversation object
		msgs, _ := rt.db.GetConversationMessages(convID, callerID)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id":       convID,
			"isGroup":  false,
			"messages": msgs,
		})
		return
	}

	// Group conversation: 3+ members
	groupName := req.Name
	if groupName == "" {
		groupName = "New Group"
	}
	convID, err := rt.db.CreateGroup(callerID, memberIDs, groupName)
	if err != nil {
		ctx.Logger.WithError(err).Error("createConversation group")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"id":      convID,
		"isGroup": true,
		"name":    groupName,
	})
}

// getMyConversations handles GET /users/:userID/conversations.
func (rt *_router) getMyConversations(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	convs, err := rt.db.GetUserConversations(callerID)
	if err != nil {
		ctx.Logger.WithError(err).Error("getMyConversations")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(convs)
}

// getConversation handles GET /users/:userID/conversations/:convID.
// Opens a conversation and marks all messages as read.
func (rt *_router) getConversation(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	convID := ps.ByName("convID")
	ok, err := rt.db.IsMember(convID, callerID)
	if err != nil || !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	msgs, err := rt.db.GetConversationMessages(convID, callerID)
	if err != nil {
		ctx.Logger.WithError(err).Error("getConversation")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"id":       convID,
		"messages": msgs,
	})
}

// sendMessage handles POST /users/:userID/conversations/:convID/messages.
func (rt *_router) sendMessage(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	convID := ps.ByName("convID")
	ok, err := rt.db.IsMember(convID, callerID)
	if err != nil || !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	var req struct {
		Type      string  `json:"type"`    // "text" or "photo"
		Content   string  `json:"content"` // text or base64 data URL
		PhotoURL  string  `json:"photoUrl"`
		ReplyToID *string `json:"replyToId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// Support both API styles: {type,content} from yaml spec and {content,photoUrl} from frontend
	photoURL := req.PhotoURL
	content := req.Content
	if req.Type == "photo" {
		photoURL = req.Content
		content = ""
	}

	if content == "" && photoURL == "" {
		http.Error(w, "message must have content or photo", http.StatusBadRequest)
		return
	}

	msg, err := rt.db.SendMessage(convID, callerID, content, photoURL, req.ReplyToID)
	if err != nil {
		ctx.Logger.WithError(err).Error("sendMessage")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if msg.Reactions == nil {
		msg.Reactions = []database.Reaction{}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(msg)
}
