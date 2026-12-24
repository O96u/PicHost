package main

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "embed"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "io/fs"
 "log/slog"
 "net"
 "net/http"
 "os"
 "os/signal"
 "path/filepath"
 "strconv"
 "strings"
 "sync"
 "syscall"
 "time"
 _ "modernc.org/sqlite"
)

const version = "2.0.7"
const maxFile = int64(10 << 20)
const maxRequest = int64(101 << 20)
const sessionCookie = "pic_v2_session"

//go:embed all:web
var webFS embed.FS

type M = map[string]any
type app struct {
 db *sql.DB
 dir string
 mu sync.Mutex
 storageMu sync.Mutex
 configMu sync.Mutex
 secretKey []byte
 authSlots chan struct{}
 thumbMu sync.Mutex
 thumbReady bool
 thumbCount int
 thumbBytes int64
 jobMu sync.Mutex
 jobID string
 jobCancel context.CancelFunc
 jobWG sync.WaitGroup
 limits map[string]window
 captchas map[string]challenge
 uploadSlots chan struct{}
 trustedProxies []*net.IPNet
}
type window struct { n int; until time.Time }
type challenge struct { target int; until time.Time; confirmed bool }
type user struct { ID int64 `json:"id"`; Username string `json:"username"`; Role string `json:"role"` }

