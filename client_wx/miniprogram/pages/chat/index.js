const { request } = require('../../services/request')

Page({
  data: { from: '', loading: false, rounds: [], error: '' },

  onLoad(options) {
    this.setData({ from: options.from || 'direct' })
    return this.load()
  },

  async load() {
    if (this.data.loading) return
    this.setData({ loading: true, rounds: [], error: '' })
    try {
      const first = await request('answer')
      this.setData({ rounds: [first] })
      const followUp = await request('follow-up')
      this.setData({ rounds: [first, followUp] })
    } catch (err) {
      this.setData({ error: err.message || '请求失败，请重试' })
    } finally {
      this.setData({ loading: false })
    }
  }
})
