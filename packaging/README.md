# Deployment and client integration

Beta builds use Go with embedded Nuxt SPA. Docker and native archives share the same Go source. Use a new data directory; v1 is archived in its own branch.

## Clients

PicGo custom web uploader: URL /api/images/upload, POST, file field image, header Auth-Token: YOUR_TOKEN, response URL items[0].url (the exact plugin's JSON path syntax may differ). Twikoo IMAGE_CDN=easyimage, IMAGE_CDN_URL points to /api/index.php and the configured API token. Actual plugin interoperability must be tested; these settings describe the server contract, not a bundled PicGo plugin.

Management operations require a manage token. The upload token is insufficient for listing/deleting. Encrypted site backup passwords are never stored. Use pichost restore-site ARCHIVE NEW_DIRECTORY and supply the password on stdin.

## Release gates

Version in package.json, server/main.go and tag must match. To publish a Beta/RC from v2, commit the matching version (including the v prefix) to `.github/release-preview.txt`; this explicit marker triggers release CI, or use the existing manual `publish_preview` input. Ordinary source pushes never publish. Preview publication requires exact-commit frontend, Go, acceptance, backup and legacy-upgrade checks; sustained load is not a gate. Tag builds run frontend and Go tests, build Linux binaries, create a draft release with checksums; publishing a release triggers multiarch Docker build. No workflow writes latest. fnOS public releases require signed x86_64 and ARM64 native FPKs. Acceptance CI uses unsigned internal packages only. Package ID `pichost`, display name `PicHost图床`, desktop ID `pichost.Application`, default port 6892 (avoid Fonu's 6893). No Docker or root required. The transparent 64×64 and 256×256 RGBA fnOS icons are resampled directly from app/assets/image/logo-light.png without a background tile. Product and documentation favicons use the same light and dark source artwork; no template icons or network download at build time. Follow the official fnpack documentation: https://developer.fnnas.com/docs/cli/fnpack/ .

### fnOS application description

The store/application-center description is maintained in [fnos/description.md](fnos/description.md), using the same small Markdown subset as Fonu: plain paragraphs and `- ` bullet items. The Python standard-library renderer escapes HTML, converts bullets to `• `, and joins lines with `<br />` for the single-line `desc` manifest field. It rejects empty descriptions and control characters. Both architectures and both signing modes render before fnpack runs, then verify the archived `desc` matches exactly. No extra runtime dependencies. Preview locally with `python3 packaging/fnos/manifest-description.py packaging/fnos/description.md`; run tests with `python3 packaging/fnos/test-manifest-description.py`. Actual app-center display still requires fnOS device validation.

### fnOS update summary

Maintain a release-specific `docs/releases/v<version>.md` with a short first prose paragraph after the title, followed by detailed sections. `fnos/manifest-changelog.py` extracts that paragraph, joins wrapped lines, removes Markdown link targets, bold markers and inline-code delimiters, and escapes HTML. Both architectures write a single-line `changelog` before signing and verify the archived value. Local/test builds without matching notes use a development-only fallback (never the previous release's notes); an existing invalid summary fails even in test builds. Public releases require valid matching notes (`FPK_REQUIRE_RELEASE_NOTES=1`), and reject missing summaries before signing. Preview with `python3 packaging/fnos/manifest-changelog.py docs/releases/v2.0.0-beta.5.md --required`; tests: `python3 packaging/fnos/test-manifest-changelog.py`. Actual fnOS presentation still requires a device check. Unsigned packaging checks run in acceptance; developer signing runs in the release workflow.

### fnOS installation and lifecycle

- Install the ordinary developer-signed FPK for the correct architecture. Choose an unused administration port (1024–65535; default 6892). Enter an administrator username, password and confirmation in the install wizard. The callback provisions the first administrator through the native executable using JSON on stdin, hashes the password immediately, and never stores plaintext or passes it on a command line. Reinstall preserves existing accounts. After installation, open the desktop entry and sign in.
- FPK always listens on IPv4 (TCP4) only, including custom ports; IPv6 clients can use a reverse proxy with IPv4 upstream. Runtime logs are capped at 10 MiB per file, with three archives (40 MiB total); existing oversized logs retain their newest 10 MiB. Docker logging is unchanged.
- To change the port, stop PicHost, open the application configuration wizard, enter an unused port, save, then start again. The port is validated and saved atomically in `TRIM_PKGETC/pichost.port`; the desktop entry is updated to match. No executable configuration is sourced. The default manifest port is advisory; startup checks the selected port. Python 3 and flock are required system utilities, not bundled runtimes.
- Current-format upgrades retain the database, local image files, backups and custom port; the upgrade callback reapplies the desktop entry. Known legacy layouts can be migrated; unrecognized or conflicting layouts are rejected. Backup before installing or upgrading. Reinstallation preserves existing port configuration.
- Uninstall defaults to keeping data (the package does not actively remove it; fnOS retention still requires a device test). Selecting delete explicitly removes only `TRIM_PKGVAR/data/current` (or the retained earlier preview directory), PicHost PID/log and `TRIM_PKGETC/pichost.port` after checking the app identity, canonical fnOS private paths, process state, symlinks and mounts. v1 legacy files and external/shared/cloud storage are never actively deleted. Downloaded backups are outside this scope. Failures are reported instead of claiming success.
- CI validates metadata, all four icons, executable lifecycle hooks, wizard defaults, native payload and checksums. Linux exercises install, custom port, start/stop, config, upgrade and retention; destructive tests use disposable directories. These checks do not establish app-center trust, real retention semantics or store approval.

### Developer signing and preview retention

Set `FNPACK_DEVELOPER_KEY` and `FNPACK_DEVELOPER_CERT` in PicHost Actions secrets (same names as Fonu; repository secrets are not shared automatically). The release workflow checks the key/certificate match and validity, signs both FPKs with official fnpack, and publishes only signed packages. Manual dispatch of GitHub Release v2 on the default development branch builds signed artifacts without publishing by default. Explicitly enable publish_preview to publish the current Beta/RC after exact-commit acceptance, notes validation and signing; Docker version-tag publication precedes automated preview retention. A version tag creates a draft after acceptance and signing pass. Publish a stable draft only after reviewing manual acceptance. No version-specific filename is hard-coded in the trigger. Signing keys are never committed. Missing signing material fails the build; unsigned acceptance artifacts are not published.

For local signing set absolute `FPK_KEY_FILE` and `FPK_CERT_FILE`, then run `bash packaging/build-fpk.sh x86_64` or `arm64` after `bash packaging/build-linux.sh`. Internal unsigned builds require explicit `--nosign`.

Beta and RC each retain their newest published version per major/minor line, following Fonu. Stable publication removes previews of that stable core only. Old stable releases and drafts are retained; cleanup happens only after a successful published release with both signed FPKs and checksums.

The registered ID matches v1. Back up legacy data and follow the upgrade guide; never overwrite the original database. The native Go app uses the separate `TRIM_PKGVAR/data/current` (or the retained earlier preview directory) directory. Docker uses `/data` and retains the original mount. Real fnOS installation and developer signature trust still require device verification.

## Local verification

Check first-run setup, login, upload, image URL, gallery, token scopes, backup, restore, mobile UI, storage, and container health. A passing build is not a full regression test.
