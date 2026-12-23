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

  const pageSource = fs.readFileSync(base + 'pages/chat/index.js', 'utf8')
  const viewSource = fs.readFileSync(base + 'pages/chat/index.wxml', 'utf8')
  assert.ok(pageSource.includes("require('../../services/request')"))
  assert.ok(!pageSource.includes('mock/'))
  assert.ok(viewSource.includes('citation.knowledge_id'))
  for (const fixedValue of ['s001', 'a001', 'a002', 'k001']) {
    assert.ok(!pageSource.includes(fixedValue), `页面逻辑写死了 ${fixedValue}`)
    assert.ok(!viewSource.includes(fixedValue), `页面结构写死了 ${fixedValue}`)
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
  assert.equal(page.data.loading, false)

  const first = samples.answer
  const followUp = samples['follow-up']
  assert.equal(page.data.rounds.length, 2)
  assert.deepEqual(page.data.rounds, [first.data, followUp.data])
  assert.equal(first.data.session_id, followUp.data.session_id)
  assert.notEqual(first.data.answer_id, followUp.data.answer_id)
  for (const round of page.data.rounds) {
    for (const key of ['session_id', 'answer_id']) {
      assert.equal(typeof round[key], 'string')
    }
    assert.ok(Array.isArray(round.suggestions))
    assert.ok(Array.isArray(round.risks))
    assert.ok(Array.isArray(round.citations))
    assert.equal(round.knowledge_id, undefined)
  }
  assert.equal(typeof first.data.citations[0].knowledge_id, 'string')
  assert.deepEqual(followUp.data.suggestions, [])
  assert.deepEqual(followUp.data.risks, [])
  assert.deepEqual(followUp.data.citations, [])

  samples.answer = samples.error
  await assert.rejects(request('answer'), {
    code: 'upstream_timeout',
    message: '请求失败，请重试',
    trace_id: 'demo-error'
  })
  await page.load()
  assert.equal(page.data.rounds.length, 0)
  assert.equal(page.data.error, samples.error.error.message)
  assert.equal(page.data.loading, false)

  samples.answer = first
  samples['follow-up'] = samples.error
  await page.load()
  assert.equal(page.data.rounds.length, 1)
  assert.deepEqual(page.data.rounds[0], first.data)
  assert.equal(page.data.error, samples.error.error.message)

  const changedFirst = {
    ...first,
    data: {
      ...first.data,
      answer_id: 'test-first-next',
      citations: [{ knowledge_id: 'test-knowledge-next', title: '替换后的测试引用' }]
    }
  }
  const changedFollowUp = {
    ...followUp,
    data: { ...followUp.data, answer_id: 'test-follow-up-next' }
  }
  samples.answer = changedFirst
  samples['follow-up'] = changedFollowUp
  await page.load()
  assert.equal(page.data.rounds[0].answer_id, 'test-first-next')
  assert.equal(page.data.rounds[0].citations[0].knowledge_id, 'test-knowledge-next')
  assert.equal(page.data.rounds[1].answer_id, 'test-follow-up-next')
  assert.equal(page.data.error, '')

  const trace_id = 'test'
  for (const name of ['answer', 'follow-up']) {
    for (const invalid of [
      null, {}, { trace_id }, { data: {} }, { trace_id, data: null },
      { trace_id, error: null }, { trace_id, error: {} },
      { trace_id, error: { code: 1, message: '失败' } },
      { trace_id, error: { code: 'invalid_argument', message: '' } },
      { ...samples.error, data: {} }
    ]) {
      samples[name] = invalid
      await assert.rejects(request(name), /响应格式错误/)
    }
  }
  samples.answer = first
  samples['follow-up'] = followUp
  await assert.rejects(request('unknown'), /未注册/)
  console.log('PASS routes, two rounds, IDs, citations, empty arrays, errors, retry, changed samples, invalid responses, no hardcoded IDs')
}
run().catch(err => { console.error(err); process.exitCode = 1 })
