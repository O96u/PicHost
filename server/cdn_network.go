package main
import("context";"crypto/hmac";"encoding/hex";"encoding/json";"errors";"io";"net";"net/http";"net/netip";"net/url";"regexp";"strings";"time")
const cdnProbePath="/_pichost/cdn-probe"
var probeNonce=regexp.MustCompile("^[a-zA-Z0-9-]{16,96}$")
func(a *app) cdnProbe(w http.ResponseWriter,r *http.Request){
 if a.setting("domainSeparation","false")!="true"{fail(w,404,"NOT_FOUND","Probe unavailable");return}
 nonce:=r.URL.Query().Get("nonce");if !probeNonce.MatchString(nonce){bad(w,"Invalid probe");return}
 w.Header().Set("Access-Control-Allow-Origin","*");w.Header().Set("Cloudflare-CDN-Cache-Control","no-store");jsonOut(w,200,M{"nonce":nonce,"service":"pichost-cdn","proof":a.cdnProbeProof(nonce,hostname("https://"+a.requestHost(r)))})
}
var blockedCDNNetworks=[]netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"),netip.MustParsePrefix("100.64.0.0/10"),netip.MustParsePrefix("192.0.0.0/24"),netip.MustParsePrefix("192.0.2.0/24"),netip.MustParsePrefix("198.18.0.0/15"),netip.MustParsePrefix("198.51.100.0/24"),netip.MustParsePrefix("203.0.113.0/24"),netip.MustParsePrefix("240.0.0.0/4"),netip.MustParsePrefix("2001:db8::/32"),netip.MustParsePrefix("2001::/23"),netip.MustParsePrefix("2002::/16")}
func cdnPublicIP(ip netip.Addr)bool{
 ip=ip.Unmap();if !ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast(){return false}
 if ip.Is6()&&!netip.MustParsePrefix("2000::/3").Contains(ip){return false}
 for _,p:=range blockedCDNNetworks{if p.Contains(ip){return false}};return true
}
func newCDNHTTP()*http.Client{
 tr:=&http.Transport{TLSHandshakeTimeout:5*time.Second,ResponseHeaderTimeout:8*time.Second,DisableKeepAlives:true,DialContext:func(ctx context.Context,network,address string)(net.Conn,error){
  host,port,e:=net.SplitHostPort(address);if e!=nil||port!="443"{return nil,errors.New("HTTPS port 443 required")}
  ips,e:=net.DefaultResolver.LookupNetIP(ctx,"ip",host);if e!=nil||len(ips)==0{return nil,errors.New("DNS lookup failed")}
  for _,ip:=range ips{if !cdnPublicIP(ip){return nil,errors.New("Non-public destination blocked")}}
  d:=net.Dialer{Timeout:5*time.Second};for _,ip:=range ips{conn,e:=d.DialContext(ctx,"tcp",net.JoinHostPort(ip.String(),port));if e==nil{return conn,nil}};return nil,errors.New("Connection failed")
 }}
 return &http.Client{Transport:tr,Timeout:10*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
}
var cdnHTTP=newCDNHTTP()
func(a *app) savedCDN(origin string)bool{for _,route:=range a.cdnRoutes(){if route.Origin==origin{return true}};return false}
func validCDNHTTPS(raw string,allowPath bool)bool{u,e:=url.Parse(raw);return e==nil&&u.Scheme=="https"&&u.User==nil&&u.Fragment==""&&u.RawQuery==""&&!u.ForceQuery&&validHostname(u.Hostname())&&(u.Port()==""||u.Port()=="443")&&(allowPath||u.Path==""||u.Path=="/")}
func(a *app) cdnProbeProof(nonce,host string)string{return hex.EncodeToString(cdnHMAC(a.secretKey,"cdn-probe:"+nonce+":"+host))}
func checkCDN(ctx context.Context,client *http.Client,origin string)(int64,error){return checkCDNProof(ctx,client,origin,nil)}
func checkCDNProof(ctx context.Context,client *http.Client,origin string,expected func(string,string)string)(int64,error){
 if !validCDNHTTPS(origin,false){return 0,errors.New("Public HTTPS origin on port 443 required")}
 nonce:=randomToken(24);start:=time.Now()
 req,e:=http.NewRequestWithContext(ctx,"GET",strings.TrimRight(origin,"/")+cdnProbePath+"?nonce="+nonce,nil);if e!=nil{return 0,e}
 req.Header.Set("Cache-Control","no-cache");res,e:=client.Do(req);if e!=nil{return 0,errors.New("DNS, TLS or connection failed")};defer res.Body.Close()
 var v struct{Nonce,Service,Proof string}
 if res.StatusCode!=200||json.NewDecoder(io.LimitReader(res.Body,4096)).Decode(&v)!=nil||v.Nonce!=nonce||v.Service!="pichost-cdn"{return 0,errors.New("Unexpected origin response; check CDN host and cache rules")}
 if expected!=nil&&!hmac.Equal([]byte(v.Proof),[]byte(expected(nonce,hostname(origin)))){return 0,errors.New("Probe did not reach this PicHost instance")}
 return time.Since(start).Milliseconds(),nil
}
func(a *app) cdnCheckAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 if !a.rate("cdncheck:"+a.ip(r),30,time.Minute){fail(w,429,"RATE_LIMIT","Too many CDN tests");return}
 var b struct{Origin string};if !readJSON(w,r,&b){return}
 if a.require(w,r,false,false,true)==nil{return}
 if !a.savedCDN(b.Origin){bad(w,"Save the CDN route first");return}
 ms,e:=checkCDNProof(r.Context(),cdnHTTP,b.Origin,a.cdnProbeProof);if e!=nil{jsonOut(w,200,M{"ok":false,"message":e.Error()});return}
 jsonOut(w,200,M{"ok":true,"latencyMs":ms})
}
