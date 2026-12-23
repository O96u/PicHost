package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"golang.org/x/crypto/scrypt"
	"math"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

var usernamePattern = regexp.MustCompile("^[a-zA-Z0-9_]{3,32}$")

type authBody struct {
	Username          string
	Password          string
	CurrentPassword   string
	NewPassword       string
	AllowRegistration bool
	DomainSeparation  bool
	SiteBaseURL       string
	ImageBaseURL      string
	CaptchaID         string
	ID                string
	CaptchaPosition   float64
	TurnstileToken    string
	CapToken          string
}

func validPassword(p string) bool { return len(p) >= 8 && len(p) <= 256 }
func passwordHash(p string) (string, error) {
	salt := randomToken(16)
	b, e := scrypt.Key([]byte(p), []byte(salt), 32768, 8, 1, 32)
	if e != nil {
		return "", e
	}
	return salt + ":" + hex.EncodeToString(b), nil
}
func verifyPassword(p, hash string) bool {
	if strings.HasPrefix(hash, "scrypt$") {
		return verifyLegacyPassword(p, hash)
	}
	if !validPassword(p) {
		return false
	}
	s, h, ok := strings.Cut(hash, ":")
	if !ok {
		return false
	}
	expected, e := hex.DecodeString(h)
	if e != nil || len(expected) != 32 {
		return false
	}
	b, e := scrypt.Key([]byte(p), []byte(s), 32768, 8, 1, 32)
	return e == nil && subtle.ConstantTimeCompare(b, expected) == 1
}
func (a *app) createSession(w http.ResponseWriter, r *http.Request, u *user) error {
	raw := randomToken(32)
	res, e := a.db.Exec("INSERT INTO sessions(token_hash,user_id,expires) SELECT ?,id,? FROM users WHERE id=? AND NOT EXISTS(SELECT 1 FROM user_policies WHERE user_id=users.id AND disabled=1)", digest(raw), time.Now().Add(7*24*time.Hour).Unix(), u.ID)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return sql.ErrNoRows
	}
	_, _ = a.db.Exec("DELETE FROM sessions WHERE expires<=?", time.Now().Unix())
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: raw, Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.browserOrigin(r), "https://"), SameSite: http.SameSiteLaxMode, MaxAge: 604800})
	return nil
}
func (a *app) status(w http.ResponseWriter, r *http.Request) {
	jsonOut(w, 200, M{"initialized": a.initialized(), "allowRegistration": a.setting("allow_registration", "false") == "true", "legacyMode": false, "needsMigration": false, "adminSecretConfigured": false, "apiUploadTokenConfigured": true, "loginVerification": a.verificationPublic(), "user": a.current(r)})
}
func writeInitialSettings(tx *sql.Tx, b authBody) error {
	for k, v := range map[string]string{"allow_registration": fmt.Sprint(b.AllowRegistration), "siteBaseUrl": strings.TrimRight(b.SiteBaseURL, "/"), "imageBaseUrl": strings.TrimRight(b.ImageBaseURL, "/"), "domainSeparation": fmt.Sprint(b.DomainSeparation)} {
		if _, e := tx.Exec(settingSQL, k, v); e != nil {
			return e
		}
	}
	return nil
}
func (a *app) account(w http.ResponseWriter, r *http.Request, b authBody, setup bool) {
	b.Username = strings.TrimSpace(b.Username)
	if !usernamePattern.MatchString(b.Username) || !validPassword(b.Password) {
		bad(w, "Username or password is invalid")
		return
	}
	if !a.authWork(w) {
		return
	}
	defer func() { <-a.authSlots }()
	if setup {
		a.configMu.Lock()
		defer a.configMu.Unlock()
		if e := validateDomains(b.SiteBaseURL, b.ImageBaseURL, b.DomainSeparation); e != nil {
			bad(w, e.Error())
			return
		}
	}
	hash, e := passwordHash(b.Password)
	if e != nil {
		internal(w, e)
		return
	}
	a.storageMu.Lock()
	defer a.storageMu.Unlock()
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	var count int
	if e = tx.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); e != nil {
		internal(w, e)
		return
	}
	role := "user"
	if setup {
		if count != 0 {
			fail(w, 403, "FORBIDDEN", "Already initialized")
			return
		}
		role = "admin"
	} else {
		var allowed string
		if count == 0 || tx.QueryRow("SELECT value FROM settings WHERE key='allow_registration'").Scan(&allowed) != nil || allowed != "true" {
			fail(w, 403, "FORBIDDEN", "Registration disabled")
			return
		}
	}
	res, e := tx.Exec("INSERT INTO users(username,password_hash,role) VALUES(?,?,?)", b.Username, hash, role)
	if e != nil {
		fail(w, 409, "CONFLICT", "Username unavailable")
		return
	}
	id, e := res.LastInsertId()
	if e != nil {
		internal(w, e)
		return
	}
	if e = initUserPolicy(tx, id, role, nil, ""); e != nil {
		internal(w, e)
		return
	}
	if setup {
		if e = writeInitialSettings(tx, b); e != nil {
			internal(w, e)
			return
		}
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	u := &user{ID: id, Username: b.Username, Role: role}
	if e = a.createSession(w, r, u); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, M{"success": true, "user": u})
}
func (a *app) authRate(w http.ResponseWriter, r *http.Request, key string) bool {
	if !a.rate(key+":"+a.ip(r), a.intSetting("loginRateMax", 10), time.Duration(a.intSetting("loginRateWindowMinutes", 15))*time.Minute) {
		fail(w, 429, "RATE_LIMIT", "Too many attempts")
		return false
	}
	return true
}
func (a *app) setup(w http.ResponseWriter, r *http.Request) {
	if !a.authRate(w, r, "setup") {
		return
	}
	if a.initialized() {
		fail(w, 403, "FORBIDDEN", "Already initialized")
		return
	}
	if secret := os.Getenv("SETUP_TOKEN"); secret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Setup-Token")), []byte(secret)) != 1 {
		fail(w, 403, "FORBIDDEN", "Setup token required")
		return
	}
	var b authBody
	if readJSON(w, r, &b) {
		a.account(w, r, b, true)
	}
}
func (a *app) register(w http.ResponseWriter, r *http.Request) {
	if !a.authRate(w, r, "register") {
		return
	}
	var b authBody
	if !readJSON(w, r, &b) {
		return
	}
	if !a.verifyLogin(r, b) {
		bad(w, "Captcha invalid")
		return
	}
	a.account(w, r, b, false)
}
func (a *app) login(w http.ResponseWriter, r *http.Request) {
	if !a.authRate(w, r, "login") {
		return
	}
	var b authBody
	if !readJSON(w, r, &b) {
		return
	}
	if !a.verifyLogin(r, b) {
		bad(w, "Captcha invalid")
		return
	}
	if !a.authWork(w) {
		return
	}
	defer func() { <-a.authSlots }()
	var u user
	var hash string
	e := a.db.QueryRow("SELECT id,username,role,password_hash FROM users WHERE username=? AND NOT EXISTS(SELECT 1 FROM user_policies WHERE user_id=users.id AND disabled=1)", strings.TrimSpace(b.Username)).Scan(&u.ID, &u.Username, &u.Role, &hash)
	if e == sql.ErrNoRows {
		fail(w, 401, "UNAUTHORIZED", "Invalid credentials")
		return
	}
	if e != nil {
		internal(w, e)
		return
	}
	if strings.HasPrefix(hash, fnosRecoveryPrefix) {
		a.completeFnosRecovery(w, r, b, &u, hash)
		return
	}
	if !verifyPassword(b.Password, hash) {
		fail(w, 401, "UNAUTHORIZED", "Invalid credentials")
		return
	}
	a.storageMu.Lock()
	defer a.storageMu.Unlock()
	var fresh string
	if e = a.db.QueryRow("SELECT password_hash,role FROM users WHERE id=? AND username=? AND NOT EXISTS(SELECT 1 FROM user_policies WHERE user_id=users.id AND disabled=1)", u.ID, u.Username).Scan(&fresh, &u.Role); e != nil || fresh != hash {
		fail(w, 401, "UNAUTHORIZED", "Credentials changed")
		return
	}
	if legacyPasswordPattern.MatchString(hash) {
		updated, err := passwordHash(b.Password)
		if err != nil {
			internal(w, err)
			return
		}
		if _, err = a.db.Exec("UPDATE users SET password_hash=? WHERE id=? AND password_hash=?", updated, u.ID, hash); err != nil {
			internal(w, err)
			return
		}
	}
	if e = a.createSession(w, r, &u); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, M{"success": true, "user": u})
}
func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	a.storageMu.Lock()
	defer a.storageMu.Unlock()
	if c, e := r.Cookie(sessionCookie); e == nil {
		if _, e = a.db.Exec("DELETE FROM sessions WHERE token_hash=?", digest(c.Value)); e != nil {
			internal(w, e)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	jsonOut(w, 200, M{"success": true})
}
func (a *app) password(w http.ResponseWriter, r *http.Request) {
	u := a.require(w, r, false, false, false)
	if u == nil || !a.authRate(w, r, "password") {
		return
	}
	var b authBody
	if !readJSON(w, r, &b) {
		return
	}
	if !a.authWork(w) {
		return
	}
	defer func() { <-a.authSlots }()
	if !validPassword(b.NewPassword) || b.CurrentPassword == b.NewPassword {
		bad(w, "Invalid new password")
		return
	}
	var old string
	if e := a.db.QueryRow("SELECT password_hash FROM users WHERE id=?", u.ID).Scan(&old); e != nil {
		internal(w, e)
		return
	}
	if !verifyPassword(b.CurrentPassword, old) {
		fail(w, 401, "UNAUTHORIZED", "Invalid current password")
		return
	}
	hash, e := passwordHash(b.NewPassword)
	if e != nil {
		internal(w, e)
		return
	}
	a.storageMu.Lock()
	defer a.storageMu.Unlock()
	if a.current(r) == nil {
		fail(w, 401, "UNAUTHORIZED", "Session revoked")
		return
	}
	tx, e := a.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec("UPDATE users SET password_hash=? WHERE id=? AND password_hash=?", hash, u.ID, old)
	if e != nil {
		internal(w, e)
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		fail(w, 409, "CONFLICT", "Password changed concurrently")
		return
	}
	if _, e = tx.Exec("DELETE FROM sessions WHERE user_id=?", u.ID); e != nil {
		internal(w, e)
		return
	}
	if _, e = tx.Exec("DELETE FROM tokens WHERE user_id=?", u.ID); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	if e = a.createSession(w, r, u); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, M{"success": true})
}
func (a *app) checkCaptcha(id string, pos float64, consume bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.captchas[id]
	if !ok {
		return false
	}
	if !c.until.After(time.Now()) || math.IsNaN(pos) || math.Abs(pos-float64(c.target)) > captchaTolerance || consume && !c.confirmed {
		delete(a.captchas, id)
		return false
	}
	if consume {
		delete(a.captchas, id)
	} else {
		c.confirmed = true
		a.captchas[id] = c
	}
	return true
}
func (a *app) confirm(w http.ResponseWriter, r *http.Request) {
	if !a.rate("confirm:"+a.ip(r), 60, time.Minute) {
		fail(w, 429, "RATE_LIMIT", "Too many attempts")
		return
	}
	var b authBody
	if !readJSON(w, r, &b) {
		return
	}
	if !a.checkCaptcha(b.ID, b.CaptchaPosition, false) {
		bad(w, "Captcha invalid")
		return
	}
	jsonOut(w, 200, M{"success": true})
}
func (a *app) tokenInfo(w http.ResponseWriter, r *http.Request) {
	u := a.require(w, r, false, false, false)
	if u == nil {
		return
	}
	var prefix, scope string
	var recoverable bool
	e := a.db.QueryRow("SELECT t.prefix,t.scope,EXISTS(SELECT 1 FROM token_secrets s WHERE s.token_hash=t.token_hash) FROM tokens t WHERE t.user_id=?", u.ID).Scan(&prefix, &scope, &recoverable)
	if e != nil && e != sql.ErrNoRows {
		internal(w, e)
		return
	}
	jsonOut(w, 200, M{"apiUploadToken": "", "tokenPrefix": prefix, "tokenScope": scope, "hasToken": prefix != "", "recoverable": recoverable, "tokenSource": "db", "envTokenOverride": false, "env": M{"webpQuality": 80, "refererConfigured": a.setting("allowedRefererHosts", "") != "", "siteBaseUrl": a.origin(r), "imageBaseUrl": a.imageOrigin(r), "hideFolderInUrl": false, "appVersion": version}})
}
func (a *app) regenerate(w http.ResponseWriter, r *http.Request) {
	u := a.require(w, r, false, false, strings.HasPrefix(r.URL.Path, "/api/settings/"))
	if u == nil {
		return
	}
	scope := "upload"
	if r.ContentLength != 0 {
		var b struct{ Scope string }
		if !readJSON(w, r, &b) {
			return
		}
		if b.Scope != "" {
			scope = b.Scope
		}
	}
	if scope != "upload" && scope != "manage" {
		bad(w, "Invalid token scope")
		return
	}
	a.storageMu.Lock()
	defer a.storageMu.Unlock()
	u = a.require(w, r, false, false, strings.HasPrefix(r.URL.Path, "/api/settings/"))
	if u == nil {
		return
	}
	raw := randomToken(32)
	hash := digest(raw)
	ciphertext, e := a.seal(tokenSecretLabel(u.ID, hash), raw)
	if e != nil {
		internal(w, e)
		return
	}
	tx, e := a.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM tokens WHERE user_id=?", u.ID); e != nil {
		internal(w, e)
		return
	}
	if _, e = tx.Exec("INSERT INTO tokens(user_id,token_hash,prefix,scope,created_at) VALUES(?,?,?,?,?)", u.ID, hash, raw[:8], scope, now()); e != nil {
		internal(w, e)
		return
	}
	if _, e = tx.Exec("INSERT INTO token_secrets(token_hash,ciphertext) VALUES(?,?)", hash, ciphertext); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, M{"success": true, "apiUploadToken": raw, "token": raw, "tokenScope": scope, "tokenPrefix": raw[:8], "tokenSource": "db"})
}

