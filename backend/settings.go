package main
import (
 "net/http"
 "strconv"
 "strings"
 "time"
)
func (a *app) userSettings(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 if r.Method=="PATCH"{var b struct{AutoDeleteDays *int};if !readJSON(w,r,&b){return};if b.AutoDeleteDays==nil||*b.AutoDeleteDays<0||*b.AutoDeleteDays>3650{bad(w,"Invalid retention days");return};a.storageMu.Lock();e:=a.setRetention(u.ID,*b.AutoDeleteDays);a.storageMu.Unlock();if e!=nil{internal(w,e);return}}
 jsonOut(w,200,M{"autoDeleteDays":a.retention(u.ID)})
}
func (a *app) settings(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,true);if u==nil{return}
 if r.Method=="PATCH"{
  var b map[string]any;if !readJSON(w,r,&b){return}
  for k,v:=range b{switch k{case "allowRegistration":if _,ok:=v.(bool);!ok{bad(w,"Invalid registration setting");return};case "autoDeleteDays":n,ok:=v.(float64);if !ok||n<0||n>3650||n!=float64(int(n)){bad(w,"Invalid retention days");return};default:fail(w,501,"NOT_IMPLEMENTED","Unsupported settings field: "+k);return}}
  a.storageMu.Lock();defer a.storageMu.Unlock()
  tx,e:=a.db.Begin();if e!=nil{internal(w,e);return};defer tx.Rollback()
  if v,ok:=b["allowRegistration"].(bool);ok{if _,e=tx.Exec("INSERT INTO settings(key,value) VALUES('allow_registration',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",strconv.FormatBool(v));e!=nil{internal(w,e);return}}
  if n,ok:=b["autoDeleteDays"].(float64);ok{if _,e=tx.Exec(retentionSQL,0,int(n),now());e!=nil{internal(w,e);return}}
  if e=tx.Commit();e!=nil{internal(w,e);return}
 }
 jsonOut(w,200,M{"allowRegistration":a.setting("allow_registration","false")=="true","appVersion":version,"apiUploadToken":"","tokenSource":"none","envTokenOverride":false,"webpQuality":80,"webpQualitySource":"default","allowedRefererHosts":"","refererSource":"default","refererEnvFallback":"","siteBaseUrl":"","imageBaseUrl":"","siteBaseUrlConfigured":"","imageBaseUrlConfigured":"","siteBaseUrlSource":"default","imageBaseUrlSource":"default","effectiveSiteBaseUrl":a.origin(r),"effectiveImageBaseUrl":a.origin(r),"domainSeparation":false,"hideFolderInUrl":false,"storageUseDatePath":true,"autoDeleteDays":a.retention(0),"loginVerificationMethod":"slider","turnstileSiteKey":"","turnstileSecretKey":"","capApiEndpoint":"","capSecret":"","uploadMaxFileSizeMb":10,"allowedMimeTypes":[]string{"image/jpeg","image/png","image/gif","image/webp"},"preserveOriginalUpload":true,"uploadRateIpMax":60,"uploadRateTokenMax":120,"uploadRateWindowMinutes":15,"loginRateMax":10,"loginRateWindowMinutes":15,"env":M{"webpQuality":80,"refererConfigured":false,"siteBaseUrl":a.origin(r),"imageBaseUrl":a.origin(r),"hideFolderInUrl":false,"appVersion":version}})
}
func (a *app) stats(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 where,args,e:=imageFilter(r,u);if e!=nil{bad(w,e.Error());return}
 var n,bytes,web,api int64
 if e=a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(size),0),COALESCE(SUM(source='web'),0),COALESCE(SUM(source='api'),0) FROM images i WHERE "+where,args...).Scan(&n,&bytes,&web,&api);e!=nil{internal(w,e);return}
 t:=time.Now().UTC();today:=t.Format("2006-01-02");yesterday:=t.AddDate(0,0,-1).Format("2006-01-02");month:=t.Format("2006-01");lastMonth:=t.AddDate(0,-1,0).Format("2006-01")
 counts:=map[string]int64{}
 for k,v:=range map[string]string{"uploadToday":today,"uploadYesterday":yesterday,"uploadMonth":month,"uploadLastMonth":lastMonth}{var count int64;params:=append(append([]any{},args...),v+"%");if e=a.db.QueryRow("SELECT COUNT(*) FROM images i WHERE "+where+" AND uploaded_at LIKE ?",params...).Scan(&count);e!=nil{internal(w,e);return};counts[k]=count}
 m:=M{"storedCount":n,"uploadTotal":n,"uploadBytesTotal":bytes,"deleteToday":0,"deleteMonth":0,"deleteTotal":0,"bySource":M{"web":web,"api":api},"byFolder":[]M{{"folder":"images","count":n,"bytes":bytes}},"byFolderUploads":[]M{{"folder":"images","count":n}},"storageUsage":M{"usedBytes":bytes,"totalBytes":nil,"percent":nil}}
 for k,v:=range counts{m[k]=v};if u.Role=="admin"{var users int;if e=a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&users);e!=nil{internal(w,e);return};m["userCount"]=users}
 jsonOut(w,200,m)
}
func (a *app) logs(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 conds:=[]string{"1=1"};args:=[]any{}
 if u.Role!="admin"{conds=append(conds,"l.user_id=?");args=append(args,u.ID)}
 q:=r.URL.Query();if v:=q.Get("action");v!=""&&v!="all"{conds=append(conds,"l.action=?");args=append(args,v)}
 if v:=q.Get("source");v!=""&&v!="all"{conds=append(conds,"l.source=?");args=append(args,v)}
 if v:=q.Get("q");v!=""{conds=append(conds,"(instr(l.original_name,?)>0 OR instr(l.key,?)>0)");args=append(args,v,v)}
 where:=strings.Join(conds," AND ");var total int;if e:=a.db.QueryRow("SELECT COUNT(*) FROM activity_logs l WHERE "+where,args...).Scan(&total);e!=nil{internal(w,e);return}
 limit:=boundedInt(q.Get("limit"),30,1,100);page:=boundedInt(q.Get("page"),1,1,1000000);pages:=(total+limit-1)/limit;if pages==0{pages=1};if page>pages{page=pages}
 rows,e:=a.db.Query("SELECT l.id,l.user_id,l.action,l.key,l.original_name,l.size,l.content_type,l.source,l.created_at,u.username FROM activity_logs l JOIN users u ON u.id=l.user_id WHERE "+where+" ORDER BY l.id DESC LIMIT ? OFFSET ?",append(args,limit,(page-1)*limit)...);if e!=nil{internal(w,e);return};defer rows.Close()
 items:=[]M{};for rows.Next(){var id,owner,size int64;var action,key,name,mime,source,at,username string;if e=rows.Scan(&id,&owner,&action,&key,&name,&size,&mime,&source,&at,&username);e!=nil{internal(w,e);return};items=append(items,M{"id":id,"userId":owner,"action":action,"key":key,"originalName":name,"size":size,"contentType":mime,"source":source,"createdAt":at,"username":username,"status":"success","storage":localStorage()})}
 if e=rows.Err();e!=nil{internal(w,e);return}
 jsonOut(w,200,M{"items":items,"total":total,"page":page,"pageSize":limit,"totalPages":pages,"summary":M{"total":total},"users":[]M{}})
}
