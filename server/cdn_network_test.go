package main
import("context";"encoding/json";"io";"net/http";"net/http/httptest";"net/netip";"strings";"testing")
type cdnRoundTrip func(*http.Request)(*http.Response,error)
func(f cdnRoundTrip)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestCDNProbe(t *testing.T){
 for _,ip:=range []string{"127.0.0.1","10.0.0.1","169.254.169.254","100.64.0.1","::1","fc00::1","::ffff:192.168.1.1","2001:db8::1"}{if cdnPublicIP(netip.MustParseAddr(ip)){t.Fatal("unsafe IP "+ip)}}
 if !cdnPublicIP(netip.MustParseAddr("1.1.1.1")){t.Fatal("public IP rejected")}
 client:=&http.Client{Transport:cdnRoundTrip(func(r *http.Request)(*http.Response,error){raw,_:=json.Marshal(M{"nonce":r.URL.Query().Get("nonce"),"service":"pichost-cdn"});return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(string(raw)))},nil})}
 if _,e:=checkCDN(context.Background(),client,"https://probe.example");e!=nil{t.Fatal(e)}
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true,"cdnRoutes":[]cdnRoute{{Name:"CDN",Origin:"https://cdn.example",Enabled:true}}});e!=nil{t.Fatal(e)}
 for _,host:=range []string{"cdn.example","admin.example","unknown.example"}{w:=httptest.NewRecorder();a.handler().ServeHTTP(w,httptest.NewRequest("GET","https://"+host+cdnProbePath+"?nonce=1234567890123456",nil));if host=="cdn.example"{requireCode(t,w,200);if w.Header().Get("Cache-Control")!="no-store"{t.Fatal("probe cached")}}else{requireCode(t,w,404)}}
}

func TestCDNProbeProof(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 client:=&http.Client{Transport:cdnRoundTrip(func(r *http.Request)(*http.Response,error){
  nonce:=r.URL.Query().Get("nonce");raw,_:=json.Marshal(M{"nonce":nonce,"service":"pichost-cdn","proof":a.cdnProbeProof(nonce,"wrong.example")})
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(string(raw)))},nil
 })}
 if _,e=checkCDNProof(context.Background(),client,"https://probe.example",a.cdnProbeProof);e==nil{t.Fatal("wrong origin proof accepted")}
 client.Transport=cdnRoundTrip(func(r *http.Request)(*http.Response,error){
  nonce:=r.URL.Query().Get("nonce");raw,_:=json.Marshal(M{"nonce":nonce,"service":"pichost-cdn","proof":a.cdnProbeProof(nonce,r.URL.Hostname())})
  return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(string(raw)))},nil
 })
 if _,e=checkCDNProof(context.Background(),client,"https://probe.example",a.cdnProbeProof);e!=nil{t.Fatal(e)}
}
