<script setup>
// ECharts treemap:矩形颜色按 grade,无 grade 按 size 映射蓝紫渐变;点击下钻由父组件处理。
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { TreemapChart } from 'echarts/charts'
import { TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { formatBytes, gradeColor, sizeColor, basename } from '../utils/format'

echarts.use([TreemapChart, TooltipComponent, CanvasRenderer])

const props = defineProps({
  tree: { type: Object, default: null },
  highlightPath: { type: String, default: '' },
})
const emit = defineEmits(['nodeclick'])

const el = ref(null)
let chart = null
let ro = null

// 递归构建 echarts data;命中 highlightPath 的节点加高亮 emphasis
function buildChildren(node, maxSize, highlightPath) {
  if (!node || !node.children || !node.children.length) return []
  const out = []
  for (const c of node.children) {
    let color = gradeColor(c.grade)
    if (!color) color = sizeColor(maxSize ? c.size / maxSize : 0)
    const item = {
      name: c.name || basename(c.path),
      value: c.size || 0,
      path: c.path || '',
      isOther: c.name === '__other__',
      grade: c.grade,
      size: c.size || 0,
      fileCount: c.fileCount || 0,
      children: c.children && c.children.length ? buildChildren(c, maxSize, highlightPath) : undefined,
      itemStyle: { color },
    }
    if (highlightPath && item.path === highlightPath) {
      item.emphasis = {
        itemStyle: { borderColor: '#ffffff', borderWidth: 3, shadowBlur: 10, shadowColor: 'rgba(0,0,0,0.5)' },
        label: { fontWeight: 'bold' },
      }
    }
    out.push(item)
  }
  return out
}

function maxChildSize(node) {
  if (!node || !node.children) return 0
  return node.children.reduce((m, c) => Math.max(m, c.size || 0), 0)
}

function buildOption() {
  const node = props.tree
  const max = maxChildSize(node)
  const data = buildChildren(node, max, props.highlightPath)
  const shown = node && node.children && node.children.length
  return {
    tooltip: shown
      ? {
          confine: true,
          backgroundColor: 'rgba(32,36,48,0.96)',
          borderColor: '#3a4152',
          borderWidth: 1,
          padding: 10,
          textStyle: { color: '#e6e8ee', fontSize: 12 },
          formatter: (p) => {
            const d = p.data
            if (!d || !d.name) return ''
            const g = d.grade ? `<div style="margin-top:4px;color:${gradeColor(d.grade)}">分级:${d.gradeName || d.grade}</div>` : ''
            return `<div style="max-width:360px;word-break:break-all">
              <b>${d.name}</b>
              <div style="margin-top:4px;color:#9aa1b2">${d.path || ''}</div>
              <div style="margin-top:4px">大小:${formatBytes(d.size)} · 文件数:${d.fileCount ?? '-'}</div>
              ${g}
            </div>`
          },
        }
      : undefined,
    series: [
      {
        type: 'treemap',
        nodeClick: false,
        roam: false,
        breadcrumb: { show: false },
        top: 0,
        left: 0,
        right: 0,
        bottom: 0,
        itemStyle: { borderColor: '#14171d', borderWidth: 2, gapWidth: 2 },
        label: {
          show: true,
          color: '#e6e8ee',
          fontSize: 12,
          overflow: 'truncate',
          textBorderColor: 'rgba(20,23,29,0.85)',
          textBorderWidth: 2,
        },
        upperLabel: { show: true, height: 24, color: '#e6e8ee', fontSize: 12 },
        levels: [
          { itemStyle: { borderColor: '#14171d', borderWidth: 3, gapWidth: 3 } },
          { itemStyle: { gapWidth: 2 } },
          { itemStyle: { gapWidth: 1 } },
        ],
        data,
      },
    ],
  }
}

function render() {
  if (!chart) return
  chart.setOption(buildOption(), true)
}

function init() {
  if (!el.value) return
  chart = echarts.init(el.value)
  chart.on('click', (params) => {
    const d = params.data
    // 只有带 children 的目录(非 __other__)可下钻
    if (d && d.path && d.children && d.children.length && !d.isOther) {
      emit('nodeclick', d)
    }
  })
  ro = new ResizeObserver(() => chart && chart.resize())
  ro.observe(el.value)
  render()
}

watch(() => props.tree, render, { deep: true })
watch(() => props.highlightPath, render)

onMounted(init)
onBeforeUnmount(() => {
  if (ro) ro.disconnect()
  if (chart) {
    chart.dispose()
    chart = null
  }
})
</script>

<template>
  <div class="treemap-wrap">
    <div ref="el" class="chart" />
    <div v-if="tree && !(tree.children && tree.children.length)" class="empty">该目录下暂无子目录</div>
    <div v-else-if="!tree" class="empty">暂无数据(请先选择盘符并等待扫描完成)</div>
  </div>
</template>

<style scoped>
.treemap-wrap {
  position: relative;
  flex: 1;
  height: 100%;
  min-height: 0;
}
.chart {
  width: 100%;
  height: 100%;
}
.empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-dim);
  pointer-events: none;
}
</style>
