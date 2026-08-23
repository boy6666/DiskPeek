<script setup>
// 右侧窄面板:可删候选 / 最大文件 / 扩展名 三个页签
import { ref, computed } from 'vue'
import { store, notify } from '../store'
import { api } from '../api'
import { formatBytes, gradeColor, basename, isUnder } from '../utils/format'
import Modal from './Modal.vue'
import AiResult from './AiResult.vue'

const TABS = [
  { key: 'candidates', label: '可删候选' },
  { key: 'largest', label: '最大文件' },
  { key: 'exts', label: '扩展名' },
]
const GRADE_FILTERS = [
  { key: '', label: '全部' },
  { key: 'green', label: '绿色' },
  { key: 'yellow', label: '黄色' },
  { key: 'orange', label: '橙色' },
  { key: 'red', label: '红色' },
]

const gradeFilter = ref('')

// 候选按分级筛选
const filteredCandidates = computed(() => {
  if (!gradeFilter.value) return store.candidates
  return store.candidates.filter((c) => c.grade === gradeFilter.value)
})

// 候选详情弹窗
const detailCandidate = ref(null)
const cmdData = ref(null) // 生成命令结果
const cmdLoading = ref(false)
const cmdError = ref('')

// 最大文件行悬浮 AI
const hoverIdx = ref(-1)
const aiTarget = ref(null) // 打开 AI 弹窗的路径

// 当前树根(用于候选定位判定)
const currentRoot = computed(() =>
  store.breadcrumb.length ? store.breadcrumb[store.breadcrumb.length - 1].path : ''
)

function openDetail(c) {
  detailCandidate.value = c
  cmdData.value = null
  cmdError.value = ''
}

async function generateCommand(c) {
  cmdLoading.value = true
  cmdError.value = ''
  cmdData.value = null
  try {
    const data = await api.commands(c.path, c.action || 'delete')
    cmdData.value = data
  } catch (e) {
    cmdError.value = e.message
  } finally {
    cmdLoading.value = false
  }
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
    notify('已复制到剪贴板', 'ok')
  } catch (e) {
    notify('复制失败,请手动选择复制')
  }
}

function locateInTree(c) {
  if (isUnder(c.path, currentRoot.value)) {
    store.highlightPath = c.path
    notify(`已在 treemap 高亮:${c.path}`, 'ok')
  } else {
    notify('该路径不在当前浏览目录下,请先切到对应盘/目录', 'error')
  }
}

// 扩展名条形
const extsMax = computed(() => (store.exts.length ? Math.max(...store.exts.map((e) => e.size || 0)) : 0))
</script>

