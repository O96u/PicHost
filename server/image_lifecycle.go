package main

import (
 "context"
 "database/sql"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "time"
)

func(a *app) findDuplicate(ctx context.Context,u *user,b backend,hash string,names []string)(imageRow,bool,error){
 var i imageRow
 e:=a.db.QueryRowContext(ctx,"SELECT i.key,i.user_id,i.original_name,i.content_type,i.size,i.uploaded_at,i.source FROM images i JOIN image_details d ON d.image_key=i.key WHERE i.user_id=? AND i.backend_id=? AND d.sha256=? AND NOT EXISTS(SELECT 1 FROM image_trash WHERE image_key=i.key) ORDER BY i.uploaded_at,i.key LIMIT 1",u.ID,b.ID,hash).Scan(&i.Key,&i.UserID,&i.Name,&i.Mime,&i.Size,&i.At,&i.Source)
 if e==sql.ErrNoRows{return i,false,nil};if e!=nil{return i,false,e}
 i.Username=u.Username;i.BackendID=b.ID;i.BackendName=b.Name;i.BackendType=b.Type
 if len(names)>0{tx,e:=a.db.BeginTx(ctx,nil);if e!=nil{return i,false,e};defer tx.Rollback();for _,name:=range names{if _,e=tx.Exec("INSERT OR IGNORE INTO image_tags(image_key,tag_id) SELECT ?,id FROM tags WHERE user_id=? AND name=?",i.Key,u.ID,strings.TrimSpace(name));e!=nil{return i,false,e}};if e=tx.Commit();e!=nil{return i,false,e}}
 return i,true,nil
}
func(a *app) fillImageDetails(key string,m M){
 var hash,name,expires,deleted,purge string;var width,height int
 if e:=a.db.QueryRow("SELECT COALESCE(d.sha256,''),COALESCE(d.display_name,''),COALESCE(d.expires_at,''),COALESCE(d.width,0),COALESCE(d.height,0),COALESCE(t.deleted_at,''),COALESCE(t.purge_at,'') FROM images i LEFT JOIN image_details d ON d.image_key=i.key LEFT JOIN image_trash t ON t.image_key=i.key WHERE i.key=?",key).Scan(&hash,&name,&expires,&width,&height,&deleted,&purge);e!=nil{return}
 m["sha256"]=hash;m["width"]=width;m["height"]=height;m["displayName"]=name;m["expiresAt"]=nullable(expires);m["deletedAt"]=nullable(deleted);m["purgeAt"]=nullable(purge)
 if len(hash)>=16{if src,ok:=m["thumbnailUrl"].(string);ok{m["thumbnailUrl"]=src+"?v="+hash[:16]}}
}
func(a *app) removeImage(u *user,key string)(int,string){a.storageMu.Lock();defer a.storageMu.Unlock();return a.removeImageLocked(u,key)}
func(a *app) removeImageLocked(u *user,key string)(int,string){
 if !imageKey.MatchString(key){return 400,"INVALID_IMAGE_KEY"}
 if a.setting("trashEnabled","true")!="true"{return a.deleteOneLocked(u,key)}
 tx,e:=a.db.Begin();if e!=nil{return 500,"DELETE_FAILED"};defer tx.Rollback()
 var owner int64;if e=tx.QueryRow("SELECT user_id FROM images WHERE key=?",key).Scan(&owner);e==sql.ErrNoRows{return 404,"IMAGE_NOT_FOUND"}else if e!=nil{return 500,"DELETE_FAILED"}
 if u.Role!="admin"&&u.ID!=owner{return 403,"FORBIDDEN"}
 // Read setting before the transaction would be preferable with a single SQLite connection.
 var raw string;days:=7
 if e=tx.QueryRow("SELECT value FROM settings WHERE key='trashRetentionDays'").Scan(&raw);e==nil{days=boundedInt(raw,7,1,365)}else if e!=sql.ErrNoRows{return 500,"DELETE_FAILED"}
 if _,e=tx.Exec("INSERT OR IGNORE INTO image_trash(image_key,deleted_at,purge_at) VALUES(?,?,?)",key,now(),time.Now().UTC().AddDate(0,0,days).Format(time.RFC3339Nano));e!=nil{return 500,"DELETE_FAILED"}
 if e=tx.Commit();e!=nil{return 500,"DELETE_FAILED"};return 200,""
}
func(a *app) trashAPI(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,true,false,false);if u==nil{return}
 var b struct{Key string;Keys []string};if r.URL.Query().Get("key")!=""{b.Key=r.URL.Query().Get("key")}else if !readJSON(w,r,&b){return}
 if b.Key!=""{b.Keys=append(b.Keys,b.Key)};if len(b.Keys)==0||len(b.Keys)>100{bad(w,"Invalid batch");return}
 a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,true,false,false);if u==nil{return}
 done:=[]string{};pending:=[]string{};failed:=[]M{}
 for _,key:=range b.Keys{
  status,code:=a.trashOne(u,key,r.Method=="DELETE");if status==200{done=append(done,key);if r.Method=="DELETE"&&a.remoteDeletePending(key){pending=append(pending,key)}}else{failed=append(failed,M{"key":key,"error":M{"code":code,"message":"Trash operation failed"}})}
 }
 if len(done)==0&&len(failed)==1&&len(b.Keys)==1{code:=failed[0]["error"].(M)["code"].(string);status:=400;if code=="FORBIDDEN"{status=403}else if code=="IMAGE_NOT_FOUND"{status=404}else if code=="DELETE_FAILED"{status=500};fail(w,status,code,"Trash operation failed");return}
 jsonOut(w,200,M{"success":len(failed)==0&&len(pending)==0,"restored":done,"deleted":done,"failed":failed,"remoteDeletePendingKeys":pending})
}
func(a *app) trashOne(u *user,key string,purge bool)(int,string){
 if !imageKey.MatchString(key){return 400,"INVALID_IMAGE_KEY"}
 var owner int64;if e:=a.db.QueryRow("SELECT i.user_id FROM images i JOIN image_trash t ON t.image_key=i.key WHERE i.key=?",key).Scan(&owner);e==sql.ErrNoRows{return 404,"IMAGE_NOT_FOUND"}else if e!=nil{return 500,"DELETE_FAILED"}
 if u.Role!="admin"&&u.ID!=owner{return 403,"FORBIDDEN"}
 if purge{return a.deleteOneLocked(u,key)}
 // Expired explicit dates must not immediately trash a restored image again.
 tx,e:=a.db.Begin();if e!=nil{return 500,"DELETE_FAILED"};defer tx.Rollback()
 if _,e=tx.Exec("DELETE FROM image_trash WHERE image_key=?",key);e!=nil{return 500,"DELETE_FAILED"}
 if _,e=tx.Exec("UPDATE image_details SET expires_at='' WHERE image_key=? AND expires_at!='' AND julianday(expires_at)<=julianday('now')",key);e!=nil{return 500,"DELETE_FAILED"}
 if _,e=tx.Exec("INSERT INTO image_retention_exempt(image_key,restored_at) VALUES(?,?) ON CONFLICT(image_key) DO UPDATE SET restored_at=excluded.restored_at",key,now());e!=nil{return 500,"DELETE_FAILED"}
 if e=tx.Commit();e!=nil{return 500,"DELETE_FAILED"};return 200,""
}
func(a *app) purgeExpiredTrash(ctx context.Context){
 if !a.storageMu.TryLock(){return};defer a.storageMu.Unlock()
 rows,e:=a.db.QueryContext(ctx,"SELECT t.image_key,i.user_id FROM image_trash t JOIN images i ON i.key=t.image_key WHERE julianday(t.purge_at)<=julianday('now') ORDER BY t.purge_at LIMIT 100");if e!=nil{return}
 type entry struct{key string;owner int64};items:=[]entry{};for rows.Next(){var v entry;if e=rows.Scan(&v.key,&v.owner);e!=nil{rows.Close();return};items=append(items,v)};e=rows.Err();rows.Close();if e!=nil{return}
 for _,v:=range items{if ctx.Err()!=nil{return};a.deleteOneLocked(&user{ID:v.owner,Role:"user"},v.key)}
}
func(a *app) detailsAPI(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,true,false,false);if u==nil{return}
 var b struct{Key string;DisplayName *string;ExpiresAt *string};if !readJSON(w,r,&b){return}
 if !imageKey.MatchString(b.Key)||b.DisplayName==nil&&b.ExpiresAt==nil{bad(w,"Invalid image details");return}
 if b.DisplayName!=nil{v:=strings.TrimSpace(*b.DisplayName);if len([]rune(v))>255||strings.ContainsAny(v,"\r\n\x00"){bad(w,"Invalid display name");return};b.DisplayName=&v}
 if b.ExpiresAt!=nil&&*b.ExpiresAt!=""{at,e:=time.Parse(time.RFC3339,*b.ExpiresAt);if e!=nil||!at.After(time.Now()){bad(w,"Expiry must be in the future");return};v:=at.UTC().Format(time.RFC3339Nano);b.ExpiresAt=&v}
 a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,true,false,false);if u==nil{return}
 tx,e:=a.db.Begin();if e!=nil{internal(w,e);return};defer tx.Rollback()
 var owner int64;if e=tx.QueryRow("SELECT user_id FROM images WHERE key=? AND NOT EXISTS(SELECT 1 FROM image_trash WHERE image_key=images.key)",b.Key).Scan(&owner);e==sql.ErrNoRows{fail(w,404,"IMAGE_NOT_FOUND","Image not found");return}else if e!=nil{internal(w,e);return}
 if u.Role!="admin"&&u.ID!=owner{fail(w,403,"FORBIDDEN","Image access denied");return}
 if _,e=tx.Exec("INSERT OR IGNORE INTO image_details(image_key) VALUES(?)",b.Key);e!=nil{internal(w,e);return}
 if b.DisplayName!=nil{if _,e=tx.Exec("UPDATE image_details SET display_name=? WHERE image_key=?",*b.DisplayName,b.Key);e!=nil{internal(w,e);return}}
 if b.ExpiresAt!=nil{if _,e=tx.Exec("UPDATE image_details SET expires_at=? WHERE image_key=?",*b.ExpiresAt,b.Key);e!=nil{internal(w,e);return}}
 if e=tx.Commit();e!=nil{internal(w,e);return};m:=M{"success":true};a.fillImageDetails(b.Key,m);jsonOut(w,200,m)
}
var errImageAccessDenied=errors.New("Image access denied")

