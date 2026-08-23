<script setup>
// AI 分析结果弹窗:打开时自动调用 /api/ai/analyze 并展示结构化建议。
import { ref, watch, onMounted } from 'vue'
import { api } from '../api'
import { notify } from '../store'
import { gradeColor } from '../utils/format'
import Modal from './Modal.vue'

const props = defineProps({
  path: { type: String, default: '' },
})
const emit = defineEmits(['close'])

const loading = ref(false)
const error = ref('')
const model = ref('')
const result = ref(null)

async function analyze() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    const data = await api.aiAnalyze(props.path)
    model.value = (data && data.model) || ''
    result.value = (data && data.result) || null
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

onMounted(analyze)
watch(() => props.path, analyze)
</script>

<template>
  <Modal :title="`AI 分析 · ${path.split(/[\\/]/).pop() || path}`" width="640px" @close="emit('close')">
    <div v-if="loading" class="tip">分析中,请稍候…</div>
    <div v-else-if="error" class="err">{{ error }}(可在设置页配置 AI)</div>
    <template v-else-if="result">
      <div class="grid">
        <div class="row">
          <span class="k">分级</span>
          <span class="dot" :style="{ background: gradeColor(result.grade) || '#5b9bd5' }" />
          <span>{{ result.grade || '-' }}</span>
        </div>
        <div class="row"><span class="k">建议动作</span><span>{{ result.action || '-' }}</span></div>
        <div class="row"><span class="k">置信度</span><span>{{ result.confidence ?? '-' }}%</span></div>
        <div class="row"><span class="k">类别</span><span>{{ result.cat || '-' }}</span></div>
        <div class="row"><span class="k">模型</span><span>{{ model || '-' }}</span></div>
      </div>
      <div class="block">
        <div class="block-title">摘要</div>
        <div class="summary">{{ result.summary || '无' }}</div>
      </div>
      <div v-if="result.suggestedCommands && result.suggestedCommands.length" class="block">
        <div class="block-title">建议命令(不执行)</div>
        <div v-for="(c, i) in result.suggestedCommands" :key="i" class="cmd">
          <span class="cmd-shell">{{ c.shell }}</span>
          <code>{{ c.text }}</code>
        </div>
      </div>
    </template>
    <template v-else>
      <div class="tip">无分析结果</div>
    </template>
    <template #footer>
      <button @click="emit('close')">关闭</button>
      <button class="primary" :disabled="loading" @click="analyze">重新分析</button>
    </template>
  </Modal>
</template>

<style scoped>
.tip,
.err {
  padding: 20px 0;
  text-align: center;
  color: var(--text-dim);
}
.err {
  color: #f3b6b2;
}
.grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px 20px;
  margin-bottom: 14px;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.k {
  color: var(--text-dim);
  min-width: 64px;
}
.dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  flex: 0 0 auto;
}
.block {
  margin-bottom: 12px;
}
.block-title {
  color: var(--text-dim);
  margin-bottom: 6px;
  font-size: 12px;
}
.summary {
  line-height: 1.6;
  white-space: pre-wrap;
}
.cmd {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}
.cmd-shell {
  font-size: 11px;
  color: var(--accent);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 1px 6px;
  flex: 0 0 auto;
}
code {
  background: #14171d;
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 4px 8px;
  color: #c9d3e0;
  word-break: break-all;
  flex: 1;
}
</style>
