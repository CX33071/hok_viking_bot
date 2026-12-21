const assert = require('node:assert/strict')
const fs = require('node:fs')
const base = __dirname + '/../miniprogram/'
const pages = require(base + 'app.json').pages
const samples = require(base + 'mock/samples')
const { request } = require(base + 'services/request')

let page
let url
global.wx = { navigateTo(options) { url = options.url } }
global.Page = config => {
  page = config
  page.setData = values => Object.assign(page.data, values)
}

async function run() {
  assert.equal(require(base + 'app.json').window.navigationBarTitleText, '王者荣耀AI策略助手')
  assert.equal(require(base + '../project.config.json').projectname, '王者荣耀AI策略助手')
  for (const path of pages) {
    for (const ext of ['js', 'wxml']) assert.ok(fs.existsSync(base + path + '.' + ext))
  }
  require(base + pages[0])
  page.openChat()
  const target = new URL(url, 'https://test.invalid')
  assert.ok(pages.includes(target.pathname.slice(1)))
  require(base + target.pathname.slice(1))
  const pending = page.onLoad(Object.fromEntries(target.searchParams))
  assert.equal(page.data.loading, true)
  await pending
  assert.equal(page.data.from, 'home')
  const first = samples.answer
  assert.deepEqual(page.data.result, first.data)
  for (const key of ['session_id', 'answer_id', 'knowledge_id']) {
    assert.equal(typeof page.data.result[key], 'string')
  }
  samples.answer = samples.error
  await assert.rejects(request('answer'), {
    code: 'upstream_timeout',
    message: '请求失败，请重试',
    trace_id: 'demo-error'
  })
  await page.load()
  assert.equal(page.data.result, null)
  assert.equal(page.data.error, samples.error.error.message)
  assert.equal(page.data.loading, false)
  samples.answer = { ...first, data: { ...first.data, answer_id: 'test-next' } }
  await page.load()
  assert.equal(page.data.result.answer_id, 'test-next')
  assert.equal(page.data.error, '')
  const trace_id = 'test'
  for (const invalid of [
    null, {}, { trace_id }, { data: {} }, { trace_id, data: null },
    { trace_id, error: null }, { trace_id, error: {} },
    { trace_id, error: { code: 1, message: '失败' } },
    { trace_id, error: { code: 'invalid_argument', message: '' } },
    { ...samples.error, data: {} }
  ]) {
    samples.answer = invalid
    await assert.rejects(request('answer'), /响应格式错误/)
  }
  samples.answer = first
  await assert.rejects(request('unknown'), /未注册/)
  console.log('PASS routes, parameters, loading, IDs, error, retry, changed sample, invalid response')
}
run().catch(err => { console.error(err); process.exitCode = 1 })
