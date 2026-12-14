package main

import (
 "bytes"
 "encoding/base64"
 "errors"
 "image/png"
 "net/http"
 "strings"
 "time"
 _ "time/tzdata"
 "unicode"
 "unicode/utf8"
)

var siteDefaults=map[string]string{"siteName":"PicHost","siteDescription":"","siteLogo":"","siteFavicon":"","defaultLocale":"browser","defaultTheme":"system","siteTimeZone":"UTC"}
const brandAssetLimit=256<<10

func validateSiteSetting(k string,v any)(string,error){
 x,ok:=v.(string);if !ok||!utf8.ValidString(x){return "",errors.New("Invalid setting: "+k)}
 x=strings.TrimSpace(x)
 switch k{
 case "siteName","siteDescription":
  limit:=120;if k=="siteDescription"{limit=300}
  if utf8.RuneCountInString(x)>limit||(k=="siteName"&&x==""){return "",errors.New("Invalid site text length")}
  for _,r:=range x{if unicode.IsControl(r){return "",errors.New("Site text contains control characters")}}
 case "defaultLocale":
  if x!="browser"&&x!="zh-CN"&&x!="en"{return "",errors.New("Invalid default language")}
 case "defaultTheme":
  if x!="system"&&x!="light"&&x!="dark"{return "",errors.New("Invalid default theme")}
 case "siteTimeZone":
  if x==""||x=="Local"||len(x)>100{return "",errors.New("Invalid time zone")}
  if _,e:=time.LoadLocation(x);e!=nil{return "",errors.New("Invalid IANA time zone")}
 case "siteLogo","siteFavicon":
  if x==""{return "",nil}
  raw,e:=decodeBrandAsset(x);if e!=nil{return "",e}
  pic,e:=png.Decode(bytes.NewReader(raw));if e!=nil{return "",errors.New("Invalid PNG image")}
  if k=="siteFavicon"&&(pic.Bounds().Dx()>64||pic.Bounds().Dy()>64){return "",errors.New("Favicon dimensions must not exceed 64 pixels")}
  var clean bytes.Buffer;if e=png.Encode(&clean,pic);e!=nil||clean.Len()>brandAssetLimit{return "",errors.New("PNG exceeds 256 KiB after validation")}
  return base64.StdEncoding.EncodeToString(clean.Bytes()),nil
 default:return "",errors.New("Unknown site setting")
 }
 return x,nil
}

func decodeBrandAsset(x string)([]byte,error){
 if len(x)>base64.StdEncoding.EncodedLen(brandAssetLimit){return nil,errors.New("PNG exceeds 256 KiB")}
 raw,e:=base64.StdEncoding.DecodeString(x);if e!=nil||len(raw)>brandAssetLimit{return nil,errors.New("Invalid PNG image")}
 cfg,e:=png.DecodeConfig(bytes.NewReader(raw));if e!=nil||cfg.Width<1||cfg.Height<1||cfg.Width>256||cfg.Height>256{return nil,errors.New("PNG dimensions must be 1–256 pixels")}
 return raw,nil
}
func(a *app) siteLocation()*time.Location{
 loc,e:=time.LoadLocation(a.setting("siteTimeZone","UTC"));if e!=nil||loc==time.Local{return time.UTC};return loc
}
func utcDateTime(t time.Time)string{return t.UTC().Format("2006-01-02T15:04:05.000Z")}

func(a *app) siteBranding(w http.ResponseWriter,r *http.Request){
 m:=M{};for _,k:=range []string{"siteName","siteDescription","defaultLocale","defaultTheme","siteTimeZone"}{m[k]=a.setting(k,siteDefaults[k])}
 for _,asset:=range []struct{key,field,path string}{{"siteLogo","logoUrl","/api/site/logo"},{"siteFavicon","faviconUrl","/api/site/favicon"}}{
  m[asset.field]=""
  if value:=a.setting(asset.key,"");value!=""{if raw,e:=decodeBrandAsset(value);e==nil{m[asset.field]=asset.path+"?v="+digest(string(raw))[:16]}}
 }
 jsonOut(w,200,m)
}
func(a *app) siteAsset(w http.ResponseWriter,r *http.Request){
 key:="siteLogo";if r.URL.Path=="/api/site/favicon"{key="siteFavicon"}
 raw,e:=decodeBrandAsset(a.setting(key,""));if e!=nil{fail(w,404,"NOT_FOUND","No custom image");return}
 w.Header().Set("Content-Type","image/png")
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("Content-Security-Policy","default-src 'none'; sandbox")
 if r.Method!="HEAD"{_,_=w.Write(raw)}
}
