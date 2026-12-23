const samples = require('../mock/samples')

// 仅在此处选择样例。后续由 F 将 readLocal 替换为真实传输方法。
const scenario = { answer: 'answer', 'follow-up': 'follow-up' }

function readLocal(name) {
  if (!Object.prototype.hasOwnProperty.call(scenario, name)) {
    throw new Error('未注册的请求')
  }
  return samples[scenario[name]]
}

function isText(value) {
  return typeof value === 'string' && value.trim().length > 0
}

function unpack(res) {
  if (!res || !isText(res.trace_id)) throw new Error('响应格式错误')
  if ('error' in res) {
    const err = res.error
    if ('data' in res || !err || !isText(err.code) || !isText(err.message)) {
      throw new Error('响应格式错误')
    }
    const error = new Error(err.message)
    error.code = err.code
    error.trace_id = res.trace_id
    throw error
  }
  if (res.data == null) throw new Error('响应格式错误')
  return res.data
}

async function request(name) {
  const res = await readLocal(name)
  return unpack(res)
}

module.exports = { request }
