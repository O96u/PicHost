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
 "strconv"
 "strings"
 "testing"
)

func deliveryRequest(h http.Handler,method,target,referer string,cookie *http.Cookie,body string)*httptest.ResponseRecorder{
 req:=httptest.NewRequest(method,target,strings.NewReader(body))
 if referer!=""{req.Header.Set("Referer",referer)}
 if cookie!=nil{req.AddCookie(cookie)}
 if body!=""{req.Header.Set("Content-Type","application/json")}
 w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w
}
func deliveryUpload(t *testing.T,h http.Handler,cookie *http.Cookie,raw []byte)string{
 t.Helper()
 var buf bytes.Buffer;mw:=multipart.NewWriter(&buf);part,e:=mw.CreateFormFile("image","delivery.png");if e!=nil{t.Fatal(e)}
 if _,e=part.Write(raw);e!=nil{t.Fatal(e)};if e=mw.Close();e!=nil{t.Fatal(e)}
 req:=httptest.NewRequest("POST","https://admin.example/api/images/upload",&buf);req.Header.Set("Content-Type",mw.FormDataContentType());req.AddCookie(cookie)
 w:=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,200)
 var result struct{Items []struct{Key,URL,ThumbnailURL string}}
 if e=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||len(result.Items)!=1{t.Fatalf("invalid upload result: %s",w.Body.String())}
 item:=result.Items[0];if item.URL!="https://img.example/"+item.Key||!strings.HasPrefix(item.ThumbnailURL,"https://img.example/thumb/"+item.Key){t.Fatal("wrong delivery origin")}
 return item.Key
}
func deliverySetup(t *testing.T)(*app,http.Handler,*http.Cookie){
 t.Helper();a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};t.Cleanup(func(){a.db.Close()})
 h:=a.handler();w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200)
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true});e!=nil{t.Fatal(e)}
 return a,h,w.Result().Cookies()[0]
}
func deliveryCreate(t *testing.T,h http.Handler,cookie *http.Cookie,config M)string{
 t.Helper();raw,_:=json.Marshal(config)
 w:=deliveryRequest(h,"POST","https://admin.example/api/admin/storage","",cookie,string(raw));requireCode(t,w,200)
 var out struct{ID string};if e:=json.Unmarshal(w.Body.Bytes(),&out);e!=nil||out.ID==""{t.Fatal("missing backend ID")}
 return out.ID
}
func exerciseDelivery(t *testing.T,a *app,h http.Handler,cookie *http.Cookie,id string,public bool,raw []byte)string{
 t.Helper()
 api:="https://admin.example/api/admin/storage/"+id
 key:=deliveryUpload(t,h,cookie,raw);img:="https://img.example/"+key;thumb:="https://img.example/thumb/"+key
 w:=deliveryRequest(h,"GET",img,"",nil,"");requireCode(t,w,200);if !bytes.Equal(w.Body.Bytes(),raw){t.Fatal("proxy bytes mismatch")}
 requireCode(t,deliveryRequest(h,"HEAD",img,"",nil,""),200)
 requireCode(t,deliveryRequest(h,"GET",thumb,"",nil,""),200)
 requireCode(t,deliveryRequest(h,"GET","https://admin.example/"+key,"",nil,""),404)
 requireCode(t,deliveryRequest(h,"GET","https://img.example/api/health","",nil,""),404)
 requireCode(t,deliveryRequest(h,"GET","https://third.example/"+key,"",nil,""),404)
 if public{
  for _,bad:=range []string{"https://img.example","http://ADMIN.example.:99/other","https://account.r2.cloudflarestorage.com","https://cdn.example/?x=1","https://cdn.example/a/../b"}{
   patch,_:=json.Marshal(M{"servingMode":"public","publicUrl":bad});requireCode(t,deliveryRequest(h,"PATCH",api,"",cookie,string(patch)),400)
  }
  requireCode(t,deliveryRequest(h,"PATCH",api,"",cookie,`{"servingMode":"public","publicUrl":"https://cdn.example/root"}`),200)
  for _,method:=range []string{"GET","HEAD"}{w=deliveryRequest(h,method,img,"",nil,"");requireCode(t,w,302);if w.Header().Get("Location")!="https://cdn.example/root/prefix/"+key||w.Header().Get("Cache-Control")!="no-store"{t.Fatal("bad redirect or caching")}}
  requireCode(t,deliveryRequest(h,"GET",thumb,"",nil,""),200)
  if e:=a.applyConfig(M{"imageBaseUrl":"https://cdn.example"});e==nil{t.Fatal("domain edit allowed redirect loop")}
  // Simulate existing conflicting database from an old release.
  if _,e:=a.db.Exec("UPDATE storage_backends SET public_url=? WHERE id=?","https://img.example",id);e!=nil{t.Fatal(e)}
  requireCode(t,deliveryRequest(h,"GET",img,"",nil,""),200)
  if _,e:=a.db.Exec("UPDATE storage_backends SET public_url=? WHERE id=?","https://cdn.example/root",id);e!=nil{t.Fatal(e)}
 }else{requireCode(t,deliveryRequest(h,"PATCH",api,"",cookie,`{"servingMode":"public","publicUrl":"https://cdn.example"}`),400)}
 if e:=a.applyConfig(M{"allowedRefererHosts":"blog.example"});e!=nil{t.Fatal(e)}
 requireCode(t,deliveryRequest(h,"GET",img,"https://evil.example/",nil,""),403)
 requireCode(t,deliveryRequest(h,"GET",thumb,"https://evil.example/",nil,""),403)
 w=deliveryRequest(h,"GET",img,"https://blog.example/",nil,"");requireCode(t,w,200)
 if !bytes.Equal(w.Body.Bytes(),raw)||w.Header().Get("Cloudflare-CDN-Cache-Control")!="no-store"{t.Fatal("hotlink proxy fallback failed")}
 if e:=a.applyConfig(M{"allowedRefererHosts":""});e!=nil{t.Fatal(e)}
 requireCode(t,deliveryRequest(h,"DELETE","https://admin.example/api/images?key="+key,"",cookie,""),200)
 requireCode(t,deliveryRequest(h,"GET",img,"",nil,""),404)
 requireCode(t,deliveryRequest(h,"GET",thumb,"",nil,""),404)
 body,_:=json.Marshal(M{"keys":[]string{key}})
 requireCode(t,deliveryRequest(h,"POST","https://admin.example/api/images/trash/restore","",cookie,string(body)),200)
 w=deliveryRequest(h,"GET",img,"",nil,"");if public{requireCode(t,w,302)}else{requireCode(t,w,200)}
 requireCode(t,deliveryRequest(h,"GET",thumb,"",nil,""),200)
 requireCode(t,deliveryRequest(h,"DELETE","https://admin.example/api/images?key="+key,"",cookie,""),200)
 requireCode(t,deliveryRequest(h,"DELETE","https://admin.example/api/images/trash?key="+key,"",cookie,""),200)
 requireCode(t,deliveryRequest(h,"GET",img,"",nil,""),404)
 requireCode(t,deliveryRequest(h,"GET",thumb,"",nil,""),404)
 return key
}
func TestStorageProviderDeliveryMatrix(t *testing.T){
 cases:=[]struct{name,host,region string;pathStyle bool}{
  {"Cloudflare_R2","account.r2.cloudflarestorage.com","auto",true},
  {"Alibaba_OSS","oss-cn-hangzhou.aliyuncs.com","cn-hangzhou",false},
  {"Tencent_COS","cos.ap-guangzhou.myqcloud.com","ap-guangzhou",false},
  {"Amazon_S3","s3.us-east-1.amazonaws.com","us-east-1",false},
  {"MinIO","minio.example","us-east-1",true},
  {"Custom_S3","s3-custom.example","us-east-1",true},
 }
 for _,tc:=range cases{t.Run(tc.name,func(t *testing.T){
  a,h,cookie:=deliverySetup(t);objects:=map[string][]byte{}
  previous:=remoteHTTP;defer func(){remoteHTTP=previous}()
  remoteHTTP=&http.Client{Transport:testTransport(func(r *http.Request)(*http.Response,error){
   key:=r.URL.Path;headers:=make(http.Header);status:=200;var data []byte
   if r.URL.Host=="cdn.example"{
    if r.Header.Get("Authorization")!=""{t.Fatal("credentials leaked to public URL")}
    key=strings.TrimPrefix(key,"/root/")
    if got,ok:=objects[key];ok{data=got}else{status=404}
   }else{
    wantHost:=tc.host;if !tc.pathStyle{wantHost="bucket."+wantHost}
    if r.URL.Host!=wantHost{t.Fatalf("unexpected endpoint: %s, want %s",r.URL.Host,wantHost)}
    if !strings.HasPrefix(r.Header.Get("Authorization"),"AWS4-HMAC-SHA256 "){t.Fatal("unsigned S3 request")}
    if tc.pathStyle{if !strings.HasPrefix(key,"/bucket/"){t.Fatalf("missing path-style bucket: %s",key)};key=strings.TrimPrefix(key,"/bucket/")}else{key=strings.TrimPrefix(key,"/")}
    if !strings.HasPrefix(key,"prefix/"){t.Fatalf("wrong object prefix: %s",key)}
    switch r.Method{
    case "PUT":if r.Header.Get("If-None-Match")!="*"{t.Fatal("missing conditional write")};var e error;data,e=io.ReadAll(r.Body);if e!=nil{t.Fatal(e)};objects[key]=data;data=nil;headers.Set("ETag",`"test"`)
    case "GET","HEAD":if got,ok:=objects[key];ok{data=got;headers.Set("Content-Type","image/png")}else{status=404}
    case "DELETE":delete(objects,key);status=204
    default:t.Fatalf("unexpected S3 method %s",r.Method)
    }
   }
   length:=len(data);headers.Set("Content-Length",strconv.Itoa(length));if r.Method=="HEAD"{data=nil}
   return &http.Response{StatusCode:status,Status:fmt.Sprintf("%d %s",status,http.StatusText(status)),Header:headers,ContentLength:int64(length),Body:io.NopCloser(bytes.NewReader(data)),Request:r},nil
  })}
  id:=deliveryCreate(t,h,cookie,M{"type":"s3","name":tc.name,"config":M{"endpoint":"https://"+tc.host,"region":tc.region,"bucket":"bucket","prefix":"prefix","forcePathStyle":tc.pathStyle},"secrets":M{"accessKeyId":"test","secretAccessKey":"secret"},"isDefault":true})
  raw:=fixturePNG(t,color.White)
  exerciseDelivery(t,a,h,cookie,id,true,raw)
  if len(objects)!=0{t.Fatal("permanent delete left remote object")}
  b,e:=a.backend(id);if e!=nil{t.Fatal(e)}
  if result:=a.verifyStorage(t.Context(),b);result["ok"]!=true{t.Fatalf("full connection test: %v",result)}
  if len(objects)!=0{t.Fatal("connection test left temporary object")}
 })}
}

