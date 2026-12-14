# FAQ

**Upgrade from v1?** No. Fresh data directory; v1 database/archive unsupported. Keep the old instance until the current release is validated.

**Forgot password or verification locked out?** An admin session can reset another account. No reset-password, slider or clear-domains CLI. Test verification/domain settings before enabling them on the only administrator account.

**Retrieve token?** Only a hash is stored. Regenerate if lost; the previous token stops working.

**Online site restore?** No, use restore-site to a nonexistent directory, see [Storage](./storage.md).

**Production ready?** Beta. Automated acceptance passed; live device/provider/client validation remains pending.
