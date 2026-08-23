<script setup>
// 设置视图:AI 配置、缓存、规则(规则保存在"保存"后 PUT 生效)
import { ref, reactive, onMounted } from 'vue'
import { store, loadSettings, loadRules, saveSettings, saveRules, notify } from '../store'

const GRADE_OPTIONS = ['green', 'yellow', 'orange', 'red']
const ACTION_OPTIONS = ['delete', 'clean', 'relocate', 'keep', 'inspect']
const ACTION_LABEL = {
  delete: '删除',
  clean: '清理',
  relocate: '迁移/软链',
  keep: '保留',
  inspect: '人工确认',
}

// ---------- AI 配置 ----------
const aiForm = reactive({ enabled: false, baseUrl: '', apiKey: '', model: '' })
const cacheOn = ref(false)
const uiForm = reactive({ defaultRoot: '', theme: 'dark', language: 'zh' })

function syncFromSettings() {
  const s = store.settings
  if (!s) return
  const ai = s.ai || {}
  aiForm.enabled = !!ai.enabled
  aiForm.baseUrl = ai.baseUrl || ''
  aiForm.apiKey = ''
  aiForm.model = ai.model || ''
  cacheOn.value = !!(s.cache && s.cache.enabled)
  const ui = s.ui || {}
  uiForm.defaultRoot = ui.defaultRoot || ''
  uiForm.theme = ui.theme || 'dark'
  uiForm.language = ui.language || 'zh'
}

async function saveAiCache() {
  const settings = {
    ai: { enabled: aiForm.enabled, baseUrl: aiForm.baseUrl, apiKey: aiForm.apiKey, model: aiForm.model },
    cache: { enabled: cacheOn.value },
    ui: uiForm,
    rules: localRules.value,
  }
  const ok = await saveSettings(settings)
  if (ok) await loadSettings()
}

// ---------- 规则 ----------
const localRules = ref([])

