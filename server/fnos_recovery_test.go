package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFnosFixedRecoveryPassword(t *testing.T) {
	t.Setenv("SETUP_TOKEN","")
	t.Setenv("SITE_BASE_URL","")
	t.Setenv("TRUSTED_PROXY_CIDRS","")
	dir:=t.TempDir()
	if err:=initializeAdmin(dir,strings.NewReader(`{"username":"renamed_admin","password":"old-password"}`));err!=nil { t.Fatal(err) }
	a,err:=newApp(dir);if err!=nil { t.Fatal(err) }
	if _,err=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('other','unused','admin')");err!=nil { t.Fatal(err) }
	if _,err=a.db.Exec(settingSQL,"loginVerificationMethod","none");err!=nil { t.Fatal(err) }
	a.db.Close()
	if err=resetFnosAdminCommand([]string{"reset-fnos-admin",dir});err!=nil { t.Fatal(err) }
	a,err=newApp(dir);if err!=nil { t.Fatal(err) };defer a.db.Close()
	var hash string
	if err=a.db.QueryRow("SELECT password_hash FROM users WHERE id=1 AND username='renamed_admin'").Scan(&hash);err!=nil { t.Fatal(err) }
	if verifyPassword("123456",hash) || !verifyFnosRecovery("123456",hash,time.Now()) || verifyFnosRecovery("123456",hash,time.Now().Add(16*time.Minute)) { t.Fatal("temporary credential not scoped or expiring") }
	h:=a.handler()
	login:=func(peer,host,forward,body string)*httptest.ResponseRecorder{
		r:=httptest.NewRequest("POST","http://"+host+"/api/auth/login",strings.NewReader(body))
		r.RemoteAddr=peer;r.Header.Set("Content-Type","application/json")
		if forward!="" {r.Header.Set("X-Forwarded-For",forward)}
		r=r.WithContext(context.WithValue(r.Context(),http.LocalAddrContextKey,&net.TCPAddr{IP:net.ParseIP("192.168.1.20"),Port:6892}))
		w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
	}
	body:=`{"username":"renamed_admin","password":"123456"}`
	requireCode(t,login("203.0.113.1:1234","192.168.1.20:6892","",body),401)
	requireCode(t,login("192.168.1.10:1234","public.example","",body),401)
	requireCode(t,login("192.168.1.10:1234","192.168.1.20:6892","203.0.113.1",body),401)
	w:=login("192.168.1.10:1234","192.168.1.20:6892","",body)
	requireCode(t,w,409);if len(w.Result().Cookies())!=0 { t.Fatal("temporary password issued session") }
	w=login("192.168.1.10:1234","192.168.1.20:6892","",`{"username":"renamed_admin","password":"123456","newPassword":"new-secure-password"}`)
	requireCode(t,w,200);if len(w.Result().Cookies())!=1 { t.Fatal("missing session after recovery") }
	requireCode(t,login("192.168.1.10:1234","192.168.1.20:6892","",body),401)
	if err=a.db.QueryRow("SELECT password_hash FROM users WHERE id=1").Scan(&hash);err!=nil||!verifyPassword("new-secure-password",hash){t.Fatal("new password not set")}
	if err=a.db.QueryRow("SELECT password_hash FROM users WHERE username='other'").Scan(&hash);err!=nil||hash!="unused"{t.Fatal("other administrator modified")}
}

func TestFnosRecoveryRejectsNonAdminIDOne(t *testing.T){
	dir:=t.TempDir()
	if err:=initializeAdmin(dir,strings.NewReader(`{"username":"admin","password":"old-password"}`));err!=nil{t.Fatal(err)}
	a,err:=newApp(dir);if err!=nil{t.Fatal(err)}
	_,err=a.db.Exec("UPDATE users SET role='user' WHERE id=1");a.db.Close();if err!=nil{t.Fatal(err)}
	if err=resetFnosAdminCommand([]string{"reset-fnos-admin",dir});err==nil{t.Fatal("reset non-admin user")}
}
