package main
import (
 "bytes"
 "image"
 "image/png"
 "encoding/json"
 "mime/multipart"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
)
func invoke(h http.Handler,method,path,body string,c *http.Cookie)*httptest.ResponseRecorder{
 req:=httptest.NewRequest(method,path,strings.NewReader(body));if body!=""{req.Header.Set("Content-Type","application/json")};if c!=nil{req.AddCookie(c)};w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w
}
func requireCode(t *testing.T,w *httptest.ResponseRecorder,code int){t.Helper();if w.Code!=code{t.Fatalf("status %d expected %d: %s",w.Code,code,w.Body.String())}}
func TestCore(t *testing.T){
 t.Setenv("SETUP_TOKEN","");t.Setenv("SITE_BASE_URL","")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 requireCode(t,invoke(h,"GET","/api/health","",nil),200)
 requireCode(t,invoke(h,"GET","/api/images","",nil),401)
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password","allowRegistration":true}`,nil);requireCode(t,w,200);cookies:=w.Result().Cookies();if len(cookies)!=1{t.Fatal("missing session")};cookie:=cookies[0]
 requireCode(t,invoke(h,"POST","/api/setup",`{"username":"second","password":"test-password"}`,nil),403)
 requireCode(t,invoke(h,"GET","/api/auth/me","",cookie),200)
 var token string;if e=a.db.QueryRow("SELECT token_hash FROM sessions").Scan(&token);e!=nil||token==cookie.Value||token!=digest(cookie.Value){t.Fatal("session token stored incorrectly")}
 w=invoke(h,"POST","/api/tags",`{"name":"test","color":"#64748b"}`,cookie);requireCode(t,w,200)
 var fixture bytes.Buffer;if e=png.Encode(&fixture,image.NewRGBA(image.Rect(0,0,8,8)));e!=nil{t.Fatal(e)}
 var buf bytes.Buffer;mw:=multipart.NewWriter(&buf);p,e:=mw.CreateFormFile("files","test.png");if e!=nil{t.Fatal(e)};_,_=p.Write(fixture.Bytes());_ = mw.WriteField("tagNames",`["test"]`);_ = mw.Close()
 req:=httptest.NewRequest("POST","/api/images/upload",&buf);req.Header.Set("Content-Type",mw.FormDataContentType());req.AddCookie(cookie);w=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,200)
 var result struct{Items []struct{Key string;Tags []M}};if e=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||len(result.Items)!=1||len(result.Items[0].Tags)!=1{t.Fatalf("upload response: %s",w.Body.String())};key:=result.Items[0].Key
 requireCode(t,invoke(h,"GET","/"+key,"",nil),200)
 requireCode(t,invoke(h,"GET","/thumb/"+key,"",nil),200)
 requireCode(t,invoke(h,"GET","/api/images?limit=30","",cookie),200)
 requireCode(t,invoke(h,"PATCH","/api/images/details",`{"key":"`+key+`","displayName":"Custom Gallery Name"}`,cookie),200)
 for _,path:=range []string{"/api/images/search?q=custom+gallery","/api/images/search?q=test.png","/api/images?tagIds=1"}{w=invoke(h,"GET",path,"",cookie);requireCode(t,w,200);var list struct{Total int;Items []M};if e=json.Unmarshal(w.Body.Bytes(),&list);e!=nil||list.Total!=1||len(list.Items)!=1||list.Items[0]["key"]!=key{t.Fatalf("gallery filter mismatch: %s %s",path,w.Body.String())}}
 hash,e:=passwordHash("other-password");if e!=nil{t.Fatal(e)};res,e:=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES(?,?,'user')","other",hash);if e!=nil{t.Fatal(e)};id,_:=res.LastInsertId()
 session:=httptest.NewRecorder();if e=a.createSession(session,httptest.NewRequest("GET","/",nil),&user{ID:id,Username:"other",Role:"user"});e!=nil{t.Fatal(e)};other:=session.Result().Cookies()[0]
 w=invoke(h,"GET","/api/images/search?q=custom+gallery","",other);requireCode(t,w,200);var hidden struct{Total int};if e=json.Unmarshal(w.Body.Bytes(),&hidden);e!=nil||hidden.Total!=0{t.Fatal("search leaked another user image")}
 requireCode(t,invoke(h,"DELETE","/api/images?key="+key,"",other),403)
 requireCode(t,invoke(h,"DELETE","/api/images?key="+key,"",cookie),200)
 requireCode(t,invoke(h,"GET","/"+key,"",nil),404)
 requireCode(t,invoke(h,"GET","/api/images/trash","",cookie),200)
 requireCode(t,invoke(h,"POST","/api/images/trash/restore?key="+key,"",other),403)
 requireCode(t,invoke(h,"POST","/api/images/trash/restore?key="+key,"",cookie),200)
 requireCode(t,invoke(h,"GET","/"+key,"",nil),200)
 requireCode(t,invoke(h,"DELETE","/api/images?key="+key,"",cookie),200)
 requireCode(t,invoke(h,"DELETE","/api/images/trash?key="+key,"",cookie),200)
 requireCode(t,invoke(h,"GET","/"+key,"",nil),404)
 requireCode(t,invoke(h,"POST","/api/auth/logout","",cookie),200)
 requireCode(t,invoke(h,"GET","/api/auth/me","",cookie),401)
 requireCode(t,invoke(h,"GET","/api/admin/backup/jobs","",nil),401)
}
func TestRejectV1(t *testing.T){
 dir:=t.TempDir();if e:=os.WriteFile(filepath.Join(dir,"pichost.db"),[]byte("old"),0600);e!=nil{t.Fatal(e)}
 if a,e:=newApp(dir);e==nil{a.db.Close();t.Fatal("accepted v1 directory")}
}
func TestCaptchaSingleUse(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 w:=invoke(a.handler(),"GET","/api/auth/captcha","",nil);requireCode(t,w,200);var data struct{ID string};_ = json.Unmarshal(w.Body.Bytes(),&data)
 target:=float64(a.captchas[data.ID].target);if !a.checkCaptcha(data.ID,target,false)||!a.checkCaptcha(data.ID,target,true)||a.checkCaptcha(data.ID,target,true){t.Fatal("captcha replay")}
}
