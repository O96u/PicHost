package main

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"crypto/subtle"
	"encoding/hex"

	"golang.org/x/crypto/scrypt"
)

// The fixed recovery password is never a regular login credential. Only an
// explicitly reset ID-1 administrator can use it, for 15 minutes, to replace
// it with a new valid password before obtaining a session.
const fnosRecoveryPassword = "123456"
const fnosRecoveryPrefix = "fnos-recovery$"

func fnosRecoveryHash(hash string) string {
	return fnosRecoveryPrefix + strconv.FormatInt(time.Now().Add(15*time.Minute).Unix(),10) + "$" + hash
}

func verifyFnosRecovery(password, encoded string, now time.Time) bool {
	if password != fnosRecoveryPassword || !strings.HasPrefix(encoded,fnosRecoveryPrefix) {
		return false
	}
	exp, hash, ok := strings.Cut(strings.TrimPrefix(encoded,fnosRecoveryPrefix),"$")
	until, err := strconv.ParseInt(exp,10,64)
	if !ok || err != nil || now.Unix() >= until { return false }
	salt, value, ok := strings.Cut(hash,":")
	expected, err := hex.DecodeString(value)
	if !ok || err != nil || len(expected)!=32 { return false }
	raw, err := scrypt.Key([]byte(password),[]byte(salt),32768,8,1,32)
	return err==nil && subtle.ConstantTimeCompare(raw,expected)==1
}

func privateRecoveryIP(ip net.IP) bool {
	return ip!=nil && ip.To4()!=nil && (ip.IsPrivate() || ip.IsLoopback())
}

// Require a direct request to the actual local IPv4 listener address, reject
// forwarding headers and configured proxy peers. A proxy that intentionally
// strips every identifying header cannot be reliably detected; administrators
// must temporarily disable public forwarding while using the recovery code.
func (a *app) directFnosRecovery(r *http.Request) bool {
	peer := peerIP(r)
	if !privateRecoveryIP(peer) || a.trustsPeer(r) { return false }
	for key := range r.Header {
		k := strings.ToLower(key)
		if k=="forwarded" || strings.HasPrefix(k,"x-forwarded-") || k=="x-real-ip" || k=="cf-connecting-ip" || k=="true-client-ip" {
			return false
		}
	}
	host := r.Host
	if h,_,err:=net.SplitHostPort(host);err==nil { host=h }
	ip := net.ParseIP(host)
	local,ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || !privateRecoveryIP(ip) { return false }
	localHost,_,err := net.SplitHostPort(local.String())
	return err==nil && ip.Equal(net.ParseIP(localHost))
}

func (a *app) completeFnosRecovery(w http.ResponseWriter,r *http.Request,b authBody,u *user,oldHash string) {
	if u.ID!=1 || u.Role!="admin" || !a.directFnosRecovery(r) || !verifyFnosRecovery(b.Password,oldHash,time.Now()) {
		fail(w,401,"UNAUTHORIZED","Invalid credentials");return
	}
	if b.NewPassword=="" {
		fail(w,409,"RECOVERY_PASSWORD_CHANGE_REQUIRED","Set a new password to complete administrator recovery");return
	}
	if !validPassword(b.NewPassword) || b.NewPassword==fnosRecoveryPassword {
		bad(w,"Invalid new password");return
	}
	hash,err:=passwordHash(b.NewPassword)
	if err!=nil { internal(w,err);return }
	a.storageMu.Lock();defer a.storageMu.Unlock()
	// Verify the time limit again after hashing and lock acquisition.
	if !verifyFnosRecovery(b.Password,oldHash,time.Now()) { fail(w,401,"UNAUTHORIZED","Invalid credentials");return }
	tx,err:=a.db.BeginTx(r.Context(),nil)
	if err!=nil { internal(w,err);return };defer tx.Rollback()
	res,err:=tx.Exec("UPDATE users SET password_hash=? WHERE id=1 AND role='admin' AND username=? AND password_hash=? AND NOT EXISTS(SELECT 1 FROM user_policies WHERE user_id=1 AND disabled=1)",hash,u.Username,oldHash)
	if err!=nil { internal(w,err);return }
	if n,e:=res.RowsAffected();e!=nil||n!=1 { fail(w,409,"CONFLICT","Credentials changed");return }
	for _,q:=range []string{"DELETE FROM sessions WHERE user_id=1","DELETE FROM tokens WHERE user_id=1"}{
		if _,err=tx.Exec(q);err!=nil { internal(w,err);return }
	}
	if err=tx.Commit();err!=nil { internal(w,err);return }
	if err=a.createSession(w,r,u);err!=nil { internal(w,err);return }
	jsonOut(w,200,M{"success":true,"user":u})
}
