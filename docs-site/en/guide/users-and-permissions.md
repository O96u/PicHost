# Users and permissions

First administrator is created at setup; public registration is off by default. Admins manage users, roles, disabled state, passwords, quotas and storage bindings. Regular users manage their own images. Administrator sessions have broader access. Quota zero means unlimited; trash counts towards physical usage.

One token per account, generated manually, with upload-only or own-image management scope; it never grants admin access. Full value returned at generation only; scope can change and token can be revoked. Password change/reset or disabling revokes sessions and tokens. No global token or legacy secret login.
