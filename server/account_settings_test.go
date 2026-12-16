package main

import (
	"testing"
)

func TestOwnAccountSettings(t *testing.T) {
	t.Setenv("SETUP_TOKEN","")
	t.Setenv("SITE_BASE_URL","")
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.handler()
	w := invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil)
	requireCode(t,w,200)
	old := w.Result().Cookies()[0]
	requireCode(t,invoke(h,"POST","/api/admin/users",`{"username":"occupied","password":"test-password","role":"user"}`,old),200)
	for _, tc := range []struct{ body string; code int }{
		{`{"username":"new_admin","currentPassword":"wrong-password"}`,401},
		{`{"username":"occupied","currentPassword":"test-password"}`,409},
		{`{"username":"a","currentPassword":"test-password"}`,400},
		{`{"username":"admin","currentPassword":"test-password"}`,400},
	} {
		requireCode(t,invoke(h,"PATCH","/api/auth/account",tc.body,old),tc.code)
	}
	if _, err := a.db.Exec("INSERT INTO tokens(user_id,token_hash,prefix,scope,created_at) VALUES(1,'account-token','prefix','manage','now')"); err != nil {
		t.Fatal(err)
	}
	w = invoke(h,"PATCH","/api/auth/account",`{"username":"new_admin","currentPassword":"test-password"}`,old)
	requireCode(t,w,200)
	current := w.Result().Cookies()[0]
	requireCode(t,invoke(h,"GET","/api/auth/me","",old),401)
	requireCode(t,invoke(h,"GET","/api/auth/me","",current),200)
	var name, role, hash string
	var count int
	if err := a.db.QueryRow("SELECT username,role,password_hash FROM users WHERE id=1").Scan(&name,&role,&hash); err != nil || name != "new_admin" || role != "admin" || !verifyPassword("test-password",hash) {
		t.Fatal("identity or password changed incorrectly")
	}
	if err := a.db.QueryRow("SELECT COUNT(*) FROM tokens WHERE user_id=1").Scan(&count); err != nil || count != 1 {
		t.Fatal("username-only change revoked API token")
	}
	w = invoke(h,"PATCH","/api/auth/account",`{"username":"new_admin","currentPassword":"test-password","newPassword":"another-password"}`,current)
	requireCode(t,w,200)
	if err := a.db.QueryRow("SELECT COUNT(*) FROM tokens WHERE user_id=1").Scan(&count); err != nil || count != 0 {
		t.Fatal("password change retained API token")
	}
	requireCode(t,invoke(h,"GET","/api/auth/me","",current),401)
}
