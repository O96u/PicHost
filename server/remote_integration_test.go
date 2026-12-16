package main

import (
 "bytes"
 "context"
 "encoding/json"
 "image/color"
 "io"
 "net/http"
 "net/http/httptest"
 "mime/multipart"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/aws/aws-sdk-go-v2/aws"
 "github.com/aws/aws-sdk-go-v2/service/s3"
)

// This test is opt-in and creates a new random bucket, never touches existing buckets.
func TestRealS3(t *testing.T){
 endpoint:=os.Getenv("PIC_TEST_S3_ENDPOINT");if endpoint==""{t.Skip("set PIC_TEST_S3_ENDPOINT for a disposable S3 service")}
 access,secret:=os.Getenv("PIC_TEST_S3_ACCESS"),os.Getenv("PIC_TEST_S3_SECRET");if access==""||secret==""{t.Fatal("missing test credentials")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 bucket:="pichost-ci-"+randomToken(8)
 b:=backend{ID:"test",Name:"test",Type:"s3",Enabled:true,Mode:"proxy",Config:backendConfig{Endpoint:endpoint,Region:"us-east-1",Bucket:bucket,ForcePathStyle:true},Secret:backendSecrets{AccessKeyID:access,SecretAccessKey:secret}}
 client:=b.s3client()
 if _,e:=client.CreateBucket(ctx,&s3.CreateBucketInput{Bucket:aws.String(bucket)});e!=nil{t.Fatal("create disposable bucket failed:",e)}
 defer func(){c,stop:=context.WithTimeout(context.Background(),15*time.Second);defer stop();if _,e:=client.DeleteBucket(c,&s3.DeleteBucketInput{Bucket:aws.String(bucket)});e!=nil{t.Error("delete test bucket:",e)}}()
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 raw:=fixturePNG(t,color.White);f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 key:="images/2026/01/"+randomToken(16)+".png"
 if _,e=b.put(ctx,key,f);e!=nil{t.Fatal(e)}
 defer func(){c,stop:=context.WithTimeout(context.Background(),15*time.Second);defer stop();_ = b.remove(c,key,"")}()
 if _,e=b.put(ctx,key,f);e==nil{t.Fatal("conditional upload overwrote object")}
 in,e:=b.open(ctx,key,"");if e!=nil{t.Fatal(e)};got,e:=io.ReadAll(in);in.Close();if e!=nil||!bytes.Equal(raw,got){t.Fatal("remote checksum mismatch")}
 if _,e=client.HeadBucket(ctx,&s3.HeadBucketInput{Bucket:aws.String(bucket)});e!=nil{t.Fatal(e)}
 if e=b.remove(ctx,key,"");e!=nil{t.Fatal(e)}
 if in,e=b.open(ctx,key,"");e==nil{in.Close();t.Fatal("deleted remote object still readable")}
 // Exercise the actual application upload and delivery routes against the real service.
 h:=a.handler();w:=invoke(h,"POST","/api/setup",`{"username":"s3admin","password":"test-password"}`,nil);requireCode(t,w,200);cookie:=w.Result().Cookies()[0]
 body,_:=json.Marshal(M{"type":"s3","name":"Real S3","config":M{"endpoint":endpoint,"region":"us-east-1","bucket":bucket,"forcePathStyle":true},"secrets":M{"accessKeyId":access,"secretAccessKey":secret},"isDefault":true})
 w=invoke(h,"POST","/api/admin/storage",string(body),cookie);requireCode(t,w,200)
 var created struct{ID string};if e=json.Unmarshal(w.Body.Bytes(),&created);e!=nil||created.ID==""{t.Fatal("missing backend")}
 var buf bytes.Buffer;mw:=multipart.NewWriter(&buf);part,e:=mw.CreateFormFile("image","real.png");if e!=nil{t.Fatal(e)};if _,e=part.Write(raw);e!=nil{t.Fatal(e)};if e=mw.Close();e!=nil{t.Fatal(e)}
 req:=httptest.NewRequest("POST","/api/images/upload",&buf);req.Header.Set("Content-Type",mw.FormDataContentType());req.AddCookie(cookie);w=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,200)
 var result struct{Items []struct{Key string;Storage struct{ID string}}};if e=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||len(result.Items)!=1||result.Items[0].Storage.ID!=created.ID{t.Fatal("incorrect remote mapping")}
 remoteKey:=result.Items[0].Key
 defer func(){c,stop:=context.WithTimeout(context.Background(),15*time.Second);defer stop();_ = b.remove(c,remoteKey,"")}()
 w=invoke(h,"GET","/"+remoteKey,"",nil);requireCode(t,w,200);if !bytes.Equal(w.Body.Bytes(),raw){t.Fatal("application download mismatch")}
 requireCode(t,invoke(h,"GET","/thumb/"+remoteKey,"",nil),200)
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true});e!=nil{t.Fatal(e)}
 img:="https://img.example/"+remoteKey
 requireCode(t,deliveryRequest(h,"GET","https://admin.example/"+remoteKey,"",nil,""),404)
 requireCode(t,deliveryRequest(h,"GET","https://third.example/"+remoteKey,"",nil,""),404)
 requireCode(t,deliveryRequest(h,"GET","https://img.example/api/health","",nil,""),404)
 // MinIO disposable bucket: allow anonymous reads, then verify a real 302
 // target, authenticated proxy fallback and full write/read/delete probe.
 policy,_:=json.Marshal(M{"Version":"2012-10-17","Statement":[]M{{"Effect":"Allow","Principal":"*","Action":[]string{"s3:GetObject"},"Resource":[]string{"arn:aws:s3:::"+bucket+"/*"}}}})
 if _,e=client.PutBucketPolicy(ctx,&s3.PutBucketPolicyInput{Bucket:aws.String(bucket),Policy:aws.String(string(policy))});e!=nil{t.Fatal("test bucket policy:",e)}
 publicURL:=strings.TrimRight(endpoint,"/")+"/"+bucket
 patch,_:=json.Marshal(M{"servingMode":"public","publicUrl":publicURL})
 requireCode(t,deliveryRequest(h,"PATCH","https://admin.example/api/admin/storage/"+created.ID,"",cookie,string(patch)),200)
 w=deliveryRequest(h,"GET",img,"",nil,"");requireCode(t,w,302)
 if w.Header().Get("Location")!=publicURL+"/"+remoteKey{t.Fatal("incorrect public object URL")}
 response,e:=remoteHTTP.Get(w.Header().Get("Location"));if e!=nil{t.Fatal(e)};data,e:=io.ReadAll(response.Body);response.Body.Close();if e!=nil||response.StatusCode!=200||!bytes.Equal(data,raw){t.Fatal("real anonymous object read failed")}
 configured,e:=a.backend(created.ID);if e!=nil{t.Fatal(e)}
 if result:=a.verifyStorage(ctx,configured);result["ok"]!=true{t.Fatalf("real storage verification: %v",result)}
 if e=a.applyConfig(M{"allowedRefererHosts":"blog.example"});e!=nil{t.Fatal(e)}
 requireCode(t,deliveryRequest(h,"GET",img,"https://blocked.example/",nil,""),403)
 w=deliveryRequest(h,"GET",img,"https://blog.example/",nil,"");requireCode(t,w,200);if !bytes.Equal(w.Body.Bytes(),raw){t.Fatal("real proxy fallback mismatch")}
 requireCode(t,deliveryRequest(h,"GET","https://img.example/thumb/"+remoteKey,"https://blog.example/",nil,""),200)
 requireCode(t,deliveryRequest(h,"DELETE","https://admin.example/api/images?key="+remoteKey,"",cookie,""),200)
 requireCode(t,deliveryRequest(h,"GET",img,"",nil,""),404)
 body,_=json.Marshal(M{"keys":[]string{remoteKey}})
 requireCode(t,deliveryRequest(h,"POST","https://admin.example/api/images/trash/restore","",cookie,string(body)),200)
 requireCode(t,deliveryRequest(h,"GET",img,"",nil,""),200)
 requireCode(t,deliveryRequest(h,"DELETE","https://admin.example/api/images?key="+remoteKey,"",cookie,""),200)
 requireCode(t,deliveryRequest(h,"DELETE","https://admin.example/api/images/trash?key="+remoteKey,"",cookie,""),200)
 requireCode(t,deliveryRequest(h,"GET",img,"",nil,""),404)
 if in,e=b.open(ctx,remoteKey,"");e==nil{in.Close();t.Fatal("permanently deleted image remains in bucket")}
 response,e=remoteHTTP.Get(publicURL+"/"+remoteKey);if e!=nil{t.Fatal(e)};response.Body.Close();if response.StatusCode!=404&&response.StatusCode!=403{t.Fatalf("public object not removed: %d",response.StatusCode)}
 // The copy path treats the encrypted archive as opaque bytes. Exercise both
 // single PUT and multipart on a real disposable bucket, including verification.
 for _,size:=range []int{1024,9<<20}{
  name:=randomToken(16)+".phost.tar.gz.age"
  data:=bytes.Repeat([]byte{0x42},size)
  if e=os.WriteFile(filepath.Join(a.dir,"backups",name),data,0600);e!=nil{t.Fatal(e)}
  object:="pichost-backups/"+name
  defer func(){c,stop:=context.WithTimeout(context.Background(),15*time.Second);defer stop();_,_=client.DeleteObject(c,&s3.DeleteObjectInput{Bucket:aws.String(bucket),Key:aws.String(object)})}()
  job,e:=a.startJob("backup_remote",M{"archiveName":name,"backendId":created.ID},func(ctx context.Context,id string)error{return a.copyBackupToS3(ctx,id,name,created.ID)});if e!=nil{t.Fatal(e)}
  a.jobWG.Wait()
  result,e:=a.job(job.ID);if e!=nil||result.Status!="done"{t.Fatalf("remote copy failed: %v %v",result,e)}
  out,e:=client.GetObject(ctx,&s3.GetObjectInput{Bucket:aws.String(bucket),Key:aws.String(object)});if e!=nil{t.Fatal(e)}
  got,e:=io.ReadAll(out.Body);out.Body.Close();if e!=nil||!bytes.Equal(data,got){t.Fatal("remote backup bytes mismatch")}
  var report string;if e=a.db.QueryRow("SELECT report FROM backup_reports WHERE job_id=?",job.ID).Scan(&report);e!=nil||!strings.Contains(report,`"verified":true`){t.Fatal("missing verified backup report",e)}
 }

}

