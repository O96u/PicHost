package main

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
)
type syncInput struct{ FromBackendID,ToBackendID string; DeleteSource,SetDefault,DryRun bool }
func (a *app) syncPreview(b syncInput)(M,error){
 if b.FromBackendID==""||b.ToBackendID==""||b.FromBackendID==b.ToBackendID{return nil,errors.New("Select different source and target backends")}
 from,e:=a.backend(b.FromBackendID);if e!=nil{return nil,errors.New("Source unavailable")}
 to,e:=a.backend(b.ToBackendID);if e!=nil||!to.Enabled{return nil,errors.New("Target unavailable")}
 if sameStorageLocation(from,to){return nil,errors.New("Source and target point to the same S3 location")}
 var count,bytes,used int64;if e=a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(size),0) FROM images WHERE backend_id=?",from.ID).Scan(&count,&bytes);e!=nil{return nil,e}
 if e=a.db.QueryRow("SELECT COALESCE(SUM(size),0) FROM images WHERE backend_id=?",to.ID).Scan(&used);e!=nil{return nil,e}
 if to.Quota.Valid&&(used>to.Quota.Int64||bytes>to.Quota.Int64-used){return nil,errors.New("Target quota exceeded")}
 return M{"imageCount":count,"imageBytes":bytes,"fromBackendId":from.ID,"toBackendId":to.ID},nil
}
func syncPayload(b syncInput)M{return M{"fromBackendId":b.FromBackendID,"toBackendId":b.ToBackendID,"deleteSource":b.DeleteSource,"setDefault":b.SetDefault}}
func (a *app) syncAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 var b syncInput;if !readJSON(w,r,&b){return}
 p,e:=a.syncPreview(b);if e!=nil{bad(w,e.Error());return}
 if b.DryRun{jsonOut(w,200,M{"preview":p});return}
 j,e:=a.startJob("backend_sync",syncPayload(b),func(ctx context.Context,id string)error{return a.runSync(ctx,id,b)});if e!=nil{jobErr(w,e);return};jsonOut(w,200,M{"job":j.response()})
}
func (a *app) jobRetry(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 old,e:=a.job(r.PathValue("id"));if e!=nil||old.Status!="failed"{bad(w,"Only failed jobs can be retried");return}
 p:=M{};if e=json.Unmarshal([]byte(old.Payload),&p);e!=nil{bad(w,"Invalid job payload");return}
 var fn func(context.Context,string)error
 switch old.Type{
 case "backend_sync":
  var b syncInput;if e=json.Unmarshal([]byte(old.Payload),&b);e!=nil{bad(w,"Invalid migration payload");return};fn=func(ctx context.Context,id string)error{return a.runSync(ctx,id,b)}
 case "full_export":
  if p["scope"]!="images-and-index"{bad(w,"Start a new encrypted backup with its password");return};fn=a.exportArchive
  if p["scheduled"]==true{fn=func(ctx context.Context,id string)error{if e:=a.exportArchive(ctx,id);e!=nil{return e};return a.pruneScheduledBackups(id)}}
 case "full_restore":
  name,_:=p["archiveName"].(string);mode,_:=p["conflictMode"].(string)
  if !archivePattern.MatchString(name)||(mode!="skip"&&mode!="overwrite")||p["scope"]!="images-and-index"{bad(w,"Invalid restore payload");return}
  fn=func(ctx context.Context,id string)error{return a.restoreArchive(ctx,id,filepath.Join(a.dir,"backups",name),mode)}
 case "storage_audit":fn=a.auditStorage
 case "backup_remote":
  name,_:=p["archiveName"].(string);backendID,_:=p["backendId"].(string);fn=func(ctx context.Context,id string)error{return a.copyBackupToS3(ctx,id,name,backendID)}
 default:bad(w,"Start a new job to retry this operation");return
 }
 j,e:=a.startJob(old.Type,p,fn);if e!=nil{jobErr(w,e);return};jsonOut(w,200,M{"job":j.response()})
}
func (a *app) runSync(ctx context.Context,id string,b syncInput)error{
 if _,e:=a.syncPreview(b);e!=nil{return e}
 from,e:=a.backend(b.FromBackendID);if e!=nil{return e};to,e:=a.backend(b.ToBackendID);if e!=nil{return e}
 objects,e:=a.objects(ctx,from.ID);if e!=nil{return e}
 if e=a.progress(id,0,len(objects),"Migrating");e!=nil{return e}
 for i,v:=range objects{
  if e=ctx.Err();e!=nil{return e}
  if e=a.migrateOne(ctx,v,from,to,b.DeleteSource);e!=nil{return e}
  if e=a.progress(id,i+1,len(objects),"Migrating");e!=nil{return e}
 }
 if e=ctx.Err();e!=nil{return e}
 if b.SetDefault{_,e=a.db.Exec("UPDATE settings SET value=? WHERE key='default_backend'",to.ID)}
 return e
}
func (a *app) migrateOne(ctx context.Context,v archiveObject,from,to backend,deleteSource bool)error{
 var pending int;if e:=a.db.QueryRow("SELECT COUNT(*) FROM pending_remote_deletes WHERE key=?",v.Key).Scan(&pending);e!=nil{return e};if pending!=0{return errors.New("Pending source cleanup must be resolved before migrating again")}
 if e:=a.db.QueryRow("SELECT COUNT(*) FROM retained_copies WHERE image_key=? AND backend_id=?",v.Key,to.ID).Scan(&pending);e!=nil{return e};if pending!=0{return errors.New("Target contains a retained copy; resolve it before migrating again")}
 f,hash,e:=a.stageObject(ctx,v);if e!=nil{return e};defer os.Remove(f.path)
 ref:="";created:=false;committed:=false;dest:=a.imagePath(v.Key)
 defer func(){if created&&!committed{if to.Type=="local"{_ = os.Remove(dest)}else{_ = to.remove(context.Background(),v.Key,ref)}}}()
 if to.Type=="local"{
  if e=os.MkdirAll(filepath.Dir(dest),0700);e!=nil{return e}
  if e=os.Link(f.path,dest);e!=nil{return e};created=true
 }else{
  if to.Type=="s3"{
   // Do not overwrite existing external objects.
   ref,e=to.putNew(ctx,v.Key,f)
  }else{ref,e=to.put(ctx,v.Key,f)}
  if e!=nil{return e};created=true
 }
 var in io.ReadCloser
 if to.Type=="local"{in,e=os.Open(dest)}else{in,e=to.open(ctx,v.Key,ref)}
 if e!=nil{return e};got,e:=hashCopy(ctx,io.Discard,in,v.Size);in.Close();if e!=nil{return e};if got!=hash{return errors.New("Target checksum mismatch")}
 tx,e:=a.db.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 res,e:=tx.Exec("UPDATE images SET backend_id=? WHERE key=? AND backend_id=?",to.ID,v.Key,from.ID);if e!=nil{return e};if n,_:=res.RowsAffected();n!=1{return errors.New("Image mapping changed")}
 if _,e=tx.Exec("DELETE FROM remote_objects WHERE image_key=?",v.Key);e!=nil{return e}
 if to.Type!="local"{if _,e=tx.Exec("INSERT INTO remote_objects(image_key,ref) VALUES(?,?)",v.Key,ref);e!=nil{return e}}
 if !deleteSource||from.Type=="local"{if _,e=tx.Exec("INSERT INTO retained_copies(image_key,backend_id,ref,sha256,size) VALUES(?,?,?,?,?)",v.Key,from.ID,v.Ref,hash,v.Size);e!=nil{return e}}
 if deleteSource&&from.Type!="local"{if _,e=tx.Exec("INSERT INTO pending_remote_deletes(key,backend_id,ref) VALUES(?,?,?)",v.Key,from.ID,v.Ref);e!=nil{return e}}
 if e=ctx.Err();e!=nil{return e};if e=tx.Commit();e!=nil{return e};committed=true
 if deleteSource{
  if from.Type=="local"{if e=os.Remove(a.imagePath(v.Key));e!=nil&&!os.IsNotExist(e){return e};if _,e=a.db.Exec("DELETE FROM retained_copies WHERE image_key=? AND backend_id=?",v.Key,from.ID);e!=nil{return e}}else if e=from.remove(ctx,v.Key,v.Ref);e==nil{_,e=a.db.Exec("DELETE FROM pending_remote_deletes WHERE key=?",v.Key);if e!=nil{return e}}
 }
 return nil
}
