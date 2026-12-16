package main
import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "fmt"
 "mime/multipart"
 "net/http"
 "net/url"
 "os"
 "strings"
 "sync"
 "time"
)
type telegramDeleteError struct { reason string; permanent bool }
func(e *telegramDeleteError) Error() string {return "Telegram delete: "+e.reason}

type telegramRef struct { FileID string `json:"file_id"`; MessageID int64 `json:"message_id"`; ChatID int64 `json:"chat_id,omitempty"` }
var telegramClients=struct{sync.Mutex;clients map[string]*http.Client}{clients:map[string]*http.Client{}}
func (b backend) tgClient()*http.Client{
 if b.Config.APIProxyURL==""{return remoteHTTP}
 telegramClients.Lock();defer telegramClients.Unlock();key:=b.Config.APIProxyURL;if c:=telegramClients.clients[key];c!=nil{return c}
 if len(telegramClients.clients)>=32{for k,c:=range telegramClients.clients{c.CloseIdleConnections();delete(telegramClients.clients,k);break}}
 u,_:=url.Parse(key);tr:=remoteTransport();tr.Proxy=http.ProxyURL(u)
 c:=&http.Client{Transport:tr,Timeout:90*time.Second,CheckRedirect:remoteHTTP.CheckRedirect};telegramClients.clients[key]=c;return c
}
func (b backend) tgCall(ctx context.Context,method,contentType string,body io.Reader,out any)error{
 req,e:=http.NewRequestWithContext(ctx,"POST","https://api.telegram.org/bot"+b.Secret.BotToken+"/"+method,body);if e!=nil{return errors.New("Telegram request invalid")};req.Header.Set("Content-Type",contentType)
 client:=b.tgClient()
 resp,e:=client.Do(req);if e!=nil{if method=="deleteMessage"{return &telegramDeleteError{reason:"Telegram network request failed or timed out"}};return errors.New("Telegram request failed")};defer resp.Body.Close()
 var result struct{OK bool; Result json.RawMessage; Description string; ErrorCode int `json:"error_code"`}
 if e=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&result);e!=nil||!result.OK||resp.StatusCode!=200{
  if method=="deleteMessage"&&e==nil&&!result.OK{
   desc:=strings.ToLower(result.Description)
   if result.ErrorCode==400&&strings.Contains(desc,"message to delete not found"){if v,ok:=out.(*bool);ok{*v=true};return nil}
   if result.ErrorCode==400&&strings.Contains(desc,"message can\u0027t be deleted"){return &telegramDeleteError{reason:"message cannot be deleted (Telegram time limit or message restrictions)",permanent:true}}
   if result.ErrorCode==403||result.ErrorCode==401||strings.Contains(desc,"not enough rights")||strings.Contains(desc,"chat not found"){return &telegramDeleteError{reason:"bot permissions, credentials or chat access rejected"}}
   return &telegramDeleteError{reason:fmt.Sprintf("API rejected request (code %d)",result.ErrorCode)}
  };return errors.New("Telegram API rejected request")
 }
 if out!=nil{return json.Unmarshal(result.Result,out)};return nil
}
func (b backend) tgJSON(ctx context.Context,method string,body M,out any)error{raw,_:=json.Marshal(body);return b.tgCall(ctx,method,"application/json",bytes.NewReader(raw),out)}
func (b backend) telegramPut(ctx context.Context,key string,f staged)(string,error){
 in,e:=os.Open(f.path);if e!=nil{return "",e};defer in.Close()
 pr,pw:=io.Pipe();mw:=multipart.NewWriter(pw);defer pr.Close()
 go func(){e:=mw.WriteField("chat_id",b.Config.ChatID);if e==nil{e=mw.WriteField("caption",key)};if e==nil{e=mw.WriteField("disable_content_type_detection","true")};if e==nil{var p io.Writer;p,e=mw.CreateFormFile("document",f.name);if e==nil{_,e=io.Copy(p,in)}};if e==nil{e=mw.Close()};_ = pw.CloseWithError(e)}()
 var msg struct{MessageID int64 `json:"message_id"`; Chat struct{ID int64 `json:"id"`} `json:"chat"`; Document struct{FileID string `json:"file_id"`} `json:"document"`}
 e=b.tgCall(ctx,"sendDocument",mw.FormDataContentType(),pr,&msg);if e!=nil{return "",e}
 if msg.MessageID<=0||msg.Document.FileID==""{
  // Do not accept photo/sticker variants: Telegram may have transformed the original bytes.
  // Clean up the newly sent message when its identifier is available, without retrying the upload.
  if msg.MessageID>0{cleanup,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel();if err:=b.tgJSON(cleanup,"deleteMessage",M{"chat_id":b.Config.ChatID,"message_id":msg.MessageID},nil);err!=nil{return "",errors.New("Telegram returned non-document media; cleanup failed")}}
  return "",errors.New("Telegram returned no usable document reference")
 }
 raw,_:=json.Marshal(telegramRef{FileID:msg.Document.FileID,MessageID:msg.MessageID,ChatID:msg.Chat.ID});return string(raw),nil
}
func (b backend) telegramRemove(ctx context.Context,ref string)error{
 var t telegramRef;if e:=json.Unmarshal([]byte(ref),&t);e!=nil||t.MessageID<=0{return &telegramDeleteError{reason:"invalid stored message reference",permanent:true}}
 var chat any=b.Config.ChatID
 if t.ChatID!=0{chat=t.ChatID}
 var deleted bool
 if err:=b.tgJSON(ctx,"deleteMessage",M{"chat_id":chat,"message_id":t.MessageID},&deleted);err!=nil{return err}
 // The already-absent case is also returned successfully by tgCall.
 if !deleted{return errors.New("Telegram did not confirm message deletion")}
 return nil
}
func (b backend) telegramOpen(ctx context.Context,ref string)(io.ReadCloser,error){
 var t telegramRef;if e:=json.Unmarshal([]byte(ref),&t);e!=nil||t.FileID==""{return nil,errors.New("Invalid Telegram reference")}
 var info struct{Path string `json:"file_path"`}
 if e:=b.tgJSON(ctx,"getFile",M{"file_id":t.FileID},&info);e!=nil{return nil,e}
 if info.Path==""||strings.ContainsAny(info.Path,"?#\\")||strings.Contains(info.Path,"..")||strings.HasPrefix(info.Path,"/"){return nil,errors.New("Invalid Telegram file path")}
 req,e:=http.NewRequestWithContext(ctx,"GET","https://api.telegram.org/file/bot"+b.Secret.BotToken+"/"+info.Path,nil);if e!=nil{return nil,errors.New("Invalid Telegram download")}
 client:=b.tgClient();resp,e:=client.Do(req);if e!=nil{return nil,errors.New("Telegram download failed")};if resp.StatusCode!=200{resp.Body.Close();return nil,errors.New("Telegram download failed")};return resp.Body,nil
}
// Read-only permission inspection. Channel deletion permission is checked
// separately from connectivity and does not guarantee deletion of old messages.
func (b backend) telegramPermissions(ctx context.Context)(bool,error){
 var me struct{ID int64 `json:"id"`}
 if e:=b.tgJSON(ctx,"getMe",M{},&me);e!=nil||me.ID<=0{return false,errors.New("Telegram bot identity unavailable")}
 var chat struct{Type string `json:"type"`}
 if e:=b.tgJSON(ctx,"getChat",M{"chat_id":b.Config.ChatID},&chat);e!=nil{return false,errors.New("Telegram chat unavailable")}
 if chat.Type=="private"{return true,nil}
 if chat.Type!="channel"&&chat.Type!="group"&&chat.Type!="supergroup"{return false,errors.New("Telegram chat type unavailable")}
 var member struct{
  Status string `json:"status"`
  CanDelete bool `json:"can_delete_messages"`
  CanPost bool `json:"can_post_messages"`
 }
 if e:=b.tgJSON(ctx,"getChatMember",M{"chat_id":b.Config.ChatID,"user_id":me.ID},&member);e!=nil{return false,errors.New("Telegram bot permissions unavailable")}
 if member.Status=="creator"{return true,nil}
 if member.Status=="left"||member.Status=="kicked"{return false,errors.New("Telegram bot is not a chat member")}
 if chat.Type=="channel"&&(member.Status!="administrator"||!member.CanPost){return false,errors.New("Telegram bot requires channel posting permission")}
 return member.Status=="administrator"&&member.CanDelete,nil
}
func (b backend) telegramTest(ctx context.Context)error{if e:=b.tgJSON(ctx,"getMe",M{},nil);e!=nil{return e};return b.tgJSON(ctx,"getChat",M{"chat_id":b.Config.ChatID},nil)}
