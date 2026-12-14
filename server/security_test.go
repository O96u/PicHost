package main
import (
 "encoding/json"
 "net/http"
 "io"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
)
func TestSecurityPolicies(t *testing.T){
 dir:=t.TempDir();a,e:=newApp(dir);if e!=nil{t.Fatal(e)};defer func(){a.db.Close()}()
 h:=a.handler();w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);c:=w.Result().Cookies()[0]
 w=invoke(h,"POST","/api/user/api-token/regenerate",`{"scope":"upload"}`,c);requireCode(t,w,200)
 var token struct{APIUploadToken string};if e=json.Unmarshal(w.Body.Bytes(),&token);e!=nil||token.APIUploadToken==""{t.Fatal("missing token")}
 req:=httptest.NewRequest("GET","/api/images",nil);req.Header.Set("Auth-Token",token.APIUploadToken);w=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,401)
 w=invoke(h,"POST","/api/user/api-token/regenerate",`{"scope":"manage"}`,c);requireCode(t,w,200);_ = json.Unmarshal(w.Body.Bytes(),&token)
 if u:=a.token(token.APIUploadToken,false);u==nil||u.Role!="user"{t.Fatal("management token inherited admin permissions")}
 w=invoke(h,"GET","/api/user/api-token","",c);requireCode(t,w,200);if strings.Contains(w.Body.String(),token.APIUploadToken){t.Fatal("token leaked")}
 requireCode(t,invoke(h,"PATCH","/api/settings",`{"allowRegistration":true,"unknown":true}`,c),400)
 if a.setting("allow_registration","false")!="false"{t.Fatal("partial settings write")}
 requireCode(t,invoke(h,"PATCH","/api/settings",`{"allowedRefererHosts":"allowed.example","loginVerificationMethod":"cap","capApiEndpoint":"https://cap.example","capSecret":"private-secret"}`,c),200)
 var value string;if e=a.db.QueryRow("SELECT value FROM settings WHERE key='capSecret'").Scan(&value);e!=nil||!strings.HasPrefix(value,"enc:v1:")||strings.Contains(value,"private-secret"){t.Fatal("secret not encrypted")}
 w=invoke(h,"GET","/api/settings","",c);requireCode(t,w,200);if strings.Contains(w.Body.String(),"private-secret"){t.Fatal("secret leaked")}
 key:="/images/2026/01/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.png"
 req=httptest.NewRequest("GET",key,nil);req.Header.Set("Referer","https://unapproved.example/");w=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,403)
 req=httptest.NewRequest("GET",key,nil);req.Header.Set("Referer","https://allowed.example/");w=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,404)
 if e=a.applyConfig(M{"siteBaseUrl":"https://site.example","imageBaseUrl":"https://img.example","domainSeparation":true});e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{url string;status int}{{"https://img.example/api/health",404},{"https://unknown.example/api/health",404},{"https://site.example/api/health",200},{"https://site.example"+key,404}}{
  req=httptest.NewRequest("GET",tc.url,nil);w=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,tc.status)
 }
 req=httptest.NewRequest("GET","http://127.0.0.1:6892/api/health",nil);req.RemoteAddr="127.0.0.1:12345";w=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,200)
 a.db.Close();a,e=newApp(dir);if e!=nil{t.Fatal(e)};if a.secretSetting("capSecret")!="private-secret"{t.Fatal("secret not restored on restart")}
 a.db.Close();if e=os.Remove(filepath.Join(dir,"secret.key"));e!=nil{t.Fatal(e)};if b,e:=newApp(dir);e==nil{b.db.Close();t.Fatal("missing encryption key accepted")}
}
func TestAdminUserManagement(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);c:=w.Result().Cookies()[0]
 requireCode(t,invoke(h,"POST","/api/admin/users",`{"username":"person","password":"test-password","role":"user"}`,c),200)
 requireCode(t,invoke(h,"GET","/api/admin/users","",nil),401)
 requireCode(t,invoke(h,"GET","/api/admin/users","",c),200)
 requireCode(t,invoke(h,"DELETE","/api/admin/users/1","",c),400)
 requireCode(t,invoke(h,"DELETE","/api/admin/users/2","",c),200)
 var count int;if e=a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count);e!=nil||count!=1{t.Fatal("unexpected user count")}
}

type verificationTransport func(*http.Request)(*http.Response,error)
func(f verificationTransport)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestExternalVerification(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 old:=verifyHTTP;defer func(){verifyHTTP=old}()
 req:=httptest.NewRequest("POST","https://site.example/api/auth/login",nil)
 verifyHTTP=&http.Client{Transport:verificationTransport(func(r *http.Request)(*http.Response,error){
  if r.URL.String()!="https://cap.example/siteverify"{t.Fatal("incorrect verifier URL")}
  var body map[string]string;if e:=json.NewDecoder(r.Body).Decode(&body);e!=nil||body["secret"]!="cap-test"||body["response"]!="test-token"{t.Fatal("incorrect verifier request")}
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader("{\"success\":true}")),Header:make(http.Header)},nil
 })}
 if e=a.applyConfig(M{"loginVerificationMethod":"cap","capApiEndpoint":"https://cap.example","capSecret":"cap-test"});e!=nil{t.Fatal(e)}
 if !a.verifyLogin(req,authBody{CapToken:"test-token"})||a.verifyLogin(req,authBody{}){t.Fatal("invalid cap validation")}
 verifyHTTP=&http.Client{Transport:verificationTransport(func(r *http.Request)(*http.Response,error){
  if r.URL.String()!="https://challenges.cloudflare.com/turnstile/v0/siteverify"{t.Fatal("incorrect turnstile URL")}
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader("{\"success\":true,\"hostname\":\"other.example\"}")),Header:make(http.Header)},nil
 })}
 if e=a.applyConfig(M{"loginVerificationMethod":"turnstile","turnstileSiteKey":"site-key","turnstileSecretKey":"test"});e!=nil{t.Fatal(e)}
 if a.verifyLogin(req,authBody{TurnstileToken:"test-token"}){t.Fatal("accepted wrong turnstile hostname")}
}
