package main

// The legacy database is never opened by newApp. Migration publishes a complete
// new directory only after all checks pass. Stop every legacy writer first.
import (
 "archive/tar"
 "compress/gzip"
 "context"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "regexp"
 "strings"
 "time"

 "golang.org/x/crypto/scrypt"
 "crypto/subtle"
 "golang.org/x/sys/unix"
)

var legacyPasswordPattern=regexp.MustCompile("^scrypt\\$16384\\$8\\$1\\$[a-f0-9]{32}\\$[a-f0-9]{128}$")
func verifyLegacyPassword(p,h string)bool{
 if !validPassword(p)||!legacyPasswordPattern.MatchString(h){return false}
 parts:=strings.Split(h,"$")
 expected,e:=hex.DecodeString(parts[5]);if e!=nil{return false}
 actual,e:=scrypt.Key([]byte(p),[]byte(parts[4]),16384,8,1,64)
 return e==nil&&subtle.ConstantTimeCompare(actual,expected)==1
}

// Keep exact legacy keys, including mixed-case identifiers and flat/nested paths.
// Never permit traversal, control characters, URL escapes or arbitrary files.
type safeImageKey struct{}
var legacySegment=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")
var legacyFilename=regexp.MustCompile("(?i)^[a-z0-9][a-z0-9._-]{0,254}\\.(jpg|jpeg|png|gif|webp|svg|ico)$")
func(safeImageKey) MatchString(key string)bool{
 if len(key)>1024||strings.Contains(key,".."){return false}
 parts:=strings.Split(key,"/")
 if len(parts)<2||parts[0]!="images"||!legacyFilename.MatchString(parts[len(parts)-1]){return false}
 for _,p:=range parts[1:len(parts)-1]{if !legacySegment.MatchString(p){return false}}
 return true
}

// Old public URLs omitted images/ and optionally the date path. Rewrite only
// exact indexed paths; no filesystem lookup and no catch-all of application routes.
func(a *app) rewriteLegacyImage(r *http.Request)*http.Request{
 if r.Method!="GET"&&r.Method!="HEAD"{return r}
 raw:=strings.TrimPrefix(r.URL.Path,"/")
 if strings.HasPrefix(raw,"images/")||strings.HasPrefix(raw,"thumb/")||strings.HasPrefix(raw,"api/")||strings.HasPrefix(raw,"_nuxt/"){return r}
 key:="images/"+raw
 if !imageKey.MatchString(key)||a.setting("legacy_imported","")!="1"{return r}
 var found string
 e:=a.db.QueryRow("SELECT key FROM images WHERE key=?",key).Scan(&found)
 if e==sql.ErrNoRows&&!strings.Contains(raw,"/")&&a.setting("legacy_hidden_links","false")=="true"{
  // Prefer a flat exact key; otherwise accept only an unambiguous suffix.
  rows,err:=a.db.Query("SELECT key FROM images WHERE substr(key,-length(?))=? LIMIT 2","/"+raw,"/"+raw)
  if err!=nil{return r}
  n:=0;for rows.Next(){if rows.Scan(&found)!=nil{rows.Close();return r};n++};err=rows.Err();rows.Close()
  if err!=nil||n!=1{return r};e=nil
 }
 if e!=nil{return r}
 clone:=r.Clone(r.Context());clone.URL.Path="/"+found;clone.URL.RawPath="";return clone
}

func regularLegacyFile(root,key string)(string,error){
 if !imageKey.MatchString(key){return "",errors.New("unsupported legacy image path")}
 p:=root
 for _,part:=range strings.Split(key,"/"){
  p=filepath.Join(p,part);st,e:=os.Lstat(p);if e!=nil{return "",e}
  if st.Mode()&os.ModeSymlink!=0{return "",errors.New("legacy symlink refused")}
  if p!=filepath.Join(root,filepath.FromSlash(key))&&!st.IsDir(){return "",errors.New("invalid legacy directory")}
 }
 st,e:=os.Stat(p);if e!=nil||!st.Mode().IsRegular(){return "",errors.New("legacy original missing or not regular")}
 return p,nil
}

