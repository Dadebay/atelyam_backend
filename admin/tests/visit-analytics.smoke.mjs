// Run after npm run build. Uses only local fixture responses, never a live account.
import assert from 'node:assert/strict'
import http from 'node:http'
import { readFile, mkdir } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const { chromium } = await import(process.env.PLAYWRIGHT_MODULE_PATH || 'playwright')
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../dist')
const output = path.resolve(process.env.VISIT_TEST_OUTPUT || '../.local/output/analytics')
await mkdir(output, { recursive: true })
const server = http.createServer(async (req, res) => {
  try {
    const requested = decodeURIComponent(new URL(req.url, 'http://localhost').pathname)
    const file = path.resolve(root, `.${requested === '/' ? '/index.html' : requested}`)
    if (!file.startsWith(`${root}/`)) { res.writeHead(403); res.end(); return }
    const body = await readFile(file)
    const type = { '.js': 'text/javascript', '.css': 'text/css', '.html': 'text/html', '.ttf': 'font/ttf', '.png': 'image/png' }[path.extname(file)] || 'application/octet-stream'
    res.writeHead(200, { 'Content-Type': type }); res.end(body)
  } catch { res.writeHead(404); res.end() }
})
await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
const browser = await chromium.launch({ channel: 'chrome', headless: true })
const page = await browser.newPage({ viewport: { width: 1440, height: 1100 } })
const errors = []
page.on('pageerror', (error) => errors.push(error.message))
await page.addInitScript(() => localStorage.setItem('atelyam_admin_language', 'tr'))
let lastAnalytics = null
await page.route('**/api/admin/**', async (route) => {
  const url = new URL(route.request().url())
  let body = { items: [], hasMore: false, nextOffset: 0, totalCount: 0, pendingCount: 0 }
  if (url.pathname.endsWith('/me')) body = { id: 1, username: 'ui-fixture', superuser: true }
  if (url.pathname.endsWith('/overview')) body = { users: 2, products: 2, pendingProducts: 0, approvedProducts: 2, businesses: 1, pendingBusinesses: 0 }
  if (url.pathname.endsWith('/analytics/visits')) {
    lastAnalytics = url
    const kind = url.searchParams.get('kind')
    const name = { business: 'Synag dükan', product: 'Synag köýnek', category: 'Synag kategoriýa', business_category: 'Tikinçilik' }[kind]
    const offset = Number(url.searchParams.get('offset'))
    const from = url.searchParams.get('from'), to = url.searchParams.get('to')
    body = {
      from, to, timeZone: 'Asia/Ashgabat', kind, total: { visits: 9, users: 1, visitors: 3, guestVisitors: 2 },
      byKind: { business: { visits: 4, users: 1, visitors: 3, guestVisitors: 2 }, product: { visits: 3, users: 1, visitors: 2, guestVisitors: 1 }, category: { visits: 1, users: 1, visitors: 1, guestVisitors: 0 }, business_category: { visits: 1, users: 0, visitors: 1, guestVisitors: 1 } },
      daily: [{ day: from, visits: 2, users: 1, visitors: 1, guestVisitors: 0 }, { day: to, visits: 7, users: 1, visitors: 3, guestVisitors: 2 }],
      items: url.searchParams.get('q') ? [] : [{ id: 10 + offset, name: name + (offset ? ' 2' : ''), image: '', visits: kind === 'business' ? 2 : kind === 'product' ? 2 : 1, users: kind === 'business_category' ? 0 : 1, visitors: kind === 'business' || kind === 'product' ? 2 : 1, guestVisitors: kind === 'category' ? 0 : 1, lastVisit: `${to}T12:00:00+05:00` }],
      firstEventAt: `${from}T12:00:00+05:00`, hasMore: offset === 0, nextOffset: offset + 25,
    }
  }
  await route.fulfill({ json: body })
})
try {
  await page.goto(`http://127.0.0.1:${server.address().port}/#analytics`)
  await page.getByRole('heading', { name: 'Ziyaret analitiği', exact: true }).waitFor()
  await page.getByText('Synag dükan', { exact: true }).waitFor()
  assert.equal(await page.locator('.visit-metric').count(), 4)
  assert.equal((await page.locator('.visit-metric').nth(1).textContent()).includes('3'), true)
  assert.match(await page.locator('.visit-metric').nth(2).textContent(), /Misafir ziyaretçi2/)
  assert.match(await page.locator('.visit-metric').nth(3).textContent(), /Giriş yapan hesap1/)
  await page.getByRole('combobox', { name: 'Sıralama', exact: true }).selectOption('visitors')
  await page.waitForResponse((response) => response.url().includes('sort=visitors'))
  await page.getByRole('tab', { name: 'Ürünler', exact: true }).click()
  await page.getByText('Synag köýnek', { exact: true }).waitFor()
  assert.equal(lastAnalytics.searchParams.get('kind'), 'product')
  await page.getByRole('button', { name: 'Sonraki', exact: true }).click()
  await page.getByText('Synag köýnek 2', { exact: true }).waitFor()
  assert.equal(lastAnalytics.searchParams.get('offset'), '25')
  await page.getByRole('tab', { name: 'İşletme türleri', exact: true }).click()
  await page.getByText('Tikinçilik', { exact: true }).waitFor()
  assert.equal(lastAnalytics.searchParams.get('offset'), '0')
  await page.getByRole('textbox', { name: 'Ad veya numara ile ara' }).fill('not-found')
  await page.getByRole('heading', { name: 'Eşleşen kayıt yok' }).waitFor()
  assert.equal(lastAnalytics.searchParams.get('q'), 'not-found')
  await page.getByRole('textbox', { name: 'Ad veya numara ile ara' }).fill('')
  await page.getByText('Tikinçilik', { exact: true }).waitFor()
  await page.getByRole('tab', { name: 'İşletmeler', exact: true }).click()
  await page.getByText('Synag dükan', { exact: true }).waitFor()
  await page.screenshot({ path: path.join(output, 'analytics-desktop.png'), fullPage: true })
  await page.setViewportSize({ width: 390, height: 844 })
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  await page.screenshot({ path: path.join(output, 'analytics-mobile.png'), fullPage: true })
  await page.setViewportSize({ width: 1440, height: 1100 })
  await page.getByRole('combobox', { name: 'Dil', exact: true }).selectOption('en')
  await page.getByRole('heading', { name: 'Visit analytics' }).waitFor()
  assert.deepEqual(errors, [])
  console.log('PASS: analytics page, counts, tabs, pagination, search, responsive width and language switching')
} finally {
  await browser.close()
  await new Promise((resolve) => server.close(resolve))
}