type testTransport func(*http.Request)(*http.Response,error)
func(f testTransport) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestTelegramProtocol(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 raw:=fixturePNG(t,color.White);f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 previous:=remoteHTTP;defer func(){remoteHTTP=previous}()
 stored:=[]byte(nil);deleted:=false
 remoteHTTP=&http.Client{Transport:testTransport(func(r *http.Request)(*http.Response,error){
  if r.URL.Host!="api.telegram.org"{t.Fatal("unexpected host")}
  var value any=M{"ok":true,"result":true};var data []byte
  switch {
  case strings.HasSuffix(r.URL.Path,"/getMe"),strings.HasSuffix(r.URL.Path,"/getChat"):
  case strings.HasSuffix(r.URL.Path,"/sendDocument"):
   reader,e:=r.MultipartReader();if e!=nil{t.Fatal(e)}
   forceDocument:=false
   for{part,e:=reader.NextPart();if e==io.EOF{break};if e!=nil{t.Fatal(e)};contents,e:=io.ReadAll(part);part.Close();if e!=nil{t.Fatal(e)};if part.FormName()=="document"{stored=contents};if part.FormName()=="disable_content_type_detection"{forceDocument=string(contents)=="true"}}
   if !forceDocument{t.Error("Telegram upload must disable automatic content type detection")}
   value=M{"ok":true,"result":M{"message_id":42,"document":M{"file_id":"fixture-file"}}}
  case strings.HasSuffix(r.URL.Path,"/getFile"):
   value=M{"ok":true,"result":M{"file_path":"documents/test.png"}}
  case strings.HasSuffix(r.URL.Path,"/documents/test.png"):
   data=stored
  case strings.HasSuffix(r.URL.Path,"/deleteMessage"):
   deleted=true
  default:t.Fatal("unexpected Telegram operation")
  }
  if data==nil{data,_=json.Marshal(value)}
  return &http.Response{StatusCode:200,Header:make(http.Header),Body:io.NopCloser(bytes.NewReader(data)),Request:r},nil
 })}
 b:=backend{Type:"telegram",Config:backendConfig{ChatID:"test"},Secret:backendSecrets{BotToken:"fixture-token"}}
 ctx:=context.Background();if e=b.telegramTest(ctx);e!=nil{t.Fatal(e)}
 ref,e:=b.telegramPut(ctx,"images/2026/01/test.png",f);if e!=nil{t.Fatal(e)}
 in,e:=b.telegramOpen(ctx,ref);if e!=nil{t.Fatal(e)};data,e:=io.ReadAll(in);in.Close();if e!=nil||!bytes.Equal(data,raw){t.Fatal("Telegram bytes mismatch")}
 if e=b.telegramRemove(ctx,ref);e!=nil||!deleted{t.Fatal("Telegram delete failed")}
}

