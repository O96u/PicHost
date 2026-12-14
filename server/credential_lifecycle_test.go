package main

import (
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)

func TestCredentialLifecycle(t *testing.T){
 t.Setenv("SETUP_TOKEN","")
 t.Setenv("SITE_BASE_URL","")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 h:=a.handler()
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200)
 admin:=w.Result().Cookies()[0]
 requireCode(t,invoke(h,"POST","/api/admin/users",`{"username":"operator","password":"test-password","role":"admin"}`,admin),200)
 var id int64
 if e=a.db.QueryRow("SELECT id FROM users WHERE username='operator'").Scan(&id);e!=nil{t.Fatal(e)}
 path:=fmt.Sprintf("/api/admin/users/%d",id)
 login:=func(password string,want int)*http.Cookie{
  t.Helper()
  // Supply a confirmed, one-use challenge without bypassing the login handler.
  cid:=randomToken(16)
  a.mu.Lock();a.captchas[cid]=challenge{target:50,until:time.Now().Add(time.Minute),confirmed:true};a.mu.Unlock()
  req:=fmt.Sprintf(`{"username":"operator","password":%q,"captchaId":%q,"captchaPosition":50}`,password,cid)
  // Use independent client IPs to avoid testing the rate limiter here.
  r:=httptest.NewRequest("POST","/api/auth/login",strings.NewReader(req))
  r.RemoteAddr=fmt.Sprintf("192.0.2.%d:12345",len(cid)+len(password))
  r.Header.Set("Content-Type","application/json")
  res:=httptest.NewRecorder();h.ServeHTTP(res,r);requireCode(t,res,want)
  if want!=200{return nil}
  return res.Result().Cookies()[0]
 }
 generate:=func(c *http.Cookie,scope string)string{
  t.Helper()
  res:=invoke(h,"POST","/api/user/api-token/regenerate",`{"scope":"`+scope+`"}`,c);requireCode(t,res,200)
  var v struct{APIUploadToken string};if e:=json.Unmarshal(res.Body.Bytes(),&v);e!=nil||v.APIUploadToken==""{t.Fatal("missing token")}
  return v.APIUploadToken
 }
 tokenCode:=func(raw string,want int){
  t.Helper()
  req:=httptest.NewRequest("GET","/api/images",nil);req.Header.Set("Auth-Token",raw)
  res:=httptest.NewRecorder();h.ServeHTTP(res,req);requireCode(t,res,want)
 }
 revoked:=func(c *http.Cookie,raw string){
  t.Helper();requireCode(t,invoke(h,"GET","/api/auth/me","",c),401);tokenCode(raw,401)
  if a.token(raw,true)!=nil{t.Fatal("revoked token still usable for upload")}
 }
 c1,c2:=login("test-password",200),login("test-password",200)
 raw:=generate(c1,"manage")
 requireCode(t,invoke(h,"GET","/api/admin/users","",c1),200);tokenCode(raw,200)
 requireCode(t,invoke(h,"PATCH",path,`{"role":"user"}`,admin),200)
 revoked(c1,raw);revoked(c2,raw)
 c1=login("test-password",200)
 requireCode(t,invoke(h,"GET","/api/admin/users","",c1),403)
 raw=generate(c1,"manage")
 requireCode(t,invoke(h,"PATCH",path,`{"role":"admin"}`,admin),200)
 revoked(c1,raw)
 c1=login("test-password",200)
 requireCode(t,invoke(h,"GET","/api/admin/users","",c1),200)
 raw=generate(c1,"manage")
 requireCode(t,invoke(h,"PATCH",path,`{"disabled":true}`,admin),200)
 revoked(c1,raw);login("test-password",401)
 requireCode(t,invoke(h,"PATCH",path,`{"disabled":false}`,admin),200)
 revoked(c1,raw)
 c1=login("test-password",200);raw=generate(c1,"manage")
 requireCode(t,invoke(h,"PATCH",path,`{"password":"reset-password"}`,admin),200)
 revoked(c1,raw);login("test-password",401)
 c1,c2=login("reset-password",200),login("reset-password",200)
 raw=generate(c1,"manage")
 w=invoke(h,"PATCH","/api/auth/password",`{"currentPassword":"reset-password","newPassword":"changed-password"}`,c1);requireCode(t,w,200)
 revoked(c1,raw);revoked(c2,raw)
 c1=w.Result().Cookies()[0];requireCode(t,invoke(h,"GET","/api/auth/me","",c1),200)
 old:=generate(c1,"manage");raw=generate(c1,"manage");tokenCode(old,401);tokenCode(raw,200)
 requireCode(t,invoke(h,"PATCH","/api/user/api-token",`{"scope":"upload"}`,c1),200)
 tokenCode(raw,401);if a.token(raw,true)==nil{t.Fatal("upload token lost upload access")}
 requireCode(t,invoke(h,"DELETE","/api/user/api-token","",c1),200);tokenCode(raw,401)
 if a.token(raw,true)!=nil{t.Fatal("deleted token accepted")}
 raw=generate(c1,"manage")
 c2=login("changed-password",200)
 requireCode(t,invoke(h,"POST","/api/auth/logout","",c1),200)
 requireCode(t,invoke(h,"GET","/api/auth/me","",c1),401)
 requireCode(t,invoke(h,"GET","/api/auth/me","",c2),200);tokenCode(raw,200)
 if _,e=a.db.Exec("UPDATE sessions SET expires=? WHERE token_hash=?",time.Now().Unix()-1,digest(c2.Value));e!=nil{t.Fatal(e)}
 requireCode(t,invoke(h,"GET","/api/auth/me","",c2),401)
 requireCode(t,invoke(h,"DELETE",path,"",admin),200);tokenCode(raw,401)
 requireCode(t,invoke(h,"GET","/api/auth/me","",admin),200)
}