func legacyDatabase(dir string)(bool,error){
 st,e:=os.Lstat(filepath.Join(dir,"pichost.db"))
 if os.IsNotExist(e){return false,nil}
 if e!=nil{return false,e}
 if !st.Mode().IsRegular(){return false,errors.New("legacy database is not a regular file")}
 return true,nil
}
func existingCurrent(dir string)(bool,error){
 st,e:=os.Lstat(filepath.Join(dir,"pichost-v2.db"))
 if os.IsNotExist(e){return false,nil}
 if e!=nil{return false,e}
 if !st.Mode().IsRegular(){return false,errors.New("current database is not a regular file")}
 u:=url.URL{Scheme:"file",Path:filepath.ToSlash(filepath.Join(dir,"pichost-v2.db")),RawQuery:"mode=ro"}
 db,e:=sql.Open("sqlite",u.String());if e!=nil{return false,e};defer db.Close()
 var count int
 if e=db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('users','settings','images','user_policies')").Scan(&count);e!=nil||count!=4{return false,errors.New("unrecognized or incomplete application database; inspect before starting")}
 return true,nil
}

func migratedCurrent(dir string)bool{
 st,e:=os.Lstat(dir);if e!=nil||!st.IsDir(){return false}
 ok,e:=existingCurrent(dir);if e!=nil||!ok{return false}
 u:=url.URL{Scheme:"file",Path:filepath.ToSlash(filepath.Join(dir,"pichost-v2.db")),RawQuery:"mode=ro"}
 db,e:=sql.Open("sqlite",u.String());if e!=nil{return false};defer db.Close()
 var marker string
 return db.QueryRow("SELECT value FROM settings WHERE key='legacy_imported'").Scan(&marker)==nil&&marker=="1"
}

// The public data directory is /data. Keep legacy files intact and publish
// converted data under current. Explicit old preview mounts remain supported.
func startupDataDir(dir string)(string,error){return startupDataDirContext(context.Background(),dir,func(string){})}
func startupDataDirContext(ctx context.Context,dir string,progress func(string))(string,error){
 progress("detecting")
 dir,e:=filepath.Abs(dir);if e!=nil{return "",e}
 target:=filepath.Join(dir,"current")
 current,e:=existingCurrent(dir);if e!=nil{return "",e}
 if migratedCurrent(target){if current{return "",errors.New("both current data layouts detected; select DATA_DIR explicitly")};return target,nil}
 if _,e=os.Lstat(target);e==nil{return "",errors.New("incomplete or conflicting migration target; review before starting")}else if !os.IsNotExist(e){return "",e}
 source:=dir
 if explicit:=os.Getenv("LEGACY_DATA_DIR");explicit!=""{source,e=filepath.Abs(explicit);if e!=nil{return "",e}}
 yes,e:=legacyDatabase(source);if e!=nil{return "",e}
 if !yes&&source==dir&&dir=="/data-v2"{source="/data";yes,e=legacyDatabase(source);if e!=nil{return "",e}}
 if !yes{
  if os.Getenv("LEGACY_DATA_DIR")!=""{return "",errors.New("LEGACY_DATA_DIR does not contain pichost.db")}
  if !current{
   // A populated image directory without its database is not a fresh install.
   for _,name:=range []string{"images","backups"}{entries,e:=os.ReadDir(filepath.Join(dir,name));if e!=nil&&!os.IsNotExist(e){return "",e};if len(entries)>0{return "",errors.New("data files found without database; restore the database before starting")}}
  }
  return dir,nil
 }
 if current{return "",errors.New("both legacy and current databases detected; select the desired DATA_DIR explicitly")}
 if e=os.MkdirAll(dir,0700);e!=nil{return "",e}
 if e=migrateLegacyWithProgress(ctx,source,target,false,progress);e!=nil{return "",e}
 return target,nil
}

type legacyReport struct{
 Users int
 Images int
 LocalImages int
 RemoteImages int
 Tokens int
 Tags int
 ArchiveImport bool
 Notes []string
}

