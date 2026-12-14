package main

import (
 "bytes"
 "encoding/json"
 "fmt"
 "image/color"
 "io"
 "mime/multipart"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync"
 "testing"
)

func TestStorageVisibilityAndHistoricalImages(t *testing.T){
 t.Setenv("SETUP_TOKEN","");t.Setenv("SITE_BASE_URL","")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);admin:=w.Result().Cookies()[0]
 account:=func(name string)*http.Cookie{
  t.Helper()
  requireCode(t,invoke(h,"POST","/api/admin/users",fmt.Sprintf(`{"username":%q,"password":"test-password","role":"user"}`,name),admin),200)
  var id int64;if e:=a.db.QueryRow("SELECT id FROM users WHERE username=?",name).Scan(&id);e!=nil{t.Fatal(e)}
  s:=httptest.NewRecorder();if e:=a.createSession(s,httptest.NewRequest("GET","/",nil),&user{ID:id,Username:name,Role:"user"});e!=nil{t.Fatal(e)};return s.Result().Cookies()[0]
 }
 alice,bob:=account("alice"),account("bob")
 var aliceID int64;if e=a.db.QueryRow("SELECT id FROM users WHERE username='alice'").Scan(&aliceID);e!=nil{t.Fatal(e)}
 // Real HTTP S3 fixture: uploads, reads, thumbnails and purges remain
 // functional even after the owner loses permission to upload to that node.
 var mu sync.Mutex
 objects:=map[string][]byte{}
 remote:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  mu.Lock();defer mu.Unlock()
  switch r.Method{
  case "PUT":data,e:=io.ReadAll(r.Body);if e!=nil{w.WriteHeader(500);return};objects[r.URL.Path]=data;w.Header().Set("ETag",`"test"`);w.WriteHeader(200)
  case "GET","HEAD":data,ok:=objects[r.URL.Path];if !ok{w.WriteHeader(404);return};w.Header().Set("Content-Type","image/png");w.Header().Set("Content-Length",fmt.Sprint(len(data)));if r.Method=="GET"{_,_=w.Write(data)}
  case "DELETE":delete(objects,r.URL.Path);w.WriteHeader(204)
  default:w.WriteHeader(405)
  }
 }))
 defer remote.Close()
 create:=func(name,bucket string)string{
  t.Helper()
  body,_:=json.Marshal(M{"type":"s3","name":name,"config":M{"endpoint":remote.URL,"bucket":bucket,"region":"us-east-1","forcePathStyle":true},"secrets":M{"accessKeyId":"private-key","secretAccessKey":"private-secret"}})
  w:=invoke(h,"POST","/api/admin/storage",string(body),admin);requireCode(t,w,200)
  var out struct{ID string};if e:=json.Unmarshal(w.Body.Bytes(),&out);e!=nil||out.ID==""{t.Fatal("missing backend ID")};return out.ID
 }
 assigned,hidden:=create("Assigned storage","assigned-bucket"),create("Hidden storage","hidden-bucket")
 assertList:=func(c *http.Cookie,target string,want map[string]bool){
  t.Helper()
  res:=invoke(h,"GET","/api/storage-backends","",c);requireCode(t,res,200)
  var data struct{DefaultUploadBackendID string;Backends []struct{ID,Name,Type string;UploadAllowed,Enabled bool}}
  if e:=json.Unmarshal(res.Body.Bytes(),&data);e!=nil||data.DefaultUploadBackendID!=target||len(data.Backends)!=len(want){t.Fatalf("unexpected visible storage: %s",res.Body.String())}
  for _,b:=range data.Backends{allowed,ok:=want[b.ID];if !ok||allowed!=b.UploadAllowed{t.Fatalf("incorrect permission for %s: %s",b.ID,res.Body.String())}}
  for _,s:=range []string{`"config"`,`"secret"`,`"secretsMasked"`,`"health"`,`"capacity"`,`"quotaBytes"`,`"publicUrl"`,`"verification"`,"private-secret","private-key","assigned-bucket","hidden-bucket"}{if strings.Contains(res.Body.String(),s){t.Fatalf("storage metadata leaked: %s",s)}}
 }
 requireCode(t,invoke(h,"GET","/api/storage-backends","",nil),401)
 assertList(admin,"local",map[string]bool{"local":true,assigned:true,hidden:true})
 assertList(alice,"local",map[string]bool{"local":true})
 assertList(bob,"local",map[string]bool{"local":true})
 requireCode(t,invoke(h,"GET","/api/admin/storage","",alice),403)
 bind:=func(id string){t.Helper();requireCode(t,invoke(h,"PATCH",fmt.Sprintf("/api/admin/users/%d",aliceID),fmt.Sprintf(`{"backendId":%q}`,id),admin),200)}
 upload:=func(c *http.Cookie,id,token string,want int)string{
  t.Helper()
  var buf bytes.Buffer;mw:=multipart.NewWriter(&buf);part,e:=mw.CreateFormFile("file","fixture.png");if e!=nil{t.Fatal(e)}
  if _,e=part.Write(fixturePNG(t,color.White));e!=nil{t.Fatal(e)}
  if id!=""{if e=mw.WriteField("backendId",id);e!=nil{t.Fatal(e)}}
  if e=mw.Close();e!=nil{t.Fatal(e)}
  req:=httptest.NewRequest("POST","/api/images/upload",&buf);req.Header.Set("Content-Type",mw.FormDataContentType());if c!=nil{req.AddCookie(c)};if token!=""{req.Header.Set("Auth-Token",token)}
  out:=httptest.NewRecorder();h.ServeHTTP(out,req);requireCode(t,out,want)
  if want!=200{if !strings.Contains(out.Body.String(),`"FORBIDDEN"`){t.Fatalf("expected forbidden upload: %s",out.Body.String())};return ""}
  var data struct{Items []struct{Key string;Storage struct{ID string}}};if e=json.Unmarshal(out.Body.Bytes(),&data);e!=nil||len(data.Items)!=1||data.Items[0].Storage.ID!=id{t.Fatalf("incorrect upload destination: %s",out.Body.String())};return data.Items[0].Key
 }
 localKey:=upload(alice,"local","",200)
 bind(assigned)
 assertList(alice,assigned,map[string]bool{"local":false,assigned:true})
 assertList(bob,"local",map[string]bool{"local":true})
 upload(alice,hidden,"",400);upload(alice,"local","",400)
 w=invoke(h,"POST","/api/user/api-token/regenerate",`{"scope":"manage"}`,alice);requireCode(t,w,200)
 var tok struct{APIUploadToken string};if e=json.Unmarshal(w.Body.Bytes(),&tok);e!=nil||tok.APIUploadToken==""{t.Fatal("missing token")}
 upload(nil,hidden,tok.APIUploadToken,400);upload(nil,"local",tok.APIUploadToken,400)
 remoteKey:=upload(nil,assigned,tok.APIUploadToken,200)
 bind("")
 assertList(alice,"local",map[string]bool{"local":true,assigned:false})
 assertList(bob,"local",map[string]bool{"local":true})
 upload(alice,assigned,"",400)
 // Switching the global default affects unbound accounts, not bound ones.
 requireCode(t,invoke(h,"PATCH","/api/admin/storage/"+hidden,`{"isDefault":true}`,admin),200)
 assertList(bob,hidden,map[string]bool{hidden:true})
 assertList(alice,hidden,map[string]bool{"local":false,assigned:false,hidden:true})
 bind("local")
 assertList(alice,"local",map[string]bool{"local":true,assigned:false})
 requireCode(t,invoke(h,"PATCH","/api/admin/storage/"+assigned,`{"enabled":false}`,admin),200)
 assertList(alice,"local",map[string]bool{"local":true,assigned:false})
 assertList(bob,hidden,map[string]bool{hidden:true})
 for _,key:=range []string{localKey,remoteKey}{
  requireCode(t,invoke(h,"GET","/"+key,"",nil),200)
  requireCode(t,invoke(h,"GET","/thumb/"+key,"",nil),200)
 }
 w=invoke(h,"GET","/api/images?backendId="+assigned,"",alice);requireCode(t,w,200)
 var list struct{Total int;Items []struct{Key string}};if e=json.Unmarshal(w.Body.Bytes(),&list);e!=nil||list.Total!=1||len(list.Items)!=1||list.Items[0].Key!=remoteKey{t.Fatal("historical gallery filter lost image")}
 w=invoke(h,"GET","/api/images?backendId="+assigned,"",bob);requireCode(t,w,200);list.Total=-1;if e=json.Unmarshal(w.Body.Bytes(),&list);e!=nil||list.Total!=0{t.Fatal("foreign backend filter exposed image")}
 requireCode(t,invoke(h,"DELETE","/api/images?key="+remoteKey,"",alice),200)
 assertList(alice,"local",map[string]bool{"local":true,assigned:false})
 requireCode(t,invoke(h,"POST","/api/images/trash/restore?key="+remoteKey,"",alice),200)
 requireCode(t,invoke(h,"GET","/"+remoteKey,"",nil),200)
 requireCode(t,invoke(h,"DELETE","/api/images?key="+remoteKey,"",alice),200)
 requireCode(t,invoke(h,"DELETE","/api/images/trash?key="+remoteKey,"",alice),200)
 assertList(alice,"local",map[string]bool{"local":true})
 requireCode(t,invoke(h,"GET","/"+remoteKey,"",nil),404)
}