func tokenSecretLabel(userID int64, hash string) string {
	return fmt.Sprintf("api-token:%d:%s", userID, hash)
}

// Only an authenticated browser session may reveal its own token, after
// password verification. The API authentication path continues using hashes.
func (a *app) revealToken(w http.ResponseWriter, r *http.Request) {
	u := a.require(w, r, false, false, false)
	if u == nil {
		return
	}
	if !a.authRate(w, r, "token-reveal") {
		return
	}
	if !a.rate(fmt.Sprintf("token-reveal-user:%d", u.ID), a.intSetting("loginRateMax", 10), time.Duration(a.intSetting("loginRateWindowMinutes", 15))*time.Minute) {
		fail(w, 429, "RATE_LIMIT", "Too many attempts")
		return
	}
	var b struct{ Password string }
	if !readJSON(w, r, &b) {
		return
	}
	if !a.authWork(w) {
		return
	}
	defer func() { <-a.authSlots }()
	var passwordHash string
	if e := a.db.QueryRow("SELECT password_hash FROM users WHERE id=?", u.ID).Scan(&passwordHash); e != nil {
		fail(w, 401, "UNAUTHORIZED", "Session revoked")
		return
	}
	valid := verifyPassword(b.Password, passwordHash)
	// Recheck under the same lock used by revocation, password changes and
	// administrator policy mutations. Never reveal after session invalidation.
	a.storageMu.Lock()
	defer a.storageMu.Unlock()
	fresh := a.current(r)
	if fresh == nil || fresh.ID != u.ID {
		fail(w, 401, "UNAUTHORIZED", "Session revoked")
		return
	}
	var currentHash string
	if e := a.db.QueryRow("SELECT password_hash FROM users WHERE id=?", u.ID).Scan(&currentHash); e != nil || currentHash != passwordHash {
		fail(w, 401, "UNAUTHORIZED", "Credentials changed")
		return
	}
	if !valid {
		_, e := a.db.Exec("INSERT INTO activity_logs(user_id,action,key,original_name,size,content_type,source,created_at) VALUES(?,'settings','','API Token verification failed',0,'','web',?)", u.ID, now())
		if e != nil {
			internal(w, e)
			return
		}
		fail(w, 403, "INVALID_PASSWORD", "Incorrect password")
		return
	}
	var hash, prefix, scope, ciphertext string
	e := a.db.QueryRow("SELECT t.token_hash,t.prefix,t.scope,COALESCE(s.ciphertext,'') FROM tokens t LEFT JOIN token_secrets s ON s.token_hash=t.token_hash WHERE t.user_id=?", u.ID).Scan(&hash, &prefix, &scope, &ciphertext)
	if e == sql.ErrNoRows {
		fail(w, 404, "TOKEN_NOT_CONFIGURED", "Token not configured")
		return
	}
	if e != nil {
		internal(w, e)
		return
	}
	if ciphertext == "" {
		fail(w, 409, "TOKEN_NOT_RECOVERABLE", "Existing token must be regenerated once")
		return
	}
	raw, e := a.unseal(tokenSecretLabel(u.ID, hash), ciphertext)
	if e != nil || len(raw) != 64 || digest(raw) != hash || !strings.HasPrefix(raw, prefix) {
		fail(w, 500, "TOKEN_UNAVAILABLE", "Token could not be decrypted")
		return
	}
	if _, e = a.db.Exec("INSERT INTO activity_logs(user_id,action,key,original_name,size,content_type,source,created_at) VALUES(?,'settings','','API Token revealed',0,'','web',?)", u.ID, now()); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, M{"success": true, "apiUploadToken": raw, "tokenScope": scope})
}
