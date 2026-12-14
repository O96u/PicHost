package main

import (
 "bytes"
 "encoding/base64"
 "encoding/json"
 "image"
 "image/png"
 "net/http"
 "net/http/httptest"
 "testing"
 "time"
)

func TestSiteBrandingSettings(t *testing.T){
 dir:=t.TempDir();a,e:=newApp(dir);if e!=nil{t.Fatal(e)}
 h:=a.handler()
 requireCode(t,invoke(h,"PATCH","/api/settings",`{"siteName":"Unauthorized"}`,nil),401)
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);cookie:=w.Result().Cookies()[0]
 w=invoke(h,"GET","/api/site/branding","",nil);requireCode(t,w,200)
 var public M;if e=json.Unmarshal(w.Body.Bytes(),&public);e!=nil||public["siteName"]!="PicHost"||public["logoUrl"]!=""{t.Fatal("incorrect defaults")}
 var raw bytes.Buffer;if e=png.Encode(&raw,image.NewRGBA(image.Rect(0,0,16,16)));e!=nil{t.Fatal(e)}
 encoded:=base64.StdEncoding.EncodeToString(raw.Bytes())
 payload,_:=json.Marshal(M{"siteName":"Test Host","siteDescription":"Image hosting","siteLogo":encoded,"siteFavicon":encoded,"defaultLocale":"en","defaultTheme":"dark","siteTimeZone":"Asia/Shanghai","allowRegistration":true})
 requireCode(t,invoke(h,"PATCH","/api/settings",string(payload),cookie),200)
 // Failed validation is atomic and rejects arbitrary HTML or oversized dimensions.
 for _,body:=range []string{`{"siteName":"Changed","siteLogo":"PHNjcmlwdD4="}`,`{"siteName":"Changed","siteTimeZone":"Invalid/Zone"}`,`{"siteName":"Changed","defaultTheme":"invalid"}`,`{"siteName":""}`}{requireCode(t,invoke(h,"PATCH","/api/settings",body,cookie),400)}
 if a.setting("siteName","")!="Test Host"{t.Fatal("invalid patch partly applied")}
 hash,e:=passwordHash("user-password");if e!=nil{t.Fatal(e)}
 result,e:=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES(?,?,'user')","ordinary",hash);if e!=nil{t.Fatal(e)};id,_:=result.LastInsertId()
 session:=httptest.NewRecorder();if e=a.createSession(session,httptest.NewRequest("GET","/",nil),&user{ID:id,Username:"ordinary",Role:"user"});e!=nil{t.Fatal(e)}
 requireCode(t,invoke(h,"PATCH","/api/settings",`{"siteName":"Unauthorized"}`,session.Result().Cookies()[0]),403)
 a.db.Close()
 a,e=newApp(dir);if e!=nil{t.Fatal(e)};defer a.db.Close();h=a.handler()
 w=invoke(h,"GET","/api/site/branding","",nil);requireCode(t,w,200);public=M{}
 if e=json.Unmarshal(w.Body.Bytes(),&public);e!=nil||len(public)!=7||public["siteName"]!="Test Host"||public["siteTimeZone"]!="Asia/Shanghai"||public["defaultTheme"]!="dark"||public["defaultLocale"]!="en"{t.Fatalf("public settings not persisted or excessive: %v",public)}
 for _,path:=range []string{"/api/site/logo","/api/site/favicon"}{
  w=invoke(h,"GET",path,"",nil);requireCode(t,w,200);if w.Header().Get("Content-Type")!="image/png"||w.Header().Get("Cache-Control")!="no-store"{t.Fatal("unsafe asset headers")};if _,e=png.Decode(w.Body);e!=nil{t.Fatal(e)}
 }
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true});e!=nil{t.Fatal(e)}
 for _,path:=range []string{"/api/site/logo","/api/site/favicon","/api/site/branding"}{
  for _,host:=range []string{"img.example","third.example"}{w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest(http.MethodGet,"https://"+host+path,nil));requireCode(t,w,404)}
 }
 if e=a.applyConfig(M{"siteLogo":"","siteFavicon":"","siteName":"PicHost"});e!=nil{t.Fatal(e)}
 w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","https://admin.example/api/site/logo",nil));requireCode(t,w,404)
}

func TestSiteTimezoneLogDates(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 h:=a.handler();w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);cookie:=w.Result().Cookies()[0]
 if e=a.applyConfig(M{"siteTimeZone":"Asia/Shanghai"});e!=nil{t.Fatal(e)}
 for _,at:=range []string{"2026-01-01T15:59:59.000Z","2026-01-01T16:00:00.000Z","2026-01-02T15:59:59.000Z","2026-01-02T16:00:00.000Z"}{
  if _,e=a.db.Exec("INSERT INTO activity_logs(user_id,action,key,original_name,size,content_type,source,created_at) VALUES(1,'upload','','',0,'image/png','web',?)",at);e!=nil{t.Fatal(e)}
 }
 w=invoke(h,"GET","/api/logs?action=upload&from=2026-01-02&to=2026-01-02","",cookie);requireCode(t,w,200)
 var logs struct{Total int};if e=json.Unmarshal(w.Body.Bytes(),&logs);e!=nil||logs.Total!=2{t.Fatalf("timezone filter: %s",w.Body.String())}
 requireCode(t,invoke(h,"GET","/api/logs?from=invalid","",cookie),400)
 if loc,e:=time.LoadLocation("America/Los_Angeles");e!=nil||loc==nil{t.Fatal("timezone database not available")}
}
