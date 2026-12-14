package main

import (
 "context"
 "strings"
)

// Load metadata in two bounded queries rather than two queries per image.
func(a *app) pageMetadata(ctx context.Context,data []imageRow)(map[string]M,map[string][]M,error){
 details:=map[string]M{};tags:=map[string][]M{}
 if len(data)==0{return details,tags,nil}
 args:=make([]any,len(data));for i,v:=range data{args[i]=v.Key;details[v.Key]=M{}}
 keys:=strings.TrimSuffix(strings.Repeat("?,",len(args)),",")
 rows,e:=a.db.QueryContext(ctx,"SELECT i.key,COALESCE(d.sha256,''),COALESCE(d.display_name,''),COALESCE(d.expires_at,''),COALESCE(d.width,0),COALESCE(d.height,0),COALESCE(t.deleted_at,''),COALESCE(t.purge_at,'') FROM images i LEFT JOIN image_details d ON d.image_key=i.key LEFT JOIN image_trash t ON t.image_key=i.key WHERE i.key IN ("+keys+")",args...);if e!=nil{return nil,nil,e}
 for rows.Next(){var key,hash,name,expires,deleted,purge string;var width,height int;if e=rows.Scan(&key,&hash,&name,&expires,&width,&height,&deleted,&purge);e!=nil{rows.Close();return nil,nil,e};details[key]=M{"sha256":hash,"displayName":name,"expiresAt":nullable(expires),"width":width,"height":height,"deletedAt":nullable(deleted),"purgeAt":nullable(purge)}}
 e=rows.Err();rows.Close();if e!=nil{return nil,nil,e}
 rows,e=a.db.QueryContext(ctx,"SELECT it.image_key,t.id,t.name,t.color,t.created_at FROM image_tags it JOIN tags t ON t.id=it.tag_id WHERE it.image_key IN ("+keys+") ORDER BY it.image_key,t.name",args...);if e!=nil{return nil,nil,e};defer rows.Close()
 for rows.Next(){var key,name,color,at string;var id int64;if e=rows.Scan(&key,&id,&name,&color,&at);e!=nil{return nil,nil,e};tags[key]=append(tags[key],M{"id":id,"name":name,"color":color,"createdAt":at,"imageCount":0})}
 return details,tags,rows.Err()
}
