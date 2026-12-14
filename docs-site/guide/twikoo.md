# Twikoo / EasyImage

在 PicHost API 页生成仅上传 Token。Twikoo 使用 EasyImage 兼容上传地址 https://pic.example.com/api/index.php。服务端 multipart 字段为 image、token，响应 code=200、result=success、url。

```sh
curl -X POST https://pic.example.com/api/index.php -F 'image=@demo.png' -F 'token=YOUR_TOKEN'
```

Twikoo 具体配置以其对应版本说明为准。使用管理域上传，返回图片域直链。接口契约已通过自动测试，实际 Twikoo 客户端尚待验证。
