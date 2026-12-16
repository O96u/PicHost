package main

import (
 "database/sql"
 "encoding/json"
 "net/http"
)

func(a *app) remoteDeleteList(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 page:=boundedInt(r.URL.Query().Get("page"),1,1,1000000)
 var total int
 if e:=a.db.QueryRow("SELECT COUNT(*) FROM pending_remote_deletes").Scan(&total);e!=nil{internal(w,e);return}
 rows,e:=a.db.Query("SELECT p.key,p.backend_id,COALESCE(b.name,p.backend_id),COALESCE(b.type,''),p.ref,COALESCE(s.attempts,0),COALESCE(s.next_at,0),COALESCE(s.blocked,0),COALESCE(s.reason,'') FROM pending_remote_deletes p LEFT JOIN remote_delete_status s ON s.key=p.key LEFT JOIN storage_backends b ON b.id=p.backend_id ORDER BY p.rowid DESC LIMIT 20 OFFSET ?",(page-1)*20)
 if e!=nil{internal(w,e);return};defer rows.Close()
 items:=[]M{}
 for rows.Next(){
  var key,id,name,kind,ref,reason string;var attempts int;var next int64;var blocked bool
  if e=rows.Scan(&key,&id,&name,&kind,&ref,&attempts,&next,&blocked,&reason);e!=nil{internal(w,e);return}
  item:=M{"key":key,"backendId":id,"backendName":name,"type":kind,"attempts":attempts,"nextAt":next,"blocked":blocked,"reason":reason}
  if kind=="telegram"{var v telegramRef;if json.Unmarshal([]byte(ref),&v)==nil&&v.MessageID>0{item["messageId"]=v.MessageID}}
  items=append(items,item)
 }
 if e=rows.Err();e!=nil{internal(w,e);return}
 jsonOut(w,200,M{"items":items,"total":total,"page":page,"pageSize":20})
}

func(a *app) remoteDeleteAction(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 var body struct{Key string;Action string;Confirm bool}
 if !readJSON(w,r,&body){return}
 if !imageKey.MatchString(body.Key)||(body.Action!="retry"&&body.Action!="acknowledge")||!body.Confirm{bad(w,"Valid task and explicit confirmation required");return}
 a.storageMu.Lock();defer a.storageMu.Unlock()
 if a.require(w,r,false,false,true)==nil{return}
 var id,ref string
 if e:=a.db.QueryRow("SELECT backend_id,ref FROM pending_remote_deletes WHERE key=?",body.Key).Scan(&id,&ref);e==sql.ErrNoRows{fail(w,404,"NOT_FOUND","Cleanup task not found");return}else if e!=nil{internal(w,e);return}
 if body.Action=="acknowledge"{
  if _,e:=a.db.Exec("DELETE FROM pending_remote_deletes WHERE key=? AND backend_id=?",body.Key,id);e!=nil{internal(w,e);return}
  jsonOut(w,200,M{"success":true,"acknowledged":true});return
 }
 var current string
 e:=a.db.QueryRow("SELECT backend_id FROM images WHERE key=?",body.Key).Scan(&current)
 if e!=nil&&e!=sql.ErrNoRows{internal(w,e);return}
 b,e:=a.backend(id);if e!=nil||b.Type=="local"{bad(w,"Storage unavailable");return}
 if current!=""{
  active,e:=a.backend(current)
  if e!=nil||current==id||sameStorageLocation(b,active){fail(w,409,"CONFLICT","Cleanup would affect an active image");return}
 }
 done:=a.finishRemoteDelete(r.Context(),b,body.Key,ref)
 jsonOut(w,200,M{"success":done,"pending":!done})
}