func TestTelegramUnexpectedMediaCleanup(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 raw:=fixturePNG(t,color.White);f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 previous:=remoteHTTP;defer func(){remoteHTTP=previous}()
 uploads,deletes:=0,0
 remoteHTTP=&http.Client{Transport:testTransport(func(r *http.Request)(*http.Response,error){
  var result any
  switch {
  case strings.HasSuffix(r.URL.Path,"/sendDocument"):
   uploads++;_,_=io.Copy(io.Discard,r.Body)
   result=M{"message_id":42,"sticker":M{"file_id":"unexpected"}}
  case strings.HasSuffix(r.URL.Path,"/deleteMessage"):
   deletes++;var payload struct{MessageID int64 `json:"message_id"`};if e:=json.NewDecoder(r.Body).Decode(&payload);e!=nil||payload.MessageID!=42{t.Error("incorrect cleanup message ID")};result=true
  default:t.Fatal("unexpected Telegram operation")
  }
  data,_:=json.Marshal(M{"ok":true,"result":result});return &http.Response{StatusCode:200,Header:make(http.Header),Body:io.NopCloser(bytes.NewReader(data)),Request:r},nil
 })}
 b:=backend{Type:"telegram",Config:backendConfig{ChatID:"test"},Secret:backendSecrets{BotToken:"fixture-token"}}
 ref,e:=b.telegramPut(context.Background(),"images/2026/01/test.png",f)
 if e==nil||ref!=""||uploads!=1||deletes!=1{t.Fatalf("expected one rejected upload and cleanup; uploads=%d deletes=%d error=%v",uploads,deletes,e)}
}