function slug(s) {
  return (s || '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
}

// 新增规则表单
const newRule = reactive({
  name: '',
  pathGlob: '',
  fileName: '',
  fileExt: '',
  grade: 'green',
  action: 'delete',
  reason: '',
  minSizeBytes: 0,
  staleDays: 0,
  confidence: 60,
  isDir: true,
})

function addRule() {
  if (!newRule.name.trim()) {
    notify('请填写规则名称')
    return
  }
  let id = slug(newRule.name) || 'rule-' + Date.now()
  // 避免 id 冲突
  let n = 1
  while (localRules.value.some((r) => r.id === id)) id = slug(newRule.name) + '-' + n++
  const pathGlob = newRule.pathGlob
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
  const fileExt = newRule.fileExt
    .split(',')
    .map((s) => s.trim().replace(/^\./, '.'))
    .filter(Boolean)
  localRules.value.push({
    id,
    enabled: true,
    name: newRule.name.trim(),
    match: {
      pathGlob: pathGlob.length ? pathGlob : null,
      fileName: newRule.fileName.trim() || null,
      fileExt: fileExt.length ? fileExt : null,
    },
    minSizeBytes: Number(newRule.minSizeBytes) || 0,
    staleDays: Number(newRule.staleDays) || 0,
    isDir: newRule.isDir,
    grade: newRule.grade,
    action: newRule.action,
    reason: newRule.reason.trim(),
    confidence: Number(newRule.confidence) || 0,
  })
  Object.assign(newRule, {
    name: '',
    pathGlob: '',
    fileName: '',
    fileExt: '',
    reason: '',
    grade: 'green',
    action: 'delete',
  })
  notify('规则已加入列表,点击"保存规则"后生效', 'ok')
}

function removeRule(id) {
  localRules.value = localRules.value.filter((r) => r.id !== id)
}

async function saveRulesNow() {
  await saveRules(localRules.value)
  await loadRules()
}

onMounted(async () => {
  await loadSettings()
  syncFromSettings()
  await loadRules()
  // 以 /api/rules 结果为准(失败时回退到 settings.rules)
  localRules.value = JSON.parse(JSON.stringify(store.rules || []))
})
</script>

<template>
  <div class="settings">
    <header class="head">
      <button @click="store.view = 'main'">← 返回</button>
      <h1>设置</h1>
    </header>

    <div class="body">
      <!-- AI 配置 -->
      <section class="card">
        <h2>AI 配置</h2>
        <div class="field">
          <div class="lbl">启用 AI 分析</div>
          <label class="switch">
            <input v-model="aiForm.enabled" type="checkbox" />
            <span class="slider" />
          </label>
        </div>
        <div class="field">
          <div class="lbl">Base URL</div>
          <input v-model="aiForm.baseUrl" class="wide" type="text" placeholder="https://api.deepseek.com/v1" />
        </div>
        <div class="field">
          <div class="lbl">API Key</div>
          <input v-model="aiForm.apiKey" class="wide" type="password" placeholder="留空 = 不修改已存密钥" autocomplete="off" />
        </div>
        <div class="field">
          <div class="lbl">模型</div>
          <input v-model="aiForm.model" class="wide" type="text" placeholder="deepseek-chat" />
        </div>
        <div class="hint">密钥保存在本机 data/settings.json(明文,离线工具).</div>
        <div class="actions">
          <button class="primary" @click="saveAiCache">保存</button>
        </div>
      </section>

      <!-- 缓存 -->
      <section class="card">
        <h2>缓存</h2>
        <div class="field">
          <div class="lbl">启用扫描缓存(SQLite,跨启动复用;关闭则仅内存)</div>
          <label class="switch">
            <input v-model="cacheOn" type="checkbox" />
            <span class="slider" />
          </label>
        </div>
        <div class="actions">
          <button class="primary" @click="saveAiCache">保存</button>
        </div>
      </section>

      <!-- 规则 -->
      <section class="card">
        <h2>规则</h2>
        <table class="rules">
          <thead>
            <tr>
              <th>id</th>
              <th>名称</th>
              <th>分级</th>
              <th>动作</th>
              <th>原因</th>
              <th>启用</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="!localRules.length">
              <td colspan="7" class="empty">暂无规则</td>
            </tr>
            <tr v-for="r in localRules" :key="r.id">
              <td class="cell-id" :title="r.id">{{ r.id }}</td>
              <td class="cell-name" :title="r.name">{{ r.name }}</td>
              <td>
                <select v-model="r.grade">
                  <option v-for="g in GRADE_OPTIONS" :key="g" :value="g">{{ g }}</option>
                </select>
              </td>
              <td>
                <select v-model="r.action">
                  <option v-for="a in ACTION_OPTIONS" :key="a" :value="a">{{ ACTION_LABEL[a] || a }}</option>
                </select>
              </td>
              <td class="cell-reason"><input v-model="r.reason" type="text" placeholder="原因" /></td>
              <td>
                <label class="switch">
                  <input v-model="r.enabled" type="checkbox" />
                  <span class="slider" />
                </label>
              </td>
              <td>
                <button class="danger" title="删除" @click="removeRule(r.id)">删除</button>
              </td>
            </tr>
          </tbody>
        </table>

        <h3>新增规则</h3>
        <div class="rule-form">
          <div class="field">
            <div class="lbl">名称 *</div>
            <input v-model="newRule.name" type="text" placeholder="如:npm 缓存" />
          </div>
          <div class="field">
            <div class="lbl">路径 glob(逗号分隔)</div>
            <input v-model="newRule.pathGlob" type="text" placeholder="**/node_modules/.cache/**, **/npm-cache/**" />
          </div>
          <div class="field">
            <div class="lbl">文件名 glob</div>
            <input v-model="newRule.fileName" type="text" placeholder="如 *.tmp、pagefile*" />
          </div>
          <div class="field">
            <div class="lbl">扩展名(逗号分隔)</div>
            <input v-model="newRule.fileExt" type="text" placeholder="如 .dmp, .tmp" />
          </div>
          <div class="field">
            <div class="lbl">分级</div>
            <select v-model="newRule.grade">
              <option v-for="g in GRADE_OPTIONS" :key="g" :value="g">{{ g }}</option>
            </select>
          </div>
          <div class="field">
            <div class="lbl">动作</div>
            <select v-model="newRule.action">
              <option v-for="a in ACTION_OPTIONS" :key="a" :value="a">{{ ACTION_LABEL[a] || a }}</option>
            </select>
          </div>
          <div class="field">
            <div class="lbl">原因</div>
            <input v-model="newRule.reason" type="text" placeholder="规则命中理由" />
          </div>
          <div class="field">
            <div class="lbl">最小大小(字节)</div>
            <input v-model.number="newRule.minSizeBytes" type="number" min="0" />
          </div>
          <div class="field">
            <div class="lbl">过期天数</div>
            <input v-model.number="newRule.staleDays" type="number" min="0" />
          </div>
          <div class="field">
            <div class="lbl">置信度</div>
            <input v-model.number="newRule.confidence" type="number" min="0" max="100" />
          </div>
          <div class="field">
            <div class="lbl">作用于目录</div>
            <label class="switch">
              <input v-model="newRule.isDir" type="checkbox" />
              <span class="slider" />
            </label>
          </div>
        </div>
        <div class="actions">
          <button @click="addRule">加入列表</button>
          <button class="primary" @click="saveRulesNow">保存规则</button>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.settings {
  flex: 1;
  overflow: auto;
  display: flex;
  flex-direction: column;
}
.head {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 16px;
  border-bottom: 1px solid var(--border);
  background: var(--bg-panel);
  flex: 0 0 auto;
}
.head h1 {
  font-size: 16px;
  margin: 0;
  font-weight: 600;
}
.body {
  max-width: 980px;
  width: 100%;
  margin: 0 auto;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.card {
  background: var(--bg-panel);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 16px;
}
.card h2 {
  margin: 0 0 12px;
  font-size: 14px;
}
.card h3 {
  margin: 18px 0 10px;
  font-size: 13px;
  color: var(--text-dim);
}
.field {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 10px;
}
.lbl {
  width: 130px;
  flex: 0 0 auto;
  color: var(--text-dim);
}
input.wide {
  flex: 1;
}
.field input[type='text'],
.field input[type='password'] {
  flex: 1;
}
.hint {
  color: var(--text-dim);
  font-size: 12px;
  margin: 4px 0 10px;
}
.actions {
  display: flex;
  gap: 8px;
  margin-top: 6px;
}
.rules {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}
.rules th,
.rules td {
  border-bottom: 1px solid rgba(47, 53, 70, 0.6);
  padding: 6px 8px;
  text-align: left;
  vertical-align: middle;
}
.rules th {
  color: var(--text-dim);
  font-weight: 500;
  white-space: nowrap;
}
.cell-id {
  color: var(--text-dim);
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cell-name {
  max-width: 180px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cell-reason input {
  width: 200px;
}
.empty {
  color: var(--text-dim);
  text-align: center;
  padding: 20px !important;
}
.rule-form {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0 18px;
}
.rule-form .field input[type='text'],
.rule-form .field input[type='number'] {
  flex: 1;
}
</style>
