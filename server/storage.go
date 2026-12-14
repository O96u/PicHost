package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "os"
 "strconv"
 "strings"
 "sync"
 "time"
 "github.com/aws/aws-sdk-go-v2/aws"
 "github.com/aws/aws-sdk-go-v2/service/s3"
)

type backendConfig struct {
 Endpoint string `json:"endpoint,omitempty"`
 Region string `json:"region,omitempty"`
 Bucket string `json:"bucket,omitempty"`
 Prefix string `json:"prefix,omitempty"`
 ForcePathStyle bool `json:"forcePathStyle"`
 ChatID string `json:"chatId,omitempty"`
 APIProxyURL string `json:"apiProxyUrl,omitempty"`
}
type backendSecrets struct { AccessKeyID string; SecretAccessKey string; BotToken string }
type backend struct { ID,Name,Type,Mode,PublicURL string; Config backendConfig; Secret backendSecrets; Quota sql.NullInt64; Enabled bool }
type scanner interface{Scan(...any)error}
const backendCols="id,name,type,config,secret,quota,enabled,serving_mode,public_url"
func (a *app) scanBackend(row scanner)(backend,error){
 var b backend;var c,s string;var enabled int
 e:=row.Scan(&b.ID,&b.Name,&b.Type,&c,&s,&b.Quota,&enabled,&b.Mode,&b.PublicURL);if e!=nil{return b,e};b.Enabled=enabled==1
 if e=json.Unmarshal([]byte(c),&b.Config);e!=nil{return b,e};plain,e:=a.unseal("storage:"+b.ID,s);if e!=nil{return b,e};e=json.Unmarshal([]byte(plain),&b.Secret);return b,e
}
func (a *app) backend(id string)(backend,error){return a.scanBackend(a.db.QueryRow("SELECT "+backendCols+" FROM storage_backends WHERE id=?",id))}
func (a *app) backends()([]backend,error){
 rows,e:=a.db.Query("SELECT "+backendCols+" FROM storage_backends ORDER BY id!='local',name");if e!=nil{return nil,e};defer rows.Close()
 out:=[]backend{};for rows.Next(){b,e:=a.scanBackend(rows);if e!=nil{return nil,e};out=append(out,b)};return out,rows.Err()
}
func validHTTP(raw string)bool{u,e:=url.Parse(raw);return e==nil&&(u.Scheme=="http"||u.Scheme=="https")&&u.Hostname()!=""&&u.User==nil&&u.RawQuery==""&&!u.ForceQuery&&u.Fragment==""}
func (b backend) validate()error{
 if strings.TrimSpace(b.Name)==""||len(b.Name)>200{return errors.New("Invalid name")}
 if b.Mode!="proxy"&&b.Mode!="public"{return errors.New("Invalid serving mode")}
 if b.Mode=="public"{if e:=b.validatePublicURL();e!=nil{return e}}
 if b.Quota.Valid&&b.Quota.Int64<=0{return errors.New("Invalid quota")}
 switch b.Type{
 case "local":if !b.Enabled||b.Mode!="proxy"{return errors.New("Local storage must remain enabled in proxy mode")}
 case "s3":
  if !validHTTP(b.Config.Endpoint)||b.Config.Bucket==""||b.Config.Region==""||b.Secret.AccessKeyID==""||b.Secret.SecretAccessKey==""{return errors.New("Incomplete S3 configuration")}
  if strings.Contains(b.Config.Prefix,"..")||strings.ContainsAny(b.Config.Prefix,"\\?#\r\n"){return errors.New("Invalid prefix")}
 case "telegram":
  if b.Config.ChatID==""||b.Secret.BotToken==""||b.Mode!="proxy"||b.Config.APIProxyURL!=""&&!validHTTP(b.Config.APIProxyURL){return errors.New("Invalid Telegram configuration")}
  if strings.ContainsAny(b.Secret.BotToken,"/\\?# \r\n"){return errors.New("Invalid bot token")}
 default:return errors.New("Invalid storage type")
 };return nil
}
func (a *app) storageList(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 // Only read non-secret metadata. Ordinary accounts may see their upload
 // destination and backends containing their own images (including trash).
 // Determine scope in the same SQL snapshot as the returned nodes.
 rows,e:=a.db.QueryContext(r.Context(),`WITH policy AS (
 SELECT u.role,COALESCE(p.backend_id,'') AS bound,
 COALESCE(NULLIF(p.backend_id,''),(SELECT value FROM settings WHERE key='default_backend'),'local') AS target
 FROM users u LEFT JOIN user_policies p ON p.user_id=u.id
 WHERE u.id=? AND COALESCE(p.disabled,0)=0
 )
 SELECT b.id,b.name,b.type,b.enabled,
 b.enabled=1 AND (b.id=p.target OR (p.role='admin' AND p.bound='')) AS allowed,
 b.id=p.target AS is_target
 FROM storage_backends b CROSS JOIN policy p
 WHERE p.role='admin' OR b.id=p.target OR EXISTS(
 SELECT 1 FROM images i WHERE i.user_id=? AND i.backend_id=b.id
 )
 ORDER BY b.id!='local',b.name,b.id`,u.ID,u.ID);if e!=nil{internal(w,e);return};defer rows.Close()
 out:=[]M{};def:=""
 for rows.Next(){var id,name,kind string;var enabled,allowed,target bool
  if e=rows.Scan(&id,&name,&kind,&enabled,&allowed,&target);e!=nil{internal(w,e);return}
  if target&&allowed{def=id}
  // A disabled or superseded destination remains visible only as a
  // historical/filter option; never advertise it as an upload target.
  out=append(out,M{"id":id,"name":name,"type":kind,"uploadAllowed":allowed,"enabled":enabled})
 }
 if e=rows.Err();e!=nil{internal(w,e);return}
 jsonOut(w,200,M{"backends":out,"defaultUploadBackendId":def})
}
func (a *app) storageInfo(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 bs,e:=a.backends();if e!=nil{internal(w,e);return};active:=a.setting("default_backend","local");out:=[]M{}
 for _,b:=range bs{
  var count,used int64;if e=a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(size),0) FROM images WHERE backend_id=?",b.ID).Scan(&count,&used);e!=nil{internal(w,e);return}
  capacity:=a.capacity(b,used)
  var quota any;if b.Quota.Valid{quota=b.Quota.Int64}
  mask:=M{};if b.Secret.AccessKeyID!=""{mask["accessKeyId"]="********"};if b.Secret.SecretAccessKey!=""{mask["secretAccessKey"]="********"};if b.Secret.BotToken!=""{mask["botToken"]="********"}
  out=append(out,M{"id":b.ID,"name":b.Name,"type":b.Type,"config":b.Config,"secretsMasked":mask,"quotaBytes":quota,"enabled":b.Enabled,"isDefault":b.ID==active,"sortOrder":0,"servingMode":b.Mode,"publicUrl":b.PublicURL,"usage":M{"count":count,"bytes":used},"capacity":capacity,"health":a.health(b.ID),"verification":a.storageVerification(b.ID)})
 }
 jsonOut(w,200,M{"backends":out,"activeBackendId":active,"envOverride":false})
}
type backendPatch struct { Type string; Name *string; Config *backendConfig; Secrets *backendSecrets; QuotaBytes *int64; Enabled *bool; IsDefault *bool; ServingMode *string; PublicURL *string }
func (a *app) storageChange(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 a.storageMu.Lock();defer a.storageMu.Unlock()
 id:=r.PathValue("id");active:=a.setting("default_backend","local")
 var b backend;var e error;creating:=r.Method=="POST"
 if creating{b=backend{ID:randomToken(12),Enabled:true,Mode:"proxy"}}else{b,e=a.backend(id);if e!=nil{fail(w,404,"INVALID_REQUEST","Storage backend not found");return}}
 var count int;if e=a.db.QueryRow("SELECT (SELECT COUNT(*) FROM images WHERE backend_id=?)+(SELECT COUNT(*) FROM pending_remote_deletes WHERE backend_id=?)+(SELECT COUNT(*) FROM retained_copies WHERE backend_id=?)",b.ID,b.ID,b.ID).Scan(&count);e!=nil{internal(w,e);return}
 var bound int;if e=a.db.QueryRow("SELECT COUNT(*) FROM user_policies WHERE backend_id=?",b.ID).Scan(&bound);e!=nil{internal(w,e);return}
 if r.Method=="DELETE"{if id=="local"||id==active||count!=0||bound!=0{bad(w,"Storage is in use");return};if _,e=a.db.Exec("DELETE FROM storage_backends WHERE id=?",id);e!=nil{internal(w,e);return};jsonOut(w,200,M{"success":true});return}
 var p backendPatch;if !readJSON(w,r,&p){return}
 if creating{b.Type=p.Type;if b.Type!="s3"&&b.Type!="telegram"{bad(w,"Invalid backend type");return};b.Name=b.Type}else if p.Type!=""&&p.Type!=b.Type{bad(w,"Cannot change storage type");return}
 if p.Name!=nil{b.Name=strings.TrimSpace(*p.Name)}
 if p.Config!=nil{if count>0&&*p.Config!=b.Config{bad(w,"Cannot change storage location while objects exist");return};b.Config=*p.Config}
 if p.Secrets!=nil{
  if p.Secrets.AccessKeyID!=""&&p.Secrets.AccessKeyID!="********"{b.Secret.AccessKeyID=p.Secrets.AccessKeyID};if p.Secrets.SecretAccessKey!=""&&p.Secrets.SecretAccessKey!="********"{b.Secret.SecretAccessKey=p.Secrets.SecretAccessKey};if p.Secrets.BotToken!=""&&p.Secrets.BotToken!="********"{if count>0&&p.Secrets.BotToken!=b.Secret.BotToken{bad(w,"Cannot change bot while objects exist");return};b.Secret.BotToken=p.Secrets.BotToken}
 }
 if p.QuotaBytes!=nil{if *p.QuotaBytes<0||*p.QuotaBytes>9007199254740991{bad(w,"Invalid quota");return};b.Quota=sql.NullInt64{Int64:*p.QuotaBytes,Valid:*p.QuotaBytes!=0}}
 if p.Enabled!=nil{b.Enabled=*p.Enabled}
 if p.ServingMode!=nil{b.Mode=*p.ServingMode};if p.PublicURL!=nil{b.PublicURL=strings.TrimRight(strings.TrimSpace(*p.PublicURL),"/")}
 if b.Config.Region==""&&b.Type=="s3"{b.Config.Region="auto"}
 makeDefault:=p.IsDefault!=nil&&*p.IsDefault
 if !b.Enabled&&(b.ID==active||makeDefault||bound!=0){bad(w,"Default storage must remain enabled");return}
 if e=b.validate();e!=nil{bad(w,e.Error());return}
 if b.Mode=="public"&&publicHostConflict(b.PublicURL,append([]string{a.configuredSite(),a.imageOrigin(r),a.requestOrigin(r)},a.cdnOrigins()...)...){bad(w,"Public URL must use a different hostname from PicHost");return}
 c,_:=json.Marshal(b.Config);s,_:=json.Marshal(b.Secret);sealed,e:=a.seal("storage:"+b.ID,string(s));if e!=nil{internal(w,e);return}
 tx,e:=a.db.Begin();if e!=nil{internal(w,e);return};defer tx.Rollback()
 if _,e=tx.Exec("INSERT INTO storage_backends("+backendCols+") VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,config=excluded.config,secret=excluded.secret,quota=excluded.quota,enabled=excluded.enabled,serving_mode=excluded.serving_mode,public_url=excluded.public_url",b.ID,b.Name,b.Type,string(c),sealed,b.Quota,b.Enabled,b.Mode,b.PublicURL);e!=nil{internal(w,e);return}
 if makeDefault{if _,e=tx.Exec("UPDATE settings SET value=? WHERE key='default_backend'",b.ID);e!=nil{internal(w,e);return}}
 if _,e=tx.Exec("DELETE FROM storage_verification WHERE backend_id=?",b.ID);e!=nil{internal(w,e);return}
 if _,e=tx.Exec("DELETE FROM storage_health WHERE backend_id=?",b.ID);e!=nil{internal(w,e);return}
 if e=tx.Commit();e!=nil{internal(w,e);return};jsonOut(w,200,M{"success":true,"id":b.ID})
}
var remoteHTTP=&http.Client{Timeout:90*time.Second,Transport:remoteTransport(),CheckRedirect:func(req *http.Request,via []*http.Request)error{return http.ErrUseLastResponse}}
func remoteTransport()*http.Transport{t:=http.DefaultTransport.(*http.Transport).Clone();t.MaxIdleConns=64;t.MaxIdleConnsPerHost=8;t.MaxConnsPerHost=16;t.ResponseHeaderTimeout=30*time.Second;t.TLSHandshakeTimeout=10*time.Second;return t}
var s3Cache=struct{sync.Mutex;clients map[string]*s3.Client}{clients:map[string]*s3.Client{}}
func (b backend) s3client()*s3.Client{
 raw,_:=json.Marshal([]any{b.Config,b.Secret});key:=digest(string(raw));s3Cache.Lock();defer s3Cache.Unlock();if c:=s3Cache.clients[key];c!=nil{return c};if len(s3Cache.clients)>=64{for k:=range s3Cache.clients{delete(s3Cache.clients,k);break}}
 creds:=aws.CredentialsProviderFunc(func(context.Context)(aws.Credentials,error){return aws.Credentials{AccessKeyID:b.Secret.AccessKeyID,SecretAccessKey:b.Secret.SecretAccessKey,Source:"PicHost"},nil})
 c:=s3.New(s3.Options{Region:b.Config.Region,Credentials:creds,BaseEndpoint:aws.String(b.Config.Endpoint),UsePathStyle:b.Config.ForcePathStyle,HTTPClient:remoteHTTP,RequestChecksumCalculation:aws.RequestChecksumCalculationWhenRequired,ResponseChecksumValidation:aws.ResponseChecksumValidationWhenRequired});s3Cache.clients[key]=c;return c
}
func (b backend) objectKey(key string)string{if p:=strings.Trim(b.Config.Prefix,"/");p!=""{return p+"/"+key};return key}
func (b backend) put(ctx context.Context,key string,f staged)(string,error){
 if b.Type=="telegram"{return b.telegramPut(ctx,key,f)}
 in,e:=os.Open(f.path);if e!=nil{return "",e};defer in.Close()
 _,e=b.s3client().PutObject(ctx,&s3.PutObjectInput{Bucket:aws.String(b.Config.Bucket),Key:aws.String(b.objectKey(key)),Body:in,ContentLength:aws.Int64(f.size),ContentType:aws.String(f.mime),IfNoneMatch:aws.String("*")})
 return "",e
}
func (b backend) remove(ctx context.Context,key,ref string)error{
 ctx,cancel:=context.WithTimeout(ctx,30*time.Second);defer cancel()
 if b.Type=="telegram"{return b.telegramRemove(ctx,ref)}
 _,e:=b.s3client().DeleteObject(ctx,&s3.DeleteObjectInput{Bucket:aws.String(b.Config.Bucket),Key:aws.String(b.objectKey(key))});return e
}
func (b backend) open(ctx context.Context,key,ref string)(io.ReadCloser,error){
 if b.Type=="telegram"{return b.telegramOpen(ctx,ref)}
 out,e:=b.s3client().GetObject(ctx,&s3.GetObjectInput{Bucket:aws.String(b.Config.Bucket),Key:aws.String(b.objectKey(key))});if e!=nil{return nil,e};return out.Body,nil
}
func (b backend) serve(w http.ResponseWriter,r *http.Request,key,mime,ref string){
 if b.Mode=="public"&&b.Type=="s3"&&mime!="image/svg+xml"&&w.Header().Get("Cloudflare-CDN-Cache-Control")!="no-store"&&!publicHostConflict(b.PublicURL,"http://"+r.Host){
  if target,e:=b.publicObjectURL(key);e==nil{w.Header().Set("Cache-Control","no-store");w.Header().Set("Cloudflare-CDN-Cache-Control","no-store");http.Redirect(w,r,target,302);return}
 }
 // Invalid or conflicting existing redirects fall back to signed proxy access.
 if b.Type=="s3"{
  c:=b.s3client()
  if r.Method=="HEAD"{out,e:=c.HeadObject(r.Context(),&s3.HeadObjectInput{Bucket:aws.String(b.Config.Bucket),Key:aws.String(b.objectKey(key))});if e!=nil{fail(w,502,"UNAVAILABLE","Storage unavailable");return};w.Header().Set("Content-Type",mime);imageCache(w);w.Header().Set("Accept-Ranges","bytes");if out.ContentLength!=nil{w.Header().Set("Content-Length",strconv.FormatInt(*out.ContentLength,10))};return}
  req:=&s3.GetObjectInput{Bucket:aws.String(b.Config.Bucket),Key:aws.String(b.objectKey(key))}
  if v:=r.Header.Get("Range");v!=""{if !strings.HasPrefix(v,"bytes=")||strings.Contains(v,","){w.WriteHeader(416);return};req.Range=aws.String(v)}
  out,e:=c.GetObject(r.Context(),req);if e!=nil{fail(w,502,"UNAVAILABLE","Storage unavailable");return};defer out.Body.Close()
  w.Header().Set("Content-Type",mime);imageCache(w);w.Header().Set("Accept-Ranges","bytes");if out.ContentLength!=nil{w.Header().Set("Content-Length",strconv.FormatInt(*out.ContentLength,10))}
  if out.ContentRange!=nil{w.Header().Set("Content-Range",*out.ContentRange);w.WriteHeader(206)}
  _,_=io.Copy(w,out.Body);return
 }
 in,e:=b.open(r.Context(),key,ref);if e!=nil{fail(w,502,"UNAVAILABLE","Storage unavailable");return};defer in.Close()
 w.Header().Set("Content-Type",mime);imageCache(w);if r.Method!="HEAD"{_,_=io.Copy(w,in)}
}
func (a *app) storageTest(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};b,e:=a.backend(r.PathValue("id"));if e!=nil{fail(w,404,"INVALID_REQUEST","Storage not found");return}
 h:=a.verifyStorage(r.Context(),b);jsonOut(w,200,h)
}
func (a *app) cleanupRemote(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};a.storageMu.Lock();defer a.storageMu.Unlock()
 count,total,e:=a.retryRemoteDeletes(r.Context(),100);if e!=nil{internal(w,e);return};jsonOut(w,200,M{"success":count==total,"deleted":count,"remainingInBatch":total-count})
}
