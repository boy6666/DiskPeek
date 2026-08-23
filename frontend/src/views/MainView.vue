<script setup>
// 主视图:顶部工具栏 + 面包屑 + treemap + 右侧面板 + 底部扫描状态条
import { ref, computed } from 'vue'
import { store, selectDisk, startScan, doSearch, notify, drillDown, navigateBreadcrumb, jumpToPath } from '../store'
import { api } from '../api'
import { formatBytes, basename } from '../utils/format'
import Treemap from '../components/Treemap.vue'
import RightPanel from '../components/RightPanel.vue'
import AiResult from '../components/AiResult.vue'

// 当前树根路径(搜索/定位/AI 分析的默认作用域)
const currentRoot = computed(() =>
  store.breadcrumb.length ? store.breadcrumb[store.breadcrumb.length - 1].path : ''
)

const aiTarget = ref(null)

const rescanning = ref(false)

function usedPct(d) {
  if (!d || !d.totalBytes) return 0
  return Math.round(((d.totalBytes - d.freeBytes) / d.totalBytes) * 100)
}

async function onRescan() {
  rescanning.value = true
  const paths = store.currentDisk ? [`${store.currentDisk.letter}:\\`] : undefined
  await startScan(paths)
  rescanning.value = false
  notify('已开始重新扫描', 'ok')
}

async function onSearch() {
  await doSearch(store.searchQuery, currentRoot.value)
}

function onSearchResultClick(f) {
  // 若结果是目录直接进入,否则进入其父目录
  const isDir = /[\\/]$/.test(f.path)
  const target = isDir ? f.path : (f.path.replace(/[\\/][^\\/]*$/, '') || f.path)
  jumpToPath(target)
  store.searchResults = null
}

async function onCancelScan() {
  try {
    await api.scanCancel()
    notify('已请求取消扫描', 'ok')
  } catch (e) {
    notify(e.message)
  }
}

// 扫描状态供状态条使用
const scanStatus = computed(() => store.scanStatus)
</script>

<template>
  <div class="main">
    <!-- 顶部工具栏 -->
    <header class="toolbar">
      <div class="disks">
        <button
          v-for="d in store.disks"
          :key="d.letter"
          class="disk-tab"
          :class="{ active: store.currentDisk && d.letter === store.currentDisk.letter }"
          :title="`${d.label}${d.label === d.letter + ':' ? '' : d.label} 已用 ${usedPct(d)}% · 剩余 ${formatBytes(d.freeBytes)}`"
          @click="selectDisk(d)"
        >
          {{ d.label }}
          <span class="disk-pct" :class="{ low: usedPct(d) < 20 }">{{ usedPct(d) }}%</span>
        </button>
      </div>

      <div class="search-wrap">
        <input
          v-model="store.searchQuery"
          type="text"
          placeholder="搜索文件/目录(回车)"
          @keyup.enter="onSearch"
        />
        <div v-if="store.searchResults" class="search-drop">
          <div v-if="!store.searchResults.length" class="drop-tip">无匹配结果</div>
          <div
            v-for="(f, i) in store.searchResults"
            :key="f.path + i"
            class="drop-item"
            @click="onSearchResultClick(f)"
          >
            <div class="drop-main">
              <div class="drop-name">{{ f.name || basename(f.path) }}</div>
              <div class="drop-path">{{ f.path }}</div>
            </div>
            <span class="drop-size">{{ formatBytes(f.size) }}</span>
          </div>
        </div>
      </div>

      <div class="actions">
        <button :disabled="rescanning" @click="onRescan">
          {{ rescanning ? '扫描中…' : '重新扫描' }}
        </button>
        <button @click="aiTarget = currentRoot">AI 分析</button>
        <button @click="store.view = 'settings'">设置</button>
      </div>
    </header>

    <!-- 面包屑 -->
    <div class="breadcrumb">
      <template v-for="(b, i) in store.breadcrumb" :key="b.path + i">
        <span
          class="crumb"
          :class="{ current: i === store.breadcrumb.length - 1 }"
          @click="navigateBreadcrumb(i)"
        >
          {{ b.name }}
        </span>
        <span v-if="i < store.breadcrumb.length - 1" class="sep">/</span>
      </template>
    </div>

    <!-- 主区 -->
    <div class="content">
      <Treemap
        class="treemap"
        :tree="store.tree"
        :highlight-path="store.highlightPath"
        @nodeclick="drillDown"
      />
      <RightPanel />
    </div>

    <!-- 底部状态条 -->
    <footer class="statusbar">
      <template v-if="scanStatus && scanStatus.running">
        <span class="st-doing">扫描中 {{ scanStatus.phase || 'walk' }}:</span>
        <div class="prog-wrap">
          <div class="prog" :style="{ width: (scanStatus.progressPct || 0) + '%' }" />
        </div>
        <span class="st-pct">{{ scanStatus.progressPct || 0 }}%</span>
        <span class="st-bytes">已扫 {{ formatBytes(scanStatus.scannedBytes) }} · {{ scanStatus.scannedFiles || 0 }} 文件</span>
        <span class="st-path" :title="scanStatus.currentPath">{{ scanStatus.currentPath }}</span>
        <button class="cancel" @click="onCancelScan">取消</button>
      </template>
      <template v-else>
        <span class="st-idle">就绪</span>
        <span
          v-if="scanStatus && scanStatus.running === false && scanStatus.elapsedMs"
          class="st-idle-dim"
        >
          上次扫描耗时 {{ (scanStatus.elapsedMs / 1000).toFixed(1) }}s
        </span>
        <span v-if="store.treeLoading" class="st-idle-dim">树加载中…</span>
      </template>
    </footer>

    <!-- 工具栏 AI 分析弹窗 -->
    <AiResult v-if="aiTarget" :path="aiTarget" @close="aiTarget = null" />
  </div>
