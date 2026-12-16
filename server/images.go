package main

import (
 "bytes"
 "context"
 "database/sql"
 "image/jpeg"
 "image/color"
 "image/draw"
 xdraw "golang.org/x/image/draw"
 "encoding/json"
 "errors"
 "fmt"
 "html"
 "image"
 _ "image/gif"
 _ "image/png"
 _ "golang.org/x/image/webp"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "time"
)

var imageKey=safeImageKey{}
type imageRow struct {
 Key string; UserID int64; Name string; Mime string; Size int64; At string; Source string; Username string; BackendID string; BackendName string; BackendType string
}
func localStorage()M{return M{"id":"local","name":"Local","type":"local"}}
func (a *app) item(r *http.Request,i imageRow,tags []M,admin bool)M{
 m:=a.itemWithDetails(a.imageOrigin(r),i,tags,admin,nil)
 return m
}
func (a *app) itemWithDetails(origin string,i imageRow,tags []M,admin bool,details M)M{
 u:=origin+"/"+i.Key
 m:=M{"key":i.Key,"url":u,"originalName":i.Name,"contentType":i.Mime,"size":i.Size,"uploadedAt":i.At,"markdown":"![]("+u+")","html":"<img src=\""+html.EscapeString(u)+"\" alt=\""+html.EscapeString(i.Name)+"\">","storage":M{"id":i.BackendID,"name":i.BackendName,"type":i.BackendType},"uploadSource":i.Source,"tags":tags}
 m["thumbnailUrl"]=origin+"/thumb/"+i.Key
 if details==nil{a.fillImageDetails(i.Key,m)}else{for k,v:=range details{m[k]=v};if hash,ok:=m["sha256"].(string);ok&&len(hash)>=16{m["thumbnailUrl"]=m["thumbnailUrl"].(string)+"?v="+hash[:16]}}
 name:=i.Name
 if display,ok:=m["displayName"].(string);ok&&strings.TrimSpace(display)!=""{name=display}
 alt:=strings.NewReplacer("\\","\\\\","[","\\[","]","\\]","\r"," ","\n"," ","<","&lt;",">","&gt;","&","&amp;").Replace(name)
 m["markdown"]="!["+alt+"]("+u+")"
 m["html"]="<img src=\""+html.EscapeString(u)+"\" alt=\""+html.EscapeString(name)+"\">"
 if i.Mime=="image/svg+xml"{m["thumbnailUrl"]=u}
 if m["deletedAt"]!=nil{m["thumbnailUrl"]=""}
 if admin{m["owner"]=M{"userId":i.UserID,"username":i.Username}}
 return m
}
func (a *app) imagePath(key string)string{return filepath.Join(a.dir,filepath.FromSlash(key))}
type staged struct{path,name,mime string;size int64;hash string;width,height int}
func (a *app) stage(part io.Reader,name string)(staged,error){
 f,e:=os.CreateTemp(filepath.Join(a.dir,"staging"),"upload-");if e!=nil{return staged{},e}
 path:=f.Name();success:=false;defer func(){f.Close();if !success{os.Remove(path)}}()
 n,e:=io.Copy(f,io.LimitReader(part,maxFile+1));if e!=nil{return staged{},e}
 if n==0||n>maxFile{return staged{},errors.New("File size exceeds limit or is empty")}
 if _,e=f.Seek(0,io.SeekStart);e!=nil{return staged{},e}
 data,e:=io.ReadAll(f);if e!=nil{return staged{},e}
 mime,width,height,e:=validatePicture(data);if e!=nil{return staged{},e}
 if e=f.Sync();e!=nil{return staged{},e};if e=f.Close();e!=nil{return staged{},e}
 name=filepath.Base(strings.ReplaceAll(name,"\\","/"));if name=="."||name==""{name="image"};if len([]rune(name))>255{name=string([]rune(name)[:255])}
 success=true;return staged{path:path,name:name,mime:mime,size:n,hash:hashBytes(data),width:width,height:height},nil
}
func (a *app) upload(w http.ResponseWriter,r *http.Request){
 easy:=r.URL.Path=="/api/index.php"
 replyErr:=func(status int,code,msg string){if easy{jsonOut(w,status,M{"result":"failed","code":status,"message":msg})}else{fail(w,status,code,msg)}}
 if !a.rate("upload:"+a.ip(r),a.intSetting("uploadRateIpMax",60),time.Duration(a.intSetting("uploadRateWindowMinutes",15))*time.Minute){replyErr(429,"RATE_LIMIT","Too many uploads");return}
 var u *user;source:="web"
 if !easy{if raw:=r.Header.Get("Auth-Token");raw!=""{u=a.token(strings.TrimSpace(raw),true);source="api";if u==nil{replyErr(401,"UNAUTHORIZED","Invalid token");return}}else{u=a.current(r)}}
 select{case a.uploadSlots<-struct{}{}:defer func(){<-a.uploadSlots}();default:replyErr(429,"RATE_LIMIT","Upload capacity reached");return}
 limit:=int64(a.intSetting("uploadMaxFileSizeMb",10))<<20
 requestLimit:=limit*10+(1<<20)
 if r.ContentLength>requestLimit{replyErr(413,"FILE_TOO_LARGE","Request too large");return}
 r.Body=http.MaxBytesReader(w,r.Body,requestLimit)
 reader,e:=r.MultipartReader();if e!=nil{replyErr(400,"INVALID_REQUEST","Multipart request required");return}
 files:=[]staged{};uploadErrors:=[]M{};tagNames:=[]string{};token:="";backendID:="";parts:=0;fileCount:=0
 defer func(){for _,f:=range files{os.Remove(f.path)}}()
 for{
  part,e:=reader.NextPart();if e==io.EOF{break};if e!=nil{replyErr(400,"INVALID_REQUEST","Invalid or oversized multipart body");return}
  parts++;if parts>30{replyErr(400,"INVALID_REQUEST","Too many parts");return}
  field:=part.FormName()
  if field=="image"||field=="file"||field=="files"{
   fileCount++;if fileCount>10||easy&&fileCount>1{replyErr(400,"TOO_MANY_FILES","Too many images");return}
   f,e:=a.stage(part,part.FileName());if e!=nil{uploadErrors=append(uploadErrors,M{"name":part.FileName(),"error":M{"code":"INVALID_FILE_SIGNATURE","message":e.Error()}})}else if f.size>limit||!a.mimeAllowed(f.mime){os.Remove(f.path);uploadErrors=append(uploadErrors,M{"name":f.name,"error":M{"code":"INVALID_REQUEST","message":"Image rejected by upload policy"}})}else{files=append(files,f)}
  }else{
   b,e:=io.ReadAll(io.LimitReader(part,8193));if e!=nil||len(b)>8192{replyErr(400,"INVALID_REQUEST","Field too large");return}
   if field=="token"{token=strings.TrimSpace(string(b))};if field=="backendId"{backendID=strings.TrimSpace(string(b))}
   if field=="tagNames"{var arr []string;if json.Unmarshal(b,&arr)==nil{tagNames=append(tagNames,arr...)}else if len(b)>0{tagNames=append(tagNames,string(b))}}
  }
  if e=part.Close();e!=nil{replyErr(400,"INVALID_REQUEST","Invalid multipart body");return}
 }
 if easy||r.Header.Get("Auth-Token")==""&&token!=""{u=a.token(token,true);source="api";if u==nil{replyErr(401,"UNAUTHORIZED","Invalid token");return}}
 if source=="web"&&!a.sameOrigin(r){a.logOriginDenied(r);replyErr(403,"FORBIDDEN","Cross-origin request denied");return}
 if u==nil{replyErr(401,"UNAUTHORIZED","Authentication required");return}
 if fileCount==0{replyErr(400,"INVALID_REQUEST","No image received");return}
 if !a.rate("upload-user:"+strconv.FormatInt(u.ID,10),a.intSetting("uploadRateTokenMax",120),time.Duration(a.intSetting("uploadRateWindowMinutes",15))*time.Minute){replyErr(429,"RATE_LIMIT","Too many uploads");return}
 if len(tagNames)>50{replyErr(400,"INVALID_REQUEST","Too many tags");return}
 items:=[]M{}
 for _,f:=range files{
  if e=r.Context().Err();e!=nil{return}
  processed,e:=a.processUpload(f);if e!=nil{uploadErrors=append(uploadErrors,M{"name":f.name,"error":M{"code":"UPLOAD_FAILED","message":"Image processing failed"}});continue};if processed.path!=f.path{defer os.Remove(processed.path)}
  if processed.size>limit{uploadErrors=append(uploadErrors,M{"name":f.name,"error":M{"code":"FILE_TOO_LARGE","message":"Processed file exceeds upload limit"}});continue}
  authorize:=func()bool{var active *user;if source=="api"{raw:=strings.TrimSpace(r.Header.Get("Auth-Token"));if easy||raw==""{raw=token};active=a.token(raw,true)}else{active=a.current(r)};return active!=nil&&active.ID==u.ID&&active.Role==u.Role}
  i,tags,e:=a.storeImageChecked(r.Context(),processed,u,source,tagNames,backendID,authorize);if e!=nil{slogImageError(e);code,msg:="UPLOAD_FAILED","Storage failed";if errors.Is(e,errQuota){code="QUOTA_EXCEEDED";msg=e.Error()}else if errors.Is(e,errStorageDenied){code="FORBIDDEN";msg=e.Error()}else if errors.Is(e,errJobBusy){code="CONFLICT";msg="Backup or migration in progress; retry after completion"};uploadErrors=append(uploadErrors,M{"name":f.name,"error":M{"code":code,"message":msg}});continue}
  items=append(items,a.item(r,i,tags,u.Role=="admin"))
 }
 if easy{if len(items)==0{replyErr(400,"UPLOAD_FAILED","Image rejected");return};i:=items[0];jsonOut(w,200,M{"result":"success","code":200,"url":i["url"],"srcName":i["originalName"],"thumb":i["url"],"del":""});return}
 status:=200;if len(items)==0{status=400};jsonOut(w,status,M{"success":len(items)>0,"items":items,"errors":uploadErrors})
}
func slogImageError(e error){fmt.Fprintln(os.Stderr,"image operation:",e)}
func (a *app) storeImage(ctx context.Context,f staged,u *user,source string,names []string)(imageRow,[]M,error){
 return a.storeImageTo(ctx,f,u,source,names,"")
}
func (a *app) storeImageTo(ctx context.Context,f staged,u *user,source string,names []string,requested string)(imageRow,[]M,error){return a.storeImageChecked(ctx,f,u,source,names,requested,nil)}
func (a *app) storeImageChecked(ctx context.Context,f staged,u *user,source string,names []string,requested string,authorize func()bool)(imageRow,[]M,error){
 ext:=imageExtension(f.mime)
 key:="images/"+time.Now().UTC().Format("2006/01")+"/"+randomToken(16)+"."+ext
 i:=imageRow{Key:key,UserID:u.ID,Name:f.name,Mime:f.mime,Size:f.size,At:now(),Source:source,Username:u.Username}
 if !a.storageMu.TryLock(){
  a.jobMu.Lock();busy:=a.jobID!="";a.jobMu.Unlock()
  if busy{return i,nil,errJobBusy}
  a.storageMu.Lock()
 };defer a.storageMu.Unlock()
 if e:=ctx.Err();e!=nil{return i,nil,e};if authorize!=nil&&!authorize(){return i,nil,errStorageDenied}
 b,e:=a.uploadBackend(u,requested);if e!=nil{return i,nil,e}
 i.BackendID=b.ID;i.BackendName=b.Name;i.BackendType=b.Type
 if f.hash!=""&&a.setting("deduplicateImages","true")=="true"{existing,found,e:=a.findDuplicate(ctx,u,b,f.hash,names);if e!=nil{return i,nil,e};if found{tags,e:=a.tagsForImage(existing.Key);return existing,tags,e}}
 if e=a.checkUserQuota(u.ID,f.size);e!=nil{return i,nil,e}
 var used int64;if e=a.db.QueryRow("SELECT COALESCE(SUM(size),0) FROM images WHERE backend_id=?",b.ID).Scan(&used);e!=nil{return i,nil,e}
 if b.Quota.Valid&&(used>b.Quota.Int64||f.size>b.Quota.Int64-used){return i,nil,fmt.Errorf("%w: storage capacity exceeded",errQuota)}
 dest:=a.imagePath(key)
 var ref string;written:=false;committed:=false;journaled:=false
 defer func(){if journaled&&!committed{if e:=a.recoverLocalFile(key);e!=nil{slogImageError(e)}}else if written&&!committed&&b.Type!="local"{if e:=b.remove(context.Background(),key,ref);e!=nil{_,_=a.db.Exec("INSERT OR IGNORE INTO pending_remote_deletes(key,backend_id,ref) VALUES(?,?,?)",key,b.ID,ref)}}}()
 // Remote IO is outside SQLite transactions; storageMu still serializes capacity changes.
 if b.Type=="local"{if e=os.MkdirAll(filepath.Dir(dest),0700);e!=nil{return i,nil,e};if _,e=os.Lstat(dest);!os.IsNotExist(e){return i,nil,errors.New("Image destination already exists")};if e=a.beginLocalJournal(key,"create","create-"+randomToken(16),f.hash);e!=nil{return i,nil,e};journaled=true;if e=os.Link(f.path,dest);e!=nil{return i,nil,e}}else{ref,e=b.put(ctx,key,f);if e!=nil{return i,nil,e}};written=true
 tx,e:=a.db.BeginTx(ctx,nil);if e!=nil{return i,nil,e};defer tx.Rollback()
 if _,e=tx.Exec("INSERT INTO images(key,user_id,original_name,content_type,size,uploaded_at,source,backend_id) VALUES(?,?,?,?,?,?,?,?)",i.Key,i.UserID,i.Name,i.Mime,i.Size,i.At,i.Source,b.ID);e!=nil{return i,nil,e}
 for _,name:=range names{
  name=strings.TrimSpace(name);if name==""{continue}
  if _,e=tx.Exec("INSERT OR IGNORE INTO image_tags(image_key,tag_id) SELECT ?,id FROM tags WHERE user_id=? AND name=?",key,u.ID,name);e!=nil{return i,nil,e}
 }
 if _,e=tx.Exec("INSERT INTO image_details(image_key,sha256,width,height) VALUES(?,?,?,?)",key,f.hash,f.width,f.height);e!=nil{return i,nil,e}
 if e=record(tx,i,"upload");e!=nil{return i,nil,e}
 if b.Type!="local"{if _,e=tx.Exec("INSERT INTO remote_objects(image_key,ref) VALUES(?,?)",key,ref);e!=nil{return i,nil,e}}
 if journaled{if _,e=tx.Exec("DELETE FROM local_file_journal WHERE image_key=?",key);e!=nil{return i,nil,e}}
 if e=tx.Commit();e!=nil{return i,nil,e};committed=true;if journaled{_ = os.Remove(f.path)}
 tags,e:=a.tagsForImage(key);return i,tags,e
}
func record(tx *sql.Tx,i imageRow,action string)error{
 _,e:=tx.Exec("INSERT INTO activity_logs(user_id,action,key,original_name,size,content_type,source,created_at) VALUES(?,?,?,?,?,?,?,?)",i.UserID,action,i.Key,i.Name,i.Size,i.Mime,i.Source,now());return e
}
func imageFilter(r *http.Request,u *user)(string,[]any,error){
 q:=r.URL.Query();conds:=[]string{"NOT EXISTS(SELECT 1 FROM image_trash tr WHERE tr.image_key=i.key)"};if r.URL.Path=="/api/images/trash"{conds=[]string{"EXISTS(SELECT 1 FROM image_trash tr WHERE tr.image_key=i.key)"}};args:=[]any{}
 if u.Role!="admin"{conds=append(conds,"i.user_id=?");args=append(args,u.ID)}
 if v:=q.Get("backendId");v!=""&&v!="all"{conds=append(conds,"i.backend_id=?");args=append(args,v)}
 if v:=q.Get("contentType");v!=""&&v!="all"{conds=append(conds,"i.content_type=?");args=append(args,v)}
 if v:=q.Get("uploadSource");v!=""&&v!="all"{if v!="api"&&v!="web"{return "",nil,errors.New("Invalid source")};conds=append(conds,"i.source=?");args=append(args,v)}
 if v:=strings.TrimSpace(q.Get("q"));v!=""{if len(v)>200{return "",nil,errors.New("Search too long")};conds=append(conds,"(instr(lower(i.original_name),lower(?))>0 OR instr(i.key,?)>0 OR i.key IN (SELECT d.image_key FROM image_details d WHERE instr(lower(d.display_name),lower(?))>0))");args=append(args,v,v,v)}
 raw:=q.Get("tagIds");if raw==""{raw=q.Get("tagId")}
 if raw!=""{
  raw=strings.Trim(raw,"[]");ids:=strings.Split(raw,",");if len(ids)>50{return "",nil,errors.New("Too many tags")}
  clauses:=[]string{}
  for _,v:=range ids{id,e:=strconv.ParseInt(strings.TrimSpace(v),10,64);if e!=nil||id<=0{return "",nil,errors.New("Invalid tag")};clauses=append(clauses,"i.key IN (SELECT it.image_key FROM image_tags it JOIN tags t ON t.id=it.tag_id WHERE t.id=? AND t.user_id=?)");args=append(args,id,u.ID)}
  op:=" OR ";if q.Get("tagMode")=="and"{op=" AND "};conds=append(conds,"("+strings.Join(clauses,op)+")")
 }
 if q.Get("untagged")=="1"||q.Get("untagged")=="true"{if raw!=""{return "",nil,errors.New("Conflicting tag filters")};conds=append(conds,"NOT EXISTS(SELECT 1 FROM image_tags it WHERE it.image_key=i.key)")}
 return strings.Join(conds," AND "),args,nil
}
func (a *app) list(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,true,false,false);if u==nil{return}
 where,args,e:=imageFilter(r,u);if e!=nil{bad(w,e.Error());return}
 var total int;if e=a.db.QueryRow("SELECT COUNT(*) FROM images i WHERE "+where,args...).Scan(&total);e!=nil{internal(w,e);return}
 if r.URL.Path=="/api/images/count"{jsonOut(w,200,M{"total":total});return}
 limit:=boundedInt(r.URL.Query().Get("limit"),30,1,100);page:=boundedInt(r.URL.Query().Get("page"),1,1,1000000)
 pages:=(total+limit-1)/limit;if pages==0{pages=1};if page>pages{page=pages}
 rows,e:=a.db.Query("SELECT i.key,i.user_id,i.original_name,i.content_type,i.size,i.uploaded_at,i.source,u.username,i.backend_id,b.name,b.type FROM images i JOIN users u ON u.id=i.user_id JOIN storage_backends b ON b.id=i.backend_id WHERE "+where+" ORDER BY i.uploaded_at DESC,i.key DESC LIMIT ? OFFSET ?",append(args,limit,(page-1)*limit)...);if e!=nil{internal(w,e);return}
 data:=[]imageRow{}
 for rows.Next(){var i imageRow;if e=rows.Scan(&i.Key,&i.UserID,&i.Name,&i.Mime,&i.Size,&i.At,&i.Source,&i.Username,&i.BackendID,&i.BackendName,&i.BackendType);e!=nil{rows.Close();internal(w,e);return};data=append(data,i)}
 e=rows.Err();rows.Close();if e!=nil{internal(w,e);return}
 details,tagMap,e:=a.pageMetadata(r.Context(),data);if e!=nil{internal(w,e);return}
 origin:=a.imageOrigin(r);items:=[]M{};for _,i:=range data{tags:=tagMap[i.Key];if tags==nil{tags=[]M{}};items=append(items,a.itemWithDetails(origin,i,tags,u.Role=="admin",details[i.Key]))}
 jsonOut(w,200,M{"items":items,"total":total,"page":page,"pageSize":limit,"totalPages":pages})
}
func (a *app) serveImage(w http.ResponseWriter,r *http.Request){
 if !a.allowImage(w,r){return}
 key:=strings.TrimPrefix(r.URL.Path,"/");if !imageKey.MatchString(key){http.NotFound(w,r);return}
 var mime,id,ref,hash string;if e:=a.db.QueryRow("SELECT i.content_type,i.backend_id,COALESCE(o.ref,''),COALESCE(d.sha256,'') FROM images i LEFT JOIN remote_objects o ON o.image_key=i.key LEFT JOIN image_details d ON d.image_key=i.key WHERE i.key=? AND NOT EXISTS(SELECT 1 FROM image_trash WHERE image_key=i.key)",key).Scan(&mime,&id,&ref,&hash);e!=nil{http.NotFound(w,r);return}
 if mime=="image/svg+xml"{w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'none'; sandbox");w.Header().Set("X-Content-Type-Options","nosniff")}
 if id!="local"{b,e:=a.backend(id);if e!=nil{fail(w,503,"UNAVAILABLE","Storage unavailable");return};if b.Mode=="public"&&publicHostConflict(b.PublicURL,a.configuredSite(),a.imageOrigin(r),a.requestOrigin(r)){b.Mode="proxy"};b.serve(w,r,key,mime,ref);return}
 f,e:=os.Open(a.imagePath(key));if e!=nil{http.NotFound(w,r);return};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular(){http.NotFound(w,r);return}
 w.Header().Set("Content-Type",mime);imageCache(w)
 modified:=st.ModTime();if len(hash)==64{w.Header().Set("ETag","\""+hash+"\"");modified=time.Time{}}
 http.ServeContent(w,r,filepath.Base(key),modified,f)
}
func (a *app) deleteOne(u *user,key string)(int,string){
 a.storageMu.Lock();defer a.storageMu.Unlock()
 return a.deleteOneLocked(u,key)
}
func (a *app) deleteOneLocked(u *user,key string)(int,string){
 if !imageKey.MatchString(key){return 400,"INVALID_IMAGE_KEY"}
 var backendID,ref string
 if e:=a.db.QueryRow("SELECT i.backend_id,COALESCE(o.ref,'') FROM images i LEFT JOIN remote_objects o ON o.image_key=i.key WHERE i.key=?",key).Scan(&backendID,&ref);e==sql.ErrNoRows{return 404,"IMAGE_NOT_FOUND"}else if e!=nil{return 500,"DELETE_FAILED"}
 b,e:=a.backend(backendID);if e!=nil{return 500,"DELETE_FAILED"}
 var i imageRow;i.Key=key
 e=a.db.QueryRow("SELECT user_id,original_name,content_type,size,uploaded_at,source FROM images WHERE key=?",key).Scan(&i.UserID,&i.Name,&i.Mime,&i.Size,&i.At,&i.Source)
 if e==sql.ErrNoRows{return 404,"IMAGE_NOT_FOUND"};if e!=nil{return 500,"DELETE_FAILED"}
 if u.Role!="admin"&&u.ID!=i.UserID{return 403,"FORBIDDEN"}
 if b.Type!="local"{
  tx,e:=a.db.Begin();if e!=nil{return 500,"DELETE_FAILED"};defer tx.Rollback()
  if _,e=tx.Exec("INSERT INTO pending_remote_deletes(key,backend_id,ref) VALUES(?,?,?)",key,b.ID,ref);e!=nil{return 500,"DELETE_FAILED"}
  if _,e=tx.Exec("DELETE FROM images WHERE key=?",key);e!=nil{return 500,"DELETE_FAILED"};if e=record(tx,i,"delete");e!=nil{return 500,"DELETE_FAILED"};if e=tx.Commit();e!=nil{return 500,"DELETE_FAILED"}
  a.finishRemoteDelete(context.Background(),b,key,ref);return 200,""
 }
 path:=a.imagePath(key);stageName:="delete-"+randomToken(16);trash:=filepath.Join(a.dir,"staging",stageName)
 if e=a.beginLocalJournal(key,"delete",stageName,"");e!=nil{return 500,"DELETE_FAILED"}
 defer func(){if e:=a.recoverLocalFile(key);e!=nil{slogImageError(e)}}()
 if e=os.Rename(path,trash);e!=nil&&!os.IsNotExist(e){return 500,"DELETE_FAILED"}
 tx,e:=a.db.Begin();if e!=nil{return 500,"DELETE_FAILED"};defer tx.Rollback()
 if _,e=tx.Exec("DELETE FROM images WHERE key=?",key);e!=nil{return 500,"DELETE_FAILED"}
 if e=record(tx,i,"delete");e!=nil{return 500,"DELETE_FAILED"}
 if e=tx.Commit();e!=nil{return 500,"DELETE_FAILED"};return 200,""
}
func (a *app) delete(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,true,false,false);if u==nil{return}
 var b struct{Key string;Keys []string}
 if r.URL.Query().Get("key")!=""{b.Key=r.URL.Query().Get("key")}else if !readJSON(w,r,&b){return}
 a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,true,false,false);if u==nil{return}
 if r.Method=="DELETE"{status,code:=a.removeImageLocked(u,b.Key);if status!=200{fail(w,status,code,"Delete failed");return};pending:=a.remoteDeletePending(b.Key);jsonOut(w,200,M{"success":!pending,"remoteDeletePending":pending});return}
 if len(b.Keys)==0||len(b.Keys)>100{bad(w,"Invalid batch");return}
 deleted:=[]string{};pending:=[]string{};failed:=[]M{};for _,key:=range b.Keys{status,code:=a.removeImageLocked(u,key);if status==200{deleted=append(deleted,key);if a.remoteDeletePending(key){pending=append(pending,key)}}else{failed=append(failed,M{"key":key,"error":M{"code":code,"message":"Delete failed"}})}}
 status:=200;if len(deleted)==0&&len(failed)>0{status=400};jsonOut(w,status,M{"success":len(failed)==0&&len(pending)==0,"deleted":deleted,"failed":failed,"remoteDeletePendingKeys":pending})
}