func TestTelegramPermissions(t *testing.T){
 previous:=remoteHTTP;defer func(){remoteHTTP=previous}()
 for _,tc:=range []struct{name,kind,status string;post,del,allowed,fail bool}{
  {"channel-admin","channel","administrator",true,true,true,false},
  {"channel-no-delete","channel","administrator",true,false,false,false},
  {"channel-no-post","channel","administrator",false,true,false,true},
  {"channel-member","channel","member",false,false,false,true},
  {"group-admin","supergroup","administrator",false,true,true,false},
  {"group-left","group","left",false,false,false,true},
  {"private","private","",false,false,true,false},
 }{t.Run(tc.name,func(t *testing.T){
  remoteHTTP=&http.Client{Transport:testTransport(func(r *http.Request)(*http.Response,error){
   var value any
   switch{
   case strings.HasSuffix(r.URL.Path,"/getMe"):value=M{"id":123}
   case strings.HasSuffix(r.URL.Path,"/getChat"):value=M{"type":tc.kind}
   case strings.HasSuffix(r.URL.Path,"/getChatMember"):
    value=M{"status":tc.status,"can_post_messages":tc.post,"can_delete_messages":tc.del}
   default:t.Fatal("unexpected Telegram permission operation")
   }
   raw,_:=json.Marshal(M{"ok":true,"result":value})
   return &http.Response{StatusCode:200,Header:make(http.Header),Body:io.NopCloser(bytes.NewReader(raw)),Request:r},nil
  })}
  b:=backend{Type:"telegram",Config:backendConfig{ChatID:"test"},Secret:backendSecrets{BotToken:"fixture-token"}}
  allowed,e:=b.telegramPermissions(context.Background())
  if allowed!=tc.allowed||(e!=nil)!=tc.fail{t.Fatalf("permission check: allowed=%v error=%v",allowed,e)}
 })}
}

func TestTelegramDeleteResponses(t *testing.T){
 previous:=remoteHTTP;defer func(){remoteHTTP=previous}()
 for _,tc:=range []struct{name,body string;status int;success,blocked bool}{
  {"success",`{"ok":true,"result":true}`,200,true,false},
  {"false-result",`{"ok":true,"result":false}`,200,false,false},
  {"already-absent",`{"ok":false,"error_code":400,"description":"Bad Request: message to delete not found"}`,400,true,false},
  {"time-limit",`{"ok":false,"error_code":400,"description":"Bad Request: message can't be deleted"}`,400,false,true},
  {"permission",`{"ok":false,"error_code":403,"description":"Forbidden"}`,403,false,false},
  {"rate-limit",`{"ok":false,"error_code":429,"description":"Too Many Requests"}`,429,false,false},
 }{t.Run(tc.name,func(t *testing.T){
  remoteHTTP=&http.Client{Transport:testTransport(func(r *http.Request)(*http.Response,error){
   if !strings.HasSuffix(r.URL.Path,"/deleteMessage"){t.Fatal("unexpected operation")}
   return &http.Response{StatusCode:tc.status,Header:make(http.Header),Body:io.NopCloser(strings.NewReader(tc.body)),Request:r},nil
  })}
  b:=backend{Type:"telegram",Config:backendConfig{ChatID:"test"},Secret:backendSecrets{BotToken:"fixture-token"}}
  e:=b.telegramRemove(context.Background(),`{"file_id":"fixture","message_id":42}`)
  blocked:=false;if detail,ok:=e.(*telegramDeleteError);ok{blocked=detail.permanent}
  if (e==nil)!=tc.success||blocked!=tc.blocked{t.Fatalf("unexpected result: %v blocked=%v",e,blocked)}
 })}
}
