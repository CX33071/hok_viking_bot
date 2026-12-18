const { request } = require('../../services/request')

Page({
  data: { from: '', loading: false, result: null, error: '' },

  onLoad(options) {
    this.setData({ from: options.from || 'direct' })
    return this.load()
  },

  async load() {
    if (this.data.loading) return
    this.setData({ loading: true, result: null, error: '' })
    try {
      const result = await request('answer')
      this.setData({ result })
    } catch (err) {
      this.setData({ error: err.message || '请求失败，请重试' })
    } finally {
      this.setData({ loading: false })
    }
  }
})