func(a *app) replaceAPI(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,true,false,false);if u==nil{return}
 key:=r.URL.Query().Get("key");if !imageKey.MatchString(key){bad(w,"Invalid key");return}
 select{case a.uploadSlots<-struct{}{}:defer func(){<-a.uploadSlots}();default:fail(w,429,"RATE_LIMIT","Upload capacity reached");return}
 limit:=int64(a.intSetting("uploadMaxFileSizeMb",10))<<20
 r.Body=http.MaxBytesReader(w,r.Body,limit+(1<<20));mr,e:=r.MultipartReader();if e!=nil{bad(w,"Multipart required");return}
 p,e:=mr.NextPart();if e!=nil||p.FormName()!="file"{bad(w,"File required");return}
 f,e:=a.stage(p,p.FileName());if e!=nil{if errors.Is(e,errRasterValidationBudget){fail(w,400,"IMAGE_RESOURCE_LIMIT",e.Error())}else{bad(w,"Invalid image")};return};defer os.Remove(f.path)
 if _,e=mr.NextPart();e!=io.EOF{bad(w,"Only one file allowed");return}
 if f.size>limit||!a.mimeAllowed(f.mime){bad(w,"Upload policy rejected image");return}
 if a.setting("stripEXIF","false")=="true"{raw,e:=os.ReadFile(f.path);if e!=nil{internal(w,e);return};clean,e:=stripExif(raw,f.mime);if e!=nil{bad(w,"Image metadata cleanup failed");return};if e=os.WriteFile(f.path,clean,0600);e!=nil{internal(w,e);return};f.hash=hashBytes(clean);f.size=int64(len(clean))}
 a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,true,false,false);if u==nil{return}
 if e=a.replaceLocalLocked(r.Context(),u,key,f);e!=nil{if errors.Is(e,errImageAccessDenied){fail(w,403,"FORBIDDEN",e.Error())}else{bad(w,e.Error())};return}
 m:=M{"success":true,"key":key};a.fillImageDetails(key,m);jsonOut(w,200,m)
}
// Same-format local replacement only; keep the public URL and owner stable.
func(a *app) replaceLocal(ctx context.Context,u *user,key string,f staged)error{
 a.storageMu.Lock();defer a.storageMu.Unlock()
 return a.replaceLocalLocked(ctx,u,key,f)
}
func(a *app) replaceLocalLocked(ctx context.Context,u *user,key string,f staged)error{
 var owner,oldSize int64;var mime,id string
 if e:=a.db.QueryRow("SELECT user_id,size,content_type,backend_id FROM images WHERE key=? AND NOT EXISTS(SELECT 1 FROM image_trash WHERE image_key=images.key)",key).Scan(&owner,&oldSize,&mime,&id);e!=nil{return errors.New("Image not found")}
 if u.Role!="admin"&&u.ID!=owner{return errImageAccessDenied}
 if id!="local"||mime!=f.mime{return errors.New("Replacement requires local storage and the same image format")}
 if e:=a.checkUserQuota(owner,f.size-oldSize);e!=nil{return e}
 b,e:=a.backend(id);if e!=nil{return e};if b.Quota.Valid{var used int64;if e=a.db.QueryRow("SELECT COALESCE(SUM(size),0) FROM images WHERE backend_id=?",id).Scan(&used);e!=nil{return e};if used-oldSize+f.size>b.Quota.Int64{return errors.New("Storage quota exceeded")}}
 dest:=a.imagePath(key);stageName:="replace-"+randomToken(16);old:=filepath.Join(a.dir,"staging",stageName)
 if e=a.beginLocalJournal(key,"replace",stageName,f.hash);e!=nil{return e}
 defer func(){if e:=a.recoverLocalFile(key);e!=nil{slogImageError(e)}}()
 if e=os.Link(dest,old);e!=nil{return e}
 tx,e:=a.db.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 if _,e=tx.Exec("UPDATE images SET size=?,original_name=? WHERE key=?",f.size,f.name,key);e!=nil{return e}
 if _,e=tx.Exec("INSERT INTO image_details(image_key,sha256,width,height) VALUES(?,?,?,?) ON CONFLICT(image_key) DO UPDATE SET sha256=excluded.sha256,width=excluded.width,height=excluded.height",key,f.hash,f.width,f.height);e!=nil{return e}
 if e=os.Rename(f.path,dest);e!=nil{return e}
 if e=tx.Commit();e!=nil{return e};return nil
}

