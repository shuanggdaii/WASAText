// group.go implements group management endpoints matching doc/api.yaml paths.
package api

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"wasatext/service/api/reqcontext"

	"github.com/julienschmidt/httprouter"
)

// addToGroup handles POST /users/:userID/conversations/:convID/add.
// Body: {"members": ["username1", "username2"]}
func (rt *_router) addToGroup(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	convID := ps.ByName("convID")
	var req struct {
		Members []string `json:"members"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Members) == 0 {
		http.Error(w, "bad request: members array required", http.StatusBadRequest)
		return
	}

	for _, username := range req.Members {
		u, err := rt.db.GetUserByUsername(username)
		if err != nil {
			http.Error(w, "user not found: "+username, http.StatusNotFound)
			return
		}
		if err := rt.db.AddToGroup(convID, callerID, u.ID); err != nil {
			if err.Error() == "forbidden" || err.Error() == "not a group" {
				http.Error(w, err.Error(), http.StatusForbidden)
				return
			}
			ctx.Logger.WithError(err).Error("addToGroup")
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
	}

	conv, err := rt.db.GetConversationByID(convID)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(conv)
}

// leaveGroup handles POST /users/:userID/conversations/:convID/leave.
func (rt *_router) leaveGroup(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	convID := ps.ByName("convID")
	if err := rt.db.LeaveGroup(convID, callerID); err != nil {
		if err.Error() == "not a member" {
			http.Error(w, "not a member", http.StatusForbidden)
			return
		}
		ctx.Logger.WithError(err).Error("leaveGroup")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setGroupName handles PATCH /users/:userID/conversations/:convID/name.
// Body: {"name": "New Name"}
func (rt *_router) setGroupName(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	convID := ps.ByName("convID")
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" {
		http.Error(w, "bad request: name required", http.StatusBadRequest)
		return
	}

	if err := rt.db.SetGroupName(convID, callerID, req.Name); err != nil {
		if err.Error() == "forbidden" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		ctx.Logger.WithError(err).Error("setGroupName")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setGroupPhoto handles PATCH /users/:userID/conversations/:convID/photo.
// Accepts multipart/form-data with field "photo".
func (rt *_router) setGroupPhoto(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	convID := ps.ByName("convID")

	if err := r.ParseMultipartForm(5 << 20); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		http.Error(w, "bad request: image field required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	ct := header.Header.Get("Content-Type")
	if ct == "" {
		ct = "image/jpeg"
	}
	data, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "failed to read file", http.StatusInternalServerError)
		return
	}
	dataURL := "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data)

	if err := rt.db.SetGroupPhoto(convID, callerID, dataURL); err != nil {
		if err.Error() == "forbidden" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		ctx.Logger.WithError(err).Error("setGroupPhoto")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