<template>
  <aside class="panel">
    <div class="tabs">
      <button
        v-for="t in TABS"
        :key="t.key"
        class="tab"
        :class="{ active: store.rightTab === t.key }"
        @click="store.rightTab = t.key"
      >
        {{ t.label }}
      </button>
    </div>

    <!-- 页签1:可删候选 -->
    <div v-if="store.rightTab === 'candidates'" class="tab-body">
      <div class="grade-pills">
        <button
          v-for="f in GRADE_FILTERS"
          :key="f.key"
          class="pill"
          :class="{ active: gradeFilter === f.key }"
          @click="gradeFilter = f.key"
        >
          {{ f.label }}
        </button>
      </div>
      <div class="list">
        <div v-if="!store.candidates.length" class="tip">暂无候选(完成一次扫描后自动生成)</div>
        <div
          v-for="(c, i) in filteredCandidates"
          :key="c.path + i"
          class="row"
          @click="openDetail(c)"
        >
          <span class="dot" :style="{ background: gradeColor(c.grade) || '#5b9bd5' }" />
          <div class="main">
            <div class="name" :title="c.path">{{ basename(c.path) || c.path }}</div>
            <div class="reason" :title="c.reason">{{ c.reason }}</div>
          </div>
          <span class="size">{{ formatBytes(c.size) }}</span>
        </div>
      </div>
    </div>

    <!-- 页签2:最大文件 -->
    <div v-else-if="store.rightTab === 'largest'" class="tab-body">
      <div class="list">
        <div v-if="!store.largest.length" class="tip">暂无数据(完成一次扫描后自动生成)</div>
        <div
          v-for="(f, i) in store.largest"
          :key="f.path + i"
          class="row"
          @mouseenter="hoverIdx = i"
          @mouseleave="hoverIdx = -1"
        >
          <div class="main">
            <div class="name" :title="f.path">{{ basename(f.path) || f.path }}</div>
            <div class="reason">{{ f.path }}</div>
          </div>
          <span v-if="f.ext" class="ext">{{ f.ext }}</span>
          <span class="size">{{ formatBytes(f.size) }}</span>
          <button v-if="hoverIdx === i" class="mini-ai" @click="aiTarget = f.path">AI 分析</button>
        </div>
      </div>
    </div>

    <!-- 页签3:扩展名 -->
    <div v-else class="tab-body">
      <div class="ext-head">
        <span>共 {{ store.exts.length }} 种扩展名</span>
        <span>{{ formatBytes(store.extsTotalSize) }}</span>
      </div>
      <div class="list">
        <div v-if="!store.exts.length" class="tip">暂无数据</div>
        <div v-for="e in store.exts.slice(0, 30)" :key="e.ext" class="ext-row" :title="`${e.ext} · ${e.count} 个文件`">
          <span class="ext-name">.{{ e.ext }}</span>
          <div class="bar-bg">
            <div class="bar" :style="{ width: extsMax ? (e.size / extsMax) * 100 + '%' : '0%' }" />
          </div>
          <span class="ext-count">{{ e.count }}</span>
          <span class="ext-size">{{ formatBytes(e.size) }}</span>
        </div>
      </div>
    </div>

    <!-- 候选详情弹窗 -->
    <Modal v-if="detailCandidate" title="候选详情" width="620px" @close="detailCandidate = null">
      <div class="cand-grid">
        <div class="cand-path">{{ detailCandidate.path }}</div>
        <div class="row"><span class="k">大小</span><span>{{ formatBytes(detailCandidate.size) }}</span></div>
        <div class="row"><span class="k">文件数</span><span>{{ detailCandidate.fileCount }}</span></div>
        <div class="row">
          <span class="k">分级</span>
          <span class="dot" :style="{ background: gradeColor(detailCandidate.grade) || '#5b9bd5' }" />
          <span>{{ detailCandidate.grade || '-' }}</span>
        </div>
        <div class="row"><span class="k">动作</span><span>{{ detailCandidate.action || '-' }}</span></div>
        <div class="row"><span class="k">置信度</span><span>{{ detailCandidate.confidence ?? '-' }}%</span></div>
        <div class="row"><span class="k">原因</span><span>{{ detailCandidate.reason || '-' }}</span></div>
      </div>

      <div v-if="cmdError" class="cmd-err">{{ cmdError }}</div>

      <div v-if="cmdData" class="cmds">
        <div class="cmds-note">DiskPeek 不执行任何命令,请务必人工审阅后再执行。</div>
        <div v-if="cmdData.note" class="cmds-note dim">{{ cmdData.note }}</div>
        <div v-for="(cm, i) in cmdData.commands" :key="i" class="cmd">
          <div class="cmd-head">
            <span class="shell">{{ cm.shell }}</span>
            <span class="risk" :class="cm.risk">{{ cm.risk }}</span>
            <span class="cmd-title">{{ cm.title }}</span>
            <button class="copy" @click="copyText(cm.text)">复制</button>
          </div>
          <code>{{ cm.text }}</code>
        </div>
      </div>

      <template #footer>
        <button @click="detailCandidate = null">关闭</button>
        <button v-if="detailCandidate" @click="locateInTree(detailCandidate)">在 treemap 中定位</button>
        <button class="primary" :disabled="cmdLoading" @click="generateCommand(detailCandidate)">
          {{ cmdLoading ? '生成中…' : '生成命令' }}
        </button>
      </template>
    </Modal>

    <!-- AI 分析弹窗(最大文件) -->
    <AiResult v-if="aiTarget" :path="aiTarget" @close="aiTarget = null" />
  </aside>
</template>

