package main

import (
 "bytes"
 "context"
 "errors"
 "encoding/json"
 "fmt"
 "image"
 "image/png"
 "io"
 "net/http"
 "net/url"
 "os"
 "strings"
 "time"
)

func canonicalPublicHost(raw string)string{
 return strings.TrimSuffix(hostname(raw),".")
}
func publicHostConflict(raw string,origins ...string)bool{
 h:=canonicalPublicHost(raw);if h==""{return false}
 for _,origin:=range origins{if h==canonicalPublicHost(origin){return true}}
 return false
}
func (b backend) validatePublicURL()error{
 u,e:=url.Parse(b.PublicURL)
 if e!=nil||!validHTTP(b.PublicURL)||!validHostname(strings.TrimSuffix(u.Hostname(),"."))||strings.ContainsAny(u.Path,"\\?#{}"){return errors.New("Invalid public URL")}
 for _,part:=range strings.Split(u.Path,"/"){if part=="."||part==".."{return errors.New("Invalid public URL path")}}
 host:=canonicalPublicHost(b.PublicURL)
 if host=="r2.cloudflarestorage.com"||strings.HasSuffix(host,".r2.cloudflarestorage.com"){return errors.New("Use a public R2 domain, not the S3 API endpoint")}
 return nil
}
func (b backend) publicObjectURL(key string)(string,error){
 if e:=b.validatePublicURL();e!=nil{return "",e}
 u,_:=url.Parse(b.PublicURL)
 u.Path=strings.TrimRight(u.Path,"/")+"/"+b.objectKey(key);u.RawPath=""
 return u.String(),nil
}

// Explicit administrator test only. Periodic health probes remain read-only.
// A unique object is written, read and removed; no existing object is modified.
func(a *app) verifyStorage(parent context.Context,b backend)M{
 a.storageMu.Lock();defer a.storageMu.Unlock()
 current,e:=a.backend(b.ID);if e!=nil{return M{"ok":false,"message":"Storage unavailable"}}
 b=current
 if b.Type=="local"{return a.probeStorage(parent,b)}
 ctx,cancel:=context.WithTimeout(parent,45*time.Second);defer cancel()
 start:=time.Now()
 checks:=M{"upload":false,"read":false,"delete":false}
 if b.Mode=="public"{checks["publicRead"]=false}
 finish:=func(ok bool,message string)M{
  latency:=time.Since(start).Milliseconds();checked:=now()
  // Persist explicit verification status separately from its detailed response.
  // Scheduled health checks continue to measure connectivity only.
  result:=M{"ok":ok,"message":message,"checks":checks,"latencyMs":latency,"checkedAt":checked}
  raw,_:=json.Marshal(result)
  _,_=a.db.Exec("INSERT INTO storage_verification(backend_id,result) VALUES(?,?) ON CONFLICT(backend_id) DO UPDATE SET result=excluded.result",b.ID,string(raw))
  return result
 }
 if b.Type=="telegram"{allowed,err:=b.telegramPermissions(ctx);checks["deletePermission"]=allowed;if err!=nil{return finish(false,err.Error())};if !allowed{return finish(false,"Telegram bot requires delete messages permission for managed storage")}}
 if b.Mode=="public"&&publicHostConflict(b.PublicURL,a.configuredSite(),a.setting("imageBaseUrl","")){return finish(false,"Public URL conflicts with PicHost hostname")}
 var raw bytes.Buffer
 if e=png.Encode(&raw,image.NewRGBA(image.Rect(0,0,2,2)));e!=nil{return finish(false,"Cannot create test image")}
 f,e:=a.stage(bytes.NewReader(raw.Bytes()),"connection-test.png");if e!=nil{return finish(false,"Cannot stage test image")};defer os.Remove(f.path)
 key:="images/2099/01/pichost-health-"+randomToken(24)+".png"
 ref,e:=b.put(ctx,key,f);if e!=nil{return finish(false,"Test upload failed; check endpoint and write permission")}
 checks["upload"]=true
 message:=""
 in,e:=b.open(ctx,key,ref)
 if e!=nil{message="Test read failed"}else{got,err:=io.ReadAll(io.LimitReader(in,int64(raw.Len()+1)));in.Close();if err!=nil||!bytes.Equal(got,raw.Bytes()){message="Test read content mismatch"}else{checks["read"]=true}}
 if b.Mode=="public"&&message==""{
  target,e:=b.publicObjectURL(key)
  if e!=nil{message="Invalid public URL"}else{
   req,e:=http.NewRequestWithContext(ctx,"GET",target,nil)
   if e!=nil{message="Invalid public URL"}else{
    // No credentials and no redirect following on the public request.
    req.Header.Set("Cache-Control","no-cache")
    req.Header.Set("Accept-Encoding","identity")
    client:=*remoteHTTP;client.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
    response,e:=client.Do(req)
    if e!=nil{message="Public URL request failed"}else{
     got,err:=io.ReadAll(io.LimitReader(response.Body,int64(raw.Len()+1)));response.Body.Close()
     if response.StatusCode!=200||err!=nil||!bytes.Equal(got,raw.Bytes()){message="Public URL did not return the test image (check domain, prefix and public permissions)"}else{checks["publicRead"]=true}
    }
   }
  }
 }
 // Always attempt cleanup even if request was cancelled or verification failed.
 cleanup,stop:=context.WithTimeout(context.Background(),20*time.Second);defer stop()
 if e=b.remove(cleanup,key,ref);e!=nil{if b.Type=="telegram"{var msg telegramRef;_ = json.Unmarshal([]byte(ref),&msg);return finish(false,fmt.Sprintf("Test message cleanup failed; delete message %d manually",msg.MessageID))};return finish(false,"Test object cleanup failed; remove the test object manually: "+b.objectKey(key))}
 checks["delete"]=true
 if message!=""{return finish(false,message)}
 return finish(true,"Upload, read and delete verified")
}
