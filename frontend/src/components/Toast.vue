<script setup>
import { ref, watch } from 'vue'
import { store } from '../store'

const visible = ref(false)
const typeClass = ref('')

// store.toast.ts 变化即触发新消息显示(3 秒后由 store 自动清空)
watch(
  () => store.toast.ts,
  () => {
    if (!store.toast.msg) {
      visible.value = false
      return
    }
    typeClass.value = store.toast.type
    visible.value = true
  }
)
</script>

<template>
  <transition name="toast">
    <div v-if="visible" class="toast" :class="[typeClass]">{{ store.toast.msg }}</div>
  </transition>
</template>

<style scoped>
.toast {
  position: fixed;
  top: 14px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 9999;
  max-width: 70vw;
  padding: 8px 16px;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: #2a2f3d;
  color: var(--text);
  box-shadow: 0 4px 18px rgba(0, 0, 0, 0.5);
  font-size: 13px;
  white-space: pre-wrap;
  word-break: break-all;
}
.toast.error {
  border-color: rgba(210, 73, 63, 0.6);
  color: #f3b6b2;
}
.toast.ok {
  border-color: rgba(55, 184, 100, 0.6);
  color: #b8e8c9;
}
.toast-enter-active,
.toast-leave-active {
  transition: all 0.25s;
}
.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateX(-50%) translateY(-8px);
}
</style>