func(a *app) backfillImageHashes(ctx context.Context){
 if !a.storageMu.TryLock(){return};defer a.storageMu.Unlock()
 rows,e:=a.db.QueryContext(ctx,"SELECT i.key,i.size,i.content_type FROM images i LEFT JOIN image_details d ON d.image_key=i.key WHERE i.backend_id='local' AND COALESCE(d.sha256,'')='' ORDER BY i.key LIMIT 10");if e!=nil{return}
 type entry struct{key,mime string;size int64};items:=[]entry{}
 for rows.Next(){var v entry;if e=rows.Scan(&v.key,&v.size,&v.mime);e!=nil{rows.Close();return};items=append(items,v)}
 e=rows.Err();rows.Close();if e!=nil{return}
 for _,v:=range items{if ctx.Err()!=nil{return};if !imageKey.MatchString(v.key)||v.size<=0||v.size>maxFile{continue}
  file,e:=os.Open(a.imagePath(v.key));if e!=nil{continue};raw,e:=io.ReadAll(io.LimitReader(file,maxFile+1));file.Close();if e!=nil||int64(len(raw))!=v.size{continue}
  mime,w,h,e:=validatePicture(raw);if e!=nil||mime!=v.mime{continue}
  _,_=a.db.Exec("INSERT INTO image_details(image_key,sha256,width,height) VALUES(?,?,?,?) ON CONFLICT(image_key) DO UPDATE SET sha256=excluded.sha256,width=excluded.width,height=excluded.height WHERE image_details.sha256=''",v.key,hashBytes(raw),w,h)
 }
}
