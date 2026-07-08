// message.go implements per-message operations matching doc/api.yaml paths.
package api

import (
	"encoding/json"
	"net/http"
	"wasatext/service/api/reqcontext"
	"wasatext/service/database"

	"github.com/julienschmidt/httprouter"
)

// deleteMessage handles DELETE /users/:userID/conversations/:convID/messages/:msgID.
func (rt *_router) deleteMessage(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	convID := ps.ByName("convID")
	msgID := ps.ByName("msgID")

	ok, _ := rt.db.IsMember(convID, callerID)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	err := rt.db.DeleteMessage(msgID, callerID)
	if err != nil {
		switch err.Error() {
		case "forbidden":
			http.Error(w, "cannot delete another user's message", http.StatusForbidden)
		case "message not found":
			http.Error(w, "not found", http.StatusNotFound)
		default:
			ctx.Logger.WithError(err).Error("deleteMessage")
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// forwardMessage handles POST /users/:userID/conversations/:convID/messages/:msgID/forward.
// Body: {"destConversationId": "<uuid>"}
func (rt *_router) forwardMessage(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		DestConversationID string `json:"destConversationId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.DestConversationID == "" {
		http.Error(w, "bad request: destConversationId required", http.StatusBadRequest)
		return
	}

	ok, _ := rt.db.IsMember(req.DestConversationID, callerID)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	msgID := ps.ByName("msgID")
	msg, err := rt.db.ForwardMessage(msgID, req.DestConversationID, callerID)
	if err != nil {
		ctx.Logger.WithError(err).Error("forwardMessage")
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

// commentMessage handles POST /users/:userID/conversations/:convID/messages/:msgID/reactions.
// Body: {"emoticon": "👍"}
func (rt *_router) commentMessage(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	convID := ps.ByName("convID")
	msgID := ps.ByName("msgID")

	ok, _ := rt.db.IsMember(convID, callerID)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	var req struct {
		Emoticon string `json:"emoticon"`
		Emoji    string `json:"emoji"` // also accept "emoji" from frontend
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request: emoticon required", http.StatusBadRequest)
		return
	}
	emoji := req.Emoticon
	if emoji == "" {
		emoji = req.Emoji
	}
	if emoji == "" {
		http.Error(w, "bad request: emoticon required", http.StatusBadRequest)
		return
	}

	if err := rt.db.AddReaction(msgID, callerID, emoji); err != nil {
		ctx.Logger.WithError(err).Error("commentMessage")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	// Return the reaction object as per spec
	caller, _ := rt.db.GetUserByID(callerID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"id":        msgID + "_" + callerID,
		"messageId": msgID,
		"user":      caller,
		"emoticon":  emoji,
	})
}

// getMessageReactions handles GET /users/:userID/conversations/:convID/messages/:msgID/reactions.
func (rt *_router) getMessageReactions(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	convID := ps.ByName("convID")
	msgID := ps.ByName("msgID")

	ok, _ := rt.db.IsMember(convID, callerID)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	reactions, err := rt.db.GetReactionsByMessageID(msgID)
	if err != nil {
		ctx.Logger.WithError(err).Error("getMessageReactions")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(reactions)
}

// uncommentMessage handles DELETE /users/:userID/conversations/:convID/messages/:msgID/reactions/:reactionID.
func (rt *_router) uncommentMessage(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	convID := ps.ByName("convID")
	msgID := ps.ByName("msgID")

	ok, _ := rt.db.IsMember(convID, callerID)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if err := rt.db.RemoveReaction(msgID, callerID); err != nil {
		ctx.Logger.WithError(err).Error("uncommentMessage")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
