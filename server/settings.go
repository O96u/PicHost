package main
import (
 "strconv"
 "net/http"
 "strings"
 "time"
)
func (a *app) userSettings(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 if r.Method=="PATCH"{var b struct{AutoDeleteDays *int};if !readJSON(w,r,&b){return};if b.AutoDeleteDays==nil||*b.AutoDeleteDays<0||*b.AutoDeleteDays>3650{bad(w,"Invalid retention days");return};a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,false,false,false);if u==nil{return};e:=a.setRetention(u.ID,*b.AutoDeleteDays);if e!=nil{internal(w,e);return}}
 jsonOut(w,200,M{"autoDeleteDays":a.retention(u.ID)})
}
func (a *app) settings(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,true);if u==nil{return}
 if r.Method=="PATCH"{var b M;if !readJSON(w,r,&b){return};if e:=a.applyConfigChecked(b,func()bool{return a.require(w,r,false,false,true)!=nil});e!=nil{if e!=errConfigAuthorization{bad(w,e.Error())};return}}
 result:=M{"allowRegistration":a.setting("allow_registration","false")=="true","appVersion":version,"apiUploadToken":"","tokenSource":"none","envTokenOverride":false,"webpQuality":80,"webpQualitySource":"default","allowedRefererHosts":"","refererSource":"default","refererEnvFallback":"","siteBaseUrl":"","imageBaseUrl":"","siteBaseUrlConfigured":"","imageBaseUrlConfigured":"","siteBaseUrlSource":"default","imageBaseUrlSource":"default","effectiveSiteBaseUrl":a.origin(r),"effectiveImageBaseUrl":a.origin(r),"domainSeparation":false,"hideFolderInUrl":false,"storageUseDatePath":true,"autoDeleteDays":a.retention(0),"loginVerificationMethod":"slider","turnstileSiteKey":"","turnstileSecretKey":"","capApiEndpoint":"","capSecret":"","uploadMaxFileSizeMb":10,"allowedMimeTypes":[]string{"image/jpeg","image/png","image/gif","image/webp"},"preserveOriginalUpload":true,"uploadRateIpMax":60,"uploadRateTokenMax":120,"uploadRateWindowMinutes":15,"loginRateMax":10,"loginRateWindowMinutes":15,"env":M{"webpQuality":80,"refererConfigured":false,"siteBaseUrl":a.origin(r),"imageBaseUrl":a.origin(r),"hideFolderInUrl":false,"appVersion":version}}
 a.fillConfig(r,result);jsonOut(w,200,result)
}
func (a *app) stats(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 where,args,e:=imageFilter(r,u);if e!=nil{bad(w,e.Error());return}
 var n,bytes,web,api int64
 if e=a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(size),0),COALESCE(SUM(source='web'),0),COALESCE(SUM(source='api'),0) FROM images i WHERE "+where,args...).Scan(&n,&bytes,&web,&api);e!=nil{internal(w,e);return}
 loc:=a.siteLocation();t:=time.Now().In(loc);day:=time.Date(t.Year(),t.Month(),t.Day(),0,0,0,0,loc);month:=time.Date(t.Year(),t.Month(),1,0,0,0,0,loc)
 periods:=map[string][2]time.Time{"uploadToday":{day,day.AddDate(0,0,1)},"uploadYesterday":{day.AddDate(0,0,-1),day},"uploadMonth":{month,month.AddDate(0,1,0)},"uploadLastMonth":{month.AddDate(0,-1,0),month}}
 counts:=map[string]int64{}
 for k,period:=range periods{var count int64;params:=append(append([]any{},args...),utcDateTime(period[0]),utcDateTime(period[1]));if e=a.db.QueryRow("SELECT COUNT(*) FROM images i WHERE "+where+" AND julianday(uploaded_at)>=julianday(?) AND julianday(uploaded_at)<julianday(?)",params...).Scan(&count);e!=nil{internal(w,e);return};counts[k]=count}
 var deletedToday,deletedMonth,deletedTotal int64
 filter:="action='delete'";logArgs:=[]any{};if u.Role!="admin"{filter+=" AND user_id=?";logArgs=append(logArgs,u.ID)}
 if e=a.db.QueryRow("SELECT COALESCE(SUM(julianday(created_at)>=julianday(?) AND julianday(created_at)<julianday(?)),0),COALESCE(SUM(julianday(created_at)>=julianday(?) AND julianday(created_at)<julianday(?)),0),COUNT(*) FROM activity_logs WHERE "+filter,append([]any{utcDateTime(day),utcDateTime(day.AddDate(0,0,1)),utcDateTime(month),utcDateTime(month.AddDate(0,1,0))},logArgs...)...).Scan(&deletedToday,&deletedMonth,&deletedTotal);e!=nil{internal(w,e);return}
 m:=M{"trashSupported":true,"trashEnabled":a.setting("trashEnabled","true")=="true","trashRetentionDays":a.intSetting("trashRetentionDays",7),"storedCount":n,"uploadTotal":n,"uploadBytesTotal":bytes,"deleteToday":deletedToday,"deleteMonth":deletedMonth,"deleteTotal":deletedTotal,"bySource":M{"web":web,"api":api},"byFolder":[]M{{"folder":"images","count":n,"bytes":bytes}},"byFolderUploads":[]M{{"folder":"images","count":n}},"storageUsage":M{"usedBytes":bytes,"totalBytes":nil,"percent":nil}}
 for k,v:=range counts{m[k]=v};if u.Role=="admin"{var users int;if e=a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&users);e!=nil{internal(w,e);return};m["userCount"]=users}
 jsonOut(w,200,m)
}
func (a *app) logs(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 conds:=[]string{"1=1"};args:=[]any{}
 if u.Role!="admin"{conds=append(conds,"l.user_id=?");args=append(args,u.ID)}
 q:=r.URL.Query();if u.Role=="admin"{if v:=q.Get("userId");v!=""&&v!="all"{id,e:=strconv.ParseInt(v,10,64);if e!=nil||id<=0{bad(w,"Invalid user ID");return};conds=append(conds,"l.user_id=?");args=append(args,id)}};if v:=q.Get("action");v!=""&&v!="all"{conds=append(conds,"l.action=?");args=append(args,v)}
 if v:=q.Get("source");v!=""&&v!="all"{conds=append(conds,"l.source=?");args=append(args,v)}
 if v:=q.Get("q");v!=""{conds=append(conds,"(instr(l.original_name,?)>0 OR instr(l.key,?)>0)");args=append(args,v,v)}
 loc:=a.siteLocation()
 for _,field:=range []string{"from","to"}{if v:=q.Get(field);v!=""{day,e:=time.ParseInLocation("2006-01-02",v,loc);if e!=nil{bad(w,"Invalid date range");return};if field=="from"{conds=append(conds,"julianday(l.created_at)>=julianday(?)")}else{day=day.AddDate(0,0,1);conds=append(conds,"julianday(l.created_at)<julianday(?)")};args=append(args,utcDateTime(day))}}
 where:=strings.Join(conds," AND ");var total int;if e:=a.db.QueryRow("SELECT COUNT(*) FROM activity_logs l WHERE "+where,args...).Scan(&total);e!=nil{internal(w,e);return}
 limit:=boundedInt(q.Get("limit"),30,1,100);page:=boundedInt(q.Get("page"),1,1,1000000);pages:=(total+limit-1)/limit;if pages==0{pages=1};if page>pages{page=pages}
 rows,e:=a.db.Query("SELECT l.id,l.user_id,l.action,l.key,l.original_name,l.size,l.content_type,l.source,l.created_at,u.username FROM activity_logs l JOIN users u ON u.id=l.user_id WHERE "+where+" ORDER BY l.id DESC LIMIT ? OFFSET ?",append(args,limit,(page-1)*limit)...);if e!=nil{internal(w,e);return};defer rows.Close()
 items:=[]M{};for rows.Next(){var id,owner,size int64;var action,key,name,mime,source,at,username string;if e=rows.Scan(&id,&owner,&action,&key,&name,&size,&mime,&source,&at,&username);e!=nil{internal(w,e);return};items=append(items,M{"id":id,"userId":owner,"action":action,"key":key,"originalName":name,"size":size,"contentType":mime,"source":source,"createdAt":at,"username":username,"status":"success","storage":localStorage()})}
 if e=rows.Err();e!=nil{internal(w,e);return}
 rows.Close();users:=[]M{};if u.Role=="admin"{ur,e:=a.db.Query("SELECT id,username FROM users ORDER BY username LIMIT 10000");if e!=nil{internal(w,e);return};for ur.Next(){var id int64;var name string;if e=ur.Scan(&id,&name);e!=nil{ur.Close();internal(w,e);return};users=append(users,M{"id":id,"username":name})};e=ur.Err();ur.Close();if e!=nil{internal(w,e);return}}
 jsonOut(w,200,M{"items":items,"total":total,"page":page,"pageSize":limit,"totalPages":pages,"summary":M{"total":total},"users":users})
}
