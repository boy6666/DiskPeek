<script setup>
import { onMounted } from 'vue'
import { store, loadDisks, loadSettings, selectDisk, startStatusPolling } from './store'
import MainView from './views/MainView.vue'
import SettingsView from './views/SettingsView.vue'
import Toast from './components/Toast.vue'

// 首屏:拉设置与盘符,默认选中第一个盘(或 settings.ui.defaultRoot 对应盘)
onMounted(async () => {
  startStatusPolling()
  await Promise.all([loadSettings(), loadDisks()])
  const disks = store.disks
  if (!disks.length) return
  let chosen = disks[0]
  const defRoot = store.settings && store.settings.ui && store.settings.ui.defaultRoot
  const m = defRoot && defRoot.match(/^([A-Za-z]):\\/)
  if (m) {
    const hit = disks.find((d) => d.letter.toUpperCase() === m[1].toUpperCase())
    if (hit) chosen = hit
  }
  selectDisk(chosen)
})
</script>

<template>
  <div class="app">
    <MainView v-if="store.view === 'main'" />
    <SettingsView v-else />
    <Toast />
  </div>
</template>

<style scoped>
.app {
  height: 100%;
  display: flex;
  flex-direction: column;
}
</style>
