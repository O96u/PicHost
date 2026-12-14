package main
import (
 "context"
 "errors"
 "io"
 "net/http"
 "os"
)
func publicJobError(e error)string{
 // Only expose known safe messages; remote SDK errors may contain secrets or signed URLs.
 for _,msg:=range []string{"Indexed image checksum mismatch","Target checksum mismatch","Restore requires existing matching users","Local quota exceeded","Archive exceeds configured size limit","Overwrite requires the same owner, format and local storage","Insufficient disk space for restore","Unindexed destination exists; audit before restoring","Target contains a retained copy; resolve it before migrating again","Pending source cleanup must be resolved before migrating again","Database consistency check failed"}{if e.Error()==msg{return msg}}
 return "Job failed; see server logs"
}
func(a *app) retainedAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};rows,e:=a.db.Query("SELECT image_key,backend_id,sha256,size FROM retained_copies ORDER BY image_key,backend_id LIMIT 1000");if e!=nil{internal(w,e);return};defer rows.Close()
 items:=[]M{};for rows.Next(){var key,id,hash string;var size int64;if e=rows.Scan(&key,&id,&hash,&size);e!=nil{internal(w,e);return};items=append(items,M{"key":key,"backendId":id,"sha256":hash,"size":size})};if e=rows.Err();e!=nil{internal(w,e);return};jsonOut(w,200,M{"items":items})
}
func(a *app) retainedCleanupAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};var b struct{Key,BackendID string;Confirm bool};if !readJSON(w,r,&b){return}
 if !b.Confirm||!imageKey.MatchString(b.Key){bad(w,"Explicit confirmation required");return}
 a.storageMu.Lock();defer a.storageMu.Unlock()
 if e:=a.cleanRetained(r.Context(),b.Key,b.BackendID);e!=nil{bad(w,"Retained copy not removed; verify current image and storage mapping");return}
 jsonOut(w,200,M{"success":true})
}
func(a *app) cleanRetained(ctx context.Context,key,id string)error{
 var oldRef,oldHash string;var oldSize int64
 if e:=a.db.QueryRow("SELECT ref,sha256,size FROM retained_copies WHERE image_key=? AND backend_id=?",key,id).Scan(&oldRef,&oldHash,&oldSize);e!=nil{return e}
 var v archiveObject;v.Key=key
 if e:=a.db.QueryRow("SELECT i.backend_id,i.size,COALESCE(o.ref,''),COALESCE(d.sha256,'') FROM images i LEFT JOIN remote_objects o ON o.image_key=i.key LEFT JOIN image_details d ON d.image_key=i.key WHERE i.key=?",key).Scan(&v.BackendID,&v.Size,&v.Ref,&v.ExpectedHash);e!=nil{return e}
 if v.BackendID==id||v.Size!=oldSize{return errors.New("Retained copy may be the only valid copy")}
 b,e:=a.backend(id);if e!=nil{return e};current,e:=a.backend(v.BackendID);if e!=nil||sameStorageLocation(b,current){return errors.New("Unsafe storage mapping")}
 in,e:=a.objectReader(ctx,v);if e!=nil{return e};hash,e:=hashCopy(ctx,io.Discard,in,v.Size);in.Close();if e!=nil||hash!=oldHash||v.ExpectedHash!=""&&hash!=v.ExpectedHash{return errors.New("Current copy checksum mismatch")}
 if b.Type=="local"{e=os.Remove(a.imagePath(key));if os.IsNotExist(e){e=nil}}else{e=b.remove(ctx,key,oldRef)};if e!=nil{return e}
 _,e=a.db.Exec("DELETE FROM retained_copies WHERE image_key=? AND backend_id=?",key,id);return e
}
