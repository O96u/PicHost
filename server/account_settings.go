package main

import (
	"database/sql"
	"net/http"
	"strings"
)

// Session-only account settings. The existing password endpoint is retained
// for compatibility; no token-authenticated credential mutations are allowed.
func (a *app) updateOwnAccount(w http.ResponseWriter, r *http.Request) {
	u := a.require(w, r, false, false, false)
	if u == nil || !a.authRate(w, r, "password") {
		return
	}
	var b struct {
		Username string
		CurrentPassword string
		NewPassword string
	}
	if !readJSON(w, r, &b) {
		return
	}
	b.Username = strings.TrimSpace(b.Username)
	if !usernamePattern.MatchString(b.Username) || (b.NewPassword != "" && (!validPassword(b.NewPassword) || b.NewPassword == b.CurrentPassword)) {
		bad(w, "Invalid username or new password")
		return
	}
	if !a.authWork(w) {
		return
	}
	defer func() { <-a.authSlots }()
	var oldName, oldHash string
	if err := a.db.QueryRow("SELECT username,password_hash FROM users WHERE id=?", u.ID).Scan(&oldName, &oldHash); err != nil {
		internal(w, err)
		return
	}
	if !verifyPassword(b.CurrentPassword, oldHash) {
		fail(w, 401, "UNAUTHORIZED", "Invalid current password")
		return
	}
	if b.Username == oldName && b.NewPassword == "" {
		bad(w, "No account changes")
		return
	}
	hash := oldHash
	if b.NewPassword != "" {
		var err error
		hash, err = passwordHash(b.NewPassword)
		if err != nil {
			internal(w, err)
			return
		}
	}
	a.storageMu.Lock()
	defer a.storageMu.Unlock()
	fresh := a.current(r)
	if fresh == nil || fresh.ID != u.ID {
		fail(w, 401, "UNAUTHORIZED", "Session revoked")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var duplicate int64
	err = tx.QueryRow("SELECT id FROM users WHERE username=? AND id<>?", b.Username, u.ID).Scan(&duplicate)
	if err == nil {
		fail(w, 409, "CONFLICT", "Username unavailable")
		return
	}
	if err != sql.ErrNoRows {
		internal(w, err)
		return
	}
	res, err := tx.Exec("UPDATE users SET username=?,password_hash=? WHERE id=? AND username=? AND password_hash=?", b.Username, hash, u.ID, oldName, oldHash)
	if err != nil {
		internal(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		fail(w, 409, "CONFLICT", "Account changed concurrently")
		return
	}
	if _, err = tx.Exec("DELETE FROM sessions WHERE user_id=?", u.ID); err != nil {
		internal(w, err)
		return
	}
	// Username-only updates retain ID-based API credentials. Password changes
	// retain the existing policy of revoking all API tokens.
	if b.NewPassword != "" {
		if _, err = tx.Exec("DELETE FROM tokens WHERE user_id=?", u.ID); err != nil {
			internal(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	fresh.Username = b.Username
	if err = a.createSession(w, r, fresh); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, M{"success":true,"user":fresh})
}
