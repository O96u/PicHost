package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResetAdminOffline(t *testing.T) {
	dir := t.TempDir()
	if err := initializeAdmin(dir, strings.NewReader(`{"username":"admin","password":"old-password"}`)); err != nil {
		t.Fatal(err)
	}
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	if err = a.db.QueryRow("SELECT id FROM users WHERE username='admin'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"UPDATE user_policies SET disabled=1,quota_bytes=123 WHERE user_id=(SELECT id FROM users WHERE username='admin')",
		"INSERT INTO sessions(token_hash,user_id,expires) VALUES('session',(SELECT id FROM users WHERE username='admin'),9999999999)",
		"INSERT INTO tokens(user_id,token_hash,prefix,scope,created_at) VALUES((SELECT id FROM users WHERE username='admin'),'token','prefix','manage','now')",
		"INSERT INTO token_secrets(token_hash,ciphertext) VALUES('token','ciphertext')",
	} {
		if _, err = a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	a.db.Close()
	if err = resetAdmin(dir, strings.NewReader(`{"newUsername":"recovered","password":"new-password"}`)); err != nil {
		t.Fatal(err)
	}
	a, err = newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	var gotID, quota int64
	var name, role, hash string
	var disabled int
	if err = a.db.QueryRow("SELECT u.id,u.username,u.role,u.password_hash,p.disabled,p.quota_bytes FROM users u JOIN user_policies p ON p.user_id=u.id").Scan(&gotID,&name,&role,&hash,&disabled,&quota); err != nil {
		t.Fatal(err)
	}
	if gotID != id || name != "recovered" || role != "admin" || disabled != 0 || quota != 123 || !verifyPassword("new-password",hash) || verifyPassword("old-password",hash) {
		t.Fatal("administrator identity, policy or password recovery incorrect")
	}
	for _, table := range []string{"sessions","tokens","token_secrets"} {
		var n int
		if err = a.db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("old credentials retained in %s: %d %v",table,n,err)
		}
	}
}

func TestResetAdminRejectsAmbiguityAndCollision(t *testing.T) {
	dir := t.TempDir()
	if err := initializeAdmin(dir, strings.NewReader(`{"username":"admin","password":"old-password"}`)); err != nil {
		t.Fatal(err)
	}
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('operator','unused','admin'),('ordinary','unused','user')"); err != nil {
		t.Fatal(err)
	}
	a.db.Close()
	for _, raw := range []string{
		`{"password":"new-password"}`,
		`{"username":"ordinary","password":"new-password"}`,
		`{"username":"admin","newUsername":"operator","password":"new-password"}`,
		`{"username":"admin","password":"short"}`,
	} {
		if err = resetAdmin(dir, strings.NewReader(raw)); err == nil {
			t.Fatalf("accepted invalid recovery: %s",raw)
		}
	}
	if err = resetAdmin(dir, strings.NewReader(`{"username":"admin","password":"new-password"}`)); err != nil {
		t.Fatal(err)
	}
	a, err = newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	var hash string
	if err = a.db.QueryRow("SELECT password_hash FROM users WHERE username='operator'").Scan(&hash); err != nil || hash != "unused" {
		t.Fatal("other administrator modified")
	}
}

func TestResetAdminNeverCreatesDatabase(t *testing.T) {
	dir := t.TempDir()
	if err := resetAdmin(dir, strings.NewReader(`{"password":"new-password"}`)); err == nil {
		t.Fatal("accepted missing database")
	}
	if _, err := os.Stat(filepath.Join(dir,"pichost-v2.db")); !os.IsNotExist(err) {
		t.Fatal("created a database")
	}
}
