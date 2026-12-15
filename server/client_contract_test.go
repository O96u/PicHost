package main

import (
 "bytes"
 "encoding/json"
 "image/color"
 "mime/multipart"
 "net/http"
 "net/http/httptest"
 "net/url"
 "testing"
)
func TestClientUploadContract(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);c:=w.Result().Cookies()[0]
 w=invoke(h,"POST","/api/user/api-token/regenerate",`{"scope":"upload"}`,c);requireCode(t,w,200)
 var token struct{APIUploadToken string};if e=json.Unmarshal(w.Body.Bytes(),&token);e!=nil||token.APIUploadToken==""{t.Fatal("missing token")}
 raw:=fixturePNG(t,color.White)
 upload:=func(path,field,header,formToken string)*httptest.ResponseRecorder{
  var buf bytes.Buffer;mw:=multipart.NewWriter(&buf);p,e:=mw.CreateFormFile(field,"client.png");if e!=nil{t.Fatal(e)};if _,e=p.Write(raw);e!=nil{t.Fatal(e)}
  if formToken!=""{if e=mw.WriteField("token",formToken);e!=nil{t.Fatal(e)}};if e=mw.Close();e!=nil{t.Fatal(e)}
  r:=httptest.NewRequest("POST",path,&buf);r.Header.Set("Content-Type",mw.FormDataContentType());r.Header.Set("Origin","https://client.example");r.Header.Set("Sec-Fetch-Site","cross-site");r.AddCookie(c);if header!=""{r.Header.Set("Auth-Token",header)};w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 verifyURL:=func(value string){t.Helper();u,e:=url.Parse(value);if e!=nil||!u.IsAbs(){t.Fatalf("invalid client URL: %q",value)};w:=invoke(h,"GET",u.RequestURI(),"",nil);requireCode(t,w,200);if !bytes.Equal(w.Body.Bytes(),raw){t.Fatal("client image bytes differ")}}
 for _,field:=range []string{"image","file","files"}{
  w=upload("/api/images/upload",field,token.APIUploadToken,"");requireCode(t,w,200)
  var result struct{Items []struct{URL string}};if e=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||len(result.Items)!=1||result.Items[0].URL==""{t.Fatal("missing PicGo URL")};verifyURL(result.Items[0].URL)
 }
 requireCode(t,upload("/api/images/upload","image","",token.APIUploadToken),200)
 requireCode(t,upload("/api/images/upload","image","invalid",token.APIUploadToken),401)
 requireCode(t,upload("/api/images/upload","image","",""),403)
 requireCode(t,upload("/api/images/upload","image","","invalid"),401)
 w=upload("/api/index.php","image","",token.APIUploadToken);requireCode(t,w,200)
 var easy struct{Result string;Code int;URL string};if e=json.Unmarshal(w.Body.Bytes(),&easy);e!=nil||easy.Code!=200||easy.Result!="success"||easy.URL==""{t.Fatal("EasyImage response mismatch")}
 verifyURL(easy.URL)
 requireCode(t,upload("/api/index.php","image","","invalid"),401)
 requireCode(t,upload("/api/index.php","image",token.APIUploadToken,""),401)
 get:=func()*httptest.ResponseRecorder{r:=httptest.NewRequest(http.MethodGet,"/api/images",nil);r.Header.Set("Auth-Token",token.APIUploadToken);w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w}
 requireCode(t,get(),401)
 mutation:=func(raw string)*httptest.ResponseRecorder{
  r:=httptest.NewRequest("PATCH","/api/images/details",bytes.NewBufferString("{}"));r.Header.Set("Content-Type","application/json");r.Header.Set("Origin","https://client.example");r.Header.Set("Sec-Fetch-Site","cross-site");r.AddCookie(c);if raw!=""{r.Header.Set("Auth-Token",raw)};w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 requireCode(t,mutation(token.APIUploadToken),401)
 requireCode(t,mutation(""),403)
 requireCode(t,invoke(h,"PATCH","/api/user/api-token",`{"scope":"manage"}`,c),200);requireCode(t,get(),200)
 requireCode(t,mutation(token.APIUploadToken),400) // valid manage token reaches request validation
 requireCode(t,mutation("invalid"),401)
 requireCode(t,invoke(h,"GET","/api/missing","",nil),404)
}
func TestVersionOrdering(t *testing.T){
 for _,v:=range []struct{candidate,current string;want bool}{{"2.0.0","2.0.0-beta.1",true},{"1.4.5","2.0.0-beta.1",false},{"2.0.0-beta.10","2.0.0-beta.2",true},{"2.0.0-beta.1","2.0.0",false}}{if newerVersion(v.candidate,v.current)!=v.want{t.Fatalf("version order: %+v",v)}}
}

func TestAPIDocumentationDeepLink(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 for _,path:=range []string{"/api","/api/","/gallery","/settings"}{w:=invoke(h,"GET",path,"",nil);requireCode(t,w,200);if w.Header().Get("Content-Type")!="text/html; charset=utf-8"{t.Fatalf("%s did not serve SPA: %s",path,w.Header().Get("Content-Type"))}}
 requireCode(t,invoke(h,"GET","/api/unknown","",nil),404)
}
