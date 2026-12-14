# Cloudflare

PicHost 是 Go 服务，不能直接部署为 Cloudflare Worker。可使用 R2 的 S3 兼容接口作为后端：Endpoint 为 https://ACCOUNT_ID.r2.cloudflarestorage.com、Region 为 auto，配置桶及受限的 Access Key / Secret。

Cloudflare Workers 专用实现仍保留在 [cloudflare 分支](https://github.com/O96u/PicHost/tree/cloudflare)，使用该分支自己的说明。它与当前版本数据格式不互通。真实 R2 账号验收尚待完成。
