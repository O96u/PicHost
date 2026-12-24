package main

import (
 "archive/tar"
 "bufio"
 "compress/gzip"
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "time"
 "filippo.io/age"
)
const stateLimit int64=64<<20
type tableSpec struct{name,columns string}
var siteTables=[]tableSpec{
 {"users","id,username,password_hash,role,auto_delete_days"},
 {"storage_backends","id,name,type,config,secret,quota,enabled,serving_mode,public_url"},
 {"settings","key,value"},
 {"user_policies","user_id,disabled,quota_bytes,backend_id"},
 {"images","key,user_id,original_name,content_type,size,uploaded_at,source,backend_id"},
 {"image_details","image_key,sha256,width,height,display_name,expires_at"},
 {"image_trash","image_key,deleted_at,purge_at"},
 {"image_retention_exempt","image_key,restored_at"},
 {"tags","id,user_id,name,color,created_at"},
 {"image_tags","image_key,tag_id"},
 {"retention_policies","user_id,days,enabled_at"},
 {"activity_logs","id,user_id,action,key,original_name,size,content_type,source,created_at"},
 {"random_routes","id,name,path,enabled,all_images,user_id,tag_mode,invalid,created_at,updated_at"},
 {"random_route_tags","route_id,tag_id,mode"},
}
type siteState struct{ Key []byte; Tables map[string][][]any }
type siteManifest struct{ FormatVersion int; AppVersion,CreatedAt string; ImageCount int; ImageBytes int64 }
func(a *app) captureSite(ctx context.Context)(siteState,error){
 s:=siteState{Key:append([]byte(nil),a.secretKey...),Tables:map[string][][]any{}}
 tx,e:=a.db.BeginTx(ctx,&sql.TxOptions{ReadOnly:true});if e!=nil{return s,e};defer tx.Rollback()
 var bytesUsed int64
 for _,spec:=range siteTables{
  rows,e:=tx.QueryContext(ctx,"SELECT "+spec.columns+" FROM "+spec.name);if e!=nil{return s,e}
  out:=[][]any{};n:=len(strings.Split(spec.columns,","))
  for rows.Next(){
   values:=make([]any,n);ptr:=make([]any,n);for i:=range values{ptr[i]=&values[i]}
   if e=rows.Scan(ptr...);e!=nil{rows.Close();return s,e}
   raw,e:=json.Marshal(values);if e!=nil{rows.Close();return s,e};bytesUsed+=int64(len(raw))+1
   if bytesUsed>stateLimit-65536||len(out)>=1000000{rows.Close();return s,errors.New("Site metadata exceeds backup limit")}
   out=append(out,values)
  };e=rows.Err();rows.Close();if e!=nil{return s,e};s.Tables[spec.name]=out
 };return s,tx.Commit()
}
func backupPassword(p string)bool{return len(p)>=12&&len(p)<=256}
func(a *app) siteExportAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 var b struct{Password string};if !readJSON(w,r,&b){return};if !backupPassword(b.Password){bad(w,"Backup password must contain 12–256 bytes");return}
 j,e:=a.startJob("full_export",M{"scope":"encrypted-site"},func(ctx context.Context,id string)error{return a.exportSite(ctx,id,b.Password)})
 if e!=nil{jobErr(w,e);return};jsonOut(w,200,M{"job":j.response()})
}
func(a *app) exportSite(ctx context.Context,id,password string)error{
 state,e:=a.captureSite(ctx);if e!=nil{return e}
 objects,e:=a.archiveObjects(ctx,"",true);if e!=nil{return e}
 if len(state.Tables["images"])!=len(objects){return errors.New("Image index changed during snapshot")}
 var size int64;for _,v:=range objects{size+=v.Size;if size>archiveLimit{return errors.New("Site image limit exceeded")}}
 raw,e:=json.Marshal(state);if e!=nil{return e};if int64(len(raw))>stateLimit{return errors.New("Site metadata too large")}
 name:=id+".phost.tar.gz.age";path:=filepath.Join(a.dir,"backups",name)
 tmp,e:=os.CreateTemp(filepath.Join(a.dir,"backups"),"partial-");if e!=nil{return e};defer os.Remove(tmp.Name());defer tmp.Close()
 recipient,e:=age.NewScryptRecipient(password);if e!=nil{return e};recipient.SetWorkFactor(16)
 encrypted,e:=age.Encrypt(tmp,recipient);if e!=nil{return e}
 gz:=gzip.NewWriter(encrypted);tw:=tar.NewWriter(gz)
 if e=writeJSONEntry(tw,"site-manifest.json",siteManifest{4,version,now(),len(objects),size});e!=nil{return e}
 if e=tw.WriteHeader(&tar.Header{Name:"state.json",Typeflag:tar.TypeReg,Mode:0600,Size:int64(len(raw))});e!=nil{return e};if _,e=tw.Write(raw);e!=nil{return e}
 for i,v:=range objects{
  if e=ctx.Err();e!=nil{return e}
  e=func()error{
   f,hash,e:=a.stageObject(ctx,v);if e!=nil{return e};defer os.Remove(f.path)
   v.Hash=hash;if e=writeJSONEntry(tw,"metadata.json",v.archiveImage);e!=nil{return e}
   if e=tw.WriteHeader(&tar.Header{Name:v.Key,Typeflag:tar.TypeReg,Mode:0600,Size:v.Size});e!=nil{return e}
   in,e:=os.Open(f.path);if e!=nil{return e};defer in.Close();_,e=io.Copy(tw,cancelReader{ctx,in});return e
  }();if e!=nil{return e};if e=a.progress(id,i+1,len(objects),"Exporting encrypted site");e!=nil{return e}
 }
 for _,closeFn:=range []func()error{tw.Close,gz.Close,encrypted.Close,tmp.Sync,tmp.Close}{if e=closeFn();e!=nil{return e}}
 if e=ctx.Err();e!=nil{return e};if e=os.Rename(tmp.Name(),path);e!=nil{return e}
 if _,e=a.db.Exec("UPDATE backup_jobs SET archive=? WHERE id=?",name,id);e!=nil{os.Remove(path);return e};return nil
}
func readSite(ctx context.Context,path,password string,visit func(archiveImage,[]byte)error)(siteManifest,siteState,error){
 var m siteManifest;var s siteState
 f,e:=os.Open(path);if e!=nil{return m,s,e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()>archiveLimit+(1<<30){return m,s,errors.New("Invalid site archive size")}
 identity,e:=age.NewScryptIdentity(password);if e!=nil{return m,s,e};identity.SetMaxWorkFactor(18)
 decrypted,e:=age.Decrypt(cancelReader{ctx,f},identity);if e!=nil{return m,s,errors.New("Invalid backup password or encrypted archive")}
 gz,e:=gzip.NewReader(decrypted);if e!=nil{return m,s,e};defer gz.Close()
 limited:=&io.LimitedReader{R:gz,N:archiveLimit+(1<<30)};tr:=tar.NewReader(limited)
 h,e:=tr.Next();if e!=nil{return m,s,e};if e=readJSONEntry(tr,h,"site-manifest.json",&m);e!=nil{return m,s,e}
 if (m.FormatVersion!=3&&m.FormatVersion!=4)||m.ImageCount<0||m.ImageCount>archiveEntries||m.ImageBytes<0||m.ImageBytes>archiveLimit{return m,s,errors.New("Unsupported site manifest")}
 h,e=tr.Next();if e!=nil||h.Name!="state.json"||h.Typeflag!=tar.TypeReg||h.Size<=0||h.Size>stateLimit{return m,s,errors.New("Invalid site metadata")}
 raw,e:=io.ReadAll(tr);if e!=nil{return m,s,e}
 dec:=json.NewDecoder(strings.NewReader(string(raw)));dec.UseNumber();if e=dec.Decode(&s);e!=nil{return m,s,e};if m.FormatVersion==3&&len(s.Tables)==len(siteTables)-2{if _,ok:=s.Tables["random_routes"];!ok{if _,ok:=s.Tables["random_route_tags"];!ok{s.Tables["random_routes"]=[][]any{};s.Tables["random_route_tags"]=[][]any{}}}};if len(s.Key)!=32||len(s.Tables)!=len(siteTables){return m,s,errors.New("Invalid site state")}
 for _,spec:=range siteTables{rows,ok:=s.Tables[spec.name];if !ok{return m,s,errors.New("Missing site table")};for _,row:=range rows{if len(row)!=len(strings.Split(spec.columns,",")){return m,s,errors.New("Invalid site table row")};for _,v:=range row{switch v.(type){case nil,string,json.Number:default:return m,s,errors.New("Invalid site value")}}}}
 if len(s.Tables["images"])!=m.ImageCount{return m,s,errors.New("Index count mismatch")}
 indexed:=map[string][]any{};for _,row:=range s.Tables["images"]{key,ok:=row[0].(string);if !ok||!imageKey.MatchString(key)||indexed[key]!=nil{return m,s,errors.New("Invalid index key")};indexed[key]=row}
 users:=map[string]string{};for _,row:=range s.Tables["users"]{uid,ok:=row[0].(json.Number);name,valid:=row[1].(string);if !ok||!valid||!usernamePattern.MatchString(name){return m,s,errors.New("Invalid account metadata")};users[uid.String()]=name}
 var size int64;seen:=map[string]bool{}
 for i:=0;i<m.ImageCount;i++{
  if e=ctx.Err();e!=nil{return m,s,e};h,e=tr.Next();if e!=nil{return m,s,e}
  var v archiveImage;if e=readJSONEntry(tr,h,"metadata.json",&v);e!=nil{return m,s,e}
  row:=indexed[v.Key];if row==nil||seen[v.Key]||v.Size<=0||v.Size>maxFile||!strings.HasSuffix(v.Key,"."+imageExtension(v.Mime)){return m,s,errors.New("Invalid image metadata")}
  uid,ok:=row[1].(json.Number);n,valid:=row[4].(json.Number);if !ok||!valid||users[uid.String()]!=v.Username||n.String()!=fmt.Sprint(v.Size)||row[2]!=v.Name||row[3]!=v.Mime||row[5]!=v.At||row[6]!=v.Source{return m,s,errors.New("Image index mismatch")}
  h,e=tr.Next();if e!=nil||h.Name!=v.Key||h.Typeflag!=tar.TypeReg||h.Size!=v.Size{return m,s,errors.New("Invalid image entry")}
  data,e:=io.ReadAll(tr);if e!=nil||int64(len(data))!=v.Size||hashBytes(data)!=v.Hash{return m,s,errors.New("Image checksum mismatch")}
  mime,_,_,e:=validatePicture(data);if e!=nil||mime!=v.Mime{return m,s,errors.New("Invalid image content")}
  if e=visit(v,data);e!=nil{return m,s,e};seen[v.Key]=true;size+=v.Size
  if size>archiveLimit{return m,s,errors.New("Image size limit exceeded")}
 }
 if size!=m.ImageBytes{return m,s,errors.New("Site image size mismatch")}
 if _,e=tr.Next();e!=io.EOF{return m,s,errors.New("Unexpected site entry")}
 n,e:=io.Copy(io.Discard,limited);if e!=nil||limited.N==0||n!=0{return m,s,errors.New("Invalid site trailer")}
 // Force age stream authentication to EOF, even after gzip completes.
 if n,e=io.Copy(io.Discard,decrypted);e!=nil||n!=0{return m,s,errors.New("Invalid encrypted trailer")}
 return m,s,nil
}
func(a *app) sitePreviewAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 if !a.rate("site-preview:"+a.ip(r),3,time.Minute){fail(w,429,"RATE_LIMIT","Too many attempts");return}
 var b struct{ArchiveName,Password string};if !readJSON(w,r,&b){return}
 if !archivePattern.MatchString(b.ArchiveName)||!strings.HasSuffix(b.ArchiveName,".age")||!backupPassword(b.Password){bad(w,"Invalid encrypted archive input");return}
 if !a.storageMu.TryLock(){fail(w,409,"CONFLICT","Storage busy");return};defer a.storageMu.Unlock()
 _ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2*time.Hour))
 m,s,e:=readSite(r.Context(),filepath.Join(a.dir,"backups",b.ArchiveName),b.Password,func(archiveImage,[]byte)error{return nil});if e!=nil{bad(w,"Site backup validation failed");return}
 jsonOut(w,200,M{"preview":M{"scope":"encrypted-site","formatVersion":m.FormatVersion,"imageCount":m.ImageCount,"imageBytes":m.ImageBytes,"userCount":len(s.Tables["users"]),"tagCount":len(s.Tables["tags"]),"createdAt":m.CreatedAt,"restoreMode":"offline-new-directory","targetBackendId":"local","resets":[]string{"default storage: local","user storage bindings","local quota","scheduled backups","automatic CDN purge credentials and queue","sessions and API tokens"}}})
}
func restoreSite(ctx context.Context,path,target,password string)error{
 target,e:=filepath.Abs(target);if e!=nil{return e};if _,e=os.Lstat(target);!os.IsNotExist(e){return errors.New("Restore target must not exist")}
 temp,e:=os.MkdirTemp(filepath.Dir(target),".pichost-restore-");if e!=nil{return e};defer os.RemoveAll(temp)
 details:=map[string]archiveImage{}
 _,s,e:=readSite(ctx,path,password,func(v archiveImage,data []byte)error{
  dest:=filepath.Join(temp,filepath.FromSlash(v.Key));if e:=os.MkdirAll(filepath.Dir(dest),0700);e!=nil{return e}
  f,e:=os.OpenFile(dest,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return e}
  _,e=f.Write(data);if e==nil{e=f.Sync()};ce:=f.Close();if e==nil{e=ce};details[v.Key]=v;return e
 });if e!=nil{return e}
 if e=os.WriteFile(filepath.Join(temp,"secret.key"),s.Key,0600);e!=nil{return e}
 a,e:=newApp(temp);if e!=nil{return e};defer a.db.Close()
 tx,e:=a.db.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 for _,name:=range []string{"settings","storage_backends"}{if _,e=tx.Exec("DELETE FROM "+name);e!=nil{return e}}
 for _,spec:=range siteTables{
  n:=len(strings.Split(spec.columns,","));placeholders:=strings.TrimSuffix(strings.Repeat("?,",n),",")
  for _,row:=range s.Tables[spec.name]{
   values:=append([]any(nil),row...);for i,v:=range values{if x,ok:=v.(json.Number);ok{num,e:=x.Int64();if e!=nil{return e};values[i]=num}else if v!=nil{if _,ok:=v.(string);!ok{return errors.New("Invalid site value")}}}
   if spec.name=="images"{values[7]="local"}
   if spec.name=="user_policies"{values[3]=""}
   if _,e=tx.Exec("INSERT INTO "+spec.name+"("+spec.columns+") VALUES("+placeholders+")",values...);e!=nil{return e}
  }
 }
 // Keep backend credentials and configuration, but restore all image bytes locally.
 if _,e=tx.Exec(settingSQL,"default_backend","local");e!=nil{return e}
 if _,e=tx.Exec(settingSQL,"backupIntervalHours","0");e!=nil{return e}
 // Restoring into a new directory must not send mutations to the old CDN account.
 if _,e=tx.Exec(settingSQL,"cdnPurgeConfig","");e!=nil{return e}
 if _,e=tx.Exec("DELETE FROM cdn_purge_queue");e!=nil{return e}
 if _,e=tx.Exec("UPDATE storage_backends SET quota=NULL WHERE id='local'");e!=nil{return e}
 for key,v:=range details{
  if _,e=tx.Exec("INSERT INTO image_details(image_key,sha256) VALUES(?,?) ON CONFLICT(image_key) DO UPDATE SET sha256=excluded.sha256",key,v.Hash);e!=nil{return e}
 }
 var count int;if e=tx.QueryRow("SELECT COUNT(*) FROM users u WHERE u.role='admin' AND NOT EXISTS(SELECT 1 FROM user_policies p WHERE p.user_id=u.id AND p.disabled=1)").Scan(&count);e!=nil||count<1{return errors.New("Backup has no enabled administrator")}
 if e=tx.QueryRow("SELECT COUNT(*) FROM storage_backends WHERE id='local' AND type='local' AND enabled=1").Scan(&count);e!=nil||count!=1{return errors.New("Backup has no local backend")}
 if e=tx.Commit();e!=nil{return e}
 if e=a.migrateSecrets();e!=nil{return e}
 var integrity string;if e=a.db.QueryRow("PRAGMA integrity_check").Scan(&integrity);e!=nil||integrity!="ok"{return errors.New("Restored database failed integrity check")}
 if _,e=a.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)");e!=nil{return e};if e=a.db.Close();e!=nil{return e}
 if _,e=os.Lstat(target);!os.IsNotExist(e){return errors.New("Restore target appeared during operation")}
 return os.Rename(temp,target)
}
func offlineCommand(args []string)error{
 if len(args)>0&&args[0]=="reset-fnos-admin"{return resetFnosAdminCommand(args)}
 if len(args)>0&&args[0]=="reset-admin"{return resetAdminCommand(args)}
 if len(args)>0&&args[0]=="reset-login-verification"{if len(args)>2{return errors.New("Usage: pichost reset-login-verification [DATA_DIRECTORY]")};dir:=os.Getenv("DATA_DIR");if dir==""{dir="./data"};if len(args)==2{dir=args[1]};return recoverConfig(dir,true)}
 if len(args)>0&&args[0]=="clear-domains"{return clearDomainsCommand(args)}
 if len(args)>0&&args[0]=="init-admin"{return initAdminCommand(args)}
 if len(args)==3&&args[0]=="migrate-legacy"{return migrateLegacy(context.Background(),args[1],args[2],false)}
 if len(args)==3&&args[0]=="import-legacy"{return importLegacyArchive(context.Background(),args[1],args[2])}
 if len(args)==2&&args[0]=="check-legacy-target"{if migratedCurrent(args[1]){return nil};return errors.New("not a completed legacy migration")}
 if len(args)!=3||args[0]!="restore-site"{return errors.New("Usage: pichost restore-site ARCHIVE NEW_DATA_DIRECTORY (password on stdin)")}
 raw,e:=bufio.NewReader(io.LimitReader(os.Stdin,258)).ReadString('\n');if e!=nil&&e!=io.EOF{return e};password:=strings.TrimRight(raw,"\r\n");if !backupPassword(password){return errors.New("Invalid backup password")}
 return restoreSite(context.Background(),args[1],args[2],password)
}
