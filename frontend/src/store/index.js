// 全局响应式状态 + 数据加载动作
import { reactive } from 'vue'
import { api } from '../api'
import { basename } from '../utils/format'

export const store = reactive({
  // 视图切换:main / settings
  view: 'main',

  // 盘符与当前树
  disks: [],
  currentDisk: null, // {letter,label,path,...}
  tree: null, // 当前展示的树节点
  treeLoading: false,
  breadcrumb: [], // [{path,name}] 从盘根到当前
  highlightPath: '', // 供 treemap 高亮定位

  // 右侧面板数据
  candidates: [],
  largest: [],
  exts: [],
  extsTotalSize: 0,
  rightTab: 'candidates',

  // 扫描
  scanning: false,
  scanTriggered: false,
  scanStatus: null,
  scanTimer: null,

  // 搜索
  searchQuery: '',
  searchResults: null,

  // 设置 / 规则
  settings: null,
  rules: [],

  // toast
  toast: { msg: '', type: 'error', ts: 0 },
})

let toastTimer = null

export function notify(msg, type = 'error', ms = 3000) {
  store.toast = { msg, type, ts: Date.now() }
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => {
    store.toast = { msg: '', type: 'error', ts: 0 }
  }, ms)
}

// 加载盘符,返回第一个(用于默认选中)
export async function loadDisks() {
  try {
    const data = await api.getDisks()
    store.disks = (data && data.disks) || []
    return store.disks
  } catch (e) {
    notify(e.message)
    return []
  }
}

// 选择盘:breadcrumb 回到盘根
export function selectDisk(disk) {
  store.currentDisk = disk
  const path = `${disk.letter}:\\`
  store.breadcrumb = [{ path, name: disk.label || `${disk.letter}:` }]
  loadTree(path)
}

// 加载指定路径的树(用于下钻/回退),同时刷新扩展名
export async function loadTree(path) {
  store.treeLoading = true
  store.highlightPath = ''
  try {
    const data = await api.tree(path)
    store.tree = data
  } catch (e) {
    // 未扫描时可能报错,保持旧树并提示
    store.tree = null
    notify(e.message)
  } finally {
    store.treeLoading = false
    loadExtensions(path)
  }
}

// 下钻
export function drillDown(node) {
  if (!node || !node.path || !(node.children && node.children.length)) return false
  store.breadcrumb.push({ path: node.path, name: node.name || basename(node.path) })
  loadTree(node.path)
  return true
}

// 直接跳到某路径(搜索定位用):保留盘根,中间层级折叠
export function jumpToPath(path) {
  const root = store.breadcrumb.length ? store.breadcrumb[0] : null
  const name = basename(path)
  store.breadcrumb = root ? [root, { path, name }] : [{ path, name }]
  loadTree(path)
}

// 面包屑回退
export function navigateBreadcrumb(index) {
  if (index < 0 || index >= store.breadcrumb.length) return
  store.breadcrumb = store.breadcrumb.slice(0, index + 1)
  const target = store.breadcrumb[store.breadcrumb.length - 1]
  loadTree(target.path)
}

export async function loadCandidates() {
  try {
    const data = await api.candidates()
    store.candidates = (data && data.candidates) || []
  } catch (e) {
    notify(e.message)
  }
}

export async function loadLargest() {
  try {
    const data = await api.largest(100)
    store.largest = (data && data.files) || []
  } catch (e) {
    notify(e.message)
  }
}

export function loadExtensions(path) {
  api
    .extensions(path)
    .then((data) => {
      store.exts = (data && data.exts) || []
      store.extsTotalSize = (data && data.totalSize) || 0
    })
    .catch((e) => notify(e.message))
}

// 重新扫描当前盘(或全部)
export async function startScan(paths) {
  try {
    await api.scan(paths)
    store.scanTriggered = true
  } catch (e) {
    notify(e.message)
  }
}

// 轮询扫描状态:每 2s 一次;running->false 时自动刷新数据
export function startStatusPolling(intervalMs = 2000) {
  stopStatusPolling()
  store.scanTimer = setInterval(async () => {
    try {
      const st = await api.scanStatus()
      const wasRunning = store.scanStatus && store.scanStatus.running
      store.scanStatus = st
      store.scanning = !!(st && st.running)
      if (wasRunning && st && !st.running && store.scanTriggered) {
        // 扫描结束:刷新树/候选/最大文件/盘符
        onScanFinished()
      }
    } catch (e) {
      // 后端未就绪时忽略,不打扰用户
    }
  }, intervalMs)
}

export function stopStatusPolling() {
  if (store.scanTimer) {
    clearInterval(store.scanTimer)
    store.scanTimer = null
  }
}

export async function onScanFinished() {
  const cur = store.breadcrumb.length ? store.breadcrumb[store.breadcrumb.length - 1].path : undefined
  if (cur) loadTree(cur)
  loadCandidates()
  loadLargest()
  loadDisks().then((disks) => {
    // 盘空间变化后刷新当前盘数据
    if (store.currentDisk && disks.length) {
      const m = disks.find((d) => d.letter === store.currentDisk.letter)
      if (m) store.currentDisk = m
    }
  })
}

export async function loadSettings() {
  try {
    const data = await api.getSettings()
    store.settings = data
    if (data && Array.isArray(data.rules)) {
      store.rules = data.rules
    }
  } catch (e) {
    notify(e.message)
  }
}

export async function loadRules() {
  try {
    const data = await api.getRules()
    // 兼容两种响应:{"rules":[...]} 或裸数组 [...]
    const arr = Array.isArray(data) ? data : data && data.rules
    if (arr) store.rules = arr
  } catch (e) {
    // 后端可能并入 settings,尝试从 settings 取
    if (!store.rules.length && store.settings && Array.isArray(store.settings.rules)) {
      store.rules = store.settings.rules
    }
  }
}

export async function saveSettings(settings) {
  try {
    await api.putSettings(settings)
    notify('设置已保存', 'ok')
    return true
  } catch (e) {
    notify(e.message)
    return false
  }
}

export async function saveRules(rules) {
  try {
    await api.putRules(rules)
    notify('规则已保存', 'ok')
    return true
  } catch (e) {
    notify(e.message)
    return false
  }
}

export async function doSearch(query, path) {
  if (!query || !query.trim()) {
    store.searchResults = null
    return
  }
  try {
    const data = await api.search(query.trim(), path)
    store.searchResults = (data && data.files) || []
  } catch (e) {
    notify(e.message)
    store.searchResults = null
  }
}
