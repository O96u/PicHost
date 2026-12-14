# fnOS store readiness checklist

Package: pichost · Display: PicHost图床 · Distributor: muxui · Native x86_64 / ARM64.

## Automated package checks

- [x] Original RGBA PNG icon assets (64/256) bundled and checked against the package; desktop uses the same branded assets.
- [x] Manifest identity, architecture, numeric version mapping, description and version-specific changelog.
- [x] Ordinary package user/group; no root, Docker, default shared directory or public setup credentials.
- [x] Install/config/uninstall wizard JSON and callback executable modes checked.
- [x] Configurable port, secure offline administrator initialization, current-format update and default keep-data design.
- [x] Explicit data removal limited to validated application-private paths; no external storage or legacy data cleanup by package.
- [x] Owner-provided signing credentials required for public FPKs; unsigned CI artifacts are not public release assets.
- [ ] Confirm latest automated acceptance and signed artifacts on the release commit.

## Real-device and store gates (not verified by CI)

- [ ] Test x86_64 and ARM64 installation on actual supported fnOS versions; establish minimum version from evidence.
- [ ] Verify developer signature trust in App Center; check icon, description, changelog and desktop entry rendering.
- [ ] Install with default and custom ports; validate collision message, wizard-created administrator login, restart and settings.
- [ ] Upgrade a previous v2 FPK with existing images, users and configured port. Confirm data remains accessible.
- [ ] Verify v1 upgrade is blocked; backup/uninstall before fresh v2 installation.
- [ ] Test uninstall keep/delete choices on disposable data; reinstall after keep; verify actual system retention and absence of external deletion.
- [ ] Capture store screenshots and prepare privacy/description materials as required by the developer portal.
- [ ] Submit signed package in the owner's developer portal and resolve review feedback. No approval or minimum system version claimed.

References: official fnpack documentation https://developer.fnnas.com/docs/cli/fnpack/ ; Fonu implementation https://github.com/O96u/Fonu/tree/v3/packaging/fonu-fpk ; community documentation mirror https://github.com/ckcoding/fnnas-docs . Official portal could not be opened in the current review; checklist is not certification of current store requirements.
