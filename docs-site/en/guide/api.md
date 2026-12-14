# API

The in-app API page provides interactive examples. One personal token per user, full value at generation only. Use Auth-Token or multipart token for upload; management tokens access only their owner's images. Admin endpoints require administrator session.

```sh
curl -X POST https://pic.example.com/api/images/upload \\
  -H 'Auth-Token: YOUR_TOKEN' \\
  -F 'image=@demo.png' \\
  -F 'tagNames=["blog"]'
```

File fields image/file/files, maximum ten files; tagNames and permitted backendId supported. Response items[0].url is delivery URL and items[0].key is storage key.

| Method | Path | Purpose |
| --- | --- | --- |
| POST | /api/images/upload | Upload |
| GET | /api/images | List (limit 30 default, 100 max) |
| GET | /api/images/search | q search |
| GET | /api/images/count | Count |
| DELETE | /api/images?key=... | Delete (trash by default) |
| POST | /api/images/batch-delete | JSON keys array |
| GET | /api/tags | Tags |
| POST | /api/index.php | EasyImage compatible |
| GET | /api/health | Health |

Filter by tagIds, tagMode, untagged, backendId. Delivery paths include /images/YYYY/MM/random.extension. Errors use HTTP status and JSON error.code/error.message. Unknown API returns 404.

PicGo custom upload: POST /api/images/upload, file field image, Auth-Token header, extract items[0].url (plugin-specific syntax). Actual client validation is pending. See [Twikoo](./twikoo.md).

## Client upgrade compatibility

| Client | Upload endpoint | Authentication | URL field |
| --- | --- | --- | --- |
| PicGo (custom HTTP uploader) | POST /api/images/upload | Auth-Token header | items[0].url |
| Twikoo (EasyImage protocol) | POST /api/index.php | multipart token | url |
| EasyImage-compatible client | POST /api/index.php | multipart token | url |

Use one personal token with upload scope for all three. A personal token preserved by in-place migration can continue working with the existing endpoint. Legacy global tokens and tokens from historical archive imports require replacement. Management, listing and deletion require manage-own-images scope. Upload to the management domain and use the returned delivery URL verbatim. Real clients and plugin versions still require device testing.
