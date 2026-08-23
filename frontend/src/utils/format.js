// 统一格式化工具

// 字节自动格式化:B/KB/MB/GB/TB,保留 1 位小数
export function formatBytes(n) {
  if (n === null || n === undefined || isNaN(n)) return '-'
  if (n < 1024) return `${Math.round(n)} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let v = n
  let i = -1
  do {
    v /= 1024
    i++
  } while (v >= 1024 && i < units.length - 1)
  return `${v.toFixed(1)} ${units[i]}`
}

// grade -> 颜色
export const GRADE_COLOR = {
  green: '#37b864',
  yellow: '#dbb42c',
  orange: '#e07b2d',
  red: '#d2493f',
  '': null,
}

export function gradeColor(g) {
  return GRADE_COLOR[g] || null
}

// 无 grade 时按相对大小映射的默认蓝紫渐变
const C_SMALL = [36, 38, 46] // #24262e
const C_LARGE = [61, 90, 128] // #3d5a80

export function sizeColor(t) {
  // t: 0..1(相对当前视图最大 size)
  const k = Math.max(0, Math.min(1, t || 0))
  const r = Math.round(C_SMALL[0] + (C_LARGE[0] - C_SMALL[0]) * k)
  const g = Math.round(C_SMALL[1] + (C_LARGE[1] - C_SMALL[1]) * k)
  const b = Math.round(C_SMALL[2] + (C_LARGE[2] - C_SMALL[2]) * k)
  return `rgb(${r},${g},${b})`
}

// 取路径最后一段作为展示名(兼容结尾反斜杠)
export function basename(p) {
  if (!p) return ''
  const t = p.replace(/[\\/]+$/, '')
  const idx = Math.max(t.lastIndexOf('\\'), t.lastIndexOf('/'))
  return idx >= 0 ? t.slice(idx + 1) : t
}

// 路径 A 是否在路径 B 之下(用于"在 treemap 中定位")
export function isUnder(path, root) {
  if (!path || !root) return false
  const a = path.toUpperCase()
  const b = root.toUpperCase()
  if (!b.endsWith('\\')) return a.startsWith(b + '\\')
  return a.startsWith(b)
}

// ISO 时间(用于 fileinfo / mtime 展示)
export function formatTime(sec) {
  if (!sec) return '-'
  const d = new Date(sec * 1000)
  const p = (x) => String(x).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}
