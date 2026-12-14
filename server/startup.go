package main

import (
 "io/fs"
 "net/http"
 "strings"
 "sync"
)

// startupGate never dispatches requests to an incomplete application. The
// only public information before startup completes is the coarse stage.
type startupGate struct {
 mu sync.RWMutex
 stage string
 app http.Handler
}
func newStartupGate()*startupGate{return &startupGate{stage:"detecting"}}
func(g *startupGate)setStage(stage string){g.mu.Lock();defer g.mu.Unlock();g.stage=stage}
func(g *startupGate)publish(h http.Handler){g.mu.Lock();defer g.mu.Unlock();g.app=h;g.stage="ready"}
func(g *startupGate)ServeHTTP(w http.ResponseWriter,r *http.Request){
 g.mu.RLock();stage,h:=g.stage,g.app;g.mu.RUnlock()
 if h!=nil{h.ServeHTTP(w,r);return}
 if r.URL.Path=="/api/startup"&&(r.Method=="GET"||r.Method=="HEAD"){
  w.Header().Set("Cache-Control","no-store")
  jsonOut(w,200,M{"stage":stage});return
 }
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Retry-After","3")
 if (r.Method=="GET"||r.Method=="HEAD")&&r.URL.Path=="/favicon.png"{
  if raw,e:=fs.ReadFile(webFS,"web/favicon.png");e==nil{w.Header().Set("Content-Type","image/png");_,_=w.Write(raw);return}
 }
 if (r.Method=="GET"||r.Method=="HEAD")&&(r.URL.Path=="/"||strings.Contains(r.Header.Get("Accept"),"text/html"))&&!strings.HasPrefix(r.URL.Path,"/api/")&&!strings.HasPrefix(r.URL.Path,"/images/")&&!strings.HasPrefix(r.URL.Path,"/thumb/"){
  w.Header().Set("Content-Type","text/html; charset=utf-8")
  w.Header().Set("Content-Security-Policy","default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
  w.WriteHeader(http.StatusServiceUnavailable)
  if r.Method!="HEAD"{_,_=w.Write([]byte(startupHTML))}
  return
 }
 fail(w,503,"STARTUP_PENDING","PicHost is not ready")
}

const startupHTML = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>PicHost · Startup</title><link rel="icon" href="/favicon.png"><style>
:root{color-scheme:light dark;font-family:system-ui,sans-serif;background:#f7f9fb;color:#172536}
body{margin:0;min-height:100vh;display:grid;place-items:center}
main{box-sizing:border-box;width:min(440px,calc(100% - 32px));padding:32px;border:1px solid #dce3e8;background:#fff;border-radius:16px;text-align:center;box-shadow:0 12px 36px #1725360b}
img{width:64px;height:64px;object-fit:contain}h1{font-size:20px;margin:12px 0}p{font-size:14px;line-height:1.6;color:#536575} .track{height:5px;border-radius:99px;background:#e2ece8;overflow:hidden;margin:24px 0} .track:after{content:'';display:block;width:35%;height:100%;background:#00b86b;border-radius:99px;animation:move 1.6s ease-in-out infinite alternate}@keyframes move{to{transform:translateX(185%)}}main.failed .track{display:none}main.failed h1{color:#b42318}small{font-size:12px;color:#64748b}@media(prefers-color-scheme:dark){:root{background:#0e1726;color:#e2e8f0}main{background:#172233;border-color:#334155}p,small{color:#aab8c8}.track{background:#334155}main.failed h1{color:#fca5a5}}@media(prefers-reduced-motion:reduce){.track:after{animation:none}}
</style></head><body><main id="card"><img src="/favicon.png" alt="PicHost"><h1 id="title">PicHost 正在启动</h1><p id="stage" role="status" aria-live="polite">正在检测数据目录…</p><div class="track" aria-hidden="true"></div><p id="hint">请勿关闭服务或修改数据目录，完成后将自动进入系统。</p><small id="note">原始数据不会被主动删除。</small></main><script>
const en=!navigator.language.toLowerCase().startsWith('zh');
document.documentElement.lang=en?'en':'zh-CN';
const messages={detecting:['正在检测数据目录…','Checking existing data…'],snapshot:['正在备份旧数据库…','Creating a legacy database snapshot…'],accounts:['正在迁移账号、配置和存储…','Migrating accounts, settings and storage…'],images:['正在迁移并校验图片…','Migrating and checking images…'],verifying:['正在检查数据库完整性…','Checking database integrity…'],publishing:['正在启用已迁移的数据…','Activating migrated data…'],opening:['正在启动服务…','Starting the service…'],failed:['启动或升级失败，请检查容器日志及数据目录权限。','Startup or upgrade failed. Check the service logs and data directory permissions.']};
const el=id=>document.getElementById(id);
function show(stage){const failed=stage==='failed';el('card').classList.toggle('failed',failed);el('title').textContent=failed?(en?'PicHost startup failed':'PicHost 启动失败'):['snapshot','accounts','images','verifying','publishing'].includes(stage)?(en?'PicHost is upgrading':'PicHost 正在升级中'):(en?'PicHost is starting':'PicHost 正在启动');el('stage').textContent=(messages[stage]||messages.detecting)[en?1:0];el('hint').textContent=failed?(en?'Do not initialize a new site. Correct the problem and restart.':'请勿初始化新站点。处理问题后重新启动服务。'):(en?'Keep the service running. This page will reload automatically.':'请保持服务运行，完成后将自动进入系统。');el('note').textContent=en?'Original data is not intentionally deleted.':'原始数据不会被主动删除。'}
show('detecting');
async function poll(){try{const r=await fetch('/api/startup',{cache:'no-store'});if(r.status===404){location.reload();return}if(r.ok){const d=await r.json();if(d.stage==='ready'){location.reload();return}show(d.stage)}}catch{}setTimeout(poll,1500)}poll();
</script></body></html>`
