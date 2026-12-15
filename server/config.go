package main

import (
 "encoding/json"
 "errors"
 "net"
 "net/http"
 "regexp"
 "strconv"
 "strings"
)

var configInts=map[string][3]int{
 "uploadMaxFileSizeMb":{1,10,10},
 "uploadRateIpMax":{1,1000,60},
 "uploadRateTokenMax":{1,5000,120},
 "uploadRateWindowMinutes":{1,1440,15},
 "loginRateMax":{1,100,10},
 "loginRateWindowMinutes":{1,1440,15},
 "logRetentionDays":{0,3650,30},
 "trashRetentionDays":{1,365,7},
 "defaultUserQuotaMiB":{0,1048576,0},
 "storageHealthIntervalMinutes":{5,1440,60},
 "backupIntervalHours":{0,720,0},
 "backupKeepCount":{1,100,7},
 "backupKeepDays":{0,3650,30},
 "webpQuality":{1,100,80},
}
const defaultMimes="image/jpeg,image/png,image/gif,image/webp,image/svg+xml,image/x-icon"
var hostLabel=regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")
func validHostname(h string)bool{
 if net.ParseIP(h)!=nil{return true}
 if len(h)>253||h==""{return false};for _,v:=range strings.Split(h,"."){if !hostLabel.MatchString(v){return false}};return true
}
func (a *app) intSetting(k string,def int)int{
 v,e:=strconv.Atoi(a.setting(k,""));if e!=nil{return def}
 if bounds,ok:=configInts[k];ok&&(v<bounds[0]||v>bounds[1]){return def};return v
}
func (a *app) mimeAllowed(m string)bool{for _,v:=range strings.Split(a.setting("allowedMimeTypes",defaultMimes),","){if m==v{return true}};return false}
func normalizedMimes(v any)(string,error){
 var raw []string
 switch x:=v.(type){case string:raw=strings.Split(x,",");case []any:for _,item:=range x{s,ok:=item.(string);if !ok{return "",errors.New("Invalid MIME list")};raw=append(raw,s)};default:return "",errors.New("Invalid MIME list")}
 out:=[]string{};seen:=map[string]bool{};for _,m:=range raw{m=strings.TrimSpace(m);if m==""{continue};ok:=false;for _,v:=range strings.Split(defaultMimes,","){if m==v{ok=true;break}};if !ok{return "",errors.New("Unsupported image MIME: "+m)};if !seen[m]{out=append(out,m);seen[m]=true}}
 if len(out)==0{return "",errors.New("At least one image format required")};return strings.Join(out,","),nil
}
func(a *app) applyConfig(b M)error{return a.applyConfigChecked(b,nil)}
var errConfigAuthorization=errors.New("Settings authorization revoked")
func(a *app) applyConfigChecked(b M,authorize func()bool)error{
 a.configMu.Lock();defer a.configMu.Unlock()
 // Validate every field first; no partial settings changes.
 changes:=map[string]string{};retention:=-1
 site:=a.setting("siteBaseUrl","");img:=a.setting("imageBaseUrl","");sep:=a.setting("domainSeparation","false")=="true"
 routes:=a.cdnRoutes()
 method:=a.setting("loginVerificationMethod","slider");tsSite:=a.setting("turnstileSiteKey","");tsSecret:=a.secretSetting("turnstileSecretKey");capEndpoint:=a.setting("capApiEndpoint","");capSecret:=a.secretSetting("capSecret")
 for k,v:=range b{
  if bounds,ok:=configInts[k];ok{n,ok:=v.(float64);if !ok||n<float64(bounds[0])||n>float64(bounds[1])||n!=float64(int(n)){return errors.New("Invalid value for "+k)};changes[k]=strconv.Itoa(int(n));continue}
  switch k{
  case "siteName","siteDescription","siteLogo","siteFavicon","defaultLocale","defaultTheme","siteTimeZone":
   x,e:=validateSiteSetting(k,v);if e!=nil{return e};changes[k]=x
  case "allowRegistration":x,ok:=v.(bool);if !ok{return errors.New("Invalid registration setting")};changes["allow_registration"]=strconv.FormatBool(x)
  case "autoDeleteDays":n,ok:=v.(float64);if !ok||n<0||n>3650||n!=float64(int(n)){return errors.New("Invalid retention days")};retention=int(n)
  case "siteBaseUrl","imageBaseUrl","capApiEndpoint","turnstileSiteKey","turnstileSecretKey","capSecret","loginVerificationMethod","allowedRefererHosts":
   x,ok:=v.(string);if !ok||len(x)>8192{return errors.New("Invalid setting: "+k)};x=strings.TrimSpace(x)
   switch k{
   case "siteBaseUrl":site=strings.TrimRight(x,"/");changes[k]=site
   case "imageBaseUrl":img=strings.TrimRight(x,"/");changes[k]=img
   case "capApiEndpoint":capEndpoint=strings.TrimRight(x,"/");if capEndpoint!=""&&!validHTTP(capEndpoint){return errors.New("Invalid Cap endpoint")};changes[k]=capEndpoint
   case "turnstileSiteKey":tsSite=x;changes[k]=x
   case "turnstileSecretKey","capSecret":
    if x=="********"{continue};if k=="turnstileSecretKey"{tsSecret=x}else{capSecret=x}
    if x==""{changes[k]=""}else{sealed,e:=a.seal("setting:"+k,x);if e!=nil{return e};changes[k]=sealed}
   case "loginVerificationMethod":method=x;changes[k]=x
   case "allowedRefererHosts":
    hosts:=strings.FieldsFunc(strings.ToLower(x),func(r rune)bool{return r==','||r==' '||r=='\n'||r=='\r'||r=='\t'})
    if len(hosts)>100{return errors.New("Too many Referer hosts")};for _,h:=range hosts{if !validHostname(h){return errors.New("Invalid Referer hostname")}};changes[k]=strings.Join(hosts,",")
   }
  case "cdnRoutes":x,e:=normalizeCDNRoutes(v);if e!=nil{return e};routes=x;raw,e:=json.Marshal(x);if e!=nil{return e};changes[k]=string(raw)
  case "domainSeparation":x,ok:=v.(bool);if !ok{return errors.New("Invalid domain separation setting")};sep=x;changes[k]=strconv.FormatBool(x)
  case "allowedMimeTypes":x,e:=normalizedMimes(v);if e!=nil{return e};changes[k]=x
  case "deduplicateImages","stripEXIF","trashEnabled":x,ok:=v.(bool);if !ok{return errors.New("Invalid boolean setting")};changes[k]=strconv.FormatBool(x)
  case "preserveOriginalUpload":x,ok:=v.(bool);if !ok{return errors.New("Invalid upload setting")};if x{changes["compressionMode"]="original"}else{changes["compressionMode"]="smart"}
  case "compressionMode":x,ok:=v.(string);if !ok||(x!="original"&&x!="webp"&&x!="smart"){return errors.New("Invalid compression mode")};changes[k]=x
  case "storageUseDatePath":if x,ok:=v.(bool);!ok||!x{return errors.New("Only date-based image paths are currently supported")}
  case "hideFolderInUrl":if x,ok:=v.(bool);!ok||x{return errors.New("Hidden folder URLs are not implemented")}
  default:return errors.New("Unsupported settings field: "+k)
  }
 }
 if _,ok:=b["compressionMode"];ok{changes["compressionMode"]=b["compressionMode"].(string)}
 if e:=validateDomains(site,img,sep);e!=nil{return e}
 if e:=validateCDNRoutes(routes,site,img,sep);e!=nil{return e}
 if method!="none"&&method!="slider"&&method!="turnstile"&&method!="cap"{return errors.New("Invalid verification method")}
 if method=="turnstile"&&(tsSite==""||tsSecret==""){return errors.New("Turnstile site key and secret required")}
 if method=="cap"&&(capEndpoint==""||capSecret==""){return errors.New("Cap endpoint and secret required")}
 a.storageMu.Lock();defer a.storageMu.Unlock()
 if authorize!=nil&&!authorize(){return errConfigAuthorization}
 if _,changed:=changes["cdnRoutes"];changed||site!=a.setting("siteBaseUrl","")||img!=a.setting("imageBaseUrl",""){
  origins:=[]string{site,img};for _,route:=range routes{origins=append(origins,route.Origin)}
  bs,e:=a.backends();if e!=nil{return e};for _,backend:=range bs{if backend.Mode=="public"&&publicHostConflict(backend.PublicURL,origins...){return errors.New("PicHost domain conflicts with a storage public URL")}}
 }
 // Removing a route also removes its saved credential. Re-adding a hostname
 // must never silently reactivate an old API token.
 removed:=[]string{}
 if _,changed:=changes["cdnRoutes"];changed{
  keep:=map[string]bool{};for _,route:=range routes{keep[route.Origin]=true}
  all:=a.cdnPurgeConfigs()
  for origin:=range all{if !keep[origin]{delete(all,origin);removed=append(removed,origin)}}
  if len(removed)>0{
   changes["cdnPurgeConfig"]=""
   if len(all)>0{raw,e:=json.Marshal(all);if e!=nil{return e};sealed,e:=a.seal("setting:cdnPurgeConfig",string(raw));if e!=nil{return e};changes["cdnPurgeConfig"]=sealed}
  }
 }
 tx,e:=a.db.Begin();if e!=nil{return e};defer tx.Rollback()
 for _,origin:=range removed{if _,e=tx.Exec("DELETE FROM cdn_purge_accepted WHERE origin=?",origin);e!=nil{return e}}
 if v,ok:=changes["cdnPurgeConfig"];ok&&v==""{if _,e=tx.Exec("DELETE FROM cdn_purge_queue");e!=nil{return e}}
 for k,v:=range changes{if _,e=tx.Exec(settingSQL,k,v);e!=nil{return e}}
 if retention>=0{if _,e=tx.Exec(retentionSQL,0,retention,now());e!=nil{return e}}
 return tx.Commit()
}
func(a *app) fillConfig(r *http.Request,m M){
 for _,k:=range []string{"siteName","siteDescription","siteLogo","siteFavicon","defaultLocale","defaultTheme","siteTimeZone"}{m[k]=a.setting(k,siteDefaults[k])}
 for k,b:=range configInts{m[k]=a.intSetting(k,b[2])}
 for _,k:=range []string{"siteBaseUrl","imageBaseUrl","allowedRefererHosts","turnstileSiteKey","capApiEndpoint"}{m[k]=a.setting(k,"")}
 for _,k:=range []string{"turnstileSecretKey","capSecret"}{if a.secretSetting(k)!=""{m[k]="********"}else{m[k]=""}}
 m["siteBaseUrlConfigured"]=m["siteBaseUrl"];m["imageBaseUrlConfigured"]=m["imageBaseUrl"];m["effectiveSiteBaseUrl"]=a.origin(r);m["effectiveImageBaseUrl"]=a.imageOrigin(r)
 m["domainSeparation"]=a.setting("domainSeparation","false")=="true";m["loginVerificationMethod"]=a.setting("loginVerificationMethod","slider");m["allowedMimeTypes"]=strings.Split(a.setting("allowedMimeTypes",defaultMimes),",")
 m["compressionMode"]=a.setting("compressionMode","original");m["preserveOriginalUpload"]=m["compressionMode"]=="original";m["deduplicateImages"]=a.setting("deduplicateImages","true")=="true";m["stripEXIF"]=a.setting("stripEXIF","false")=="true";m["trashEnabled"]=a.setting("trashEnabled","true")=="true"
 m["cdnRoutes"]=a.cdnRoutes()
 m["goFeatures"]=true
 m["runtime"]=M{"currentOrigin":a.requestOrigin(r),"currentHost":a.requestHost(r),"hostRole":"single","trustedProxy":a.trustsPeer(r),"proxyPeer":peerIP(r).String()};if m["domainSeparation"]==true{role:="unknown";h:=hostname("http://"+a.requestHost(r));if h==hostname(a.setting("siteBaseUrl","")){role="site"}else if h==hostname(a.setting("imageBaseUrl","")){role="image"};m["runtime"].(M)["hostRole"]=role}
 for _,k:=range []string{"webpQuality","uploadMaxFileSizeMb","allowedMimeTypes","uploadRateIpMax","uploadRateTokenMax","uploadRateWindowMinutes","loginRateMax","loginRateWindowMinutes","preserveOriginalUpload","storageUseDatePath","hideFolderInUrl"}{m[k+"Source"]="db"}
 m["mimeTypeOptions"]=[]M{{"mime":"image/jpeg","label":"JPEG"},{"mime":"image/png","label":"PNG"},{"mime":"image/webp","label":"WebP"},{"mime":"image/gif","label":"GIF"},{"mime":"image/svg+xml","label":"SVG"},{"mime":"image/x-icon","label":"ICO"}}
 m["env"]=M{"webpQuality":a.intSetting("webpQuality",80),"refererConfigured":m["allowedRefererHosts"]!="","siteBaseUrl":a.origin(r),"imageBaseUrl":a.imageOrigin(r),"hideFolderInUrl":false,"appVersion":version}
}

func(a *app) uploadPolicyAPI(w http.ResponseWriter,r *http.Request){
 u:=a.require(w,r,false,false,false);if u==nil{return}
 p,e:=a.policy(u.ID);if e!=nil{internal(w,e);return}
 var free any;if p.Quota>0{free=max(int64(0),p.Quota-p.Used)}
 jsonOut(w,200,M{"maxFileSizeMb":a.intSetting("uploadMaxFileSizeMb",10),"allowedMimeTypes":strings.Split(a.setting("allowedMimeTypes",defaultMimes),","),"freeBytes":free,"compressionMode":a.setting("compressionMode","original"),"deduplicateImages":a.setting("deduplicateImages","true")=="true"})
}
