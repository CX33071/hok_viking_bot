const samples = require('../mock/samples')

// 仅在此处选择样例。后续由 F 将 readLocal 替换为真实传输方法。
const scenario = { answer: 'answer' }

function readLocal(name) {
  if (!Object.prototype.hasOwnProperty.call(scenario, name)) {
    throw new Error('未注册的请求')
  }
  return samples[scenario[name]]
}

// 临时响应约定，待 B 的 #2 发布后在这里对齐。
function unpack(res) {
  if (!res || typeof res.code !== 'number') throw new Error('响应格式错误')
  if (res.code !== 0) {
    const error = new Error(res.message || '请求失败，请重试')
    error.code = res.code
    error.trace_id = res.trace_id
    throw error
  }
  if (res.data == null) throw new Error('缺少响应数据')
  return res.data
}

async function request(name) {
  const res = await readLocal(name)
  return unpack(res)
}

module.exports = { request }
