// login.go implements the simplified login endpoint (operationId: doLogin).
//
// Design decision: no passwords, no sessions, no JWT signing keys.
// The user supplies only a username. If the name is new, an account is created
// automatically. The returned identifier (a UUID) acts as a Bearer token for
// all subsequent API calls. This keeps the authentication flow trivial and lets
// the evaluation focus on messaging features.
package api

import (
	"encoding/json"
	"net/http"
	"wasatext/service/api/reqcontext"

	"github.com/julienschmidt/httprouter"
)

// loginRequest is the JSON body expected by POST /session.
type loginRequest struct {
	Name string `json:"name"`
}

// loginResponse is returned on a successful login/registration.
type loginResponse struct {
	// Identifier is the user's UUID, used as the Bearer token in subsequent requests.
	Identifier string `json:"identifier"`
}

// doLogin handles POST /session.
// It creates a new user account or returns the existing user's ID.
// Responds with HTTP 201 Created and a JSON body containing the identifier.
func (rt *_router) doLogin(w http.ResponseWriter, r *http.Request, ps httprouter.Params, ctx reqcontext.RequestContext) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Enforce the username length constraint from the spec (3–25 characters).
	if len(req.Name) < 3 || len(req.Name) > 25 {
		http.Error(w, "username must be 3-25 characters", http.StatusBadRequest)
		return
	}

	// CreateOrGetUser is idempotent: calling it twice with the same name always
	// returns the same UUID, so re-login is handled transparently.
	userID, _, err := rt.db.CreateOrGetUser(req.Name)
	if err != nil {
		ctx.Logger.WithError(err).Error("doLogin: db error")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(loginResponse{Identifier: userID})
}
