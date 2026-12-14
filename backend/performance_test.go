package main

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "image"
 "image/color"
 "image/png"
 "net/http"
 "net/http/httptest"
 "os"
 "testing"
)

func benchApp(b *testing.B)(*app,*user,*http.Cookie){
 b.Helper();a,e:=newApp(b.TempDir());if e!=nil{b.Fatal(e)};b.Cleanup(func(){a.db.Close()})
 if _,e=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('bench','test','admin')");e!=nil{b.Fatal(e)}
 u:=&user{ID:1,Username:"bench",Role:"admin"}
 r:=httptest.NewRecorder();if e=a.createSession(r,httptest.NewRequest("GET","/",nil),u);e!=nil{b.Fatal(e)}
 return a,u,r.Result().Cookies()[0]
}
func seedGallery(b *testing.B,a *app,count int){
 b.Helper();tx,e:=a.db.Begin();if e!=nil{b.Fatal(e)};defer tx.Rollback()
 insert,e:=tx.Prepare("INSERT INTO images(key,user_id,original_name,content_type,size,uploaded_at,source,backend_id) VALUES(?,1,?,'image/png',4096,'2026-01-01T00:00:00.000Z','web','local')");if e!=nil{b.Fatal(e)};defer insert.Close()
 detail,e:=tx.Prepare("INSERT INTO image_details(image_key,sha256,width,height) VALUES(?,?,640,480)");if e!=nil{b.Fatal(e)};defer detail.Close()
 if _,e=tx.Exec("INSERT INTO tags(user_id,name,color,created_at) VALUES(1,'bench','#123456',?)",now());e!=nil{b.Fatal(e)}
 for i:=0;i<count;i++{key:=fmt.Sprintf("images/2026/01/%032x.png",i);if _,e=insert.Exec(key,fmt.Sprintf("photo-%06d.png",i));e!=nil{b.Fatal(e)};if _,e=detail.Exec(key,digest(key));e!=nil{b.Fatal(e)};if i%5==0{if _,e=tx.Exec("INSERT INTO image_tags(image_key,tag_id) VALUES(?,1)",key);e!=nil{b.Fatal(e)}}}
 if e=tx.Commit();e!=nil{b.Fatal(e)}
}
func BenchmarkGallery(b *testing.B){
 for _,size:=range []int{10000,100000}{b.Run(fmt.Sprint(size),func(b *testing.B){
  a,_,cookie:=benchApp(b);seedGallery(b,a,size);h:=a.handler()
  for _,tc:=range []struct{name,path string}{{"first","/api/images?limit=30&page=1"},{"deep",fmt.Sprintf("/api/images?limit=30&page=%d",size/30)},{"search","/api/images/search?q=photo-0000&limit=30"},{"backend","/api/images?backendId=local&limit=30"},{"tag","/api/images?tagIds=1&limit=30"}}{b.Run(tc.name,func(b *testing.B){
   w:=invoke(h,"GET",tc.path,"",cookie);if w.Code!=200{b.Fatal(w.Body.String())};var result struct{Items []M;Total int};if e:=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||len(result.Items)==0||result.Total<=0{b.Fatal("invalid gallery response")}
   b.ReportAllocs();b.ResetTimer();for i:=0;i<b.N;i++{w=invoke(h,"GET",tc.path,"",cookie);if w.Code!=200{b.Fatal(w.Body.String())}}
  })}
 })}
}
func benchPNG(b *testing.B)[]byte{
 b.Helper();img:=image.NewRGBA(image.Rect(0,0,640,480));for y:=0;y<480;y++{for x:=0;x<640;x++{img.SetRGBA(x,y,color.RGBA{uint8(x),uint8(y),uint8(x^y),255})}}
 var buf bytes.Buffer;if e:=png.Encode(&buf,img);e!=nil{b.Fatal(e)};return buf.Bytes()
}
func BenchmarkUpload(b *testing.B){
 raw:=benchPNG(b)
 for _,n:=range []int{1,10}{b.Run(fmt.Sprintf("files-%d",n),func(b *testing.B){
  a,u,_:=benchApp(b);if e:=a.applyConfig(M{"deduplicateImages":false});e!=nil{b.Fatal(e)}
  b.ReportAllocs();b.SetBytes(int64(len(raw)*n));b.ResetTimer()
  for i:=0;i<b.N;i++{for j:=0;j<n;j++{f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{b.Fatal(e)};v,_,e:=a.storeImage(context.Background(),f,u,"web",nil);os.Remove(f.path);if e!=nil{b.Fatal(e)};b.StopTimer();if status,_:=a.deleteOne(u,v.Key);status!=200{b.Fatal("cleanup failed")};b.StartTimer()}}
 })}
}
func BenchmarkImageDelivery(b *testing.B){
 a,u,_:=benchApp(b);raw:=benchPNG(b);f,e:=a.stage(bytes.NewReader(raw),"bench.png");if e!=nil{b.Fatal(e)};v,_,e:=a.storeImage(context.Background(),f,u,"web",nil);if e!=nil{b.Fatal(e)};h:=a.handler()
 for _,path:=range []string{"/"+v.Key,"/thumb/"+v.Key}{b.Run(path[:min(len(path),16)],func(b *testing.B){
  w:=invoke(h,http.MethodGet,path,"",nil);if w.Code!=200{b.Fatal(w.Body.String())}
  b.ReportAllocs();b.SetBytes(int64(w.Body.Len()));b.ResetTimer();b.RunParallel(func(pb *testing.PB){for pb.Next(){if w:=invoke(h,http.MethodGet,path,"",nil);w.Code!=200{b.Error(w.Code)}}})
 })}
}
func BenchmarkWebP(b *testing.B){
 a,_,_:=benchApp(b);if e:=a.applyConfig(M{"compressionMode":"webp"});e!=nil{b.Fatal(e)}
 raw:=benchPNG(b);f,e:=a.stage(bytes.NewReader(raw),"bench.png");if e!=nil{b.Fatal(e)};defer os.Remove(f.path)
 b.ReportAllocs();b.SetBytes(int64(len(raw)));b.ResetTimer();for i:=0;i<b.N;i++{v,e:=a.processUpload(f);if e!=nil{b.Fatal(e)};if v.mime!="image/webp"{b.Fatal("not webp")};if v.path!=f.path{os.Remove(v.path)}}
}
