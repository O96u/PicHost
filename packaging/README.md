# v2 deployment and client integration

Beta builds use Go with embedded Nuxt SPA. Docker and native archives share the same Go source. Use a new data directory; v1 is archived in its own branch.

## Clients

PicGo custom web uploader: URL /api/images/upload, POST, file field image, header Auth-Token: YOUR_TOKEN, response URL items[0].url (the exact plugin's JSON path syntax may differ). Twikoo IMAGE_CDN=easyimage, IMAGE_CDN_URL points to /api/index.php and the configured API token. Actual plugin interoperability must be tested; these settings describe the server contract, not a bundled PicGo plugin.

Management operations require a manage token. The upload token is insufficient for listing/deleting. Encrypted site backup passwords are never stored. Use pichost restore-site ARCHIVE NEW_DIRECTORY and supply the password on stdin.

## Release gates

Version in package.json, server/main.go and tag must match. Tag builds run frontend and Go tests, build Linux binaries, create a draft release with checksums; publishing a v2 release triggers multiarch Docker build. No workflow writes latest. fnOS unsigned test packages are built in acceptance CI using official fnpack; signing and real device verification remain manual; signing keys are not stored here. The generated template supplies icons until final branded assets are prepared. Use separate port 6893 and appname pichost-v2. Follow the fnOS official app framework and fnpack documentation: https://developer.fnnas.com/docs/cli/fnpack/ .

## Local verification

Check first-run setup, login, upload, image URL, gallery, token scopes, backup, restore, mobile UI, storage, and container health. A passing build is not a full regression test.
