import { readFileSync, readdirSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'

const files = readdirSync('server').filter(name => name.endsWith('.go') && !name.endsWith('_test.go'))
const routes = files.map(name => readFileSync('server/' + name, 'utf8')).join('\n')
test('Go exposes core client API routes', () => {
  for (const path of ['POST /api/images/upload', 'POST /api/index.php', 'GET /api/images', 'GET /api/images/search', 'GET /api/images/count', 'DELETE /api/images', 'POST /api/images/batch-delete', 'GET /api/auth/status', 'POST /api/setup', 'GET /api/version/latest', 'GET /api/admin/backup/jobs', 'POST /api/admin/backup/site-export', 'GET /random']) {
    assert.ok(routes.includes('"' + path + '"'), path)
  }
})
