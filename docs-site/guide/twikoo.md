# Twikoo / EasyImage

在 PicHost API 页生成仅上传 Token。Twikoo 使用 EasyImage 兼容上传地址 https://pic.example.com/api/index.php。服务端 multipart 字段为 image、token，响应 code=200、result=success、url。

```sh
curl -X POST https://pic.example.com/api/index.php -F 'image=@demo.png' -F 'token=YOUR_TOKEN'
```

Twikoo 具体配置以其对应版本说明为准。使用管理域上传，返回图片域直链。接口契约已通过自动测试，实际 Twikoo 客户端尚待验证。

EasyImage 兼容接口只支持单张上传，不提供 EasyImage 后台或删除链接。原地升级保留的个人 Token 可继续使用；旧全局 Token 或历史备份导入需重新生成个人 Token。请勿将 Token 放进公开的前端页面或图片 URL。
