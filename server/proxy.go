package main
import (
 "errors"
 "net"
 "net/http"
 "strings"
)
func parseTrustedProxies(raw string)([]*net.IPNet,error){
 out:=[]*net.IPNet{}
 for _,v:=range strings.FieldsFunc(raw,func(r rune)bool{return r==','||r==' '||r=='\n'||r=='\t'}){
  if len(out)>=64{return nil,errors.New("Too many trusted proxy networks")}
  if ip:=net.ParseIP(v);ip!=nil{if ip.To4()!=nil{v+="/32"}else{v+="/128"}}
  _,n,e:=net.ParseCIDR(v);if e!=nil{return nil,errors.New("Invalid TRUSTED_PROXY_CIDRS")}
  ones,_:=n.Mask.Size();if ones==0{return nil,errors.New("Refusing to trust every proxy")}
  out=append(out,n)
 };return out,nil
}
func peerIP(r *http.Request)net.IP{host,_,e:=net.SplitHostPort(r.RemoteAddr);if e!=nil{host=r.RemoteAddr};return net.ParseIP(host)}
func(a *app) trustedIP(ip net.IP)bool{if ip==nil{return false};for _,n:=range a.trustedProxies{if n.Contains(ip){return true}};return false}
func(a *app) trustsPeer(r *http.Request)bool{return a.trustedIP(peerIP(r))}
func(a *app) ip(r *http.Request)string{
 peer:=peerIP(r);if peer==nil{return r.RemoteAddr};if !a.trustedIP(peer){return peer.String()}
 chain:=strings.Split(r.Header.Get("X-Forwarded-For"),",");if len(chain)>32{return peer.String()}
 current:=peer
 for i:=len(chain)-1;i>=0&&a.trustedIP(current);i--{v:=net.ParseIP(strings.TrimSpace(chain[i]));if v==nil{return peer.String()};current=v}
 return current.String()
}
