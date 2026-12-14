package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "net/http"
 "os"
 "path/filepath"
 "regexp"
 "time"
)

var errJobBusy=errors.New("Another backup or migration job is running")
var archivePattern=regexp.MustCompile("^[a-f0-9]{32}\\.phost\\.tar\\.gz(\\.age)?$")
type jobRow struct{ ID,Type,Status,Message,Payload,Archive,Error,Created,Finished string; Progress,Total int }
const jobCols="id,type,status,progress,total,message,payload,archive,error,created_at,finished_at"
func scanJob(s scanner)(jobRow,error){
 var j jobRow;e:=s.Scan(&j.ID,&j.Type,&j.Status,&j.Progress,&j.Total,&j.Message,&j.Payload,&j.Archive,&j.Error,&j.Created,&j.Finished);return j,e
}
func nullable(s string)any{if s==""{return nil};return s}
func (j jobRow) response()M{
 p:=M{};_ = json.Unmarshal([]byte(j.Payload),&p)
 return M{"id":j.ID,"type":j.Type,"status":j.Status,"progress":j.Progress,"total":j.Total,"message":j.Message,"payload":p,"outputPath":nil,"archiveName":nullable(j.Archive),"downloadable":j.Status=="done"&&j.Archive!="","error":nullable(j.Error),"createdAt":j.Created,"finishedAt":nullable(j.Finished)}
}
func (a *app) job(id string)(jobRow,error){return scanJob(a.db.QueryRow("SELECT "+jobCols+" FROM backup_jobs WHERE id=?",id))}
func (a *app) activeJob()any{
 j,e:=scanJob(a.db.QueryRow("SELECT "+jobCols+" FROM backup_jobs WHERE status IN ('pending','running') LIMIT 1"));if e!=nil{return nil};return j.response()
}
func (a *app) startJob(kind string,p M,fn func(context.Context,string)error)(jobRow,error){
 a.jobMu.Lock();defer a.jobMu.Unlock()
 if a.jobID!=""{return jobRow{},errJobBusy}
 id:=randomToken(16);raw,e:=json.Marshal(p);if e!=nil{return jobRow{},e}
 if _,e=a.db.Exec("INSERT INTO backup_jobs(id,type,status,payload,created_at) VALUES(?,?,'pending',?,?)",id,kind,string(raw),now());e!=nil{return jobRow{},e}
 j,e:=a.job(id);if e!=nil{return j,e}
 ctx,cancel:=context.WithCancel(context.Background());a.jobID=id;a.jobCancel=cancel;a.jobWG.Add(1)
 go func(){
  defer a.jobWG.Done()
  defer func(){cancel();a.jobMu.Lock();a.jobID="";a.jobCancel=nil;a.jobMu.Unlock()}()
  a.storageMu.Lock();defer a.storageMu.Unlock()
  _,_=a.db.Exec("UPDATE backup_jobs SET status='running',message='Running' WHERE id=?",id)
  var err error
  func(){defer func(){if recover()!=nil{err=errors.New("Unexpected job failure")}}();if ctx.Err()!=nil{err=ctx.Err();return};err=fn(ctx,id)}()
  status,msg:="done","Completed";detail:=""
  if err!=nil{status="failed";msg="Failed";detail=publicJobError(err);if errors.Is(err,context.Canceled){msg="Cancelled";detail="Cancelled"}else{slogImageError(err)}}
  _,_=a.db.Exec("UPDATE backup_jobs SET status=?,message=?,error=?,finished_at=? WHERE id=?",status,msg,detail,now(),id)
 }()
 return j,nil
}
func (a *app) stopJobs(){a.jobMu.Lock();if a.jobCancel!=nil{a.jobCancel()};a.jobMu.Unlock();a.jobWG.Wait()}
func (a *app) progress(id string,n,total int,msg string)error{_,e:=a.db.Exec("UPDATE backup_jobs SET progress=?,total=?,message=? WHERE id=?",n,total,msg,id);return e}
func (a *app) jobRoutes(m *http.ServeMux){
 m.HandleFunc("GET /api/admin/backup/estimate",a.backupEstimate)
 m.HandleFunc("GET /api/admin/backup/packages/{name}",a.packageDownload)
 m.HandleFunc("DELETE /api/admin/backup/packages/{name}",a.packageDelete)
 m.HandleFunc("POST /api/admin/backup/export",a.backupExport)
 m.HandleFunc("POST /api/admin/backup/site-export",a.siteExportAPI)
 m.HandleFunc("POST /api/admin/backup/site-preview",a.sitePreviewAPI)
 m.HandleFunc("POST /api/admin/storage/audit",a.auditAPI)
 m.HandleFunc("POST /api/admin/storage/orphans/quarantine",a.quarantineAPI)
 m.HandleFunc("POST /api/admin/backup/remote-copy",a.remoteBackupAPI)
 m.HandleFunc("GET /api/admin/storage/retained-copies",a.retainedAPI)
 m.HandleFunc("POST /api/admin/storage/retained-copies/cleanup",a.retainedCleanupAPI)
 m.HandleFunc("GET /api/admin/backup/jobs/{id}/report",a.reportAPI)
 m.HandleFunc("POST /api/admin/backup/database-check",a.databaseCheckAPI)
 m.HandleFunc("POST /api/admin/backup/restore",a.backupRestore)
 m.HandleFunc("POST /api/admin/storage/sync",a.syncAPI)
 m.HandleFunc("GET /api/admin/backup/jobs",a.jobsList)
 m.HandleFunc("GET /api/admin/backup/jobs/{id}",a.jobDetail)
 m.HandleFunc("GET /api/admin/backup/jobs/{id}/watch",a.jobDetail)
 m.HandleFunc("POST /api/admin/backup/jobs/{id}/cancel",a.jobCancelAPI)
 m.HandleFunc("POST /api/admin/backup/jobs/{id}/retry",a.jobRetry)
 m.HandleFunc("GET /api/admin/backup/jobs/{id}/download",a.jobDownload)
}
func jobErr(w http.ResponseWriter,e error){if errors.Is(e,errJobBusy){fail(w,409,"CONFLICT",e.Error())}else{internal(w,e)}}
func (a *app) jobsList(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 size:=boundedInt(r.URL.Query().Get("pageSize"),10,1,50);page:=boundedInt(r.URL.Query().Get("pageNum"),1,1,1000000)
 var count int;if e:=a.db.QueryRow("SELECT COUNT(*) FROM backup_jobs").Scan(&count);e!=nil{internal(w,e);return};pages:=max(1,(count+size-1)/size);page=min(page,pages)
 rows,e:=a.db.Query("SELECT "+jobCols+" FROM backup_jobs ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?",size,(page-1)*size);if e!=nil{internal(w,e);return}
 out:=[]M{};for rows.Next(){j,e:=scanJob(rows);if e!=nil{rows.Close();internal(w,e);return};out=append(out,j.response())};e=rows.Err();rows.Close();if e!=nil{internal(w,e);return}
 jsonOut(w,200,M{"jobs":out,"total":count,"page":page,"pageSize":size,"totalPages":pages,"activeJob":a.activeJob()})
}
func (a *app) jobDetail(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};j,e:=a.job(r.PathValue("id"));if e==sql.ErrNoRows{fail(w,404,"INVALID_REQUEST","Job not found");return};if e!=nil{internal(w,e);return};jsonOut(w,200,M{"job":j.response(),"activeJob":a.activeJob()})
}
func (a *app) jobCancelAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 a.jobMu.Lock();defer a.jobMu.Unlock()
 if a.jobID!=r.PathValue("id")||a.jobCancel==nil{fail(w,409,"CONFLICT","Job is not running");return}
 a.jobCancel();jsonOut(w,200,M{"success":true,"message":"Cancellation requested"})
}
func (a *app) jobDownload(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 j,e:=a.job(r.PathValue("id"));if e!=nil||j.Status!="done"||!archivePattern.MatchString(j.Archive){fail(w,404,"INVALID_REQUEST","Archive unavailable");return}
 f,e:=os.Open(filepath.Join(a.dir,"backups",j.Archive));if e!=nil{fail(w,404,"INVALID_REQUEST","Archive unavailable");return};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular(){fail(w,404,"INVALID_REQUEST","Archive unavailable");return}
 if filepath.Ext(j.Archive)==".age"{w.Header().Set("Content-Type","application/octet-stream")}else{w.Header().Set("Content-Type","application/gzip")};w.Header().Set("Cache-Control","no-store");w.Header().Set("Content-Disposition",fmt.Sprintf("attachment; filename=%q",j.Archive))
 _ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2*time.Hour))
 http.ServeContent(w,r,j.Archive,st.ModTime(),f)
}
func (a *app) estimate() (M,error){
 var count,bytes int64;e:=a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(size),0) FROM images WHERE NOT EXISTS(SELECT 1 FROM image_trash WHERE image_key=images.key)").Scan(&count,&bytes)
 return M{"imageCount":count,"imageBytes":bytes,"databaseBytes":0,"totalBytes":bytes,"scope":"images-and-index","maxImageCount":archiveEntries,"maxImageBytes":archiveLimit},e
}
func (a *app) backupEstimate(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};est,e:=a.estimate();if e!=nil{internal(w,e);return}
 entries,e:=os.ReadDir(filepath.Join(a.dir,"backups"));if e!=nil{internal(w,e);return};out:=[]M{}
 for _,x:=range entries{if !archivePattern.MatchString(x.Name())||!x.Type().IsRegular(){continue};s,e:=x.Info();if e==nil{out=append(out,M{"name":x.Name(),"bytes":s.Size(),"modifiedAt":s.ModTime().UTC().Format(time.RFC3339)})}}
 jsonOut(w,200,M{"estimate":est,"packages":out,"backupsDir":"backups"})
}
func (a *app) backupExport(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return};est,e:=a.estimate();if e!=nil{internal(w,e);return}
 if est["imageCount"].(int64)>archiveEntries||est["imageBytes"].(int64)>archiveLimit{bad(w,"Image backup exceeds 100000 images or 20 GiB");return}
 j,e:=a.startJob("full_export",M{"scope":"images-and-index"},a.exportArchive);if e!=nil{jobErr(w,e);return};jsonOut(w,200,M{"job":j.response(),"estimate":est})
}

