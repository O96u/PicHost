package main

import (
 "bytes"
 "encoding/json"
 "image/color"
 "mime/multipart"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestCDNHTTPAuthorizationAndDelivery(t *testing.T){
 t.Setenv("SETUP_TOKEN","");t.Setenv("SITE_BASE_URL","");t.Setenv("IMAGE_BASE_URL","")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);admin:=w.Result().Cookies()[0]
 requireCode(t,invoke(h,"POST","/api/admin/users",`{"username":"ordinary","password":"test-password","role":"user"}`,admin),200)
 var id int64;if e=a.db.QueryRow("SELECT id FROM users WHERE username='ordinary'").Scan(&id);e!=nil{t.Fatal(e)}
 session:=httptest.NewRecorder();if e=a.createSession(session,httptest.NewRequest("GET","/",nil),&user{ID:id,Username:"ordinary",Role:"user"});e!=nil{t.Fatal(e)};ordinary:=session.Result().Cookies()[0]
 routes:=[]cdnRoute{{Name:"A",Origin:"https://cdn.example",Enabled:true},{Name:"Off",Origin:"https://off.example",Enabled:false}}
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true,"cdnRoutes":routes,"allowedRefererHosts":"blog.example"});e!=nil{t.Fatal(e)}
 req:=func(method,host,path,body string,c *http.Cookie,referer string)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,"https://"+host+path,strings.NewReader(body));r.Header.Set("Content-Type","application/json");if c!=nil{r.AddCookie(c)};if referer!=""{r.Header.Set("Referer",referer)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 for _,method:=range []string{"GET","HEAD","PATCH"}{requireCode(t,req(method,"admin.example","/api/admin/cdn-purge","{}",ordinary,""),403);requireCode(t,req(method,"cdn.example","/api/admin/cdn-purge","{}",admin,""),404)}
 requireCode(t,req("POST","admin.example","/api/admin/cdn-check",`{"origin":"https://cdn.example"}`,ordinary,""),403)
 requireCode(t,req("POST","admin.example","/api/admin/cdn-check",`{"origin":"https://127.0.0.1"}`,admin,""),400)
 w=req("PATCH","admin.example","/api/admin/cdn-purge",`{"origin":"https://cdn.example","provider":"cloudflare","zoneId":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","secret":"never-return-this-secret"}`,admin,"")
 requireCode(t,w,200);if strings.Contains(w.Body.String(),"never-return-this-secret"){t.Fatal("secret leaked on write")}
 raw:=a.setting("cdnPurgeConfig","");if !strings.HasPrefix(raw,"enc:v1:")||strings.Contains(raw,"never-return-this-secret"){t.Fatal("secret not encrypted")}
 for _,path:=range []string{"/api/admin/cdn-purge","/api/settings","/api/image-cdn-routes"}{w=req("GET","admin.example",path,"",admin,"");requireCode(t,w,200);if strings.Contains(w.Body.String(),"never-return-this-secret")||strings.Contains(w.Body.String(),"enc:v1:"){t.Fatal("secret leaked on read")}}
 w=req("GET","admin.example","/api/image-cdn-routes","",ordinary,"");requireCode(t,w,200);if strings.Contains(w.Body.String(),"off.example")||strings.Contains(w.Body.String(),"secret")||!strings.Contains(w.Body.String(),"cdn.example"){t.Fatal("route list scope")}
 original:=fixturePNG(t,color.RGBA{R:70,G:90,B:100,A:255})
 var buf bytes.Buffer;mw:=multipart.NewWriter(&buf);part,e:=mw.CreateFormFile("file","cdn.png");if e!=nil{t.Fatal(e)};if _,e=part.Write(original);e!=nil{t.Fatal(e)};if e=mw.Close();e!=nil{t.Fatal(e)}
 r:=httptest.NewRequest("POST","https://admin.example/api/images/upload",&buf);r.AddCookie(ordinary);r.Header.Set("Content-Type",mw.FormDataContentType());w=httptest.NewRecorder();h.ServeHTTP(w,r);requireCode(t,w,200)
 var result struct{Items []struct{Key,URL string}};if e=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||len(result.Items)!=1{t.Fatal("upload result")}
 key:=result.Items[0].Key;if result.Items[0].URL!="https://img.example/"+key{t.Fatal("canonical URL changed")}
 for _,host:=range []string{"img.example","cdn.example"}{
  w=req("GET",host,"/"+key,"",nil,"https://blog.example/");requireCode(t,w,200);if !bytes.Equal(w.Body.Bytes(),original){t.Fatal("original differs across routes")}
  requireCode(t,req("GET",host,"/thumb/"+key,"",nil,"https://blog.example/"),200)
  requireCode(t,req("HEAD",host,"/"+key,"",nil,"https://blog.example/"),200)
  requireCode(t,req("GET",host,"/"+key,"",nil,"https://evil.example/"),403)
 }
 requireCode(t,req("GET","off.example","/"+key,"",nil,""),404)
 requireCode(t,req("DELETE","admin.example","/api/images?key="+key,"",ordinary,""),200)
 requireCode(t,req("GET","cdn.example","/"+key,"",nil,""),404)
 var count int;if e=a.db.QueryRow("SELECT COUNT(*) FROM cdn_purge_queue").Scan(&count);e!=nil||count<2{t.Fatal("trash did not enqueue purge")}
 requireCode(t,req("POST","admin.example","/api/images/trash/restore?key="+key,"",ordinary,""),200)
 requireCode(t,req("GET","cdn.example","/"+key,"",nil,""),200)
 requireCode(t,req("DELETE","admin.example","/api/images?key="+key,"",ordinary,""),200)
 requireCode(t,req("DELETE","admin.example","/api/images/trash?key="+key,"",ordinary,""),200)
 requireCode(t,req("GET","cdn.example","/"+key,"",nil,""),404)
}