func snapshotLegacy(source,dest string)error{
 st,e:=os.Lstat(filepath.Join(source,"pichost.db"));if e!=nil||!st.Mode().IsRegular(){return errors.New("legacy database missing")}
 u:=url.URL{Scheme:"file",Path:filepath.ToSlash(filepath.Join(source,"pichost.db")),RawQuery:"mode=ro"}
 db,e:=sql.Open("sqlite",u.String());if e!=nil{return e};defer db.Close();db.SetMaxOpenConns(1)
 var integrity string
 if e=db.QueryRow("PRAGMA integrity_check").Scan(&integrity);e!=nil||integrity!="ok"{return errors.New("legacy database integrity check failed")}
 // VACUUM INTO includes committed WAL data without rewriting the source DB.
 if _,e=db.Exec("VACUUM INTO ?",dest);e!=nil{return fmt.Errorf("legacy snapshot: %w",e)}
 return os.Chmod(dest,0600)
}

func migrateLegacy(ctx context.Context,source,target string,archive bool)error{return migrateLegacyWithProgress(ctx,source,target,archive,func(string){})}
func migrateLegacyWithProgress(ctx context.Context,source,target string,archive bool,progress func(string))error{
 progress("snapshot")
 source,e:=filepath.Abs(source);if e!=nil{return e};target,e=filepath.Abs(target);if e!=nil{return e}
 if source==target{return errors.New("migration target must be separate")}
 source,e=filepath.EvalSymlinks(source);if e!=nil{return e}
 parent,e:=filepath.EvalSymlinks(filepath.Dir(target));if e!=nil{return e}
 target=filepath.Join(parent,filepath.Base(target))
 if source==target{return errors.New("migration target must be separate")}
 parentFD,e:=os.Open(parent);if e!=nil{return e};defer parentFD.Close()
 fd,e:=unix.Open(filepath.Join(parent,".pichost-migration.lock"),unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW,0600);if e!=nil{return e};defer unix.Close(fd)
 var lockStat unix.Stat_t;if e=unix.Fstat(fd,&lockStat);e!=nil||lockStat.Mode&unix.S_IFMT!=unix.S_IFREG{return errors.New("invalid migration lock")}
 if e=unix.Flock(fd,unix.LOCK_EX|unix.LOCK_NB);e!=nil{return errors.New("migration already in progress")}
 defer unix.Flock(fd,unix.LOCK_UN)
 if _,e=os.Lstat(target);!os.IsNotExist(e){return errors.New("migration target already exists; never overwrite")}
 temp,e:=os.MkdirTemp(parent,".pichost-migrate-");if e!=nil{return e};defer os.RemoveAll(temp)
 a,e:=newApp(temp);if e!=nil{return e};defer a.db.Close()
 backup:=filepath.Join(temp,"backups","legacy")
 if e=os.MkdirAll(backup,0700);e!=nil{return e}
 snap:=filepath.Join(backup,"pichost.db")
 if e=snapshotLegacy(source,snap);e!=nil{return e}
 old,e:=sql.Open("sqlite",(&url.URL{Scheme:"file",Path:snap,RawQuery:"mode=ro"}).String());if e!=nil{return e};defer old.Close()
 report:=legacyReport{ArchiveImport:archive,Notes:[]string{"Original data retained; old sessions not imported; automatic retention disabled pending review.","Recheck reverse proxy, login verification and storage connectivity before public use."}}
 if archive{report.Notes=append(report.Notes,"Archive images restored locally; remote configurations and API tokens are not imported from historical unencrypted backups.")}
 // Validate and convert recognized settings; never copy internal marker keys.
 settings:=map[string]string{}
 rows,e:=old.QueryContext(ctx,"SELECT key,value FROM settings");if e!=nil{return e}
 for rows.Next(){var k,v string;if e=rows.Scan(&k,&v);e!=nil{rows.Close();return e};settings[k]=v}
 e=rows.Err();rows.Close();if e!=nil{return e}
 config:=M{"compressionMode":"original","backupIntervalHours":float64(0)}
 for k,n:=range map[string]string{"site_base_url":"siteBaseUrl","image_base_url":"imageBaseUrl","allowed_referer_hosts":"allowedRefererHosts","turnstile_site_key":"turnstileSiteKey","turnstile_secret_key":"turnstileSecretKey","cap_api_endpoint":"capApiEndpoint","cap_secret":"capSecret","login_verification_method":"loginVerificationMethod"}{
  if v:=settings[k];v!=""{config[n]=v}
 }
 // Legacy separation was derived from distinct configured hostnames, not a stored flag.
 // Database settings (including explicit empty values) take precedence over old env.
 if !archive{
  for oldKey,newKey:=range map[string]string{"site_base_url":"siteBaseUrl","image_base_url":"imageBaseUrl"}{
   if _,ok:=settings[oldKey];!ok{envKey:=strings.ToUpper(oldKey);if v:=strings.TrimSpace(os.Getenv(envKey));v!=""{config[newKey]=v}}
  }
 }
 site,_:=config["siteBaseUrl"].(string);image,_:=config["imageBaseUrl"].(string)
 if e=validateDomains(site,image,false);e!=nil{return fmt.Errorf("legacy domain configuration: %w",e)}
 config["domainSeparation"]=!archive&&hostname(site)!=""&&hostname(image)!=""&&hostname(site)!=hostname(image)
 if settings["allow_registration"]=="true"{config["allowRegistration"]=true}
 if v:=settings["webp_quality"];v!=""{var n float64;if _,e=fmt.Sscan(v,&n);e!=nil{return errors.New("invalid legacy quality")};config["webpQuality"]=n}
 if e=a.applyConfig(config);e!=nil{return fmt.Errorf("legacy settings require review: %w",e)}
 progress("accounts")
 // All rows are written to a disposable database, never the source.
 tx,e:=a.db.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 users:=map[int64]bool{};var admin int64
 rows,e=old.QueryContext(ctx,"SELECT id,username,password_hash,role,COALESCE(api_token,'') FROM users ORDER BY id");if e!=nil{return e}
 for rows.Next(){
  var id int64;var name,hash,role,token string
  if e=rows.Scan(&id,&name,&hash,&role,&token);e!=nil{rows.Close();return e}
  if id<=0||!usernamePattern.MatchString(name)||!legacyPasswordPattern.MatchString(hash)||(role!="admin"&&role!="user"){rows.Close();return errors.New("unsupported legacy account")}
  if _,e=tx.Exec("INSERT INTO users(id,username,password_hash,role) VALUES(?,?,?,?)",id,name,hash,role);e!=nil{rows.Close();return e}
  if e=initUserPolicy(tx,id,role,nil,"");e!=nil{rows.Close();return e}
  users[id]=true;report.Users++;if role=="admin"&&admin==0{admin=id}
  if !archive&&token!=""{
   if len(token)<8||len(token)>256{rows.Close();return errors.New("unsupported personal API token")}
   if _,e=tx.Exec("INSERT INTO tokens(user_id,token_hash,prefix,scope,created_at) VALUES(?,?,?,?,?)",id,digest(token),token[:8],"upload",now());e!=nil{rows.Close();return e};report.Tokens++
  }
 }
 e=rows.Err();rows.Close();if e!=nil{return e};if admin==0{return errors.New("legacy site has no administrator")}
 if settings["api_upload_token"]!=""{report.Notes=append(report.Notes,"Legacy global token is not imported; regenerate a personal token.")}
 backends:=map[string]string{"local":"local"};defaultID:="local"
 rows,e=old.QueryContext(ctx,"SELECT id,name,type,config_json,secret_json,serving_mode,public_url,quota_bytes,enabled,is_default FROM storage_backends");if e!=nil{return e}
 for rows.Next(){
  var b backend;var c,s string;var enabled,def int
  if e=rows.Scan(&b.ID,&b.Name,&b.Type,&c,&s,&b.Mode,&b.PublicURL,&b.Quota,&enabled,&def);e!=nil{rows.Close();return e}
  if b.Type=="local"{if b.ID!="local"{rows.Close();return errors.New("unexpected local storage ID")};if !archive{if _,e=tx.Exec("UPDATE storage_backends SET name=?,quota=? WHERE id='local'",b.Name,b.Quota);e!=nil{rows.Close();return e}};continue}
  if archive{continue}
  if b.ID==""||b.ID=="local"{rows.Close();return errors.New("invalid backend ID")}
  b.Enabled=enabled==1
  if json.Unmarshal([]byte(c),&b.Config)!=nil||json.Unmarshal([]byte(s),&b.Secret)!=nil{rows.Close();return errors.New("invalid legacy storage configuration")}
  if e=b.validate();e!=nil{rows.Close();return errors.New("legacy remote backend requires configuration review")}
  cRaw,_:=json.Marshal(b.Config);sRaw,_:=json.Marshal(b.Secret);sealed,e:=a.seal("storage:"+b.ID,string(sRaw));if e!=nil{rows.Close();return e}
  if _,e=tx.Exec("INSERT INTO storage_backends("+backendCols+") VALUES(?,?,?,?,?,?,?,?,?)",b.ID,b.Name,b.Type,string(cRaw),sealed,b.Quota,b.Enabled,b.Mode,b.PublicURL);e!=nil{rows.Close();return e}
  backends[b.ID]=b.Type;if def==1&&b.Enabled{defaultID=b.ID}
 }
 e=rows.Err();rows.Close();if e!=nil{return e}
 progress("images")
 // Preserve path keys and ownership; unowned historical uploads belong to the first admin.
 rows,e=old.QueryContext(ctx,"SELECT i.key,i.backend_id,i.user_id,i.original_name,i.content_type,i.size,i.uploaded_at,COALESCE((SELECT l.source FROM activity_logs l WHERE l.key=i.key AND l.action='upload' ORDER BY l.id DESC LIMIT 1),'web'),COALESCE((SELECT r.ref_json FROM storage_object_refs r WHERE r.backend_id=i.backend_id AND r.key=i.key),'') FROM images i ORDER BY i.key");if e!=nil{return e}
 aliases:=map[string]string{}
 for rows.Next(){
  if e=ctx.Err();e!=nil{rows.Close();return e}
  var key,id,name,mime,at,src,ref string;var owner sql.NullInt64;var size int64
  if e=rows.Scan(&key,&id,&owner,&name,&mime,&size,&at,&src,&ref);e!=nil{rows.Close();return e}
  if !imageKey.MatchString(key)||size<=0||size>maxFile||len(name)>1024{rows.Close();return errors.New("unsupported legacy image metadata")}
  if _,e=time.Parse(time.RFC3339Nano,at);e!=nil{rows.Close();return errors.New("invalid legacy image timestamp")}
  if !strings.Contains(","+defaultMimes+",",","+mime+",")||mime==""||strings.Contains(mime,","){rows.Close();return errors.New("unsupported legacy image MIME")}
  if !owner.Valid{owner.Int64=admin};if !users[owner.Int64]{rows.Close();return errors.New("legacy image owner missing")}
  if src=="twikoo"{src="api"};if src!="api"&&src!="web"{src="web"}
  if archive{id="local"}
  kind,ok:=backends[id];if !ok{rows.Close();return errors.New("legacy image storage missing")}
  if settings["hide_folder_in_url"]=="true"{
   base:=filepath.Base(key);if other:=aliases[base];other!=""&&other!=key{rows.Close();return errors.New("ambiguous legacy hidden image URLs; resolve duplicates before migration")};aliases[base]=key
  }
  hash:="";width,height:=0,0
  if kind=="local"{
   p,e:=regularLegacyFile(source,key);if e!=nil{rows.Close();return fmt.Errorf("legacy original unavailable: %s",key)}
   in,e:=os.Open(p);if e!=nil{rows.Close();return e}
   data,e:=io.ReadAll(io.LimitReader(in,maxFile+1));in.Close()
   if e!=nil||int64(len(data))!=size{rows.Close();return fmt.Errorf("legacy original size mismatch: %s",key)}
   actual,w,h,e:=validatePicture(data);if e!=nil||actual!=mime{rows.Close();return fmt.Errorf("unsupported legacy original: %s",key)}
   width,height=w,h;hash=hashBytes(data)
   dest:=filepath.Join(temp,filepath.FromSlash(key));if e=os.MkdirAll(filepath.Dir(dest),0700);e!=nil{rows.Close();return e}
   f,e:=os.OpenFile(dest,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{rows.Close();return e}
   _,e=f.Write(data);if e==nil{e=f.Sync()};ce:=f.Close();if e==nil{e=ce};if e!=nil{rows.Close();return e}
   report.LocalImages++
  }else{report.RemoteImages++}
  if _,e=tx.Exec("INSERT INTO images(key,user_id,original_name,content_type,size,uploaded_at,source,backend_id) VALUES(?,?,?,?,?,?,?,?)",key,owner.Int64,name,mime,size,at,src,id);e!=nil{rows.Close();return e}
  if _,e=tx.Exec("INSERT INTO image_details(image_key,sha256,width,height) VALUES(?,?,?,?)",key,hash,width,height);e!=nil{rows.Close();return e}
  if kind=="telegram"{
   var v struct{FileID string;MessageID int64}
   if json.Unmarshal([]byte(ref),&v)!=nil||v.FileID==""||v.MessageID<=0{rows.Close();return errors.New("legacy Telegram reference missing or invalid")}
   raw,_:=json.Marshal(telegramRef{FileID:v.FileID,MessageID:v.MessageID})
   if _,e=tx.Exec("INSERT INTO remote_objects(image_key,ref) VALUES(?,?)",key,string(raw));e!=nil{rows.Close();return e}
  }
  report.Images++
 }
 e=rows.Err();rows.Close();if e!=nil{return e}
 rows,e=old.QueryContext(ctx,"SELECT id,user_id,name,COALESCE(color,'#64748b'),created_at FROM tags");if e!=nil{return e}
 for rows.Next(){var id,uid int64;var name,color,at string;if e=rows.Scan(&id,&uid,&name,&color,&at);e!=nil{rows.Close();return e};if color==""{color="#64748b"};if _,e=tx.Exec("INSERT INTO tags(id,user_id,name,color,created_at) VALUES(?,?,?,?,?)",id,uid,name,color,at);e!=nil{rows.Close();return e};report.Tags++}
 e=rows.Err();rows.Close();if e!=nil{return e}
 rows,e=old.QueryContext(ctx,"SELECT image_key,tag_id FROM image_tags");if e!=nil{return e}
 for rows.Next(){var key string;var id int64;if e=rows.Scan(&key,&id);e!=nil{rows.Close();return e};if _,e=tx.Exec("INSERT INTO image_tags(image_key,tag_id) VALUES(?,?)",key,id);e!=nil{rows.Close();return e}}
 e=rows.Err();rows.Close();if e!=nil{return e}
 for k,v:=range map[string]string{"default_backend":defaultID,"legacy_imported":"1","legacy_hidden_links":settings["hide_folder_in_url"]}{if _,e=tx.Exec(settingSQL,k,v);e!=nil{return e}}
 progress("verifying")
 if e=tx.Commit();e!=nil{return e}
 var integrity string;if e=a.db.QueryRow("PRAGMA integrity_check").Scan(&integrity);e!=nil||integrity!="ok"{return errors.New("migrated database integrity check failed")}
 fk,e:=a.db.Query("PRAGMA foreign_key_check");if e!=nil{return e};invalid:=fk.Next();e=fk.Err();fk.Close();if e!=nil{return e};if invalid{return errors.New("migrated database foreign key check failed")}
 if report.RemoteImages>0{report.Notes=append(report.Notes,"Remote object references preserved; actual provider access must be verified before deleting any legacy data.")}
 raw,e:=json.MarshalIndent(report,"","  ");if e!=nil{return e}
 if e=os.WriteFile(filepath.Join(backup,"migration-report.json"),raw,0600);e!=nil{return e}
 if _,e=a.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)");e!=nil{return e}
 if e=a.db.Close();e!=nil{return e}
 if e=old.Close();e!=nil{return e}
 if e=ctx.Err();e!=nil{return e}
 progress("publishing")
 // Linux no-replace rename protects even an empty target created concurrently.
 if e=unix.Renameat2(unix.AT_FDCWD,temp,unix.AT_FDCWD,target,unix.RENAME_NOREPLACE);e!=nil{return e}
 return parentFD.Sync()
}

