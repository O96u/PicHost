# API

在后台 API 页查看交互式说明。每用户一个 Token，完整值仅创建时可见。外部上传使用 Auth-Token 请求头或 multipart token 字段；管理权限 Token 只能管理自己的图片，管理后台接口需要管理员会话。

## 上传

```sh
curl -X POST https://pic.example.com/api/images/upload \\
  -H 'Auth-Token: YOUR_TOKEN' \\
  -F 'image=@demo.png' \\
  -F 'tagNames=["博客"]'
```

字段 image/file/files，最多 10 张；支持 tagNames、允许的 backendId。响应 items[0].url 是图片地址，items[0].key 是存储键。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | /api/images/upload | 上传 |
| GET | /api/images | 分页列表（limit 默认 30、最大 100） |
| GET | /api/images/search | q 搜索，支持分页 |
| GET | /api/images/count | 数量 |
| DELETE | /api/images?key=... | 删除（默认进回收站） |
| POST | /api/images/batch-delete | JSON keys 数组 |
| GET | /api/tags | 标签 |
| POST | /api/index.php | EasyImage 兼容上传 |
| GET | /api/health | 健康检查 |

列表支持 tagIds、tagMode、untagged、backendId。图片 URL 为 /images/YYYY/MM/随机ID.扩展名。错误使用 HTTP 状态码及 JSON error.code / error.message；未知 API 返回 404。

PicGo 自定义上传插件：POST /api/images/upload，文件字段 image，Auth-Token 请求头，取 items[0].url（具体表达式按插件）。实际客户端尚待验收。[Twikoo](./twikoo.md)。

## 客户端升级兼容

| 客户端 | 上传接口 | 鉴权 | 图片地址字段 |
| --- | --- | --- | --- |
| PicGo（自定义 HTTP 上传插件） | POST /api/images/upload | Auth-Token 请求头 | items[0].url |
| Twikoo（EasyImage 上传协议） | POST /api/index.php | multipart token | url |
| EasyImage 兼容客户端 | POST /api/index.php | multipart token | url |

三个客户端共用同一个个人 Token；仅上传权限即可。已通过原地迁移保留的个人 Token 可继续使用，无需更换接口。旧全局 Token 不迁移，需改用个人 Token；历史备份导入也需重新生成 Token。管理、列表和删除接口需管理权限，仅能操作本人图片。请使用管理域上传并直接采用响应中的图片域 URL，勿拼接路径。真实客户端及插件版本仍需实机确认。
