package main
import (
 "database/sql"
 "errors"
 "fmt"
 "net/http"
 "strconv"
)
var errQuota=errors.New("Quota exceeded")
var errStorageDenied=errors.New("Storage not authorized")
func initUserPolicy(tx *sql.Tx,id int64,role string,quota *int64,backendID string)error{
 var q int64
 if quota!=nil{q=*quota}else if role!="admin"{var s string;if e:=tx.QueryRow("SELECT value FROM settings WHERE key='defaultUserQuotaMiB'").Scan(&s);e==nil{n,e:=strconv.ParseInt(s,10,64);if e!=nil||n<0||n>1048576{return errors.New("Invalid default quota")};q=n<<20}else if e!=sql.ErrNoRows{return e}}
 _,e:=tx.Exec("INSERT INTO user_policies(user_id,quota_bytes,backend_id) VALUES(?,?,?)",id,q,backendID);return e
}
type userPolicy struct{Disabled bool;Quota,Used int64;Backend string;Role string}
func(a *app) policy(id int64)(userPolicy,error){
 var p userPolicy
 e:=a.db.QueryRow("SELECT COALESCE(p.disabled,0),COALESCE(p.quota_bytes,0),COALESCE(p.backend_id,''),u.role,(SELECT COALESCE(SUM(size),0) FROM images WHERE user_id=u.id) FROM users u LEFT JOIN user_policies p ON p.user_id=u.id WHERE u.id=?",id).Scan(&p.Disabled,&p.Quota,&p.Backend,&p.Role,&p.Used);return p,e
}
func(a *app) checkUserQuota(id,delta int64)error{
 p,e:=a.policy(id);if e!=nil{return e};if p.Disabled{return errStorageDenied}
 if delta>0&&p.Quota>0&&(p.Used>p.Quota||delta>p.Quota-p.Used){return fmt.Errorf("%w: user capacity exceeded",errQuota)};return nil
}
func(a *app) uploadBackend(u *user,requested string)(backend,error){
 p,e:=a.policy(u.ID);if e!=nil||p.Disabled{return backend{},errStorageDenied}
 def:=a.setting("default_backend","local");allowed:=def;if p.Backend!=""{allowed=p.Backend}
 if requested==""{requested=allowed}
 // One optional bound backend per user; unbound users use the default. Admin sessions may choose enabled backends.
 if requested!=allowed&&(u.Role!="admin"||p.Role!="admin"||p.Backend!=""){return backend{},errStorageDenied}
 b,e:=a.backend(requested);if e!=nil||!b.Enabled{return backend{},errStorageDenied};return b,nil
}
func(a *app) quotaAPI(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return};p,e:=a.policy(u.ID);if e!=nil{internal(w,e);return}
 var free any;if p.Quota>0{free=max(int64(0),p.Quota-p.Used)}
 jsonOut(w,200,M{"quotaBytes":p.Quota,"usedBytes":p.Used,"freeBytes":free,"backendId":p.Backend})
}
func(a *app) revokeToken(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return};a.storageMu.Lock();defer a.storageMu.Unlock()
 if a.current(r)==nil{fail(w,401,"UNAUTHORIZED","Session revoked");return}
 if _,e:=a.db.Exec("DELETE FROM tokens WHERE user_id=?",u.ID);e!=nil{internal(w,e);return};jsonOut(w,200,M{"success":true})
}
func(a *app) changeTokenScope(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return};var b struct{Scope string};if !readJSON(w,r,&b){return}
 if b.Scope!="upload"&&b.Scope!="manage"{bad(w,"Invalid token scope");return}
 a.storageMu.Lock();defer a.storageMu.Unlock();if a.current(r)==nil{fail(w,401,"UNAUTHORIZED","Session revoked");return}
 res,e:=a.db.Exec("UPDATE tokens SET scope=? WHERE user_id=?",b.Scope,u.ID);if e!=nil{internal(w,e);return};if n,_:=res.RowsAffected();n!=1{fail(w,404,"INVALID_REQUEST","Token not configured");return};jsonOut(w,200,M{"success":true,"tokenScope":b.Scope})
}
