package main

import (
 "bytes"
 "context"
 "image"
 "image/color"
 "image/draw"
 "image/jpeg"
 "io"
 "net/http"
 "os"
 "time"

 xdraw "golang.org/x/image/draw"
)

// Session-only preview: never expose a trash object via a public image URL or
// redirect a browser to an external storage provider.
func(a *app) trashPreview(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","private, no-store")
 w.Header().Set("CDN-Cache-Control","no-store")
 w.Header().Set("Cloudflare-CDN-Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Content-Security-Policy","default-src 'none'; sandbox")
 w.Header().Set("Cross-Origin-Resource-Policy","same-origin")
 u:=a.require(w,r,false,false,false);if u==nil{return}
 key:=r.URL.Query().Get("key");if !imageKey.MatchString(key){http.NotFound(w,r);return}
 var owner int64;var id,ref,mime string
 if e:=a.db.QueryRowContext(r.Context(),"SELECT i.user_id,i.backend_id,COALESCE(o.ref,''),i.content_type FROM images i JOIN image_trash t ON t.image_key=i.key LEFT JOIN remote_objects o ON o.image_key=i.key WHERE i.key=?",key).Scan(&owner,&id,&ref,&mime);e!=nil||u.Role!="admin"&&owner!=u.ID{http.NotFound(w,r);return}
 select{case a.uploadSlots<-struct{}{}:defer func(){<-a.uploadSlots}();default:fail(w,429,"RATE_LIMIT","Image processor busy");return}
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
 var in io.ReadCloser;var e error
 if id=="local"{in,e=os.Open(a.imagePath(key))}else{b,err:=a.backend(id);if err!=nil{fail(w,503,"UNAVAILABLE","Storage unavailable");return};in,e=b.open(ctx,key,ref)}
 if e!=nil{fail(w,502,"UNAVAILABLE","Image unavailable");return};defer in.Close()
 data,e:=io.ReadAll(io.LimitReader(in,maxFile+1));if e!=nil||int64(len(data))>maxFile{fail(w,502,"UNAVAILABLE","Image unavailable");return}
 // SVG is never served inline from the authenticated management origin.
 if mime=="image/svg+xml"{fail(w,415,"INVALID_REQUEST","SVG preview unavailable");return}
 if r.URL.Query().Get("size")=="thumb"{
  img,e:=decodeRaster(data,mime);if e!=nil{bad(w,"Invalid image");return}
  width,height:=img.Bounds().Dx(),img.Bounds().Dy()
  if width>320||height>320{if width>=height{height=max(1,height*320/width);width=320}else{width=max(1,width*320/height);height=320}}
  dst:=image.NewRGBA(image.Rect(0,0,width,height));draw.Draw(dst,dst.Bounds(),&image.Uniform{C:color.White},image.Point{},draw.Src);xdraw.CatmullRom.Scale(dst,dst.Bounds(),img,img.Bounds(),draw.Over,nil)
  var out bytes.Buffer;if e=jpeg.Encode(&out,dst,&jpeg.Options{Quality:80});e!=nil{internal(w,e);return};data=out.Bytes();mime="image/jpeg"
 }
 w.Header().Set("Content-Type",mime)
 http.ServeContent(w,r,"preview",time.Time{},bytes.NewReader(data))
}