// Block the body after the initial auth check, then revoke the credential
// before allowing the handler to reach its mutation boundary.
type credentialGateReader struct{started,release chan struct{}; body *strings.Reader; entered bool}
func(g *credentialGateReader)Read(p []byte)(int,error){
 if !g.entered{g.entered=true;close(g.started);<-g.release}
 return g.body.Read(p)
}
func TestRevokedCredentialCannotFinishPendingWrite(t *testing.T){
 t.Setenv("SETUP_TOKEN","");t.Setenv("SITE_BASE_URL","")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);admin:=w.Result().Cookies()[0]
 requireCode(t,invoke(h,"POST","/api/admin/users",`{"username":"operator","password":"test-password","role":"admin"}`,admin),200)
 var id int64;if e=a.db.QueryRow("SELECT id FROM users WHERE username='operator'").Scan(&id);e!=nil{t.Fatal(e)}
 path:=fmt.Sprintf("/api/admin/users/%d",id)
 for _,tc:=range []struct{method,path,body string}{
  {"PATCH","/api/settings",`{"siteName":"Unauthorized"}`},
  {"POST","/api/settings/api-token/regenerate",`{"scope":"manage"}`},
  {"POST","/api/tags",`{"name":"Unauthorized"}`},
  {"PATCH","/api/user/settings",`{"autoDeleteDays":30}`},
  {"POST","/api/images/batch-delete",`{"keys":["images/2026/01/00000000000000000000000000000001.png"]}`},
  {"POST","/api/images/trash/restore",`{"key":"images/2026/01/00000000000000000000000000000001.png"}`},
  {"PATCH","/api/images/details",`{"key":"images/2026/01/00000000000000000000000000000001.png","displayName":"Unauthorized"}`},
 }{
  t.Run(tc.path,func(t *testing.T){
   requireCode(t,invoke(h,"PATCH",path,`{"role":"admin"}`,admin),200)
   s:=httptest.NewRecorder();if e:=a.createSession(s,httptest.NewRequest("GET","/",nil),&user{ID:id,Username:"operator",Role:"admin"});e!=nil{t.Fatal(e)}
   c:=s.Result().Cookies()[0]
   gate:=&credentialGateReader{started:make(chan struct{}),release:make(chan struct{}),body:strings.NewReader(tc.body)}
   req:=httptest.NewRequest(tc.method,tc.path,gate);req.Header.Set("Content-Type","application/json");req.AddCookie(c)
   res:=httptest.NewRecorder();done:=make(chan struct{})
   go func(){h.ServeHTTP(res,req);close(done)}()
   select{case <-gate.started:case <-done:t.Fatalf("handler returned before body read: %d",res.Code);case <-time.After(5*time.Second):close(gate.release);<-done;t.Fatal("body was not read")}
   // Demotion revokes the exact session that passed the first check.
   demote:=invoke(h,"PATCH",path,`{"role":"user"}`,admin)
   close(gate.release);<-done;requireCode(t,demote,200);requireCode(t,res,401)
  })
 }
 if a.setting("siteName","PicHost")!="PicHost"{t.Fatal("stale administrator changed site name")}
 var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM tags WHERE user_id=?",id).Scan(&n);e!=nil||n!=0{t.Fatal("stale session created tag")}
 if e=a.db.QueryRow("SELECT COUNT(*) FROM tokens WHERE user_id=?",id).Scan(&n);e!=nil||n!=0{t.Fatal("stale session regenerated token")}
 if a.retention(id)!=0{t.Fatal("stale session changed retention")}
}