const schema = `
PRAGMA foreign_keys=ON;
PRAGMA journal_mode=WAL;
PRAGMA busy_timeout=5000;
CREATE TABLE IF NOT EXISTS users(id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN ('admin','user')), auto_delete_days INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS user_policies(user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,disabled INTEGER NOT NULL DEFAULT 0,quota_bytes INTEGER NOT NULL DEFAULT 0,backend_id TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS sessions(token_hash TEXT PRIMARY KEY,user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,expires INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS session_expiry ON sessions(expires);
CREATE TABLE IF NOT EXISTS tokens(id INTEGER PRIMARY KEY,user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,token_hash TEXT UNIQUE NOT NULL, prefix TEXT NOT NULL,scope TEXT NOT NULL CHECK(scope IN ('upload','manage')),created_at TEXT NOT NULL);
DELETE FROM tokens WHERE id NOT IN (SELECT MAX(id) FROM tokens GROUP BY user_id);
CREATE UNIQUE INDEX IF NOT EXISTS tokens_one_per_user ON tokens(user_id);
CREATE TABLE IF NOT EXISTS token_secrets(token_hash TEXT PRIMARY KEY REFERENCES tokens(token_hash) ON DELETE CASCADE,ciphertext TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS storage_backends(id TEXT PRIMARY KEY,name TEXT NOT NULL,type TEXT NOT NULL,config TEXT NOT NULL,secret TEXT NOT NULL,quota INTEGER,enabled INTEGER NOT NULL DEFAULT 1,serving_mode TEXT NOT NULL DEFAULT 'proxy',public_url TEXT NOT NULL DEFAULT '');
INSERT OR IGNORE INTO storage_backends(id,name,type,config,secret) VALUES('local','Local','local','{}','{}');
INSERT OR IGNORE INTO settings(key,value) VALUES('default_backend','local');
CREATE TABLE IF NOT EXISTS storage_verification(backend_id TEXT PRIMARY KEY REFERENCES storage_backends(id) ON DELETE CASCADE,result TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS storage_health(backend_id TEXT PRIMARY KEY REFERENCES storage_backends(id) ON DELETE CASCADE,ok INTEGER NOT NULL,latency_ms INTEGER NOT NULL,checked_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS images(key TEXT PRIMARY KEY,user_id INTEGER NOT NULL REFERENCES users(id),original_name TEXT NOT NULL,content_type TEXT NOT NULL,size INTEGER NOT NULL,uploaded_at TEXT NOT NULL,source TEXT NOT NULL CHECK(source IN ('web','api')),backend_id TEXT NOT NULL DEFAULT 'local');
CREATE TABLE IF NOT EXISTS image_details(image_key TEXT PRIMARY KEY REFERENCES images(key) ON DELETE CASCADE,sha256 TEXT NOT NULL DEFAULT '',width INTEGER NOT NULL DEFAULT 0,height INTEGER NOT NULL DEFAULT 0,display_name TEXT NOT NULL DEFAULT '',expires_at TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS image_details_hash ON image_details(sha256);
CREATE TABLE IF NOT EXISTS image_retention_exempt(image_key TEXT PRIMARY KEY REFERENCES images(key) ON DELETE CASCADE,restored_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS image_trash(image_key TEXT PRIMARY KEY REFERENCES images(key) ON DELETE CASCADE,deleted_at TEXT NOT NULL,purge_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS image_trash_purge ON image_trash(purge_at);
CREATE TABLE IF NOT EXISTS remote_objects(image_key TEXT PRIMARY KEY REFERENCES images(key) ON DELETE CASCADE,ref TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS pending_remote_deletes(key TEXT PRIMARY KEY,backend_id TEXT NOT NULL,ref TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS remote_delete_status(key TEXT PRIMARY KEY REFERENCES pending_remote_deletes(key) ON DELETE CASCADE,attempts INTEGER NOT NULL DEFAULT 0,next_at INTEGER NOT NULL DEFAULT 0,blocked INTEGER NOT NULL DEFAULT 0,reason TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS images_backend ON images(backend_id);
CREATE INDEX IF NOT EXISTS images_backend_date ON images(backend_id,uploaded_at DESC,key DESC);
CREATE INDEX IF NOT EXISTS images_owner_backend_date ON images(user_id,backend_id,uploaded_at DESC,key DESC);
CREATE INDEX IF NOT EXISTS images_owner_date ON images(user_id,uploaded_at DESC,key);
CREATE INDEX IF NOT EXISTS images_date ON images(uploaded_at DESC,key);
CREATE INDEX IF NOT EXISTS images_date_desc ON images(uploaded_at DESC,key DESC);
CREATE INDEX IF NOT EXISTS images_owner_date_desc ON images(user_id,uploaded_at DESC,key DESC);
CREATE TABLE IF NOT EXISTS tags(id INTEGER PRIMARY KEY,user_id INTEGER NOT NULL REFERENCES users(id),name TEXT NOT NULL COLLATE NOCASE,color TEXT NOT NULL,created_at TEXT NOT NULL,UNIQUE(user_id,name));
CREATE TABLE IF NOT EXISTS image_tags(image_key TEXT NOT NULL REFERENCES images(key) ON DELETE CASCADE,tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,PRIMARY KEY(image_key,tag_id));
CREATE INDEX IF NOT EXISTS image_tags_tag ON image_tags(tag_id,image_key);
CREATE TABLE IF NOT EXISTS random_routes(id INTEGER PRIMARY KEY, name TEXT NOT NULL, path TEXT NOT NULL UNIQUE, enabled INTEGER NOT NULL CHECK(enabled IN (0,1)), all_images INTEGER NOT NULL CHECK(all_images IN (0,1)), user_id INTEGER NOT NULL DEFAULT 0, tag_mode TEXT NOT NULL CHECK(tag_mode IN ('and','or')), invalid INTEGER NOT NULL DEFAULT 0 CHECK(invalid IN (0,1)), created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS random_route_tags(route_id INTEGER NOT NULL REFERENCES random_routes(id) ON DELETE CASCADE, tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE, mode TEXT NOT NULL CHECK(mode IN ('allow','deny')), PRIMARY KEY(route_id,tag_id));
CREATE INDEX IF NOT EXISTS random_route_tags_tag ON random_route_tags(tag_id);
CREATE TRIGGER IF NOT EXISTS random_tag_deleted BEFORE DELETE ON tags BEGIN
 UPDATE random_routes SET enabled=0,invalid=1 WHERE id IN (SELECT route_id FROM random_route_tags WHERE tag_id=OLD.id);
END;
CREATE TRIGGER IF NOT EXISTS random_user_deleted BEFORE DELETE ON users BEGIN
 UPDATE random_routes SET enabled=0,invalid=1 WHERE user_id=OLD.id;
END;
CREATE TABLE IF NOT EXISTS activity_logs(id INTEGER PRIMARY KEY,user_id INTEGER NOT NULL REFERENCES users(id),action TEXT NOT NULL,key TEXT NOT NULL,original_name TEXT NOT NULL,size INTEGER NOT NULL,content_type TEXT NOT NULL,source TEXT NOT NULL,created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS retention_policies(user_id INTEGER PRIMARY KEY,days INTEGER NOT NULL CHECK(days>=0 AND days<=3650),enabled_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS local_file_journal(image_key TEXT PRIMARY KEY,kind TEXT NOT NULL,stage_name TEXT NOT NULL,new_hash TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS backup_reports(job_id TEXT PRIMARY KEY,report TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS retained_copies(image_key TEXT NOT NULL,backend_id TEXT NOT NULL,ref TEXT NOT NULL,sha256 TEXT NOT NULL,size INTEGER NOT NULL,PRIMARY KEY(image_key,backend_id));
CREATE TABLE IF NOT EXISTS backup_jobs(id TEXT PRIMARY KEY,type TEXT NOT NULL,status TEXT NOT NULL,progress INTEGER NOT NULL DEFAULT 0,total INTEGER NOT NULL DEFAULT 0,message TEXT NOT NULL DEFAULT '',payload TEXT NOT NULL DEFAULT '{}',archive TEXT NOT NULL DEFAULT '',error TEXT NOT NULL DEFAULT '',created_at TEXT NOT NULL,finished_at TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS cdn_purge_queue(path TEXT PRIMARY KEY,generation TEXT NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,next_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS cdn_purge_accepted(path TEXT NOT NULL REFERENCES cdn_purge_queue(path) ON DELETE CASCADE,generation TEXT NOT NULL,origin TEXT NOT NULL,PRIMARY KEY(path,generation,origin));
CREATE TRIGGER IF NOT EXISTS cdn_purge_reset AFTER UPDATE OF generation ON cdn_purge_queue WHEN OLD.generation!=NEW.generation BEGIN
 DELETE FROM cdn_purge_accepted WHERE path=NEW.path;
END;
CREATE TRIGGER IF NOT EXISTS cdn_purge_delete BEFORE DELETE ON images WHEN EXISTS(SELECT 1 FROM settings WHERE key='cdnPurgeConfig' AND value!='') BEGIN
 INSERT INTO cdn_purge_queue(path,generation) VALUES('/'||OLD.key,lower(hex(randomblob(16)))) ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
 INSERT INTO cdn_purge_queue(path,generation) VALUES('/thumb/'||OLD.key,lower(hex(randomblob(16)))) ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
 INSERT INTO cdn_purge_queue(path,generation) SELECT '/thumb/'||OLD.key||'?v='||substr((SELECT sha256 FROM image_details WHERE image_key=OLD.key),1,16),lower(hex(randomblob(16))) WHERE length((SELECT sha256 FROM image_details WHERE image_key=OLD.key))>=16 ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
END;
CREATE TRIGGER IF NOT EXISTS cdn_purge_trash AFTER INSERT ON image_trash WHEN EXISTS(SELECT 1 FROM settings WHERE key='cdnPurgeConfig' AND value!='') BEGIN
 INSERT INTO cdn_purge_queue(path,generation) VALUES('/'||NEW.image_key,lower(hex(randomblob(16)))) ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
 INSERT INTO cdn_purge_queue(path,generation) VALUES('/thumb/'||NEW.image_key,lower(hex(randomblob(16)))) ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
 INSERT INTO cdn_purge_queue(path,generation) SELECT '/thumb/'||NEW.image_key||'?v='||substr((SELECT sha256 FROM image_details WHERE image_key=NEW.image_key),1,16),lower(hex(randomblob(16))) WHERE length((SELECT sha256 FROM image_details WHERE image_key=NEW.image_key))>=16 ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
END;
CREATE TRIGGER IF NOT EXISTS cdn_purge_restore BEFORE DELETE ON image_trash WHEN EXISTS(SELECT 1 FROM settings WHERE key='cdnPurgeConfig' AND value!='') BEGIN
 INSERT INTO cdn_purge_queue(path,generation) VALUES('/'||OLD.image_key,lower(hex(randomblob(16)))) ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
 INSERT INTO cdn_purge_queue(path,generation) VALUES('/thumb/'||OLD.image_key,lower(hex(randomblob(16)))) ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
 INSERT INTO cdn_purge_queue(path,generation) SELECT '/thumb/'||OLD.image_key||'?v='||substr((SELECT sha256 FROM image_details WHERE image_key=OLD.image_key),1,16),lower(hex(randomblob(16))) WHERE length((SELECT sha256 FROM image_details WHERE image_key=OLD.image_key))>=16 ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
END;
CREATE TRIGGER IF NOT EXISTS cdn_purge_details AFTER UPDATE OF sha256,expires_at ON image_details WHEN (OLD.sha256!=NEW.sha256 OR OLD.expires_at!=NEW.expires_at) AND EXISTS(SELECT 1 FROM settings WHERE key='cdnPurgeConfig' AND value!='') BEGIN
 INSERT INTO cdn_purge_queue(path,generation) VALUES('/'||OLD.image_key,lower(hex(randomblob(16)))) ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
 INSERT INTO cdn_purge_queue(path,generation) VALUES('/thumb/'||OLD.image_key,lower(hex(randomblob(16)))) ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
 INSERT INTO cdn_purge_queue(path,generation) SELECT '/thumb/'||OLD.image_key||'?v='||substr(OLD.sha256,1,16),lower(hex(randomblob(16))) WHERE length(OLD.sha256)>=16 ON CONFLICT(path) DO UPDATE SET generation=excluded.generation,attempts=0,next_at=0;
END;
UPDATE backup_jobs SET status='failed',error='Interrupted by restart',finished_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE status IN ('pending','running');
CREATE INDEX IF NOT EXISTS activity_user_date ON activity_logs(user_id,created_at DESC);
`

