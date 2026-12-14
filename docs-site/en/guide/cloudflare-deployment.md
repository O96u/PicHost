# Cloudflare

The PicHost Go server cannot run as a Worker. Use R2 via the S3-compatible backend with endpoint https://ACCOUNT_ID.r2.cloudflarestorage.com, region auto, bucket and restricted access credentials. Live R2 account validation is pending.

The separate Workers implementation remains on the [cloudflare branch](https://github.com/O96u/PicHost/tree/cloudflare). Its data is not interchangeable with the current version.
