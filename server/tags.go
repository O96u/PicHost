package main
import (
 "database/sql"
 "fmt"
 "net/http"
 "regexp"
 "strconv"
 "strings"
)
type tagBody struct{ Name *string; Color *string; Key string; Keys []string; TagID int64; TagIDs []int64; SourceIDs []int64; TargetID int64; Action string }
var colorPattern=regexp.MustCompile("^#[0-9a-fA-F]{6}$")
func tagScan(rows *sql.Rows)([]M,error){
 defer rows.Close();items:=[]M{}
 for rows.Next(){var id,count int64;var name,color,at string;if e:=rows.Scan(&id,&name,&color,&at,&count);e!=nil{return nil,e};items=append(items,M{"id":id,"name":name,"color":color,"createdAt":at,"imageCount":count})}
 return items,rows.Err()
}
func (a *app) tagsForImage(key string)([]M,error){
 rows,e:=a.db.Query("SELECT t.id,t.name,t.color,t.created_at,0 FROM image_tags it JOIN tags t ON t.id=it.tag_id WHERE it.image_key=? ORDER BY t.name",key);if e!=nil{return nil,e};return tagScan(rows)
}
func (a *app) getTag(id,owner int64)(M,error){
 rows,e:=a.db.Query("SELECT t.id,t.name,t.color,t.created_at,(SELECT COUNT(*) FROM image_tags WHERE tag_id=t.id) FROM tags t WHERE t.id=? AND t.user_id=?",id,owner);if e!=nil{return nil,e};items,e:=tagScan(rows);if e!=nil{return nil,e};if len(items)==0{return nil,sql.ErrNoRows};return items[0],nil
}
func (a *app) tags(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 if r.Method=="GET"{rows,e:=a.db.Query("SELECT t.id,t.name,t.color,t.created_at,(SELECT COUNT(*) FROM image_tags WHERE tag_id=t.id) FROM tags t WHERE t.user_id=? ORDER BY t.name",u.ID);if e!=nil{internal(w,e);return};items,e:=tagScan(rows);if e!=nil{internal(w,e);return};jsonOut(w,200,M{"items":items});return}
 id,_:=strconv.ParseInt(r.PathValue("id"),10,64)
 if r.Method=="DELETE"{a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,false,false,false);if u==nil{return};res,e:=a.db.Exec("DELETE FROM tags WHERE id=? AND user_id=?",id,u.ID);if e!=nil{internal(w,e);return};if n,_:=res.RowsAffected();n!=1{fail(w,404,"INVALID_REQUEST","Tag not found");return};jsonOut(w,200,M{"success":true});return}
 var b tagBody;if !readJSON(w,r,&b){return}
 a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,false,false,false);if u==nil{return}
 name,color:="","#64748b"
 if r.Method=="PATCH"{t,e:=a.getTag(id,u.ID);if e!=nil{fail(w,404,"INVALID_REQUEST","Tag not found");return};name=t["name"].(string);color=t["color"].(string)}
 if b.Name!=nil{name=strings.TrimSpace(*b.Name)}
 if b.Color!=nil&&*b.Color!=""{color=*b.Color}
 if name==""||len([]rune(name))>64||!colorPattern.MatchString(color){bad(w,"Invalid tag name or color");return}
 if r.Method=="POST"{res,e:=a.db.Exec("INSERT INTO tags(user_id,name,color,created_at) VALUES(?,?,?,?)",u.ID,name,color,now());if e!=nil{fail(w,409,"CONFLICT","Tag unavailable");return};id,e=res.LastInsertId();if e!=nil{internal(w,e);return}}else{if _,e:=a.db.Exec("UPDATE tags SET name=?,color=? WHERE id=? AND user_id=?",name,color,id,u.ID);e!=nil{fail(w,409,"CONFLICT","Tag unavailable");return}}
 t,e:=a.getTag(id,u.ID);if e!=nil{internal(w,e);return};jsonOut(w,200,M{"tag":t})
}
func (a *app) merge(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return};var b tagBody;if !readJSON(w,r,&b){return}
 if b.TargetID<=0||len(b.SourceIDs)==0||len(b.SourceIDs)>100{bad(w,"Invalid merge");return}
 a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,false,false,false);if u==nil{return}
 tx,e:=a.db.Begin();if e!=nil{internal(w,e);return};defer tx.Rollback()
 var owner int64
 if e=tx.QueryRow("SELECT user_id FROM tags WHERE id=?",b.TargetID).Scan(&owner);e!=nil||owner!=u.ID{bad(w,"Target tag unavailable");return}
 for _,id:=range b.SourceIDs{if id==b.TargetID{continue};if e=tx.QueryRow("SELECT user_id FROM tags WHERE id=?",id).Scan(&owner);e!=nil||owner!=u.ID{bad(w,"Source tag unavailable");return}
  if _,e=tx.Exec("INSERT OR IGNORE INTO image_tags(image_key,tag_id) SELECT image_key,? FROM image_tags WHERE tag_id=?",b.TargetID,id);e!=nil{internal(w,e);return}
  if _,e=tx.Exec("DELETE FROM tags WHERE id=? AND user_id=?",id,u.ID);e!=nil{internal(w,e);return}
 }
 if e=tx.Commit();e!=nil{internal(w,e);return};t,e:=a.getTag(b.TargetID,u.ID);if e!=nil{internal(w,e);return};jsonOut(w,200,M{"tag":t})
}
func (a *app) imageTags(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 var b tagBody
 if r.Method=="DELETE"&&r.URL.Query().Get("key")!=""{b.Key=r.URL.Query().Get("key");b.TagID,_=strconv.ParseInt(r.URL.Query().Get("tagId"),10,64)}else if !readJSON(w,r,&b){return}
 batch:=r.URL.Path=="/api/images/batch-tags";keys:=b.Keys;if !batch{keys=[]string{b.Key}}
 ids:=b.TagIDs;if r.Method=="DELETE"{ids=[]int64{b.TagID}}
 if len(keys)==0||len(keys)>100||len(ids)>100||len(ids)==0&&r.Method!="PATCH"{bad(w,"Invalid batch");return}
 a.storageMu.Lock();defer a.storageMu.Unlock();u=a.require(w,r,false,false,false);if u==nil{return}
 tx,e:=a.db.Begin();if e!=nil{internal(w,e);return};defer tx.Rollback()
 for _,id:=range ids{var owner int64;if e=tx.QueryRow("SELECT user_id FROM tags WHERE id=?",id).Scan(&owner);e!=nil||owner!=u.ID{fail(w,403,"FORBIDDEN","Tag unavailable");return}}
 for _,key:=range keys{
  if !imageKey.MatchString(key){bad(w,"Invalid image key");return}
  var owner int64;if e=tx.QueryRow("SELECT user_id FROM images WHERE key=?",key).Scan(&owner);e!=nil||owner!=u.ID&&u.Role!="admin"{fail(w,403,"FORBIDDEN","Image unavailable");return}
  if r.Method=="PATCH"{if _,e=tx.Exec("DELETE FROM image_tags WHERE image_key=? AND tag_id IN (SELECT id FROM tags WHERE user_id=?)",key,u.ID);e!=nil{internal(w,e);return}}
  for _,id:=range ids{stmt:="INSERT OR IGNORE INTO image_tags(image_key,tag_id) VALUES(?,?)";if r.Method=="DELETE"||b.Action=="remove"{stmt="DELETE FROM image_tags WHERE image_key=? AND tag_id=?"}
   if _,e=tx.Exec(stmt,key,id);e!=nil{internal(w,fmt.Errorf("tag change: %w",e));return}
  }
 }
 if e=tx.Commit();e!=nil{internal(w,e);return}
 if batch{jsonOut(w,200,M{"success":true,"updated":len(keys)});return}
 items,e:=a.tagsForImage(b.Key);if e!=nil{internal(w,e);return};jsonOut(w,200,M{"tags":items})
}
