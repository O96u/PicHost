# Twikoo / EasyImage

Generate an upload-only token. Use https://pic.example.com/api/index.php as the EasyImage endpoint. Multipart fields image and token; response code=200, result=success, url.

```sh
curl -X POST https://pic.example.com/api/index.php -F 'image=@demo.png' -F 'token=YOUR_TOKEN'
```

Follow the configuration documentation for your Twikoo version. Upload to the management host, receive image-host URL. Server contract tests passed; actual client validation remains pending.

This is a single-image upload compatibility endpoint, not the EasyImage admin API; deletion links are not provided. Personal tokens preserved by in-place migration remain usable; global tokens and archive imports require a new personal token. Do not expose tokens in public frontend pages or image URLs.
