package main
import (
 "context"
 "database/sql"
 "encoding/json"
 "net/http"
 "os"
 "syscall"
 "time"
 "github.com/aws/aws-sdk-go-v2/aws"
 "github.com/aws/aws-sdk-go-v2/service/s3"
)
func(a *app) capacity(b backend,indexed int64)M{
 result:=M{"usedBytes":indexed,"indexedBytes":indexed,"totalBytes":nil,"freeBytes":nil,"percent":nil,"source":"unknown","warning":"unknown"}
 var total,free,used int64;known:=false
 if b.Type=="local"{var st syscall.Statfs_t;if e:=syscall.Statfs(a.dir,&st);e==nil&&st.Bsize>0{
  total=int64(st.Blocks)*int64(st.Bsize);free=int64(st.Bavail)*int64(st.Bsize);used=total-int64(st.Bfree)*int64(st.Bsize);known=total>0
  result["diskTotalBytes"]=total;result["diskFreeBytes"]=free;result["diskUsedBytes"]=used;result["source"]="disk"
 }}
 if b.Quota.Valid{qfree:=max(int64(0),b.Quota.Int64-indexed);result["quotaFreeBytes"]=qfree
  if !known||qfree<=free{total=b.Quota.Int64;free=qfree;used=indexed;known=true;result["source"]="quota"}
 }
 if known&&total>0{
  percent:=float64(used)*100/float64(total);warning:="normal"
  if free<=0||percent>=100{warning="full"}else if percent>=90{warning="critical"}else if percent>=80{warning="warning"}
  result["usedBytes"]=used;result["totalBytes"]=total;result["freeBytes"]=free;result["percent"]=percent;result["warning"]=warning
 };return result
}
func(a *app) health(id string)M{
 var ok bool;var latency int64;var checked string
 if e:=a.db.QueryRow("SELECT ok,latency_ms,checked_at FROM storage_health WHERE backend_id=?",id).Scan(&ok,&latency,&checked);e!=nil{return M{"status":"unknown","checkedAt":nil,"latencyMs":nil}}
 status:="healthy";if !ok{status="unhealthy"};return M{"status":status,"ok":ok,"latencyMs":latency,"checkedAt":checked}
}
func(a *app) probeStorage(parent context.Context,b backend)M{
 ctx,cancel:=context.WithTimeout(parent,15*time.Second);defer cancel();start:=time.Now()
 var e error
 switch b.Type{
 case "local":var f *os.File;f,e=os.CreateTemp(a.dir,"health-");if e==nil{e=f.Close();if er:=os.Remove(f.Name());e==nil{e=er}}
 case "s3":_,e=b.s3client().HeadBucket(ctx,&s3.HeadBucketInput{Bucket:aws.String(b.Config.Bucket)})
 case "telegram":e=b.telegramTest(ctx)
 }
 latency:=time.Since(start).Milliseconds();checked:=now();status,msg:="healthy","Connection successful";if e!=nil{status,msg="unhealthy","Connection failed"}
 // Do not publish a probe result for a backend whose connection configuration changed during the check.
 if current,err:=a.backend(b.ID);err==nil&&current.Config==b.Config&&current.Secret==b.Secret{
  _,_=a.db.Exec("INSERT INTO storage_health(backend_id,ok,latency_ms,checked_at) VALUES(?,?,?,?) ON CONFLICT(backend_id) DO UPDATE SET ok=excluded.ok,latency_ms=excluded.latency_ms,checked_at=excluded.checked_at",b.ID,e==nil,latency,checked)
 }
 return M{"ok":e==nil,"status":status,"message":msg,"latencyMs":latency,"checkedAt":checked}
}
func(a *app) checkStorageHealth(ctx context.Context){
 bs,e:=a.backends();if e!=nil{return};interval:=time.Duration(a.intSetting("storageHealthIntervalMinutes",60))*time.Minute;n:=0
 for _,b:=range bs{if ctx.Err()!=nil||n>=8{return};if !b.Enabled{continue}
  var raw string;e=a.db.QueryRow("SELECT checked_at FROM storage_health WHERE backend_id=?",b.ID).Scan(&raw);if e!=nil&&e!=sql.ErrNoRows{continue}
  at,_:=time.Parse(time.RFC3339Nano,raw);if time.Since(at)<interval{continue};a.probeStorage(ctx,b);n++
 }
}
func(a *app) storageTemplates(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 jsonOut(w,200,M{"items":[]M{
  {"id":"r2","name":"Cloudflare R2","type":"s3","config":M{"endpoint":"https://{account_id}.r2.cloudflarestorage.com","region":"auto","forcePathStyle":true}},
  {"id":"oss","name":"Alibaba Cloud OSS","type":"s3","config":M{"endpoint":"https://oss-{region}.aliyuncs.com","region":"cn-hangzhou","forcePathStyle":false}},
  {"id":"cos","name":"Tencent Cloud COS","type":"s3","config":M{"endpoint":"https://cos.{region}.myqcloud.com","region":"ap-guangzhou","forcePathStyle":false}},
  {"id":"aws","name":"Amazon S3","type":"s3","config":M{"endpoint":"https://s3.{region}.amazonaws.com","region":"us-east-1","forcePathStyle":false}},
  {"id":"minio","name":"MinIO","type":"s3","config":M{"endpoint":"https://minio.example.com","region":"us-east-1","forcePathStyle":true}},
 }})
}

func(a *app) storageVerification(id string)any{var raw string;if e:=a.db.QueryRow("SELECT result FROM storage_verification WHERE backend_id=?",id).Scan(&raw);e!=nil{return nil};var result M;if json.Unmarshal([]byte(raw),&result)!=nil{return nil};return result}
