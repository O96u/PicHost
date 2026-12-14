package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "time"
 "github.com/aws/aws-sdk-go-v2/aws"
 "github.com/aws/aws-sdk-go-v2/service/s3"
)
func(a *app) saveReport(id string,m M)error{
 raw,e:=json.Marshal(m);if e!=nil{return e}
 _,e=a.db.Exec("INSERT INTO backup_reports(job_id,report) VALUES(?,?) ON CONFLICT(job_id) DO UPDATE SET report=excluded.report",id,string(raw));return e
}
func(a *app) reportAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};var raw string
 if e:=a.db.QueryRow("SELECT report FROM backup_reports WHERE job_id=?",r.PathValue("id")).Scan(&raw);e!=nil{fail(w,404,"NOT_FOUND","Report unavailable");return}
 jsonOut(w,200,M{"report":json.RawMessage(raw)})
}
func(a *app) auditAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 j,e:=a.startJob("storage_audit",M{},a.auditStorage);if e!=nil{jobErr(w,e);return};jsonOut(w,200,M{"job":j.response()})
}
func(a *app) auditStorage(ctx context.Context,id string)error{
 objects,e:=a.archiveObjects(ctx,"",true);if e!=nil{return e}
 indexed:=map[string]bool{};issues:=[]M{};badCount,orphanCount,unverified:=0,0,0
 add:=func(kind,key,backend string){if len(issues)<1000{issues=append(issues,M{"kind":kind,"key":key,"backendId":backend})}}
 for i,v:=range objects{
  if e=ctx.Err();e!=nil{return e};if v.BackendID=="local"{indexed[v.Key]=true}
  var expected string;if e=a.db.QueryRow("SELECT COALESCE((SELECT sha256 FROM image_details WHERE image_key=?),'')",v.Key).Scan(&expected);e!=nil{return e}
  in,e:=a.objectReader(ctx,v);if e!=nil{badCount++;add("unreadable",v.Key,v.BackendID)}else{
   hash,e:=hashCopy(ctx,io.Discard,in,v.Size);in.Close()
   if e!=nil||expected!=""&&hash!=expected{badCount++;add("size-or-checksum-mismatch",v.Key,v.BackendID)}else if expected==""{unverified++;add("no-reference-checksum",v.Key,v.BackendID)}
  }
  if e=a.progress(id,i+1,len(objects),"Checking indexed images");e!=nil{return e}
 }
 rows,e:=a.db.Query("SELECT image_key FROM retained_copies WHERE backend_id='local'");if e!=nil{return e}
 for rows.Next(){var key string;if e=rows.Scan(&key);e!=nil{rows.Close();return e};indexed[key]=true};e=rows.Err();rows.Close();if e!=nil{return e}
 e=filepath.WalkDir(filepath.Join(a.dir,"images"),func(path string,d os.DirEntry,e error)error{
  if e!=nil{return e};if e=ctx.Err();e!=nil{return e};if !d.Type().IsRegular(){return nil}
  rel,e:=filepath.Rel(a.dir,path);if e!=nil{return e};key:=filepath.ToSlash(rel)
  if imageKey.MatchString(key)&&!indexed[key]{orphanCount++;add("unindexed-local-file",key,"local")};return nil
 });if e!=nil{return e}
 return a.saveReport(id,M{"checked":len(objects),"issues":issues,"invalidObjects":badCount,"localOrphans":orphanCount,"unverified":unverified,"truncated":badCount+orphanCount+unverified>len(issues),"remoteOrphanScan":false})
}
func(a *app) databaseCheckAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};var b struct{Optimize bool};if r.ContentLength!=0&&!readJSON(w,r,&b){return}
 j,e:=a.startJob("database_check",M{"optimize":b.Optimize},func(ctx context.Context,id string)error{
  var result string;if e:=a.db.QueryRowContext(ctx,"PRAGMA integrity_check").Scan(&result);e!=nil{return e}
  rows,e:=a.db.QueryContext(ctx,"PRAGMA foreign_key_check");if e!=nil{return e};invalid:=rows.Next();e=rows.Err();rows.Close();if e!=nil{return e}
  if e=a.saveReport(id,M{"integrityOK":result=="ok","foreignKeysOK":!invalid,"optimized":b.Optimize&&result=="ok"&&!invalid});e!=nil{return e}
  if result!="ok"||invalid{return errors.New("Database consistency check failed")}
  if b.Optimize{_,e=a.db.ExecContext(ctx,"PRAGMA optimize");return e};return nil
 });if e!=nil{jobErr(w,e);return};jsonOut(w,200,M{"job":j.response()})
}
func(a *app) scheduledBackup(ctx context.Context){
 hours:=a.intSetting("backupIntervalHours",0);if hours==0||!a.initialized()||ctx.Err()!=nil{return}
 var last string;_ = a.db.QueryRow("SELECT COALESCE(MAX(created_at),'') FROM backup_jobs WHERE type='full_export' AND json_extract(payload,'$.scheduled')=1").Scan(&last)
 at,_:=time.Parse(time.RFC3339Nano,last);if time.Since(at)<time.Duration(hours)*time.Hour{return}
 _,_=a.startJob("full_export",M{"scope":"images-and-index","scheduled":true},func(ctx context.Context,id string)error{
  if e:=a.exportArchive(ctx,id);e!=nil{return e};return a.pruneScheduledBackups(id)
 })
}
func(a *app) pruneScheduledBackups(current string)error{
 keep:=a.intSetting("backupKeepCount",7);days:=a.intSetting("backupKeepDays",30)
 rows,e:=a.db.Query("SELECT id,archive,created_at FROM backup_jobs WHERE type='full_export' AND archive!='' AND (status='done' OR id=?) AND json_extract(payload,'$.scheduled')=1",current);if e!=nil{return e}
 type entry struct{id,name,at string};items:=[]entry{}
 for rows.Next(){var v entry;if e=rows.Scan(&v.id,&v.name,&v.at);e!=nil{rows.Close();return e};items=append(items,v)};e=rows.Err();rows.Close();if e!=nil{return e}
 sort.Slice(items,func(i,j int)bool{return items[i].at>items[j].at})
 for i,v:=range items{
  if v.id==current||i==0||!archivePattern.MatchString(v.name){continue};at,_:=time.Parse(time.RFC3339Nano,v.at)
  if i<keep&&(days==0||time.Since(at)<time.Duration(days)*24*time.Hour){continue}
  // Never remove an archive referenced by a restore job, even a failed one.
  var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM backup_jobs WHERE type='full_restore' AND json_extract(payload,'$.archiveName')=?",v.name).Scan(&n);e!=nil{return e};if n!=0{continue}
  if e=os.Remove(filepath.Join(a.dir,"backups",v.name));e!=nil&&!os.IsNotExist(e){return e}
  if _,e=a.db.Exec("UPDATE backup_jobs SET archive='' WHERE id=?",v.id);e!=nil{return e}
 };return nil
}
func(a *app) remoteBackupAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};var b struct{ArchiveName,BackendID string};if !readJSON(w,r,&b){return}
 if !archivePattern.MatchString(b.ArchiveName)||!strings.HasSuffix(b.ArchiveName,".age"){bad(w,"Only encrypted site archives may be copied to S3");return}
 j,e:=a.startJob("backup_remote",M{"archiveName":b.ArchiveName,"backendId":b.BackendID},func(ctx context.Context,id string)error{return a.copyBackupToS3(ctx,id,b.ArchiveName,b.BackendID)})
 if e!=nil{jobErr(w,e);return};jsonOut(w,200,M{"job":j.response()})
}
func(a *app) copyBackupToS3(ctx context.Context,id,name,backendID string)error{
 if !archivePattern.MatchString(name)||!strings.HasSuffix(name,".age"){return errors.New("Invalid encrypted archive")}
 b,e:=a.backend(backendID);if e!=nil||!b.Enabled||b.Type!="s3"{return errors.New("S3 backend unavailable")}
 f,e:=os.Open(filepath.Join(a.dir,"backups",name));if e!=nil{return e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()<=0||st.Size()>5_000_000_000{return errors.New("Archive exceeds single-object upload limit")}
 key:=b.objectKey("pichost-backups/"+name)
 _,e=b.s3client().PutObject(ctx,&s3.PutObjectInput{Bucket:aws.String(b.Config.Bucket),Key:aws.String(key),Body:f,ContentLength:aws.Int64(st.Size()),ContentType:aws.String("application/octet-stream"),IfNoneMatch:aws.String("*")});if e!=nil{return e}
 return a.saveReport(id,M{"backendId":b.ID,"objectKey":key,"bytes":st.Size()})
}
func(a *app) retryRemoteDeletes(ctx context.Context,limit int)(int,int,error){
 rows,e:=a.db.QueryContext(ctx,"SELECT key,backend_id,ref FROM pending_remote_deletes ORDER BY rowid LIMIT ?",limit);if e!=nil{return 0,0,e}
 type item struct{key,id,ref string};items:=[]item{}
 for rows.Next(){var v item;if e=rows.Scan(&v.key,&v.id,&v.ref);e!=nil{rows.Close();return 0,0,e};items=append(items,v)};e=rows.Err();rows.Close();if e!=nil{return 0,0,e}
 count:=0;for _,v:=range items{
  if ctx.Err()!=nil{break};if !imageKey.MatchString(v.key){continue}
  var current string;e=a.db.QueryRow("SELECT backend_id FROM images WHERE key=?",v.key).Scan(&current);if e!=nil&&e!=sql.ErrNoRows{continue}
  if current==v.id{continue}
  b,e:=a.backend(v.id);if e!=nil||b.Type=="local"{continue}
  if current!=""{c,e:=a.backend(current);if e!=nil||sameStorageLocation(b,c){continue}}
  if e=b.remove(ctx,v.key,v.ref);e==nil{if _,e=a.db.Exec("DELETE FROM pending_remote_deletes WHERE key=? AND backend_id=?",v.key,v.id);e==nil{count++}}
 };return count,len(items),nil
}
func sameStorageLocation(a,b backend)bool{
 if a.Type!=b.Type{return false}
 switch a.Type{case "local":return true;case "s3":return strings.EqualFold(strings.TrimRight(a.Config.Endpoint,"/"),strings.TrimRight(b.Config.Endpoint,"/"))&&a.Config.Bucket==b.Config.Bucket&&a.objectKey("test")==b.objectKey("test");case "telegram":return a.Config.ChatID==b.Config.ChatID&&a.Secret.BotToken==b.Secret.BotToken};return false
}

func(a *app) quarantineAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 var b struct{Key string;Confirm bool};if !readJSON(w,r,&b){return}
 if !b.Confirm||!imageKey.MatchString(b.Key){bad(w,"Explicit confirmation and valid key required");return}
 a.storageMu.Lock();defer a.storageMu.Unlock()
 var count int;if e:=a.db.QueryRow("SELECT (SELECT COUNT(*) FROM images WHERE key=?)+(SELECT COUNT(*) FROM retained_copies WHERE image_key=?)+(SELECT COUNT(*) FROM local_file_journal WHERE image_key=?)+(SELECT COUNT(*) FROM pending_remote_deletes WHERE key=?)",b.Key,b.Key,b.Key,b.Key).Scan(&count);e!=nil{internal(w,e);return}
 if count!=0{bad(w,"File has an index, retained copy, or pending operation");return}
 source:=a.imagePath(b.Key);st,e:=os.Lstat(source);if e!=nil||!st.Mode().IsRegular(){bad(w,"Unindexed regular file not found");return}
 // Preserve the exact relative path in an isolated, private quarantine directory.
 dir,e:=os.MkdirTemp(a.dir,"quarantine-");if e!=nil{internal(w,e);return}
 target:=filepath.Join(dir,filepath.FromSlash(b.Key));if e=os.MkdirAll(filepath.Dir(target),0700);e!=nil{os.RemoveAll(dir);internal(w,e);return}
 if e=os.Rename(source,target);e!=nil{os.RemoveAll(dir);internal(w,e);return}
 jsonOut(w,200,M{"success":true,"quarantineId":filepath.Base(dir),"key":b.Key,"bytes":st.Size()})
}
