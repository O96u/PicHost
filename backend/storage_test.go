package main
import (
 "bytes"
 "context"
 "os"
 "encoding/json"
 "image"
 "image/png"
 "io"
 "mime/multipart"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync"
 "testing"
)
func TestStorageS3(t *testing.T){
 var mu sync.Mutex
 objects:=map[string][]byte{}
 remote:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  mu.Lock();defer mu.Unlock()
  if r.URL.Path=="/bucket"||r.URL.Path=="/bucket/"{w.WriteHeader(200);return}
  if !strings.HasPrefix(r.URL.Path,"/bucket/"){w.WriteHeader(404);return}
  switch r.Method{
  case "PUT":data,e:=io.ReadAll(r.Body);if e!=nil{w.WriteHeader(500);return};objects[r.URL.Path]=data;w.Header().Set("ETag", "\"test\"");w.WriteHeader(200)
  case "GET":data,ok:=objects[r.URL.Path];if !ok{w.WriteHeader(404);return};w.Header().Set("Content-Type","image/png");_,_=w.Write(data)
  case "DELETE":delete(objects,r.URL.Path);w.WriteHeader(204)
  default:w.WriteHeader(405)
  }
 }))
 defer remote.Close()
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);cookie:=w.Result().Cookies()[0]
 body,_:=json.Marshal(M{"type":"s3","name":"Mock S3","config":M{"endpoint":remote.URL,"region":"us-east-1","bucket":"bucket","forcePathStyle":true},"secrets":M{"accessKeyId":"test","secretAccessKey":"secret"},"quotaBytes":1,"isDefault":true})
 w=invoke(h,"POST","/api/admin/storage",string(body),cookie);requireCode(t,w,200)
 var created struct{ID string};if e=json.Unmarshal(w.Body.Bytes(),&created);e!=nil||created.ID==""{t.Fatalf("invalid storage: %s",w.Body.String())}
 w=invoke(h,"GET","/api/admin/storage","",cookie);requireCode(t,w,200);if strings.Contains(w.Body.String(),`"secret"`){t.Fatal("leaked storage secret")}
 var fixture bytes.Buffer;if e=png.Encode(&fixture,image.NewRGBA(image.Rect(0,0,8,8)));e!=nil{t.Fatal(e)}
 upload:=func()*httptest.ResponseRecorder{
  var buf bytes.Buffer;mw:=multipart.NewWriter(&buf);p,e:=mw.CreateFormFile("files","test.png");if e!=nil{t.Fatal(e)};_,_=p.Write(fixture.Bytes());_ = mw.Close()
  req:=httptest.NewRequest("POST","/api/images/upload",&buf);req.Header.Set("Content-Type",mw.FormDataContentType());req.AddCookie(cookie);out:=httptest.NewRecorder();h.ServeHTTP(out,req);return out
 }
 requireCode(t,upload(),400)
 requireCode(t,invoke(h,"PATCH","/api/admin/storage/"+created.ID,`{"quotaBytes":1000000}`,cookie),200)
 w=upload();requireCode(t,w,200)
 var result struct{Items []struct{Key string;Storage struct{ID string}}};if e=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||len(result.Items)!=1||result.Items[0].Storage.ID!=created.ID{t.Fatalf("incorrect storage mapping: %s",w.Body.String())}
 key:=result.Items[0].Key
 requireCode(t,invoke(h,"GET","/"+key,"",nil),200)
 requireCode(t,invoke(h,"GET","/api/images?backendId="+created.ID,"",cookie),200)
 requireCode(t,invoke(h,"PATCH","/api/admin/storage/local",`{"isDefault":true}`,cookie),200)
 requireCode(t,invoke(h,"GET","/"+key,"",nil),200)
 requireCode(t,invoke(h,"DELETE","/api/admin/storage/"+created.ID,"",cookie),400)
 migrate:=func(from,to string){
  b:=syncInput{FromBackendID:from,ToBackendID:to,DeleteSource:true}
  j,e:=a.startJob("backend_sync",syncPayload(b),func(ctx context.Context,id string)error{return a.runSync(ctx,id,b)});if e!=nil{t.Fatal(e)}
  a.jobWG.Wait();done,e:=a.job(j.ID);if e!=nil||done.Status!="done"{t.Fatalf("migration failed: %+v %v",done,e)}
  var backendID string;if e=a.db.QueryRow("SELECT backend_id FROM images WHERE key=?",key).Scan(&backendID);e!=nil||backendID!=to{t.Fatalf("incorrect mapping: %s",backendID)}
  w:=invoke(h,"GET","/"+key,"",nil);requireCode(t,w,200);if !bytes.Equal(w.Body.Bytes(),fixture.Bytes()){t.Fatal("image content changed")}
 }
 migrate(created.ID,"local")
 if _,e:=os.Stat(a.imagePath(key));e!=nil{t.Fatal(e)}
 mu.Lock();remaining:=len(objects);mu.Unlock();if remaining!=0{t.Fatal("source S3 object not deleted")}
 migrate("local",created.ID)
 if _,e:=os.Stat(a.imagePath(key));!os.IsNotExist(e){t.Fatal("source local object not deleted")}
 requireCode(t,invoke(h,"DELETE","/api/images?key="+key,"",cookie),200)
 requireCode(t,invoke(h,"DELETE","/api/admin/storage/"+created.ID,"",cookie),400)
 requireCode(t,invoke(h,"DELETE","/api/images/trash?key="+key,"",cookie),200)
 requireCode(t,invoke(h,"DELETE","/api/admin/storage/"+created.ID,"",cookie),200)
}
