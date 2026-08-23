<script setup>
defineProps({
  title: { type: String, default: '' },
  width: { type: String, default: '560px' },
})
defineEmits(['close'])
</script>

<template>
  <div class="overlay" @click.self="$emit('close')">
    <div class="modal" :style="{ width }">
      <div class="head">
        <span class="title">{{ title }}</span>
        <button class="close" @click="$emit('close')">×</button>
      </div>
      <div class="body">
        <slot />
      </div>
      <div v-if="$slots.footer" class="foot">
        <slot name="footer" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
}
.modal {
  background: var(--bg-panel);
  border: 1px solid var(--border);
  border-radius: 8px;
  max-width: 92vw;
  max-height: 84vh;
  display: flex;
  flex-direction: column;
  box-shadow: 0 10px 40px rgba(0, 0, 0, 0.6);
}
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border);
  font-size: 14px;
  font-weight: 600;
}
.close {
  background: transparent;
  border: none;
  font-size: 20px;
  line-height: 1;
  color: var(--text-dim);
  padding: 0 4px;
}
.close:hover {
  color: var(--text);
}
.body {
  padding: 14px;
  overflow: auto;
}
.foot {
  padding: 10px 14px;
  border-top: 1px solid var(--border);
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}
</style>
