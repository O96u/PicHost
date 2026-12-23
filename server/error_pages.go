package main

import (
 "html/template"
 "mime"
 "net/http"
 "path"
 "strconv"
 "strings"
)

// Only the known Nuxt document routes fall back to the SPA entry point.
// Keep this list in sync with app/pages, including trailing-slash variants.
func spaRoute(p string)bool{
 switch strings.TrimSuffix(p,"/"){
 case "","/api","/gallery","/logs","/register","/settings","/setup","/storage","/account/password":return true
 }
 return false
}

func wantsErrorHTML(r *http.Request)bool{
 if r.Method!=http.MethodGet&&r.Method!=http.MethodHead{return false}
 p:=r.URL.Path
 if p!="/api/"&&strings.HasPrefix(p,"/api/"){return false}
 if p=="/random"{return false}
 for _,prefix:=range []string{"/images","/thumb","/_nuxt","/_pichost","/cap"}{
  if p==prefix||strings.HasPrefix(p,prefix+"/"){return false}
 }
 if path.Ext(strings.TrimSuffix(p,"/"))!=""{return false}
 if r.Header.Get("Auth-Token")!=""{return false}
 if d:=r.Header.Get("Sec-Fetch-Dest");d!=""&&d!="document"&&d!="iframe"{return false}
 // Do not turn JSON clients or generic */* clients into HTML callers.
 for _,v:=range strings.Split(r.Header.Get("Accept"),","){
  typ,params,e:=mime.ParseMediaType(strings.TrimSpace(v));if e!=nil||typ!="text/html"{continue}
  if q:=params["q"];q!=""{n,e:=strconv.ParseFloat(q,64);if e!=nil||!(n>0&&n<=1){continue}}
  return true
 }
 return false
}

type errorPageText struct{
 Code int
 Lang,Title,Description string
}

func errorPage(status int,zh bool)(errorPageText,bool){
 p:=errorPageText{Code:status,Lang:"en"}
 switch status{
 case http.StatusForbidden:p.Title="Access denied";p.Description="You do not have permission to access this resource."
 case http.StatusNotFound:p.Title="Page not found";p.Description="The requested resource is not available."
 case http.StatusTooManyRequests:p.Title="Too many requests";p.Description="Please reduce the request frequency and try again later."
 case http.StatusInternalServerError:p.Title="Internal server error";p.Description="An unexpected error occurred. Please try again later."
 case http.StatusServiceUnavailable:p.Title="Service unavailable";p.Description="The service is temporarily unavailable. Please try again later."
 default:return p,false
 }
 if zh{
  p.Lang="zh-CN"
  switch status{
  case http.StatusForbidden:p.Title="访问被拒绝";p.Description="你没有权限访问此资源。"
  case http.StatusNotFound:p.Title="页面不存在";p.Description="请求的资源不存在或不可用。"
  case http.StatusTooManyRequests:p.Title="请求过于频繁";p.Description="请降低访问频率，稍后再试。"
  case http.StatusInternalServerError:p.Title="服务器内部错误";p.Description="服务遇到意外错误，请稍后再试。"
  case http.StatusServiceUnavailable:p.Title="服务暂不可用";p.Description="服务暂时无法响应，请稍后再试。"
  }
 }
 return p,true
}

func prefersChinese(r *http.Request)bool{
 best:=0.0
 zh:=false
 for _,v:=range strings.Split(r.Header.Get("Accept-Language"),","){
  bits:=strings.Split(v,";")
  lang:=strings.ToLower(strings.TrimSpace(bits[0]))
  if lang!="zh"&&!strings.HasPrefix(lang,"zh-")&&lang!="en"&&!strings.HasPrefix(lang,"en-"){continue}
  q:=1.0
  for _,param:=range bits[1:]{k,val,ok:=strings.Cut(strings.TrimSpace(param),"=");if ok&&k=="q"{n,e:=strconv.ParseFloat(val,64);if e!=nil||!(n>=0&&n<=1){q=0}else{q=n}}}
  if q>best{best=q;zh=lang=="zh"||strings.HasPrefix(lang,"zh-")}
 }
 return zh
}

// No request path, origin, settings, custom branding or internal error text is
// rendered. In particular, image-only domains never disclose the admin URL.
var errorHTML=template.Must(template.New("error").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>{{.Code}} · {{.Title}} · PicHost</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI","Microsoft YaHei",sans-serif;background:#f8fafc;color:#0f172a}
*{box-sizing:border-box}body{margin:0;min-height:100vh;min-height:100dvh;display:grid;place-items:center;padding:24px}
main{text-align:center;width:min(100%,420px)}.mark{display:grid;place-items:center;margin:0 auto 24px;width:58px;height:58px;border:1px solid #e2e8f0;border-radius:16px;background:#fff;color:#64748b}
.mark svg{width:28px;height:28px}.code{margin:0;font-size:clamp(64px,16vw,96px);font-weight:750;line-height:1;letter-spacing:-.06em;font-variant-numeric:tabular-nums;color:#334155}
h1{font-size:clamp(20px,5vw,24px);font-weight:650;margin:20px 0 10px}p{font-size:14px;line-height:1.75;margin:0;color:#64748b}.brand{display:block;margin-top:36px;font-size:12px;letter-spacing:.06em;color:#64748b}
@media(prefers-color-scheme:dark){:root{background:#0f172a;color:#f1f5f9}.mark{background:#1e293b;border-color:#334155;color:#94a3b8}.code{color:#cbd5e1}p,.brand{color:#94a3b8}}
</style></head><body><main><div class="mark" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 8v4m0 4h.01"/></svg></div><div class="code" aria-hidden="true">{{.Code}}</div><h1>{{.Title}}</h1><p>{{.Description}}</p><span class="brand">PicHost</span></main></body></html>`))

func writeErrorHTML(w http.ResponseWriter,r *http.Request,status int){
 p,ok:=errorPage(status,prefersChinese(r));if !ok{return}
 h:=w.Header()
 for _,k:=range []string{"Content-Length","Content-Encoding","Content-Disposition","Content-Range","ETag","Last-Modified","Location","Accept-Ranges","Expires"}{h.Del(k)}
 h.Set("Content-Type","text/html; charset=utf-8")
 h.Set("Cache-Control","no-store")
 h.Set("X-Content-Type-Options","nosniff")
 h.Set("Referrer-Policy","no-referrer")
 h.Set("X-Robots-Tag","noindex, nofollow")
 h.Set("Content-Security-Policy","default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
 h.Add("Vary","Accept, Accept-Language, Sec-Fetch-Dest")
 w.WriteHeader(status)
 if r.Method!=http.MethodHead{_ = errorHTML.Execute(w,p)}
}

// Intercept only final error statuses for document requests. Never buffer
// successful responses or alter API responses, redirects or image streams.
type documentErrorWriter struct{
 http.ResponseWriter
 request *http.Request
 committed,handled bool
}
func(w *documentErrorWriter)Unwrap()http.ResponseWriter{return w.ResponseWriter}
func(w *documentErrorWriter)WriteHeader(status int){
 if w.committed{return}
 if status>=100&&status<200&&status!=101{w.ResponseWriter.WriteHeader(status);return}
 w.committed=true
 if _,ok:=errorPage(status,false);ok{w.handled=true;writeErrorHTML(w.ResponseWriter,w.request,status);return}
 w.ResponseWriter.WriteHeader(status)
}
func(w *documentErrorWriter)Write(p []byte)(int,error){
 if !w.committed{w.WriteHeader(http.StatusOK)}
 if w.handled{return len(p),nil}
 return w.ResponseWriter.Write(p)
}
