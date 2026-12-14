package main

import (
 "encoding/json"
 "strings"
 "testing"
)

func TestInitializeAdmin(t *testing.T) {
 dir:=t.TempDir()
 if err:=initializeAdmin(dir,strings.NewReader(`{"username":"admin","password":"test-pass-123"}`));err!=nil{t.Fatal(err)}
 if err:=initializeAdmin(dir,strings.NewReader(`{"username":"different","password":"other-pass-123"}`));err!=nil{t.Fatal(err)}
 a,err:=newApp(dir);if err!=nil{t.Fatal(err)};defer a.db.Close()
 var name,role,hash string
 if err=a.db.QueryRow("SELECT username,role,password_hash FROM users").Scan(&name,&role,&hash);err!=nil{t.Fatal(err)}
 if name!="admin"||role!="admin"||!verifyPassword("test-pass-123",hash)||verifyPassword("other-pass-123",hash){t.Fatal("administrator was not securely preserved")}
 if a.setting("allow_registration","true")!="false"{t.Fatal("registration must default to disabled")}
 var count int;if err=a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count);err!=nil||count!=1{t.Fatal("unexpected account count")}
}

func TestInitializeAdminRejectsBadCredentials(t *testing.T) {
 for _,b:=range []authBody{{Username:"a",Password:"test-pass-123"},{Username:"admin",Password:"short"}}{
  raw,_:=json.Marshal(b);dir:=t.TempDir()
  if err:=initializeAdmin(dir,strings.NewReader(string(raw)));err==nil{t.Fatal("invalid credentials accepted")}
  a,err:=newApp(dir);if err!=nil{t.Fatal(err)};if a.initialized(){t.Fatal("invalid account created")};a.db.Close()
 }
}

func TestInitializeAdminRegistrationPreserved(t *testing.T) {
 for _,enabled:=range []bool{false,true}{
  dir:=t.TempDir()
  raw,_:=json.Marshal(authBody{Username:"admin",Password:"test-pass-123",AllowRegistration:enabled})
  if e:=initializeAdmin(dir,strings.NewReader(string(raw)));e!=nil{t.Fatal(e)}
  raw,_=json.Marshal(authBody{Username:"other",Password:"other-pass-123",AllowRegistration:!enabled})
  if e:=initializeAdmin(dir,strings.NewReader(string(raw)));e!=nil{t.Fatal(e)}
  a,e:=newApp(dir);if e!=nil{t.Fatal(e)}
  got:=a.setting("allow_registration","")=="true";a.db.Close()
  if got!=enabled{t.Fatal("registration changed during reinstall")}
 }
}
