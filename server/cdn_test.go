package main
import("net/http/httptest";"testing")
func TestCDNRouteIsolation(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 routes:=[]cdnRoute{{Name:"EdgeOne",Origin:"https://eo.example",Enabled:true},{Name:"Disabled",Origin:"https://off.example",Enabled:false}}
 if e=a.applyConfig(M{"cdnRoutes":routes});e==nil{t.Fatal("CDN without domain separation accepted")}
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true,"cdnRoutes":routes,"allowedRefererHosts":"blog.example"});e!=nil{t.Fatal(e)}
 for _,raw:=range []string{"http://bad.example","https://admin.example","https://img.example","https://eo.example","https://bad.example/path","https://bad.example?x=1","https://user:pass@bad.example"}{
  bad:=append(append([]cdnRoute{},routes...),cdnRoute{Name:"bad",Origin:raw,Enabled:true});if a.applyConfig(M{"cdnRoutes":bad})==nil{t.Fatalf("accepted invalid alias: %s",raw)}
 }
 if a.applyConfig(M{"domainSeparation":false})==nil{t.Fatal("disabled separation with CDN routes")}
 key:="/images/2026/01/abc.png";h:=a.handler()
 for _,host:=range []string{"eo.example","off.example","unknown.example"}{for _,path:=range []string{"/","/api/settings","/api/health","/api/image-cdn-routes"}{w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","https://"+host+path,nil));requireCode(t,w,404)}}
 for _,host:=range []string{"eo.example","img.example"}{r:=httptest.NewRequest("GET","https://"+host+key,nil);w:=httptest.NewRecorder();if !a.hostAllowed(w,r){t.Fatal("enabled alias denied")};r.Header.Set("Referer","https://evil.example");w=httptest.NewRecorder();if a.allowImage(w,r)||w.Header().Get("Cache-Control")!="no-store"||w.Header().Get("Cloudflare-CDN-Cache-Control")!="no-store"{t.Fatal("CDN bypassed referer policy")};if a.imageOrigin(r)!="https://img.example"{t.Fatal("canonical URL changed")}}
 for _,host:=range []string{"off.example","unknown.example","admin.example"}{if a.hostAllowed(httptest.NewRecorder(),httptest.NewRequest("GET","https://"+host+key,nil)){t.Fatal("unexpected image hostname")}}
 if e=a.applyConfig(M{"cdnRoutes":[]cdnRoute{}});e!=nil{t.Fatal(e)};if a.hostAllowed(httptest.NewRecorder(),httptest.NewRequest("GET","https://eo.example"+key,nil)){t.Fatal("removed CDN still allowed")}
}