func newApp(dir string) (*app,error) {
 if _,err:=os.Stat(filepath.Join(dir,"pichost.db")); err==nil { return nil,errors.New("v1 database detected; use the legacy migration command or startup data directory") } else if !os.IsNotExist(err) { return nil,err }
 if err:=os.MkdirAll(filepath.Join(dir,"images"),0700);err!=nil{return nil,err}
 if err:=os.MkdirAll(filepath.Join(dir,"thumbnails"),0700);err!=nil{return nil,err}
 if err:=os.MkdirAll(filepath.Join(dir,"backups"),0700);err!=nil{return nil,err}
 if err:=os.MkdirAll(filepath.Join(dir,"staging"),0700);err!=nil{return nil,err}
 db,err:=sql.Open("sqlite",filepath.Join(dir,"pichost-v2.db"));if err!=nil{return nil,err}
 db.SetMaxOpenConns(1)
 if _,err=db.Exec(schema);err!=nil{db.Close();return nil,err}
 if err=os.Chmod(filepath.Join(dir,"pichost-v2.db"),0600);err!=nil{db.Close();return nil,err}
 if _,e:=os.Stat(filepath.Join(dir,"secret.key"));os.IsNotExist(e){var n int;if err=db.QueryRow("SELECT (SELECT COUNT(*) FROM token_secrets)+(SELECT COUNT(*) FROM storage_backends WHERE secret LIKE 'enc:v1:%')+(SELECT COUNT(*) FROM settings WHERE key IN ('turnstileSecretKey','capSecret','cdnPurgeConfig') AND value LIKE 'enc:v1:%')").Scan(&n);err!=nil||n>0{db.Close();return nil,errors.New("Encryption key missing; restore secret.key before starting")}}
 key,err:=loadSecretKey(dir);if err!=nil{db.Close();return nil,err}
 proxies,err:=parseTrustedProxies(os.Getenv("TRUSTED_PROXY_CIDRS"));if err!=nil{db.Close();return nil,err}
 if os.Getenv("TRUST_PROXY")=="true"&&len(proxies)==0{slog.Warn("TRUST_PROXY ignored; configure TRUSTED_PROXY_CIDRS explicitly")}
 a:=&app{secretKey:key,authSlots:make(chan struct{},2),db:db,dir:dir,limits:map[string]window{},captchas:map[string]challenge{},uploadSlots:make(chan struct{},4),trustedProxies:proxies}
 if err=a.migrateSecrets();err!=nil{db.Close();return nil,err};if err=a.recoverLocalFiles();err!=nil{db.Close();return nil,err};return a,nil
}
func randomToken(n int) string { b:=make([]byte,n);if _,err:=rand.Read(b);err!=nil{panic(err)};return hex.EncodeToString(b) }
func digest(s string) string { h:=sha256.Sum256([]byte(s));return hex.EncodeToString(h[:]) }
func now() string {return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")}
func jsonOut(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json; charset=utf-8");w.Header().Set("Cache-Control","no-store");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func fail(w http.ResponseWriter,status int,code,msg string){jsonOut(w,status,M{"success":false,"error":M{"code":code,"message":msg},"statusMessage":msg,"data":M{"code":code,"message":msg}})}
func bad(w http.ResponseWriter,msg string){fail(w,400,"INVALID_REQUEST",msg)}
func internal(w http.ResponseWriter,err error){slog.Error("request failed","error",err);fail(w,500,"INTERNAL_ERROR","Internal server error")}
func readJSON(w http.ResponseWriter,r *http.Request,v any)bool{
 r.Body=http.MaxBytesReader(w,r.Body,1<<20)
 d:=json.NewDecoder(r.Body)
 if err:=d.Decode(v);err!=nil{bad(w,"Invalid JSON");return false}
 if err:=d.Decode(new(any));err!=io.EOF{bad(w,"Invalid JSON");return false}
 return true
}
func boundedInt(raw string, fallback,min,max int)int{n,e:=strconv.Atoi(raw);if e!=nil{return fallback};if n<min{return min};if n>max{return max};return n}
func (a *app) rate(key string,max int,ttl time.Duration)bool{
 a.mu.Lock();defer a.mu.Unlock()
 t:=time.Now()
 if len(a.limits)>=10000 {for k,v:=range a.limits{if !v.until.After(t){delete(a.limits,k)}}}
 v,ok:=a.limits[key]
 if !ok||!v.until.After(t){if !ok&&len(a.limits)>=10000{return false};v=window{until:t.Add(ttl)}}
 v.n++;a.limits[key]=v;return v.n<=max
}
func (a *app) setting(k,def string)string{var v string;if e:=a.db.QueryRow("SELECT value FROM settings WHERE key=?",k).Scan(&v);e!=nil{return def};return v}
func (a *app) initialized()bool{var n int;return a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&n)==nil&&n>0}
func (a *app) current(r *http.Request)*user{
 c,e:=r.Cookie(sessionCookie);if e!=nil{return nil}
 var u user
 e=a.db.QueryRow("SELECT u.id,u.username,u.role FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires>? AND NOT EXISTS(SELECT 1 FROM user_policies p WHERE p.user_id=u.id AND p.disabled=1)",digest(c.Value),time.Now().Unix()).Scan(&u.ID,&u.Username,&u.Role)
 if e!=nil{return nil};return &u
}
func (a *app) token(raw string,upload bool)*user{
 if raw==""||len(raw)>256{return nil}
 var u user;var scope string
 e:=a.db.QueryRow("SELECT u.id,u.username,u.role,t.scope FROM tokens t JOIN users u ON u.id=t.user_id WHERE t.token_hash=? AND NOT EXISTS(SELECT 1 FROM user_policies p WHERE p.user_id=u.id AND p.disabled=1)",digest(raw)).Scan(&u.ID,&u.Username,&u.Role,&scope)
 if e!=nil||(!upload&&scope!="manage"){return nil};u.Role="user";return &u
}
func (a *app) require(w http.ResponseWriter,r *http.Request,api,upload,admin bool)*user{
 var u *user
 if api&&r.Header.Get("Auth-Token")!=""{u=a.token(strings.TrimSpace(r.Header.Get("Auth-Token")),upload)}else{u=a.current(r)}
 if u==nil{fail(w,401,"UNAUTHORIZED","Authentication required");return nil}
 if admin&&u.Role!="admin"{fail(w,403,"FORBIDDEN","Administrator required");return nil}
 return u
}
// requestOrigin reports the actual incoming origin, not the configured URL.
func(a *app) requestOrigin(r *http.Request)string{
 scheme:="http";if r.TLS!=nil||(a.trustsPeer(r)&&r.Header.Get("X-Forwarded-Proto")=="https"){scheme="https"}
 return scheme+"://"+a.requestHost(r)
}
func(a *app) configuredSite()string{
 if s:=a.setting("siteBaseUrl","");s!=""{return s}
 if s:=strings.TrimSpace(os.Getenv("SITE_BASE_URL"));s!=""{if u,e:=originURL(s);e==nil{return strings.TrimRight(u.String(),"/")}}
 return ""
}
func(a *app) origin(r *http.Request)string{
 if s:=a.configuredSite();s!=""{return s}
 return a.requestOrigin(r)
}
// A preserved Host plus an explicitly configured HTTPS site supports TLS
// termination without trusting arbitrary forwarding headers. Different
// hosts never inherit this exception, and a trusted proxy's proto wins.
func(a *app) browserOrigin(r *http.Request)string{
 actual:=a.requestOrigin(r)
 if r.TLS==nil&&!a.trustsPeer(r){
  // Same-origin browser metadata cannot be forged by cross-origin script.
  // Only infer HTTPS with a matching preserved Host; never trust proxy IP headers here.
  if r.Header.Get("Sec-Fetch-Site")=="same-origin"{
   if u,e:=originURL(r.Header.Get("Origin"));e==nil&&u.Scheme=="https"&&equalOrigin(u.Scheme+"://"+u.Host,"https://"+a.requestHost(r)){return u.Scheme+"://"+u.Host}
  }
  configured:=a.configuredSite()
  if u,e:=originURL(configured);e==nil&&u.Scheme=="https"&&equalOrigin("https://"+u.Host,"https://"+a.requestHost(r)){return strings.TrimRight(configured,"/")}
 }
 return actual
}
func(a *app) sameOrigin(r *http.Request)bool{
 if r.Method=="GET"||r.Method=="HEAD"||r.Method=="OPTIONS"{return true}
 site:=r.Header.Get("Sec-Fetch-Site")
 if site=="cross-site"||site=="same-site"{return false}
 if raw:=r.Header.Get("Origin");raw!=""{return equalOrigin(raw,a.browserOrigin(r))}
 return true
}
// Only endpoints whose handlers authenticate explicit tokens skip cookie CSRF.
// Invalid tokens never fall back to a session.
func tokenMutation(r *http.Request)bool{
 if r.Header.Get("Auth-Token")==""{return false}
 switch r.Method+" "+r.URL.Path{
 case "DELETE /api/images","POST /api/images/batch-delete","POST /api/images/trash/restore","DELETE /api/images/trash","PATCH /api/images/details","POST /api/images/replace":return true
 }
 return false
}
func(a *app) logOriginDenied(r *http.Request){
 if !a.rate("origin-denied-log",20,time.Minute){return}
 safe:=func(raw string)string{u,e:=originURL(raw);if e!=nil||len(raw)>512{return "(missing or invalid)"};return u.Scheme+"://"+u.Host}
 site:=r.Header.Get("Sec-Fetch-Site");switch site{case "same-origin","same-site","cross-site","none":default:site="(missing or invalid)"}
 slog.Warn("cross-origin request denied","method",r.Method,"origin",safe(r.Header.Get("Origin")),"expected_origin",safe(a.browserOrigin(r)),"peer",peerIP(r).String(),"trusted_proxy",a.trustsPeer(r),"fetch_site",site)
}
func (a *app) handler()http.Handler{
 m:=http.NewServeMux()
 m.HandleFunc("GET /api/startup",func(w http.ResponseWriter,r *http.Request){jsonOut(w,200,M{"stage":"ready"})})
 m.HandleFunc("GET /api/health",func(w http.ResponseWriter,r *http.Request){if e:=a.db.PingContext(r.Context());e!=nil{fail(w,503,"UNAVAILABLE","Database unavailable");return};jsonOut(w,200,M{"ok":true,"status":"ok","version":version})})
 m.HandleFunc("GET /api/site/branding",a.siteBranding)
 m.HandleFunc("GET /api/site/logo",a.siteAsset)
 m.HandleFunc("GET /api/site/favicon",a.siteAsset)
 m.HandleFunc("GET /api/auth/status",a.status)
 m.HandleFunc("GET /api/auth/config",a.status)
 m.HandleFunc("GET /api/auth/me",func(w http.ResponseWriter,r *http.Request){if u:=a.require(w,r,false,false,false);u!=nil{jsonOut(w,200,M{"authenticated":true,"user":u})}})
 m.HandleFunc("POST /api/setup",a.setup)
 m.HandleFunc("POST /api/auth/login",a.login)
 m.HandleFunc("POST /api/auth/register",a.register)
 m.HandleFunc("POST /api/auth/logout",a.logout)
 m.HandleFunc("PATCH /api/auth/password",a.password)
 m.HandleFunc("PATCH /api/auth/account",a.updateOwnAccount)
 m.HandleFunc("GET /api/auth/captcha",a.captcha)
 m.HandleFunc("POST /api/auth/captcha/confirm",a.confirm)
 m.HandleFunc("GET /api/user/api-token",a.tokenInfo)
 m.HandleFunc("DELETE /api/user/api-token",a.revokeToken)
 m.HandleFunc("PATCH /api/user/api-token",a.changeTokenScope)
 m.HandleFunc("GET /api/user/quota",a.quotaAPI)
 m.HandleFunc("GET /api/user/upload-policy",a.uploadPolicyAPI)
 m.HandleFunc("GET /api/admin/runtime",a.runtimeAPI)
 m.HandleFunc("GET /api/version/latest",a.versionAPI)
 m.HandleFunc("POST /api/user/api-token/reveal",a.revealToken)
 m.HandleFunc("POST /api/user/api-token/regenerate",a.regenerate)
 m.HandleFunc("POST /api/settings/api-token/regenerate",a.regenerate)
 m.HandleFunc("GET /api/images",a.list)
 m.HandleFunc("GET /api/images/trash",a.list)
 m.HandleFunc("GET /api/images/trash/preview",a.trashPreview)
 m.HandleFunc("POST /api/images/trash/restore",a.trashAPI)
 m.HandleFunc("DELETE /api/images/trash",a.trashAPI)
 m.HandleFunc("PATCH /api/images/details",a.detailsAPI)
 m.HandleFunc("POST /api/images/replace",a.replaceAPI)
 m.HandleFunc("GET /api/images/search",a.list)
 m.HandleFunc("GET /api/images/count",a.list)
 m.HandleFunc("POST /api/images/upload",a.upload)
 m.HandleFunc("POST /api/index.php",a.upload)
 m.HandleFunc("DELETE /api/images",a.delete)
 m.HandleFunc("POST /api/images/batch-delete",a.delete)
 m.HandleFunc("GET /api/folders",func(w http.ResponseWriter,r *http.Request){if a.require(w,r,false,false,false)!=nil{jsonOut(w,200,M{"folders":[]string{"images"}})}})
 m.HandleFunc("GET /api/storage-backends",a.storageList)
 m.HandleFunc("GET /api/image-cdn-routes",a.cdnRoutesAPI)
 m.HandleFunc("GET /_pichost/cdn-probe",a.cdnProbe)
 m.HandleFunc("POST /api/admin/cdn-check",a.cdnCheckAPI)
 m.HandleFunc("GET /api/admin/cdn-purge",a.cdnPurgeAPI)
 m.HandleFunc("PATCH /api/admin/cdn-purge",a.cdnPurgeAPI)
 m.HandleFunc("GET /api/stats",a.stats)
 m.HandleFunc("GET /api/logs",a.logs)
 m.HandleFunc("DELETE /api/logs",a.clearLogs)
 m.HandleFunc("GET /api/admin/users",a.usersAPI)
 m.HandleFunc("POST /api/admin/users",a.usersAPI)
 m.HandleFunc("PATCH /api/admin/users/{id}",a.usersAPI)
 m.HandleFunc("DELETE /api/admin/users/{id}",a.usersAPI)
 m.HandleFunc("GET /api/settings",a.settings)
 m.HandleFunc("PATCH /api/settings",a.settings)
 m.HandleFunc("GET /api/user/settings",a.userSettings)
 m.HandleFunc("PATCH /api/user/settings",a.userSettings)
 m.HandleFunc("GET /api/admin/storage",a.storageInfo)
 m.HandleFunc("GET /api/admin/storage/templates",a.storageTemplates)
 m.HandleFunc("POST /api/admin/storage",a.storageChange)
 m.HandleFunc("PATCH /api/admin/storage/{id}",a.storageChange)
 m.HandleFunc("DELETE /api/admin/storage/{id}",a.storageChange)
 m.HandleFunc("POST /api/admin/storage/{id}/test",a.storageTest)
 a.jobRoutes(m)
 m.HandleFunc("GET /api/tags",a.tags)
 m.HandleFunc("POST /api/tags",a.tags)
 m.HandleFunc("PATCH /api/tags/{id}",a.tags)
 m.HandleFunc("DELETE /api/tags/{id}",a.tags)
 m.HandleFunc("POST /api/tags/merge",a.merge)
 m.HandleFunc("POST /api/images/tags",a.imageTags)
 m.HandleFunc("PATCH /api/images/tags",a.imageTags)
 m.HandleFunc("DELETE /api/images/tags",a.imageTags)
 m.HandleFunc("POST /api/images/batch-tags",a.imageTags)
 m.HandleFunc("GET /images/{path...}",a.serveImage)
 m.HandleFunc("GET /thumb/images/{path...}",a.thumbnail)
 m.HandleFunc("GET /api/admin/random-routes",a.randomRoutesAPI)
 m.HandleFunc("PATCH /api/admin/random-routes",a.randomRoutesAPI)
 m.HandleFunc("POST /api/admin/random-routes",a.randomRoutesAPI)
 m.HandleFunc("PATCH /api/admin/random-routes/{id}",a.randomRoutesAPI)
 m.HandleFunc("DELETE /api/admin/random-routes/{id}",a.randomRoutesAPI)
 m.HandleFunc("POST /api/admin/storage/cleanup",a.cleanupRemote)
 m.HandleFunc("GET /api/admin/storage/cleanup",a.remoteDeleteList)
 m.HandleFunc("PATCH /api/admin/storage/cleanup",a.remoteDeleteAction)
 m.HandleFunc("/api/",func(w http.ResponseWriter,r *http.Request){fail(w,404,"NOT_FOUND","Unknown API endpoint")})
 root,_:=fs.Sub(webFS,"web")
 static:=http.FileServer(http.FS(root))
 spa:=func(w http.ResponseWriter,r *http.Request){
  if r.Method!="GET"&&r.Method!="HEAD"{w.WriteHeader(405);return}
  name:=strings.TrimPrefix(r.URL.Path,"/");if name==""{name="index.html"}
  if f,e:=fs.Stat(root,name);e==nil&&!f.IsDir(){static.ServeHTTP(w,r);return}
  if !spaRoute(r.URL.Path){http.NotFound(w,r);return}
  b,e:=fs.ReadFile(root,"index.html");if e!=nil{internal(w,e);return};w.Header().Set("Content-Type","text/html; charset=utf-8");w.Header().Set("Cache-Control","no-store");if r.Method!="HEAD"{_,_=w.Write(b)}
 }
 // The Nuxt API documentation page is /api. Do not redirect it to the API catch-all.
 m.HandleFunc("GET /api",spa)
 m.HandleFunc("GET /api/{$}",spa)
 m.HandleFunc("/",spa)
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store")
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("Referrer-Policy","strict-origin-when-cross-origin")
  r=a.rewriteLegacyImage(r)
  // Negotiate only document responses, after legacy image URL rewriting.
  // APIs, images and static assets retain their original wire contracts.
  random:=a.randomRequest(r)
  if !random&&wantsErrorHTML(r){w=&documentErrorWriter{ResponseWriter:w,request:r}}
  if !a.hostAllowed(w,r,random){return}
  // Multipart upload checks the actual auth source inside its handler.
  isUpload:=r.Method=="POST"&&(r.URL.Path=="/api/images/upload"||r.URL.Path=="/api/index.php")
  if !isUpload&&!tokenMutation(r)&&!a.sameOrigin(r){a.logOriginDenied(r);fail(w,403,"FORBIDDEN","Cross-origin request denied");return}
  if random{a.randomImage(w,r);return}
  m.ServeHTTP(w,r)
 })
}
func main(){
 logOutput:=io.Writer(os.Stderr)
 if path:=os.Getenv("PICHOST_LOG_FILE");path!=""{
  writer,err:=newRotatingLog(path,10<<20,3);if err!=nil{slog.Error("open runtime log","error",err);os.Exit(1)}
  logOutput=writer
 }
 logConfig:=configureRuntimeLogging(logOutput)
 fnos:=isFnosLaunch(os.Args[1:])
 if len(os.Args)>1&&!fnos{if e:=offlineCommand(os.Args[1:]);e!=nil{slog.Error("offline operation failed","error",e);os.Exit(1)};return}
 dir:=os.Getenv("DATA_DIR");if dir==""{dir="./data"}
 port:=os.Getenv("PORT");if port==""{port="6892"}
 ctx,stop:=signal.NotifyContext(context.Background(),syscall.SIGTERM,os.Interrupt);defer stop()
 gate:=newStartupGate()
 s:=&http.Server{Addr:":"+port,Handler:gate,ReadHeaderTimeout:10*time.Second,ReadTimeout:3*time.Minute,WriteTimeout:3*time.Minute,IdleTimeout:60*time.Second,MaxHeaderBytes:1<<20}
 network:=listenNetwork(fnos)
 listener,e:=net.Listen(network,s.Addr);if e!=nil{slog.Error("listen","error",e);os.Exit(1)}
 served:=make(chan error,1)
 go func(){served<-s.Serve(listener)}()
 shutdownDone:=make(chan struct{})
 go func(){defer close(shutdownDone);<-ctx.Done();c,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel();if e:=s.Shutdown(c);e!=nil{_ = s.Close()}}()
 progress:=func(stage string){gate.setStage(stage);slog.Info("startup","stage",stage)}
 resolved,e:=startupDataDirContext(ctx,dir,progress)
 var a *app
 if e==nil&&ctx.Err()==nil{progress("opening");a,e=newApp(resolved)}
 if e!=nil{
  slog.Error("startup failed; original data retained; check configuration and permissions","error",e)
  gate.setStage("failed")
  // Keep the status page reachable; never expose a fresh setup or raw errors.
  // The administrator can correct the cause and restart the container.
  select{case <-ctx.Done():case e=<-served:if !errors.Is(e,http.ErrServerClosed){slog.Error("serve","error",e)}}
  stop();<-shutdownDone;return
 }
 if a==nil{stop();<-shutdownDone;return}
 defer a.db.Close()
 gate.publish(runtimeAccessLog(a.handler(),logConfig,a.ip))
 maintenanceDone:=make(chan struct{})
 go func(){defer close(maintenanceDone);a.maintenance(ctx)}()
 cdnDone:=make(chan struct{});go func(){defer close(cdnDone);a.cdnMaintenance(ctx)}()
 slog.Info("PicHost","version",version,"port",port,"network",network,"listen",listener.Addr().String())
 if e=<-served;e!=nil&&!errors.Is(e,http.ErrServerClosed){slog.Error("serve","error",e)}
 stop();<-shutdownDone;<-maintenanceDone;<-cdnDone;a.stopJobs()
}