// Import the exact historical format (manifest + SQLite snapshot + blobs).
// No generic archive extraction, links, absolute paths, or unknown members.
func importLegacyArchive(ctx context.Context,archive,target string)error{
 target,e:=filepath.Abs(target);if e!=nil{return e}
 if _,e=os.Lstat(target);!os.IsNotExist(e){return errors.New("migration target already exists")}
 root,e:=os.MkdirTemp(filepath.Dir(target),".pichost-legacy-archive-");if e!=nil{return e};defer os.RemoveAll(root)
 f,e:=os.Open(archive);if e!=nil{return e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()>archiveLimit+(1<<30){return errors.New("invalid legacy archive")}
 gz,e:=gzip.NewReader(f);if e!=nil{return e};defer gz.Close()
 tr:=tar.NewReader(gz);seen:=map[string]bool{};var total int64;count:=0;var manifest struct{FormatVersion int;AppVersion string;ImageCount int;ImageBytes int64;IncludesDatabase bool}
 for {
  if e=ctx.Err();e!=nil{return e}
  h,e:=tr.Next();if e==io.EOF{break};if e!=nil{return e}
  name:=strings.TrimPrefix(h.Name,"./")
  if h.Typeflag==tar.TypeDir{name=strings.TrimSuffix(name,"/");if name=="."||name==""||name=="database"||name=="meta"||name=="blobs"||strings.HasPrefix(name,"blobs/images"){continue};return errors.New("unexpected legacy archive directory")}
  if h.Typeflag!=tar.TypeReg||seen[name]||h.Size<0{return errors.New("invalid legacy archive entry")};seen[name]=true
  if len(seen)>archiveEntries+4{return errors.New("legacy archive entry limit exceeded")}
  total+=h.Size;if total>archiveLimit+(1<<30){return errors.New("legacy archive size exceeded")}
  var dest string
  switch name{
  case "manifest.json":
   if h.Size>65536{return errors.New("legacy manifest too large")};if e=json.NewDecoder(tr).Decode(&manifest);e!=nil{return e};continue
  case "database/pichost.sqlite":if h.Size>1<<30{return errors.New("legacy database too large")};dest=filepath.Join(root,"pichost.db")
  case "meta/storage_backends.json","meta/readme.txt":if h.Size>1<<20{return errors.New("legacy metadata too large")};continue
  default:
   key:=strings.TrimPrefix(name,"blobs/");if key==name||!imageKey.MatchString(key)||h.Size<=0||h.Size>maxFile{return errors.New("unsupported legacy archive member")}
   count++;dest=filepath.Join(root,filepath.FromSlash(key))
  }
  if e=os.MkdirAll(filepath.Dir(dest),0700);e!=nil{return e}
  out,e:=os.OpenFile(dest,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{return e}
  _,e=io.CopyN(out,tr,h.Size);ce:=out.Close();if e==nil{e=ce};if e!=nil{return e}
 }
 // Consume gzip trailer; reject additional uncompressed payload.
 if n,e:=io.Copy(io.Discard,io.LimitReader(gz,1025));e!=nil||n>1024{return errors.New("invalid legacy archive trailer")}
 if manifest.FormatVersion!=1||!strings.HasPrefix(manifest.AppVersion,"1.")||!manifest.IncludesDatabase||manifest.ImageCount!=count||count>archiveEntries||manifest.ImageBytes<0||manifest.ImageBytes>archiveLimit||!seen["database/pichost.sqlite"]{return errors.New("legacy manifest does not match archive")}
 db,e:=sql.Open("sqlite",(&url.URL{Scheme:"file",Path:filepath.Join(root,"pichost.db"),RawQuery:"mode=ro"}).String());if e!=nil{return e}
 var n int;var size int64;e=db.QueryRow("SELECT COUNT(*),COALESCE(SUM(size),0) FROM images").Scan(&n,&size);db.Close()
 if e!=nil||n!=count||size!=manifest.ImageBytes{return errors.New("legacy archive database count/size mismatch")}
 return migrateLegacy(ctx,root,target,true)
}