</template>

<style scoped>
.main {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 12px;
  background: var(--bg-panel);
  border-bottom: 1px solid var(--border);
  flex: 0 0 auto;
}
.disks {
  display: flex;
  gap: 4px;
  flex: 0 0 auto;
}
.disk-tab {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 10px;
  border-radius: 5px;
}
.disk-tab.active {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}
.disk-pct {
  font-size: 11px;
  color: var(--text-dim);
}
.disk-pct.low {
  color: var(--orange);
}
.disk-tab.active .disk-pct {
  color: #e6f0ff;
}
.search-wrap {
  position: relative;
  flex: 1;
  max-width: 460px;
}
.search-wrap input {
  width: 100%;
}
.search-drop {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  right: 0;
  background: var(--bg-panel);
  border: 1px solid var(--border);
  border-radius: 6px;
  max-height: 320px;
  overflow: auto;
  z-index: 500;
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.5);
}
.drop-tip {
  padding: 14px;
  color: var(--text-dim);
  text-align: center;
}
.drop-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  cursor: pointer;
  border-bottom: 1px solid rgba(47, 53, 70, 0.5);
}
.drop-item:hover {
  background: var(--bg-hover);
}
.drop-main {
  flex: 1;
  min-width: 0;
}
.drop-name {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.drop-path {
  font-size: 11px;
  color: var(--text-dim);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.drop-size {
  font-size: 12px;
  color: var(--text-dim);
  flex: 0 0 auto;
}
.actions {
  display: flex;
  gap: 6px;
  margin-left: auto;
}
.breadcrumb {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
  padding: 6px 12px;
  border-bottom: 1px solid var(--border);
  flex: 0 0 auto;
  font-size: 12px;
}
.crumb {
  color: var(--accent);
  cursor: pointer;
  padding: 2px 6px;
  border-radius: 4px;
}
.crumb:hover {
  background: var(--bg-hover);
}
.crumb.current {
  color: var(--text);
  cursor: default;
}
.sep {
  color: var(--text-dim);
}
.content {
  flex: 1;
  display: flex;
  min-height: 0;
}
.treemap {
  flex: 1;
  min-width: 0;
}
.statusbar {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 12px;
  background: var(--bg-panel);
  border-top: 1px solid var(--border);
  flex: 0 0 auto;
  font-size: 12px;
  color: var(--text-dim);
}
.st-doing {
  color: var(--accent);
  flex: 0 0 auto;
}
.prog-wrap {
  width: 160px;
  height: 8px;
  background: #14171d;
  border-radius: 4px;
  overflow: hidden;
  flex: 0 0 auto;
}
.prog {
  height: 100%;
  background: linear-gradient(90deg, #3d5a80, #5b9bd5);
  transition: width 0.4s;
}
.st-pct {
  font-variant-numeric: tabular-nums;
  flex: 0 0 auto;
}
.st-bytes {
  flex: 0 0 auto;
}
.st-path {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cancel {
  padding: 2px 10px;
  font-size: 12px;
  flex: 0 0 auto;
}
.st-idle {
  color: var(--green);
}
.st-idle-dim {
  color: var(--text-dim);
}
</style>
