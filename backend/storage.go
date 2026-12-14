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
func validHTTP(raw string)bool{u,e:=url.Parse(raw);return e==nil&&(u.Scheme=="http"||u.Scheme=="https")&&u.Hostname()!=""&&u.User==nil&&u.RawQuery==""&&u.Fragment==""}
func (b backend) validate()error{
 if strings.TrimSpace(b.Name)==""||len(b.Name)>200{return errors.New("Invalid name")}
 if b.Mode!="proxy"&&b.Mode!="public"{return errors.New("Invalid serving mode")}
 if b.Mode=="public"&&!validHTTP(b.PublicURL){return errors.New("Invalid public URL")}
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
 p,e:=a.policy(u.ID);if e!=nil{internal(w,e);return};def:=a.setting("default_backend","local");if p.Backend!=""{def=p.Backend}
 bs,e:=a.backends();if e!=nil{internal(w,e);return};out:=[]M{};for _,b:=range bs{allowed:=b.Enabled&&(b.ID==def||u.Role=="admin"&&p.Backend=="");out=append(out,M{"id":b.ID,"name":b.Name,"type":b.Type,"uploadAllowed":allowed,"enabled":b.Enabled})};jsonOut(w,200,M{"backends":out,"defaultUploadBackendId":def})
}
func (a *app) storageInfo(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 bs,e:=a.backends();if e!=nil{internal(w,e);return};active:=a.setting("default_backend","local");out:=[]M{}
 for _,b:=range bs{
  var count,used int64;if e=a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(size),0) FROM images WHERE backend_id=?",b.ID).Scan(&count,&used);e!=nil{internal(w,e);return}
  capacity:=a.capacity(b,used)
  var quota any;if b.Quota.Valid{quota=b.Quota.Int64}
  mask:=M{};if b.Secret.AccessKeyID!=""{mask["accessKeyId"]="********"};if b.Secret.SecretAccessKey!=""{mask["secretAccessKey"]="********"};if b.Secret.BotToken!=""{mask["botToken"]="********"}
  out=append(out,M{"id":b.ID,"name":b.Name,"type":b.Type,"config":b.Config,"secretsMasked":mask,"quotaBytes":quota,"enabled":b.Enabled,"isDefault":b.ID==active,"sortOrder":0,"servingMode":b.Mode,"publicUrl":b.PublicURL,"usage":M{"count":count,"bytes":used},"capacity":capacity,"health":a.health(b.ID)})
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
 var count int;if e=a.db.QueryRow("SELECT (SELECT COUNT(*) FROM images WHERE backend_id=?)+(SELECT COUNT(*) FROM pending_remote_deletes WHERE backend_id=?)",b.ID,b.ID).Scan(&count);e!=nil{internal(w,e);return}
 var bound int;if e=a.db.QueryRow("SELECT COUNT(*) FROM user_policies WHERE backend_id=?",b.ID).Scan(&bound);e!=nil{internal(w,e);return}
 if r.Method=="DELETE"{if id=="local"||id==active||count!=0||bound!=0{bad(w,"Storage is in use");return};if _,e=a.db.Exec("DELETE FROM storage_backends WHERE id=?",id);e!=nil{internal(w,e);return};jsonOut(w,200,M{"success":true});return}
 var p backendPatch;if !readJSON(w,r,&p){return}
 if creating{b.Type=p.Type;if b.Type!="s3"&&b.Type!="telegram"{bad(w,"Invalid backend type");return};b.Name=b.Type}
 if p.Name!=nil{b.Name=strings.TrimSpace(*p.Name)}
 if p.Config!=nil{if count>0&&*p.Config!=b.Config{bad(w,"Cannot change storage location while objects exist");return};b.Config=*p.Config}
 if p.Secrets!=nil{
  if p.Secrets.AccessKeyID!=""&&p.Secrets.AccessKeyID!="********"{b.Secret.AccessKeyID=p.Secrets.AccessKeyID};if p.Secrets.SecretAccessKey!=""&&p.Secrets.SecretAccessKey!="********"{b.Secret.SecretAccessKey=p.Secrets.SecretAccessKey};if p.Secrets.BotToken!=""&&p.Secrets.BotToken!="********"{if count>0&&p.Secrets.BotToken!=b.Secret.BotToken{bad(w,"Cannot change bot while objects exist");return};b.Secret.BotToken=p.Secrets.BotToken}
 }
 if p.QuotaBytes!=nil{if *p.QuotaBytes<0{bad(w,"Invalid quota");return};b.Quota=sql.NullInt64{Int64:*p.QuotaBytes,Valid:*p.QuotaBytes!=0}}
 if p.Enabled!=nil{b.Enabled=*p.Enabled}
 if p.ServingMode!=nil{b.Mode=*p.ServingMode};if p.PublicURL!=nil{b.PublicURL=strings.TrimRight(*p.PublicURL,"/")}
 if b.Config.Region==""&&b.Type=="s3"{b.Config.Region="auto"}
 makeDefault:=p.IsDefault!=nil&&*p.IsDefault
 if !b.Enabled&&(b.ID==active||makeDefault||bound!=0){bad(w,"Default storage must remain enabled");return}
 if e=b.validate();e!=nil{bad(w,e.Error());return}
 c,_:=json.Marshal(b.Config);s,_:=json.Marshal(b.Secret);sealed,e:=a.seal("storage:"+b.ID,string(s));if e!=nil{internal(w,e);return}
 tx,e:=a.db.Begin();if e!=nil{internal(w,e);return};defer tx.Rollback()
 if _,e=tx.Exec("INSERT INTO storage_backends("+backendCols+") VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,config=excluded.config,secret=excluded.secret,quota=excluded.quota,enabled=excluded.enabled,serving_mode=excluded.serving_mode,public_url=excluded.public_url",b.ID,b.Name,b.Type,string(c),sealed,b.Quota,b.Enabled,b.Mode,b.PublicURL);e!=nil{internal(w,e);return}
 if makeDefault{if _,e=tx.Exec("UPDATE settings SET value=? WHERE key='default_backend'",b.ID);e!=nil{internal(w,e);return}}
 if _,e=tx.Exec("DELETE FROM storage_health WHERE backend_id=?",b.ID);e!=nil{internal(w,e);return}
 if e=tx.Commit();e!=nil{internal(w,e);return};jsonOut(w,200,M{"success":true,"id":b.ID})
}
var remoteHTTP=&http.Client{Timeout:90*time.Second,Transport:remoteTransport(),CheckRedirect:func(req *http.Request,via []*http.Request)error{return http.ErrUseLastResponse}}
func remoteTransport()*http.Transport{t:=http.DefaultTransport.(*http.Transport).Clone();t.MaxIdleConns=64;t.MaxIdleConnsPerHost=8;t.MaxConnsPerHost=16;t.ResponseHeaderTimeout=30*time.Second;t.TLSHandshakeTimeout=10*time.Second;return t}
var s3Cache=struct{sync.Mutex;clients map[string]*s3.Client}{clients:map[string]*s3.Client{}}
func (b backend) s3client()*s3.Client{
 raw,_:=json.Marshal([]any{b.Config,b.Secret});key:=digest(string(raw));s3Cache.Lock();defer s3Cache.Unlock();if c:=s3Cache.clients[key];c!=nil{return c};if len(s3Cache.clients)>=64{for k:=range s3Cache.clients{delete(s3Cache.clients,k);break}}
 creds:=aws.CredentialsProviderFunc(func(context.Context)(aws.Credentials,error){return aws.Credentials{AccessKeyID:b.Secret.AccessKeyID,SecretAccessKey:b.Secret.SecretAccessKey,Source:"PicHost"},nil})
 c:=s3.New(s3.Options{Region:b.Config.Region,Credentials:creds,BaseEndpoint:aws.String(b.Config.Endpoint),UsePathStyle:b.Config.ForcePathStyle,HTTPClient:remoteHTTP});s3Cache.clients[key]=c;return c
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
 if b.Mode=="public"&&b.Type=="s3"&&mime!="image/svg+xml"&&w.Header().Get("Vary")!="Referer"{u,e:=url.Parse(b.PublicURL);if e!=nil{fail(w,502,"UNAVAILABLE","Invalid public URL");return};u.Path=strings.TrimRight(u.Path,"/")+"/"+b.objectKey(key);u.RawPath="";http.Redirect(w,r,u.String(),302);return}
 if b.Type=="s3"{
  c:=b.s3client()
  if r.Method=="HEAD"{out,e:=c.HeadObject(r.Context(),&s3.HeadObjectInput{Bucket:aws.String(b.Config.Bucket),Key:aws.String(b.objectKey(key))});if e!=nil{fail(w,502,"UNAVAILABLE","Storage unavailable");return};w.Header().Set("Content-Type",mime);if out.ContentLength!=nil{w.Header().Set("Content-Length",strconv.FormatInt(*out.ContentLength,10))};return}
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
 h:=a.probeStorage(r.Context(),b);jsonOut(w,200,h)
}
func (a *app) cleanupRemote(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};a.storageMu.Lock();defer a.storageMu.Unlock()
 rows,e:=a.db.Query("SELECT key,backend_id,ref FROM pending_remote_deletes LIMIT 100");if e!=nil{internal(w,e);return};type entry struct{key,id,ref string};items:=[]entry{};for rows.Next(){var v entry;if e=rows.Scan(&v.key,&v.id,&v.ref);e!=nil{rows.Close();internal(w,e);return};items=append(items,v)};e=rows.Err();rows.Close();if e!=nil{internal(w,e);return}
 count:=0;for _,v:=range items{if r.Context().Err()!=nil{break};b,e:=a.backend(v.id);if e==nil&&b.remove(r.Context(),v.key,v.ref)==nil{if _,e=a.db.Exec("DELETE FROM pending_remote_deletes WHERE key=?",v.key);e==nil{count++}}}
 jsonOut(w,200,M{"success":count==len(items),"deleted":count,"remainingInBatch":len(items)-count})
}