func (a *app) thumbnail(w http.ResponseWriter,r *http.Request){
 if !a.allowImage(w,r){return}
 key:=strings.TrimPrefix(r.URL.Path,"/thumb/");if !imageKey.MatchString(key){http.NotFound(w,r);return}
 var id,ref,at,hash,mime string;var size int64;if e:=a.db.QueryRow("SELECT i.backend_id,COALESCE(o.ref,''),i.uploaded_at,i.size,COALESCE(d.sha256,''),i.content_type FROM images i LEFT JOIN remote_objects o ON o.image_key=i.key LEFT JOIN image_details d ON d.image_key=i.key WHERE i.key=? AND NOT EXISTS(SELECT 1 FROM image_trash WHERE image_key=i.key)",key).Scan(&id,&ref,&at,&size,&hash,&mime);e!=nil{http.NotFound(w,r);return}
 cache:=filepath.Join(a.dir,"thumbnails",digest(fmt.Sprintf("v2:%s:%s:%s:%d:%s",key,id,at,size,hash))+".jpg")
 if serveThumb(w,r,cache){return}
 select{case a.uploadSlots<-struct{}{}:defer func(){<-a.uploadSlots}();default:fail(w,429,"RATE_LIMIT","Image processor busy");return}
 b,e:=a.backend(id);if e!=nil{fail(w,503,"UNAVAILABLE","Storage unavailable");return}
 var input io.ReadCloser
 if b.Type=="local"{input,e=os.Open(a.imagePath(key))}else{input,e=b.open(r.Context(),key,ref)}
 if e!=nil{http.NotFound(w,r);return};defer input.Close()
 data,e:=io.ReadAll(io.LimitReader(input,maxFile+1));if e!=nil||int64(len(data))>maxFile{bad(w,"Invalid image");return}
 if mime=="image/svg+xml"{http.NotFound(w,r);return}
 img,e:=decodeRaster(data,mime);if e!=nil{bad(w,"Invalid image");return}
 width,height:=img.Bounds().Dx(),img.Bounds().Dy();if width>480||height>480{if width>=height{height=max(1,height*480/width);width=480}else{width=max(1,width*480/height);height=480}}
 dst:=image.NewRGBA(image.Rect(0,0,width,height));draw.Draw(dst,dst.Bounds(),&image.Uniform{C:color.White},image.Point{},draw.Src);xdraw.CatmullRom.Scale(dst,dst.Bounds(),img,img.Bounds(),draw.Over,nil)
 var encoded bytes.Buffer;if e=jpeg.Encode(&encoded,dst,&jpeg.Options{Quality:80});e!=nil{internal(w,e);return}
 a.saveThumb(cache,encoded.Bytes())
 w.Header().Set("Content-Type","image/jpeg");imageCache(w);http.ServeContent(w,r,"thumbnail.jpg",time.Time{},bytes.NewReader(encoded.Bytes()))
}
