package main

import (
 "context"
 "log/slog"
 "net/http"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "time"
)
const retentionSQL="INSERT INTO retention_policies(user_id,days,enabled_at) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET days=excluded.days,enabled_at=CASE WHEN retention_policies.days=excluded.days THEN retention_policies.enabled_at ELSE excluded.enabled_at END"
func (a *app) retention(id int64)int{var days int;_ = a.db.QueryRow("SELECT days FROM retention_policies WHERE user_id=?",id).Scan(&days);return days}
func (a *app) setRetention(id int64,days int)error{_,e:=a.db.Exec(retentionSQL,id,days,now());return e}
func (a *app) cleanupExpired(ctx context.Context)int{
 if !a.storageMu.TryLock(){return 0};defer a.storageMu.Unlock()
 // Only images uploaded after a policy was enabled can expire.
 rows,e:=a.db.QueryContext(ctx,"SELECT i.key,i.user_id FROM images i JOIN users u ON u.id=i.user_id WHERE NOT EXISTS(SELECT 1 FROM image_trash WHERE image_key=i.key) AND (EXISTS(SELECT 1 FROM image_details d WHERE d.image_key=i.key AND d.expires_at!='' AND julianday(d.expires_at)<=julianday('now')) OR EXISTS(SELECT 1 FROM retention_policies p WHERE (p.user_id=i.user_id OR (p.user_id=0 AND u.role='admin')) AND p.days>0 AND NOT EXISTS(SELECT 1 FROM image_retention_exempt ex WHERE ex.image_key=i.key AND julianday(ex.restored_at)>=julianday(p.enabled_at)) AND julianday(i.uploaded_at)>=julianday(p.enabled_at) AND julianday('now')-julianday(i.uploaded_at)>=p.days)) ORDER BY i.uploaded_at LIMIT 100")
 if e!=nil{slog.Error("retention query failed","error",e);return 0}
 type candidate struct{key string;owner int64};items:=[]candidate{}
 for rows.Next(){var v candidate;if e=rows.Scan(&v.key,&v.owner);e!=nil{rows.Close();return 0};items=append(items,v)}
 e=rows.Err();rows.Close();if e!=nil{return 0}
 count:=0;for _,v:=range items{if ctx.Err()!=nil{break};if n,_:=a.removeImageLocked(&user{ID:v.owner,Role:"user"},v.key);n==200{count++}}
 return count
}
func serveThumb(w http.ResponseWriter,r *http.Request,path string)bool{
 f,e:=os.Open(path);if e!=nil{return false};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||time.Since(st.ModTime())>7*24*time.Hour{return false}
 w.Header().Set("Content-Type","image/jpeg");imageCache(w);http.ServeContent(w,r,"thumbnail.jpg",st.ModTime(),f);return true
}
func (a *app) saveThumb(path string,data []byte){
 a.thumbMu.Lock();defer a.thumbMu.Unlock()
 f,e:=os.CreateTemp(filepath.Join(a.dir,"thumbnails"),"tmp-");if e!=nil{return};defer os.Remove(f.Name())
 _,e=f.Write(data);ce:=f.Close();if e==nil{e=ce};if e!=nil{return}
 if !a.thumbReady{a.pruneThumbsLocked()}
 old,statErr:=os.Stat(path);if e=os.Rename(f.Name(),path);e!=nil{return}
 if statErr==nil&&old.Mode().IsRegular(){a.thumbBytes-=old.Size()}else{a.thumbCount++};a.thumbBytes+=int64(len(data))
 if !a.thumbReady||a.thumbBytes>512<<20||a.thumbCount>10000{a.pruneThumbsLocked()}
}
func (a *app) pruneThumbsLocked(){
 const maxCache int64=512<<20
 dir:=filepath.Join(a.dir,"thumbnails");entries,e:=os.ReadDir(dir);if e!=nil{return}
 type item struct{name string;size int64;at time.Time};items:=[]item{};var total int64
 for _,x:=range entries{
  if !x.Type().IsRegular()||!strings.HasSuffix(x.Name(),".jpg"){continue};st,e:=x.Info();if e!=nil{continue}
  if time.Since(st.ModTime())>7*24*time.Hour{_ = os.Remove(filepath.Join(dir,x.Name()));continue}
  items=append(items,item{x.Name(),st.Size(),st.ModTime()});total+=st.Size()
 }
 sort.Slice(items,func(i,j int)bool{return items[i].at.Before(items[j].at)})
 count:=len(items);for _,x:=range items{if total<=maxCache&&count<=10000{break};if os.Remove(filepath.Join(dir,x.name))==nil{total-=x.size;count--}}
 a.thumbBytes=total;a.thumbCount=count;a.thumbReady=true
}
func (a *app) maintenance(ctx context.Context){
 tick:=time.NewTicker(5*time.Minute);defer tick.Stop()
 lastCleanup:=time.Time{}
 for{
  if ctx.Err()!=nil{return}
  a.checkStorageHealth(ctx)
  a.scheduledBackup(ctx)
  if time.Since(lastCleanup)>=time.Hour{lastCleanup=time.Now()
  if a.storageMu.TryLock(){_,_,_ = a.retryRemoteDeletes(ctx,10);a.storageMu.Unlock()}
  a.backfillImageHashes(ctx)
  a.purgeExpiredTrash(ctx)
  n:=a.cleanupExpired(ctx);if n>0{slog.Info("expired images removed","count",n)}
  a.thumbMu.Lock();a.pruneThumbsLocked();a.thumbMu.Unlock()
  if days:=a.intSetting("logRetentionDays",30);days>0{_,e:=a.db.Exec("DELETE FROM activity_logs WHERE id IN (SELECT id FROM activity_logs WHERE created_at<? ORDER BY id LIMIT 1000)",time.Now().UTC().AddDate(0,0,-days).Format("2006-01-02T15:04:05.000Z"));if e!=nil{slog.Error("log cleanup failed","error",e)}}
  }
  select{case <-ctx.Done():return;case <-tick.C:}
 }
}
