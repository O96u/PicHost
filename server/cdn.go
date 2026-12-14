package main
import("encoding/json";"errors";"net";"net/http";"strings";"unicode/utf8")
type cdnRoute struct{Name string `json:"name"`;Origin string `json:"origin"`;Enabled bool `json:"enabled"`}
func(a *app) cdnRoutes()[]cdnRoute{out:=[]cdnRoute{};if json.Unmarshal([]byte(a.setting("cdnRoutes","[]")),&out)!=nil||out==nil{return []cdnRoute{}};return out}
func normalizeCDNRoutes(v any)([]cdnRoute,error){
 raw,e:=json.Marshal(v);if e!=nil||len(raw)>32768{return nil,errors.New("Invalid CDN routes")}
 var out []cdnRoute;if json.Unmarshal(raw,&out)!=nil||out==nil||len(out)>24{return nil,errors.New("Invalid CDN routes (maximum 24)")}
 for i:=range out{r:=&out[i];r.Name=strings.TrimSpace(r.Name);r.Origin=strings.TrimRight(strings.TrimSpace(r.Origin),"/");u,e:=originURL(r.Origin)
 if e!=nil||!validCDNHTTPS(r.Origin,false)||net.ParseIP(u.Hostname())!=nil||!strings.Contains(u.Hostname(),".")||strings.HasSuffix(strings.ToLower(u.Hostname()),".local")||r.Name==""||utf8.RuneCountInString(r.Name)>64||strings.ContainsAny(r.Name,"\r\n\t"){return nil,errors.New("Invalid CDN route name or HTTPS origin")}
 r.Origin="https://"+strings.ToLower(u.Host)}
 return out,nil
}
func validateCDNRoutes(routes []cdnRoute,site,img string,separation bool)error{
 if len(routes)==0{return nil};if !separation{return errors.New("CDN routes require domain separation")}
 seen:=map[string]bool{canonicalPublicHost(site):true,canonicalPublicHost(img):true}
 for _,r:=range routes{h:=canonicalPublicHost(r.Origin);if h==""||seen[h]{return errors.New("Duplicate or conflicting CDN hostname")};seen[h]=true}
 return nil
}
func(a *app) cdnHost(h string)bool{for _,r:=range a.cdnRoutes(){if r.Enabled&&h==hostname(r.Origin){return true}};return false}
func(a *app) cdnOrigins()[]string{out:=[]string{};for _,r:=range a.cdnRoutes(){out=append(out,r.Origin)};return out}
func(a *app) cdnRoutesAPI(w http.ResponseWriter,r *http.Request){if a.require(w,r,false,false,false)==nil{return};out:=[]cdnRoute{};if a.setting("domainSeparation","false")=="true"{for _,route:=range a.cdnRoutes(){if route.Enabled{out=append(out,route)}}};jsonOut(w,200,M{"routes":out})}
