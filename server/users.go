package main
import (
 "database/sql"
 "net/http"
 "strconv"
 "strings"
)
func(a *app) usersAPI(w http.ResponseWriter,r *http.Request){
 actor:=a.require(w,r,false,false,true);if actor==nil{return}
 if r.Method=="GET"{
  q:=r.URL.Query();size:=boundedInt(q.Get("pageSize"),30,1,100);page:=boundedInt(q.Get("page"),1,1,1000000)
  var total int;if e:=a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&total);e!=nil{internal(w,e);return};pages:=max(1,(total+size-1)/size);page=min(page,pages)
  rows,e:=a.db.Query("SELECT u.id,u.username,u.role,COALESCE(p.disabled,0),COALESCE(p.quota_bytes,0),COALESCE(p.backend_id,''),(SELECT COUNT(*) FROM images WHERE user_id=u.id),(SELECT COALESCE(SUM(size),0) FROM images WHERE user_id=u.id) FROM users u LEFT JOIN user_policies p ON p.user_id=u.id ORDER BY u.id LIMIT ? OFFSET ?",size,(page-1)*size);if e!=nil{internal(w,e);return};defer rows.Close()
  items:=[]M{};for rows.Next(){var u user;var count,bytes,quota int64;var disabled int;var backendID string;if e=rows.Scan(&u.ID,&u.Username,&u.Role,&disabled,&quota,&backendID,&count,&bytes);e!=nil{internal(w,e);return};items=append(items,M{"id":u.ID,"username":u.Username,"role":u.Role,"imageCount":count,"imageBytes":bytes,"disabled":disabled!=0,"quotaBytes":quota,"backendId":backendID})};if e=rows.Err();e!=nil{internal(w,e);return};jsonOut(w,200,M{"items":items,"total":total,"page":page,"pageSize":size,"totalPages":pages});return
 }
 id,_:=strconv.ParseInt(r.PathValue("id"),10,64)
 var b struct{Username string;Password string;Role string;Disabled *bool;QuotaBytes *int64;BackendID *string}
 if r.Method!="DELETE"{if !readJSON(w,r,&b){return}}
 if b.QuotaBytes!=nil&&(*b.QuotaBytes<0||*b.QuotaBytes>1<<50){bad(w,"Invalid quota");return}
 if b.Role!=""&&b.Role!="user"&&b.Role!="admin"{bad(w,"Invalid role");return}
 hash:="";if b.Password!=""{if !validPassword(b.Password){bad(w,"Invalid password");return};if !a.authWork(w){return};defer func(){<-a.authSlots}();var e error;hash,e=passwordHash(b.Password);if e!=nil{internal(w,e);return}}
 a.storageMu.Lock();defer a.storageMu.Unlock()
 if fresh:=a.current(r);fresh==nil||fresh.Role!="admin"{fail(w,403,"FORBIDDEN","Administrator required");return}
 if b.BackendID!=nil&&*b.BackendID!=""{v,e:=a.backend(*b.BackendID);if e!=nil||!v.Enabled{bad(w,"Storage unavailable");return}}
 tx,e:=a.db.Begin();if e!=nil{internal(w,e);return};defer tx.Rollback()
 if r.Method=="POST"{
  b.Username=strings.TrimSpace(b.Username);if !usernamePattern.MatchString(b.Username)||hash==""{bad(w,"Invalid username or password");return};if b.Role==""{b.Role="user"}
  res,e:=tx.Exec("INSERT INTO users(username,password_hash,role) VALUES(?,?,?)",b.Username,hash,b.Role);if e!=nil{fail(w,409,"CONFLICT","Username unavailable");return};id,e=res.LastInsertId();if e!=nil{internal(w,e);return}
  backendID:="";if b.BackendID!=nil{backendID=*b.BackendID};if e=initUserPolicy(tx,id,b.Role,b.QuotaBytes,backendID);e!=nil{internal(w,e);return}
  if b.Disabled!=nil&&*b.Disabled{if _,e=tx.Exec("UPDATE user_policies SET disabled=1 WHERE user_id=?",id);e!=nil{internal(w,e);return}}
 }else{
  if id==actor.ID&&(r.Method=="DELETE"||b.Role!=""||hash!=""||b.Disabled!=nil){bad(w,"Cannot disable, delete, or change own role/password here");return}
  var role string;if e=tx.QueryRow("SELECT role FROM users WHERE id=?",id).Scan(&role);e==sql.ErrNoRows{fail(w,404,"INVALID_REQUEST","User not found");return}else if e!=nil{internal(w,e);return}
  if r.Method=="DELETE"{
   var n int;if e=tx.QueryRow("SELECT COUNT(*) FROM images WHERE user_id=?",id).Scan(&n);e!=nil{internal(w,e);return};if n>0{bad(w,"User still owns images");return}
   for _,q:=range []string{"DELETE FROM activity_logs WHERE user_id=?","DELETE FROM retention_policies WHERE user_id=?","DELETE FROM tags WHERE user_id=?","DELETE FROM users WHERE id=?"}{if _,e=tx.Exec(q,id);e!=nil{internal(w,e);return}}
  }else{
   if _,e=tx.Exec("INSERT OR IGNORE INTO user_policies(user_id) VALUES(?)",id);e!=nil{internal(w,e);return}
   if b.QuotaBytes!=nil{if _,e=tx.Exec("UPDATE user_policies SET quota_bytes=? WHERE user_id=?",*b.QuotaBytes,id);e!=nil{internal(w,e);return}}
   if b.BackendID!=nil{if _,e=tx.Exec("UPDATE user_policies SET backend_id=? WHERE user_id=?",*b.BackendID,id);e!=nil{internal(w,e);return}}
   if b.Disabled!=nil{if _,e=tx.Exec("UPDATE user_policies SET disabled=? WHERE user_id=?",*b.Disabled,id);e!=nil{internal(w,e);return}}
   if b.Username!=""{bad(w,"Username changes are not supported");return}
   if b.Role!=""{if _,e=tx.Exec("UPDATE users SET role=? WHERE id=?",b.Role,id);e!=nil{internal(w,e);return}}
   if hash!=""{if _,e=tx.Exec("UPDATE users SET password_hash=? WHERE id=?",hash,id);e!=nil{internal(w,e);return}}
   if b.Role!=""||hash!=""||b.Disabled!=nil{for _,q:=range []string{"DELETE FROM sessions WHERE user_id=?","DELETE FROM tokens WHERE user_id=?"}{if _,e=tx.Exec(q,id);e!=nil{internal(w,e);return}}}
  }
 }
 if e=tx.Commit();e!=nil{internal(w,e);return};jsonOut(w,200,M{"success":true,"id":id})
}
func(a *app) clearLogs(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,false,false,false);if u==nil{return}
 var res sql.Result;var e error
 if u.Role=="admin"{res,e=a.db.Exec("DELETE FROM activity_logs")}else{res,e=a.db.Exec("DELETE FROM activity_logs WHERE user_id=?",u.ID)}
 if e!=nil{internal(w,e);return};n,_:=res.RowsAffected();jsonOut(w,200,M{"success":true,"deleted":n})
}
