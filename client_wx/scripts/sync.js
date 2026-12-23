// 将 JSON 转为微信小程序可以直接 require 的普通 JS 模块。
const fs = require('node:fs')
const dir = __dirname + '/../miniprogram/mock/'
const scenarios = {}
for (const name of ['answer', 'follow-up', 'error']) {
  scenarios[name] = JSON.parse(fs.readFileSync(dir + name + '.json', 'utf8'))
}
const content = '// 由 scripts/sync.js 生成，请修改源 JSON。\nmodule.exports = ' +
  JSON.stringify(scenarios, null, 2) + '\n'
if (process.argv.includes('--check')) {
  if (fs.readFileSync(dir + 'samples.js', 'utf8') !== content) {
    throw new Error('请先运行 node scripts/sync.js')
  }
} else {
  fs.writeFileSync(dir + 'samples.js', content)
}
