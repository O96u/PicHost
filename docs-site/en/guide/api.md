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