// Package management is independent of job history. Never accept arbitrary paths.
func(a *app) packageDownload(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 name:=r.PathValue("name");if !archivePattern.MatchString(name){bad(w,"Invalid backup name");return}
 path:=filepath.Join(a.dir,"backups",name);st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular(){fail(w,404,"NOT_FOUND","Archive unavailable");return}
 f,e:=os.Open(path);if e!=nil{fail(w,404,"NOT_FOUND","Archive unavailable");return};defer f.Close()
 w.Header().Set("Content-Type","application/octet-stream");w.Header().Set("Content-Disposition",fmt.Sprintf("attachment; filename=%q",name));w.Header().Set("Cache-Control","no-store")
 _=http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2*time.Hour));http.ServeContent(w,r,name,st.ModTime(),f)
}
func(a *app) packageDelete(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 name:=r.PathValue("name");if !archivePattern.MatchString(name){bad(w,"Invalid backup name");return}
 // Acquire in the same order as job scheduling; no deletion while a job is active.
 a.jobMu.Lock();defer a.jobMu.Unlock()
 if a.jobID!=""||!a.storageMu.TryLock(){jobErr(w,errJobBusy);return};defer a.storageMu.Unlock()
 path:=filepath.Join(a.dir,"backups",name);st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular(){fail(w,404,"NOT_FOUND","Archive unavailable");return}
 if e=os.Remove(path);e!=nil{internal(w,e);return}
 if _,e=a.db.Exec("UPDATE backup_jobs SET archive='' WHERE archive=?",name);e!=nil{internal(w,e);return}
 jsonOut(w,200,M{"success":true})
}
