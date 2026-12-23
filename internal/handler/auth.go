package handler

import (
	"net/http"
	"sync"
	"time"

	"onprem_release/internal/auth"
	"onprem_release/internal/httpx"
	"onprem_release/internal/model"
	"onprem_release/internal/store"
)

var loginState = struct {
	sync.Mutex
	failures map[string]int
	locked   map[string]time.Time
}{failures: map[string]int{}, locked: map[string]time.Time{}}

const dummyPasswordHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

// TASK A1 — login.
//
// POST /api/v1/login   {"username": "...", "password": "..."}
//
//  1. Read the body (httpx.DecodeJSON); a missing field -> 400.
//  2. Tell the audit middleware which username was attempted:
//     if info := model.AuditInfoFromContext(r.Context()); info != nil { info.Username = ... }
//  3. LOCKOUT: after 5 failed attempts in a row for a username, answer 429 for the next
//     15 minutes for that username, even with the correct password. A successful
//     login resets the counter. Check the lockout BEFORE checking the password.
//     A package-level variable is enough, for example:
//     var (mu sync.Mutex; fails = map[string]int{}; lockedUntil = map[string]time.Time{})
//     (the mutex is needed because every request runs in its own goroutine).
//     Count failures for unknown usernames too, otherwise 429 tells which names exist.
//  4. Find the user (h.Store.GetUserByUsername; store.ErrNotFound means unknown user).
//     An unknown user and a wrong password must give the SAME answer: 401
//     {"error": "invalid credentials"}, and should take about the same time
//     (hint: still run auth.CheckPassword against a dummy hash when the user does not exist).
//  5. On success: auth.GenerateToken(user, h.Cfg.JWTTTL), set info.UserID, answer 200 {"token": "..."}.
//
// Server errors: httpx.ServerError. Never put a password or a token in a log.
// Check: make run, then make check-api (the login, lockout and audit lines).
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil || body.Username == "" || body.Password == "" {
		httpx.Error(w, http.StatusBadRequest, "username and password are required")
		return
	}
	if info := model.AuditInfoFromContext(r.Context()); info != nil {
		info.Username = body.Username
	}
	now := time.Now()
	loginState.Lock()
	until := loginState.locked[body.Username]
	if now.Before(until) {
		loginState.Unlock()
		httpx.Error(w, http.StatusTooManyRequests, "account temporarily locked")
		return
	}
	if !until.IsZero() {
		delete(loginState.locked, body.Username)
		loginState.failures[body.Username] = 0
	}
	loginState.Unlock()
	u, err := h.Store.GetUserByUsername(r.Context(), body.Username)
	valid := false
	if err == nil {
		valid = auth.CheckPassword(body.Password, u.PasswordHash)
	} else {
		_ = auth.CheckPassword(body.Password, dummyPasswordHash)
	}
	if err != nil && err != store.ErrNotFound {
		httpx.ServerError(w, err)
		return
	}
	if !valid {
		loginState.Lock()
		loginState.failures[body.Username]++
		if loginState.failures[body.Username] >= 5 {
			loginState.locked[body.Username] = time.Now().Add(15 * time.Minute)
		}
		loginState.Unlock()
		httpx.Error(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	loginState.Lock()
	delete(loginState.failures, body.Username)
	delete(loginState.locked, body.Username)
	loginState.Unlock()
	token, err := auth.GenerateToken(u, h.Cfg.JWTTTL)
	if err != nil {
		httpx.ServerError(w, err)
		return
	}
	if info := model.AuditInfoFromContext(r.Context()); info != nil {
		id := u.ID
		info.UserID = &id
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"token": token})
}
