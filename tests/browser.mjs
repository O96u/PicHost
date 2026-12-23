import { createRequire } from 'node:module'
import assert from 'node:assert/strict'
import { mkdirSync } from 'node:fs'

const require = createRequire(process.env.PLAYWRIGHT_ROOT + '/package.json')
const { chromium } = require('playwright')

const base = 'http://127.0.0.1:6892'
const browser = await chromium.launch({ headless: true })
const context = await browser.newContext({ viewport: { width: 1280, height: 900 }, locale: 'zh-CN' })
const page = await context.newPage()
const errors = []
page.on('pageerror', (error) => {
  errors.push(error.message)
  console.error('Browser page error:', error.stack)
})
page.on('console', (message) => {
  if (message.type() === 'error') console.error('Browser console:', message.text())
})
mkdirSync('browser-results', { recursive: true })

async function request(path, options = {}) {
  const response = await context.request.fetch(base + path, options)
  assert.ok(response.ok(), path + ': ' + response.status() + ' ' + await response.text())
  return response.json()
}

try {
  await page.goto(base)
  await page.waitForURL('**/setup')
  await page.locator('link[rel=icon][href="/favicon.png"]').waitFor({ state: 'attached' })
  for (const icon of ['favicon.png', 'favicon-dark.png', 'favicon.ico']) {
    const response = await context.request.get(base + '/' + icon)
    assert.ok(response.ok(), 'favicon missing: ' + icon)
    if (icon.endsWith('.png')) {
      const bytes = await response.body()
      assert.equal(bytes.readUInt32BE(16), 64)
      assert.equal(bytes.readUInt32BE(20), 64)
      assert.equal(bytes[25], 6)
    }
  }
  await page.locator('#setup-username').fill('browser_admin')
  await page.locator('#setup-password').fill('BrowserTest-12345!')
  await page.locator('#setup-confirm').fill('BrowserTest-12345!')
  const setup = page.waitForResponse(r => r.url().endsWith('/api/setup') && r.request().method() === 'POST')
  await page.locator('form button[type=submit]').click()
  assert.equal((await setup).status(), 200)
  await page.waitForURL(base + '/')
  await page.locator('input[type=file]').first().waitFor({ state: 'attached' })
  // The preferences panel must size itself to all controls at every viewport.
  for (const width of [1280, 768, 390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    await page.getByTestId('upload-preferences-open').click()
    const panel = page.getByTestId('upload-preferences')
    await panel.waitFor()
    await page.getByTestId('upload-preferences-retention').waitFor()
    assert.equal(await page.locator('input[type=file]').count(), 0, 'hidden uploader must not intercept input')
    const layout = await panel.evaluate((el) => {
      const bounds = el.getBoundingClientRect()
      const controls = [...el.querySelectorAll('[data-testid="upload-preferences-retention"], [data-testid="upload-preferences-quality"], [data-testid="upload-preferences-copy-formats"]')]
      return {
        count: controls.length,
        contained: controls.every((control) => {
          const rect = control.getBoundingClientRect()
          return rect.bottom <= bounds.bottom + 1 && rect.right <= bounds.right + 1 && rect.left >= bounds.left - 1
        }),
        noOverflow: document.documentElement.scrollWidth <= window.innerWidth + 2
      }
    })
    assert.equal(layout.count, 3)
    assert.ok(layout.contained, 'preferences controls clipped at ' + width)
    assert.ok(layout.noOverflow, 'preferences page overflow at ' + width)
    await page.screenshot({ path: 'browser-results/upload-preferences-' + width + '.png', fullPage: true })
    await page.getByTestId('upload-preferences-back').click()
    await page.getByTestId('upload-preferences-open').waitFor()
    await panel.waitFor({ state: 'detached' })
  }
  await page.setViewportSize({ width: 1280, height: 900 })
  // Review compression before any upload; the default keeps full resolution.
  await page.getByTestId('upload-preferences-open').click()
  await page.getByTestId('client-compression-enabled').click()
  await page.getByTestId('upload-preferences-back').click()
  const widePNG = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 3000
    canvas.height = 256
    const ctx = canvas.getContext('2d')
    ctx.fillStyle = '#1677ff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  await page.locator('input[type=file]').first().setInputFiles({ name: 'compression-review.png', mimeType: 'image/png', buffer: Buffer.from(widePNG, 'base64') })
  await page.getByTestId('upload-compression-confirm').waitFor()
  assert.match(await page.getByTestId('upload-compression-dimensions').innerText(), /3000 × 256 → 3000 × 256/)
  assert.equal((await request('/api/images')).total, 0, 'no upload before review confirmation')
  await page.getByTestId('upload-compression-cancel').click()
  await page.getByTestId('upload-compression-confirm').waitFor({ state: 'detached' })
  assert.equal((await request('/api/images')).total, 0, 'cancelled compression must not upload')
  await page.locator('input[type=file]').first().setInputFiles({ name: 'compression-confirm.png', mimeType: 'image/png', buffer: Buffer.from(widePNG, 'base64') })
  await page.getByTestId('upload-compression-confirm').waitFor()
  const convertedUpload = page.waitForResponse(r => r.url().endsWith('/api/images/upload') && r.request().method() === 'POST')
  await page.getByTestId('upload-compression-confirm').click()
  const converted = await (await convertedUpload).json()
  assert.equal(converted.items.length, 1)
  assert.equal(converted.items[0].contentType, 'image/webp')
  assert.equal(converted.items[0].width, 3000)
  assert.equal(converted.items[0].height, 256)
  assert.ok(converted.items[0].size < Buffer.from(widePNG, 'base64').length, 'conversion must reduce file size')
  const convertedKey = encodeURIComponent(converted.items[0].key)
  await request('/api/images?key=' + convertedKey, { method: 'DELETE' })
  await request('/api/images/trash?key=' + convertedKey, { method: 'DELETE' })
  await page.reload()
  await page.getByTestId('upload-preferences-open').click()
  await page.getByTestId('client-compression-enabled').click()
  await page.getByTestId('upload-preferences-back').click()
  // One known-valid PNG fixture. Use a browser-generated image to avoid relying on base64 snippets.
  const png = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 32
    const ctx = canvas.getContext('2d')
    ctx.fillStyle = '#1677ff'
    ctx.fillRect(0, 0, 32, 32)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  const upload = page.waitForResponse(r => r.url().endsWith('/api/images/upload') && r.request().method() === 'POST')
  await page.locator('input[type=file]').first().setInputFiles({ name: 'browser-test.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64') })
  const result = await (await upload).json()
  assert.equal(result.items.length, 1)
  const key = result.items[0].key
  await page.getByText('browser-test.png', { exact: true }).first().waitFor()
  await page.goto(base + '/gallery')
  await page.getByText('browser-test.png', { exact: true }).first().waitFor()
  const cardActions = page.getByTestId('gallery-card-actions').first()
  await cardActions.waitFor()
  const actionButtons = cardActions.getByRole('button')
  assert.equal(await actionButtons.count(), 3)
  for (const button of await actionButtons.all()) {
    await button.hover()
    assert.equal(await button.evaluate(el => getComputedStyle(el).cursor), 'pointer', 'gallery action cursor')
  }
  for (const width of [1280, 390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    await page.getByTestId('image-open-preview').filter({ visible: true }).first().click()
    const details = page.getByTestId('image-details-body')
    await details.waitFor()
    assert.equal(await page.getByTestId('image-details-info').getByTestId('image-details-links').count(), 1, 'links belong to the information column')
    await page.getByTestId('image-details-edit').click()
    await page.getByTestId('expiry-scheduled').click()
    await page.getByTestId('expiry-editor').waitFor()
    assert.equal(await details.locator('input[type="datetime-local"]').count(), 0)
    assert.ok(await details.evaluate(el => el.scrollWidth <= el.clientWidth + 2), 'image details overflow: ' + width)
    await page.getByTestId('expiry-confirm').click()
    await page.getByTestId('expiry-editor').waitFor({ state: 'detached' })
    await page.screenshot({ path: 'browser-results/image-details-' + width + '.png', fullPage: true })
    if (width === 1280 || width === 320) {
      if (width === 320) await page.getByTestId('expiry-unlimited').click()
      const saved = page.waitForResponse(r => r.url().includes('/api/images/details') && r.request().method() === 'PATCH')
      await page.getByTestId('image-details-save').click()
      assert.equal((await saved).status(), 200)
      await details.waitFor({ state: 'hidden' })
      const updated = await request('/api/images')
      const item = updated.items.find(image => image.key === key)
      if (width === 1280) assert.ok(Date.parse(item.expiresAt) > Date.now(), 'future expiry saved')
      else assert.ok(!item.expiresAt, 'unlimited expiry saved')
      await page.getByText('browser-test.png', { exact: true }).filter({ visible: true }).first().waitFor()
    } else {
      await page.keyboard.press('Escape')
      await details.waitFor({ state: 'hidden' })
    }
  }
  await page.setViewportSize({ width: 1280, height: 900 })
  const list = await request('/api/images')
  assert.equal(list.total, 1)
  const image = await context.request.get(result.items[0].url)
  assert.ok(image.ok())
  assert.equal(image.headers()['content-type'], 'image/png')
  await request('/api/images?key=' + encodeURIComponent(key), { method: 'DELETE' })
  assert.equal((await context.request.get(result.items[0].url)).status(), 404)
  assert.equal((await request('/api/images/trash')).total, 1)
  await page.getByTestId('open-trash').click()
  await page.getByTestId('trash-dialog').getByText('browser-test.png', { exact: true }).waitFor()
  assert.equal(await page.getByTestId('trash-pagination').count(), 0)
  const restored = page.waitForResponse(r => r.url().endsWith('/api/images/trash/restore') && r.request().method() === 'POST')
  await page.getByTestId('trash-restore-item').click()
  assert.equal((await restored).status(), 200)
  await page.getByTestId('trash-empty').waitFor()
  assert.equal(await page.getByTestId('trash-pagination').count(), 0)
  await page.screenshot({ path: 'browser-results/trash-empty.png', fullPage: true })
  await page.keyboard.press('Escape')
  await page.getByTestId('trash-dialog').waitFor({ state: 'hidden' })
  assert.ok((await context.request.get(result.items[0].url)).ok())
  for (const [route, endpoint] of [['/api', '/api/user/api-token'], ['/storage', '/api/admin/storage'], ['/settings?tab=users', '/api/admin/users'], ['/settings?tab=basic', '/api/settings'], ['/settings?tab=about', '/api/admin/runtime'], ['/settings?tab=upload', '/api/settings'], ['/settings?tab=maintenance', '/api/settings'], ['/settings?tab=access', '/api/settings'], ['/settings?tab=logs', '/api/logs']]) {
    console.log('Checking page:', route, endpoint)
    const loaded = page.waitForResponse(r => r.url().includes(endpoint) && r.request().method() === 'GET')
    const navigation = await page.goto(base + route)
    assert.equal(navigation?.status(), 200, route + ' navigation')
    assert.equal((await loaded).status(), 200, endpoint)
    if (route === '/storage') {
      await page.getByTestId('encrypted-backup-card').waitFor()
      const backupButtonIds = ['image-backup-start', 'encrypted-backup-create', 'encrypted-backup-verify', 'remote-backup-copy', 'backup-audit', 'backup-database-check']
      // Compare the actual rendered text size and control height, not just props.
      const sizes = await Promise.all(backupButtonIds.map(async (id) => {
        const button = page.getByTestId(id)
        await button.waitFor()
        return button.evaluate(el => ({ font: getComputedStyle(el).fontSize, height: el.getBoundingClientRect().height }))
      }))
      for (const size of sizes.slice(1)) {
        assert.equal(size.font, sizes[0].font, 'backup action font size')
        assert.ok(Math.abs(size.height - sizes[0].height) <= 1, 'backup action height')
      }
      const desktopFirst = await page.getByTestId('encrypted-backup-card').boundingBox()
      const desktopSecond = await page.getByTestId('remote-backup-card').boundingBox()
      assert.ok(desktopFirst && desktopSecond && desktopSecond.x >= desktopFirst.x + desktopFirst.width - 1, 'desktop backup cards should be side by side')
      assert.equal(await page.getByText('支持的存储后端', { exact: true }).count(), 0)
      await page.getByRole('button', { name: '添加存储', exact: true }).click()
      await page.getByTestId('storage-endpoint').fill('https://account.r2.cloudflarestorage.com')
      await page.locator('input[name=storage-serving-mode][value=public]').check()
      const quotaSwitch = page.getByTestId('storage-quota-enabled')
      assert.equal(await quotaSwitch.getAttribute('aria-checked'), 'false')
      await quotaSwitch.click()
      assert.ok(await page.getByRole('button', { name: '保存', exact: true }).isDisabled())
      await quotaSwitch.click()
      const publicUrl = page.getByTestId('storage-public-url')
      await publicUrl.fill('https://account.r2.cloudflarestorage.com')
      assert.ok(await page.getByRole('button', { name: '保存', exact: true }).isDisabled())
      await publicUrl.fill('https://cdn.example.com')
      await page.getByText('https://cdn.example.com/images/2026/01/example.png', { exact: true }).waitFor()
      await page.screenshot({ path: 'browser-results/storage-public.png', fullPage: true })
      await page.locator('input[name=storage-serving-mode][value=proxy]').check()
      assert.equal(await publicUrl.count(), 0)
      await page.getByRole('button', { name: '取消', exact: true }).click()
    }
    if (route === '/settings?tab=basic') {
      const name = page.locator('input[data-testid=site-name], [data-testid=site-name] input')
      await name.waitFor()
      assert.equal(await name.inputValue(), 'PicHost')
      assert.equal(await page.getByText('运行信息', { exact: true }).count(), 0)
      assert.ok(await page.getByTestId('basic-save').isDisabled())
      await name.fill('Browser PicHost')
      await page.getByTestId('brand-logo-file').setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64') })
      await page.getByTestId('brand-favicon-file').setInputFiles({ name: 'favicon.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64') })
      await page.locator('[data-testid=brand-logo-reset]:enabled').waitFor()
      await page.locator('[data-testid=brand-favicon-reset]:enabled').waitFor()
      const updated = page.waitForResponse(r => r.url().endsWith('/api/settings') && r.request().method() === 'PATCH')
      await page.getByTestId('basic-save').click()
      assert.ok((await updated).ok())
      await page.locator('header img[src^="/api/site/logo"]').first().waitFor({ state: 'attached' })
      await page.locator('link[rel=icon][href^="/api/site/favicon"]').waitFor({ state: 'attached' })
      assert.equal((await request('/api/site/branding')).siteName, 'Browser PicHost')
      await page.reload()
      await name.waitFor()
      assert.equal(await name.inputValue(), 'Browser PicHost')
      await name.fill('PicHost')
      await page.getByTestId('brand-logo-reset').click()
      await page.getByTestId('brand-favicon-reset').click()
      const reset = page.waitForResponse(r => r.url().endsWith('/api/settings') && r.request().method() === 'PATCH')
      await page.getByTestId('basic-save').click()
      assert.ok((await reset).ok())
      await page.locator('link[rel=icon][href="/favicon.png"]').waitFor({ state: 'attached' })
      assert.equal((await request('/api/site/branding')).logoUrl, '')
    }
    if (route === '/settings?tab=about') await page.getByText('运行信息', { exact: true }).waitFor()
    if (route === '/settings?tab=upload') await page.getByText('服务端图片处理', { exact: true }).waitFor()
    if (['/settings?tab=users', '/settings?tab=maintenance', '/settings?tab=access'].includes(route)) {
      await page.getByTestId('settings-section').first().waitFor()
      const gap = await page.evaluate(() => {
        const header = document.querySelector('[data-testid="settings-page-header"]')
        const section = document.querySelector('[data-testid="settings-section"]')
        return section.getBoundingClientRect().top - header.getBoundingClientRect().bottom
      })
      assert.ok(Math.abs(gap - 24) <= 1, 'settings header gap: ' + route + ' (' + gap + 'px)')
    }
    if (route === '/settings?tab=maintenance') {
      await page.getByText('回收站保留天数', { exact: true }).waitFor()
      assert.ok(await page.getByRole('button', { name: '保存设置' }).isDisabled())
    }
    if (route === '/settings?tab=logs') {
      const start = page.getByRole('button', { name: '开始日期', exact: true })
      await start.click()
      await page.getByRole('button', { name: '今天', exact: true }).waitFor()
      await page.screenshot({ path: 'browser-results/log-calendar.png', fullPage: true })
      const selectedDate = page.waitForResponse(r => r.url().includes('/api/logs?') && new URL(r.url()).searchParams.has('from'))
      await page.getByRole('button', { name: '今天', exact: true }).click()
      assert.equal((await selectedDate).status(), 200)
      await start.click()
      const clearedDate = page.waitForResponse(r => r.url().includes('/api/logs?') && !new URL(r.url()).searchParams.has('from'))
      await page.getByRole('button', { name: '清除', exact: true }).click()
      assert.equal((await clearedDate).status(), 200)
    }
    if (route === '/settings?tab=users') {
      await page.getByRole('button', { name: '创建用户', exact: true }).click()
      await page.getByRole('dialog').waitFor()
      // Measure all controls in one layout frame. Sequential boundingBox calls
      // can sample different points in the modal's entrance animation.
      const fields = ['account-username', 'account-role', 'account-quota', 'account-storage']
      for (const field of fields) await page.getByTestId(field).waitFor({ state: 'visible' })
      await page.evaluate(() => document.fonts.ready)
      const alignment = await page.waitForFunction((ids) => {
        const nodes = ids.map(id => document.querySelector('[data-testid="' + id + '"]'))
        if (nodes.some(node => !node)) return false
        const [username, role, quota, storage] = nodes.map(node => node.getBoundingClientRect())
        if ([username, role, quota, storage].some(rect => rect.width <= 0 || rect.height <= 0)) return false
        const usernameRole = Math.abs(username.y - role.y)
        const quotaStorage = Math.abs(quota.y - storage.y)
        // Keep the original two-pixel tolerance and verify distinct columns.
        if (usernameRole > 2 || quotaStorage > 2 || role.x <= username.x || storage.x <= quota.x) return false
        return { usernameRole, quotaStorage }
      }, fields, { timeout: 10000 })
      const offsets = await alignment.jsonValue()
      assert.ok(offsets.usernameRole <= 2, 'username and role alignment')
      assert.ok(offsets.quotaStorage <= 2, 'quota and storage alignment')
      assert.equal(await page.getByRole('switch', { name: '启用账号' }).getAttribute('aria-checked'), 'true')
      await page.screenshot({ path: 'browser-results/create-user.png', fullPage: true })
      await page.getByRole('button', { name: '取消', exact: true }).click()
    }
    await page.screenshot({ path: 'browser-results/' + route.replace(/[^a-zA-Z0-9]+/g, '-') + '.png', fullPage: true })
  }
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 844 })
    for (const tab of ['users', 'maintenance', 'access']) {
      await page.goto(base + '/settings?tab=' + tab)
      await page.getByTestId('settings-section').first().waitFor()
      const layout = await page.evaluate(() => {
        const header = document.querySelector('[data-testid="settings-page-header"]')
        const section = document.querySelector('[data-testid="settings-section"]')
        return {
          gap: section.getBoundingClientRect().top - header.getBoundingClientRect().bottom,
          noOverflow: document.documentElement.scrollWidth <= window.innerWidth + 2
        }
      })
      assert.ok(Math.abs(layout.gap - 16) <= 1, 'mobile settings header gap: ' + tab)
      assert.ok(layout.noOverflow, 'mobile settings overflow: ' + tab + ' ' + width)
    }
  }
  await page.setViewportSize({ width: 1280, height: 900 })
  const token = await request('/api/user/api-token/regenerate', { method: 'POST', data: { scope: 'upload' } })
  await page.goto(base + '/api')
  await page.getByTestId('token-reveal-open').waitFor()
  assert.equal(await page.locator('#api-endpoint-search').locator('..').locator('kbd').count(), 0)
  await page.locator('[data-testid="token-reveal-open"]:not([disabled])').waitFor()
  await page.getByTestId('token-reveal-open').click()
  await page.locator('input[data-testid=token-reveal-password], [data-testid=token-reveal-password] input').fill('wrong-password')
  await page.getByTestId('token-reveal-submit').click()
  await page.getByTestId('token-reveal-error').waitFor()
  await page.locator('input[data-testid=token-reveal-password], [data-testid=token-reveal-password] input').fill('BrowserTest-12345!')
  await page.getByTestId('token-reveal-submit').click()
  const revealed = page.locator('input[data-testid=token-revealed-value], [data-testid=token-revealed-value] input')
  await revealed.waitFor()
  assert.equal(await revealed.inputValue(), token.apiUploadToken)
  // Real clipboard round-trip, including the HTTP-style fallback inside a focus-trapped dialog.
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: base })
  await page.evaluate(() => navigator.clipboard.writeText('clipboard-sentinel'))
  await page.getByTestId('token-copy-confirm').click()
  await page.waitForFunction(async () => (await navigator.clipboard.readText()) !== 'clipboard-sentinel')
  assert.ok(await page.evaluate(async expected => (await navigator.clipboard.readText()) === expected, token.apiUploadToken), 'native clipboard content mismatch')
  await page.evaluate(async () => {
    await navigator.clipboard.writeText('fallback-sentinel')
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined })
  })
  await page.getByTestId('token-copy-confirm').click()
  await page.evaluate(() => {
    Reflect.deleteProperty(navigator, 'clipboard')
  })
  assert.ok(await page.evaluate(async expected => (await navigator.clipboard.readText()) === expected, token.apiUploadToken), 'dialog fallback clipboard content mismatch')
  await page.evaluate(async () => {
    await navigator.clipboard.writeText('failure-sentinel')
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined })
    Object.defineProperty(document, 'execCommand', { configurable: true, value: () => true })
  })
  await page.getByTestId('token-copy-confirm').click()
  await page.evaluate(() => {
    Reflect.deleteProperty(navigator, 'clipboard')
    Reflect.deleteProperty(document, 'execCommand')
  })
  assert.ok(await page.evaluate(async () => (await navigator.clipboard.readText()) === 'failure-sentinel'), 'failed copy must not replace clipboard')
  await page.getByTestId('token-reveal-close').click()
  await revealed.waitFor({ state: 'detached' })
  assert.ok(!(await page.locator('body').innerText()).includes(token.apiUploadToken), 'token leaked outside reveal dialog')
  await page.getByTestId('token-copy-open').click()
  await page.locator('input[data-testid=token-reveal-password], [data-testid=token-reveal-password] input').waitFor()
  await page.keyboard.press('Escape')
  await page.locator('input[data-testid=token-reveal-password], [data-testid=token-reveal-password] input').waitFor({ state: 'detached' })
  const anonymous = await browser.newContext()
  assert.equal((await anonymous.request.get(base + '/api/images', { headers: { 'Auth-Token': token.apiUploadToken } })).status(), 401)
  await anonymous.close()
  await request('/api/user/api-token', { method: 'DELETE' })
  // Check the actual rendered mobile viewport and both color modes.
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 844 })
    await page.goto(base + '/settings?tab=basic')
    await page.getByTestId('basic-save').waitFor()
    await page.getByTestId('settings-mobile-navigation').waitFor()
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 2), 'mobile basic settings overflow: ' + width)
    await page.screenshot({ path: 'browser-results/basic-mobile-' + width + '.png', fullPage: true })
  }
  // Exercise the new cards at narrow mobile widths without changing backup APIs.
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 844 })
    await page.emulateMedia({ colorScheme: 'dark' })
    await page.goto(base + '/storage')
    const encrypted = page.getByTestId('encrypted-backup-card')
    const remote = page.getByTestId('remote-backup-card')
    await encrypted.waitFor()
    await remote.waitFor()
    const first = await encrypted.boundingBox()
    const second = await remote.boundingBox()
    assert.ok(first && second && second.y >= first.y + first.height - 1, 'mobile backup cards should stack')
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 2), 'mobile storage horizontal overflow: ' + width)
    assert.ok(await page.getByTestId('encrypted-backup-create').isDisabled())
    assert.ok(await page.getByTestId('encrypted-backup-verify').isDisabled())
    assert.ok(await page.getByTestId('remote-backup-copy').isDisabled())
    await page.locator('input[data-testid=encrypted-backup-password], [data-testid=encrypted-backup-password] input').fill('short')
    assert.ok(await page.getByTestId('encrypted-backup-create').isDisabled())
    await page.locator('input[data-testid=encrypted-backup-password], [data-testid=encrypted-backup-password] input').fill('mobile-test-password')
    await page.locator('[data-testid=encrypted-backup-create]:enabled').waitFor()
    assert.ok(await page.getByTestId('encrypted-backup-create').isEnabled())
    await page.locator('input[data-testid=encrypted-backup-password], [data-testid=encrypted-backup-password] input').fill('')
    if (width === 390) {
      const audited = page.waitForResponse(r => r.url().endsWith('/api/admin/storage/audit') && r.request().method() === 'POST')
      await page.getByTestId('backup-audit').click()
      assert.ok((await audited).ok())
      await page.getByTestId('backup-job-scroll').waitFor()
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 2), 'mobile task table must not overflow the page')
    }
    await page.screenshot({ path: 'browser-results/storage-mobile-' + width + '.png', fullPage: true })
  }
  await page.setViewportSize({ width: 390, height: 844 })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(base + '/gallery')
  await page.getByText('browser-test.png', { exact: true }).first().waitFor()
  await page.screenshot({ path: 'browser-results/mobile-dark.png', fullPage: true })
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 2), 'mobile horizontal overflow')
  await context.addCookies([{ name: 'pic_locale', value: 'en', url: base }])
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto(base + '/storage')
  await page.getByTestId('encrypted-backup-card').waitFor()
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 2), 'English mobile storage horizontal overflow')
  await page.screenshot({ path: 'browser-results/storage-mobile-light-en.png', fullPage: true })
  await page.goto(base + '/gallery')
  await page.getByText('browser-test.png', { exact: true }).first().waitFor()
  await page.screenshot({ path: 'browser-results/mobile-light-en.png', fullPage: true })
  // RBAC browser regression: use the same browser and real server sessions.
  await context.addCookies([{ name: 'pic_locale', value: 'zh-CN', url: base }])
  await request('/api/admin/users', { method: 'POST', data: { username: 'browser_user', password: 'BrowserUser-12345!', role: 'user' } })
  await request('/api/tags', { method: 'POST', data: { name: 'AdminPrivateFixture' } })
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.goto(base + '/settings?tab=tags')
  await page.getByText('AdminPrivateFixture', { exact: true }).filter({ visible: true }).first().waitFor()
  const shell = page.getByTestId('app-shell')
  assert.equal(await shell.getAttribute('data-user-role'), 'admin')
  await page.getByTestId('desktop-navigation').locator('a[href="/storage"]').waitFor()
  assert.equal(await page.getByTestId('settings-tab-users').count(), 1)
  // Change cookies without reloading the page, as with a login in another tab.
  // Account switching uses the real login API after the admin disables the slider.
  await request('/api/settings', { method: 'PATCH', data: { loginVerificationMethod: 'none' } })
  async function loginAs(username, password) {
    await request('/api/auth/login', { method: 'POST', data: { username, password } })
  }
  await loginAs('browser_user', 'BrowserUser-12345!')
  await request('/api/tags', { method: 'POST', data: { name: 'UserPrivateFixture' } })
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await page.locator('[data-testid="app-shell"][data-user-role="user"]').waitFor()
  await page.getByText('UserPrivateFixture', { exact: true }).filter({ visible: true }).first().waitFor()
  assert.equal(await page.getByText('AdminPrivateFixture', { exact: true }).count(), 0, 'private tags leaked after account switch')
  assert.equal(await page.locator('header a[href="/storage"]').count(), 0)
  for (const tab of ['basic', 'upload', 'domains', 'access', 'users', 'maintenance', 'about']) {
    assert.equal(await page.getByTestId('settings-tab-' + tab).count(), 0)
    await page.goto(base + '/settings?tab=' + tab)
    await page.waitForURL('**/settings?tab=tags')
    await page.getByText('UserPrivateFixture', { exact: true }).filter({ visible: true }).first().waitFor()
  }
  await page.getByTestId('settings-tab-logs').click()
  await page.waitForURL('**/settings?tab=logs')
  await page.goto(base + '/storage')
  await page.waitForURL(base + '/')
  await page.locator('[data-testid="app-shell"][data-user-role="user"]').waitFor()
  assert.equal(await page.getByTestId('encrypted-backup-card').count(), 0)
  await page.goto(base + '/gallery')
  await shell.waitFor()
  assert.equal((await request('/api/images')).total, 0)
  assert.equal(await page.getByText('browser-test.png', { exact: true }).count(), 0)
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 844 })
    await page.goto(base + '/settings?tab=tags')
    await page.getByText('UserPrivateFixture', { exact: true }).filter({ visible: true }).first().waitFor()
    await page.getByTestId('mobile-navigation-toggle').click()
    await page.getByTestId('mobile-navigation').waitFor()
    assert.equal(await page.getByTestId('mobile-navigation').locator('a[href="/storage"]').count(), 0)
    await page.getByTestId('mobile-navigation-toggle').click()
    const mobileSettings = page.getByTestId('settings-mobile-navigation')
    await mobileSettings.click()
    await page.getByRole('option').first().waitFor()
    assert.equal(await page.getByRole('option').count(), 2, 'ordinary mobile settings must have exactly two tabs')
    await page.keyboard.press('Escape')
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 2), 'ordinary mobile settings overflow: ' + width)
    await page.screenshot({ path: 'browser-results/rbac-user-mobile-' + width + '.png', fullPage: true })
  }
  await loginAs('browser_admin', 'BrowserTest-12345!')
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await page.locator('[data-testid="app-shell"][data-user-role="admin"]').waitFor()
  await page.getByText('AdminPrivateFixture', { exact: true }).filter({ visible: true }).first().waitFor()
  assert.equal(await page.getByText('UserPrivateFixture', { exact: true }).count(), 0)
  await page.getByTestId('mobile-navigation-toggle').click()
  await page.getByTestId('mobile-navigation').locator('a[href="/storage"]').waitFor()
  await page.getByTestId('mobile-navigation-toggle').click()
  await page.goto(base + '/storage')
  await page.getByTestId('encrypted-backup-card').waitFor()
  await request('/api/settings', { method: 'PATCH', data: { loginVerificationMethod: 'slider' } })
  await request('/api/auth/logout', { method: 'POST' })
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await page.waitForURL(base + '/')
  await page.locator('#login-username').waitFor()
  await page.getByTestId('slider-captcha').waitFor()
  await page.screenshot({ path: 'browser-results/login-captcha.png', fullPage: true })
  assert.equal(await page.getByTestId('encrypted-backup-card').count(), 0)
  assert.deepEqual(errors, [], 'uncaught browser errors')
  console.log('Browser regression passed: setup, upload, gallery, trash API, settings, token and mobile render')
} catch (error) {
  console.error('Failure URL:', page.url())
  console.error('Failure page:', (await page.locator('body').innerText().catch(() => '')).slice(0, 2000))
  await page.screenshot({ path: 'browser-results/failure.png', fullPage: true }).catch(() => {})
  throw error
} finally {
  await browser.close()
}
