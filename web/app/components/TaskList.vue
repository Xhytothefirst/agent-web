<script setup lang="ts">
import { ref } from 'vue'
import ElPagination from 'element-plus/es/components/pagination/index'
import 'element-plus/es/components/pagination/style/css'
import type { Task } from '../types/task'

defineProps<{
  tasks: Task[]
  selectedId: number | null
  uploading: boolean
  createError: string | null
  page: number
  pageSize: number
  total: number
}>()

const emit = defineEmits<{
  select: [id: number]
  create: [file: File]
  'page-change': [page: number]
}>()

const fileInput = ref<HTMLInputElement | null>(null)

function onFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  if (file) emit('create', file)
  input.value = '' // 允许再次选择同一文件
}

function statusLabel(status: string): string {
  return status === 'finish' ? '已结束' : '进行中'
}
</script>

<template>
  <aside class="task-list">
    <div class="create">
      <button class="create-btn" :disabled="uploading" @click="fileInput?.click()">
        {{ uploading ? '上传中…' : '创建任务' }}
      </button>
      <input ref="fileInput" type="file" class="file-input" @change="onFileChange" />
      <p v-if="createError" class="create-error">{{ createError }}</p>
    </div>
    <div class="items">
      <div
        v-for="t in tasks"
        :key="t.id"
        class="task-item"
        :class="{ active: t.id === selectedId }"
        @click="emit('select', t.id)"
      >
        <div class="name">{{ t.name }}</div>
        <div class="time">{{ t.createdAt ?? '—' }}</div>
        <span class="tag" :class="t.status === 'finish' ? 'finish' : 'start'">
          {{ statusLabel(t.status) }}
        </span>
      </div>
      <p v-if="tasks.length === 0" class="empty">暂无任务</p>
    </div>
    <div class="pager">
      <div class="total">共 {{ total }} 条</div>
      <ElPagination
        v-if="total > pageSize"
        :current-page="page"
        :page-size="pageSize"
        :total="total"
        :pager-count="5"
        small
        layout="prev, pager, next"
        @current-change="(p: number) => emit('page-change', p)"
      />
    </div>
  </aside>
</template>

<style scoped>
.task-list {
  width: 240px;
  flex-shrink: 0;
  border-right: 1px solid #e5e7eb;
  display: flex;
  flex-direction: column;
}
.create {
  flex-shrink: 0;
  padding: 0.5rem;
}
.items {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 0.5rem 0.5rem;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.create-btn {
  width: 100%;
  padding: 0.5rem 0.75rem;
  border-radius: 8px;
  border: none;
  background: #2563eb;
  color: #fff;
  font-size: 14px;
  cursor: pointer;
}
.create-btn:disabled {
  opacity: 0.6;
  cursor: default;
}
.file-input {
  display: none;
}
.create-error {
  color: #ef4444;
  font-size: 12px;
  margin: 4px 0 0;
}
.task-item {
  padding: 0.6rem 0.75rem;
  border-radius: 8px;
  cursor: pointer;
  border: 1px solid transparent;
}
.task-item:hover {
  background: #f9fafb;
}
.task-item.active {
  background: #eff6ff;
  border-color: #bfdbfe;
}
.name {
  font-size: 14px;
  font-weight: 600;
  color: #111827;
}
.time {
  font-size: 12px;
  color: #9ca3af;
  margin: 2px 0 6px;
}
.tag {
  display: inline-block;
  font-size: 12px;
  padding: 1px 8px;
  border-radius: 999px;
  color: #fff;
}
.tag.start {
  background: #22c55e;
}
.tag.finish {
  background: #ef4444;
}
.empty {
  color: #9ca3af;
  font-size: 13px;
  text-align: center;
}
.pager {
  flex-shrink: 0;
  border-top: 1px solid #e5e7eb;
  padding: 0.5rem 0.25rem;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}
.total {
  font-size: 12px;
  color: #9ca3af;
}
</style>