<style scoped>
.panel {
  width: 320px;
  flex: 0 0 320px;
  background: var(--bg-panel);
  border-left: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.tabs {
  display: flex;
  border-bottom: 1px solid var(--border);
  flex: 0 0 auto;
}
.tab {
  flex: 1;
  background: transparent;
  border: none;
  border-radius: 0;
  padding: 9px 0;
  color: var(--text-dim);
  border-bottom: 2px solid transparent;
}
.tab:hover {
  background: transparent;
  color: var(--text);
}
.tab.active {
  color: var(--text);
  border-bottom-color: var(--accent);
}
.tab-body {
  flex: 1;
  overflow: auto;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.grade-pills {
  display: flex;
  gap: 4px;
  padding: 8px;
  border-bottom: 1px solid var(--border);
  flex-wrap: wrap;
}
.pill {
  padding: 3px 9px;
  font-size: 12px;
  border-radius: 12px;
  background: transparent;
}
.pill.active {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}
.list {
  flex: 1;
  overflow: auto;
  padding: 4px 0;
}
.tip {
  padding: 20px 12px;
  color: var(--text-dim);
  text-align: center;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  cursor: pointer;
  border-bottom: 1px solid rgba(47, 53, 70, 0.4);
}
.row:hover {
  background: var(--bg-hover);
}
.dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  flex: 0 0 auto;
}
.main {
  flex: 1;
  min-width: 0;
}
.name {
  font-size: 13px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.reason {
  font-size: 11px;
  color: var(--text-dim);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  margin-top: 2px;
}
.size {
  font-size: 12px;
  color: var(--text-dim);
  flex: 0 0 auto;
  font-variant-numeric: tabular-nums;
}
.ext {
  font-size: 11px;
  color: var(--accent);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 1px 5px;
  flex: 0 0 auto;
}
.mini-ai {
  padding: 2px 8px;
  font-size: 12px;
  flex: 0 0 auto;
}
.ext-head {
  display: flex;
  justify-content: space-between;
  padding: 8px 10px;
  color: var(--text-dim);
  border-bottom: 1px solid var(--border);
  font-size: 12px;
}
.ext-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 10px;
}
.ext-name {
  width: 60px;
  text-align: right;
  font-size: 12px;
  color: var(--text);
  flex: 0 0 auto;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bar-bg {
  flex: 1;
  height: 10px;
  background: #14171d;
  border-radius: 5px;
  overflow: hidden;
  min-width: 40px;
}
.bar {
  height: 100%;
  background: linear-gradient(90deg, #3d5a80, #5b9bd5);
  border-radius: 5px;
}
.ext-count {
  font-size: 11px;
  color: var(--text-dim);
  width: 40px;
  text-align: right;
  flex: 0 0 auto;
}
.ext-size {
  font-size: 12px;
  color: var(--text-dim);
  width: 64px;
  text-align: right;
  flex: 0 0 auto;
  font-variant-numeric: tabular-nums;
}
/* 候选详情 */
.cand-grid {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.cand-path {
  word-break: break-all;
  color: var(--accent);
  padding-bottom: 6px;
  border-bottom: 1px solid var(--border);
  margin-bottom: 4px;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.k {
  color: var(--text-dim);
  width: 56px;
  flex: 0 0 auto;
}
.cmd-err {
  color: #f3b6b2;
  margin-top: 10px;
}
.cmds {
  margin-top: 14px;
  border-top: 1px solid var(--border);
  padding-top: 10px;
}
.cmds-note {
  color: var(--yellow);
  margin-bottom: 6px;
  font-size: 12px;
}
.cmds-note.dim {
  color: var(--text-dim);
}
.cmd {
  margin-bottom: 8px;
}
.cmd-head {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 4px;
}
.shell {
  font-size: 11px;
  color: var(--accent);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 1px 6px;
}
.risk {
  font-size: 11px;
  border-radius: 4px;
  padding: 1px 6px;
}
.risk.low {
  color: var(--green);
  background: rgba(55, 184, 100, 0.12);
}
.risk.medium {
  color: var(--yellow);
  background: rgba(219, 180, 44, 0.12);
}
.risk.high {
  color: var(--red);
  background: rgba(210, 73, 63, 0.12);
}
.cmd-title {
  font-size: 12px;
  color: var(--text-dim);
  flex: 1;
}
.copy {
  padding: 1px 8px;
  font-size: 11px;
}
code {
  display: block;
  background: #14171d;
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 6px 8px;
  color: #c9d3e0;
  word-break: break-all;
  white-space: pre-wrap;
  font-size: 12px;
}
</style>
