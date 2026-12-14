package main

import (
 "bytes"
 "context"
 "encoding/json"
 "image/color"
 "io"
 "net/http"
 "os"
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
   for{part,e:=reader.NextPart();if e==io.EOF{break};if e!=nil{t.Fatal(e)};contents,e:=io.ReadAll(part);part.Close();if e!=nil{t.Fatal(e)};if part.FormName()=="document"{stored=contents}}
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
