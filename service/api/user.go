// user.go implements user profile endpoints matching doc/api.yaml.
// Uses PATCH instead of PUT to match the OpenAPI specification.
package api

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"wasatext/service/api/reqcontext"
	"wasatext/service/database"

	"github.com/julienschmidt/httprouter"
)

// listUsers handles GET /users.
func (rt *_router) listUsers(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	users, err := rt.db.ListUsers()
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		ctx.Logger.WithError(err).Error("listUsers: db error")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if users == nil {
		users = []database.User{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(users)
}

// setMyUserName handles PATCH /users/:userID/username.
// Only the authenticated user may change their own username.
func (rt *_router) setMyUserName(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	targetID := ps.ByName("userID")
	if callerID != targetID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(req.Name) < 3 || len(req.Name) > 25 {
		http.Error(w, "username must be 3-25 characters", http.StatusBadRequest)
		return
	}

	if err := rt.db.UpdateUsername(callerID, req.Name); err != nil {
		if err.Error() == "username already taken" {
			http.Error(w, "username already taken", http.StatusConflict)
			return
		}
		ctx.Logger.WithError(err).Error("setMyUserName: db error")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setMyPhoto handles PATCH /users/:userID/photo.
// Accepts multipart/form-data with field "photo".
func (rt *_router) setMyPhoto(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	callerID := extractBearerToken(r)
	if callerID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	targetID := ps.ByName("userID")
	if callerID != targetID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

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
	allowed := map[string]bool{
		"image/jpeg": true, "image/png": true,
		"image/gif": true, "image/webp": true,
	}
	if !allowed[ct] {
		ct = "image/jpeg"
	}

	data, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "failed to read file", http.StatusInternalServerError)
		return
	}
	dataURL := "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data)

	if err := rt.db.UpdateUserPhoto(callerID, dataURL); err != nil {
		ctx.Logger.WithError(err).Error("setMyPhoto: db error")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
