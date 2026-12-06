<script setup lang="ts">
import { computed } from 'vue'
import CircleProgressImport from 'vue3-circle-progress/dist/circle-progress.common.js'
import 'vue3-circle-progress/dist/circle-progress.css'
import type { TaskProgress } from '../types/task'

// webpack CJS 构建导出 { default: Component }，Vite 互操作可能拿到包装对象，解包
const CircleProgress = (CircleProgressImport as any).default ?? CircleProgressImport

const props = defineProps<{
  progress: TaskProgress | null
  status: string
}>()

const percent = computed(() => {
  const p = props.progress
  if (!p || !p.total) return 0
  return Math.min(100, ((p.current ?? 0) / p.total) * 100)
})

const color = computed(() => (props.status === 'finish' ? '#ef4444' : '#22c55e'))
</script>

<template>
  <div class="ring-wrap">
    <CircleProgress
      :percent="percent"
      :size="220"
      :border-width="14"
      :border-bg-width="14"
      :fill-color="color"
      empty-color="#e5e7eb"
      :show-percent="false"
      :transition="600"
    />
    <!-- 该版本无中心 slot，用绝对定位覆盖层展示百分比与数量 -->
    <div class="center">
      <div class="pct">{{ percent.toFixed(1) }}%</div>
      <div class="count">{{ progress?.current ?? 0 }} / {{ progress?.total ?? 0 }}</div>
    </div>
  </div>
</template>

<style scoped>
.ring-wrap {
  position: relative;
  width: 220px;
  height: 220px;
}
.center {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  text-align: center;
  pointer-events: none;
}
.pct {
  font-size: 28px;
  font-weight: 700;
  color: #111827;
}
.count {
  font-size: 13px;
  color: #9ca3af;
  margin-top: 4px;
}
</style>