func TestTelegramApplicationDelivery(t *testing.T){
 a,h,cookie:=deliverySetup(t);previous:=remoteHTTP;defer func(){remoteHTTP=previous}()
 var stored []byte;deleted:=false;rejectDelete:=false
 remoteHTTP=&http.Client{Transport:testTransport(func(r *http.Request)(*http.Response,error){
  var data []byte;value:=any(M{"ok":true,"result":true})
  switch {
  case strings.HasSuffix(r.URL.Path,"/getMe"):value=M{"ok":true,"result":M{"id":123}}
  case strings.HasSuffix(r.URL.Path,"/getChat"):value=M{"ok":true,"result":M{"type":"channel"}}
  case strings.HasSuffix(r.URL.Path,"/getChatMember"):value=M{"ok":true,"result":M{"status":"administrator","can_post_messages":true,"can_delete_messages":true}}
  case strings.HasSuffix(r.URL.Path,"/sendDocument"):
   reader,e:=r.MultipartReader();if e!=nil{t.Fatal(e)}
   for{part,e:=reader.NextPart();if e==io.EOF{break};if e!=nil{t.Fatal(e)};raw,e:=io.ReadAll(part);part.Close();if e!=nil{t.Fatal(e)};if part.FormName()=="document"{stored=raw}}
   deleted=false;value=M{"ok":true,"result":M{"message_id":42,"chat":M{"id":int64(-1001234567890)},"document":M{"file_id":"test-file"}}}
  case strings.HasSuffix(r.URL.Path,"/getFile"):value=M{"ok":true,"result":M{"file_path":"documents/test.png"}}
  case strings.HasSuffix(r.URL.Path,"/documents/test.png"):data=stored
  case strings.HasSuffix(r.URL.Path,"/deleteMessage"):
   var payload struct{ChatID int64 `json:"chat_id"`;MessageID int64 `json:"message_id"`}
   if e:=json.NewDecoder(r.Body).Decode(&payload);e!=nil||payload.ChatID!=-1001234567890||payload.MessageID!=42{t.Fatalf("unexpected delete target: %+v %v",payload,e)}
   if rejectDelete{value=M{"ok":false,"error_code":403,"description":"Forbidden"}}else{deleted=true;stored=nil}
  default:t.Fatalf("unexpected Telegram request %s",r.URL.Path)
  }
  if data==nil{data,_=json.Marshal(value)}
  return &http.Response{StatusCode:200,Header:make(http.Header),Body:io.NopCloser(bytes.NewReader(data)),Request:r},nil
 })}
 id:=deliveryCreate(t,h,cookie,M{"type":"telegram","name":"Telegram","config":M{"chatId":"test"},"secrets":M{"botToken":"fixture-token"},"isDefault":true})
 exerciseDelivery(t,a,h,cookie,id,false,fixturePNG(t,color.White))
 if !deleted||stored!=nil{t.Fatal("Telegram message delete not called")}
 b,e:=a.backend(id);if e!=nil{t.Fatal(e)}
 if result:=a.verifyStorage(t.Context(),b);result["ok"]!=true||!deleted{t.Fatalf("Telegram connection test: %v",result)}
 key:=deliveryUpload(t,h,cookie,fixturePNG(t,color.White))
 requireCode(t,deliveryRequest(h,"DELETE","https://admin.example/api/images?key="+key,"",cookie,""),200)
 rejectDelete=true
 w:=deliveryRequest(h,"DELETE","https://admin.example/api/images/trash?key="+key,"",cookie,"")
 requireCode(t,w,200)
 var result struct{Success bool;RemoteDeletePendingKeys []string}
 if e:=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||result.Success||len(result.RemoteDeletePendingKeys)!=1||result.RemoteDeletePendingKeys[0]!=key{t.Fatalf("unexpected pending result: %s",w.Body.String())}
 if deleted||!a.remoteDeletePending(key){t.Fatal("failed deletion must preserve pending task")}
 rejectDelete=false
 var ref string
 if e:=a.db.QueryRow("SELECT ref FROM pending_remote_deletes WHERE key=?",key).Scan(&ref);e!=nil{t.Fatal(e)}
 if !a.finishRemoteDelete(t.Context(),b,key,ref)||!deleted||a.remoteDeletePending(key){t.Fatal("retry did not clear remote message and queue")}
}
