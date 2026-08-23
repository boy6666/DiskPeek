// 与后端 API(见 docs/api.md)对齐的轻量客户端;统一 JSON、错误处理。
// 所有方法失败时抛 Error,由调用方(store 动作)统一 toast 提示。

async function request(url, options = {}) {
  let res
  try {
    res = await fetch(url, {
      headers: { 'Content-Type': 'application/json' },
      ...options,
    })
  } catch (e) {
    throw new Error(`无法连接后端(${url}):${e && e.message ? e.message : e}`)
  }
  let data = null
  try {
    data = await res.json()
  } catch (e) {
    throw new Error(`响应不是合法 JSON(HTTP ${res.status})`)
  }
  if (!res.ok) {
    throw new Error((data && data.error) || `请求失败(HTTP ${res.status})`)
  }
  return data
}

export const api = {
  // 盘符列表
  getDisks: () => request('/api/disks'),

  // 扫描
  scan: (paths) => request('/api/scan', { method: 'POST', body: JSON.stringify(paths ? { paths } : {}) }),
  scanStatus: () => request('/api/scan/status'),
  scanCancel: () => request('/api/scan/cancel', { method: 'POST', body: '{}' }),

  // 目录树 / 文件 / 统计
  tree: (path) => request('/api/tree' + (path ? `?path=${encodeURIComponent(path)}` : '')),
  files: (path, sort = 'size', limit = 200) =>
    request(`/api/files?path=${encodeURIComponent(path)}&sort=${sort}&limit=${limit}`),
  largest: (limit = 100) => request(`/api/largest?limit=${limit}`),
  largestDirs: (limit = 50) => request(`/api/largestDirs?limit=${limit}`),
  candidates: () => request('/api/candidates'),
  extensions: (path) => request('/api/extensions' + (path ? `?path=${encodeURIComponent(path)}` : '')),

  // 搜索
  search: (query, path) => request('/api/search', { method: 'POST', body: JSON.stringify({ query, path: path || undefined }) }),

  // 命令生成(永不执行)
  commands: (path, action) => request('/api/commands', { method: 'POST', body: JSON.stringify({ path, action }) }),

  // AI 分析
  aiAnalyze: (path) => request('/api/ai/analyze', { method: 'POST', body: JSON.stringify({ path }) }),

  // 设置 / 规则
  getSettings: () => request('/api/settings'),
  putSettings: (settings) => request('/api/settings', { method: 'PUT', body: JSON.stringify(settings) }),
  getRules: () => request('/api/rules'),
  putRules: (rules) => request('/api/rules', { method: 'PUT', body: JSON.stringify({ rules }) }),
}
