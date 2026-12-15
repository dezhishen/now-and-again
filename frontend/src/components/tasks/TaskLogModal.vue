<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from '@/i18n'
import { api } from '@/api/client'
import LoadingSpinner from '@/components/LoadingSpinner.vue'

const { t } = useI18n()

const showLogs = ref(false)
const logTaskId = ref('')
const logTaskName = ref('')
const showSystemLogs = ref(false)
const logsLoading = ref(false)
const logPage = ref(1)
const logTotal = ref(0)
const logSearch = ref('')
const LOG_PAGE_SIZE = 10
const logs = ref<{ id: string; task_id: string; task_name?: string; status: string; message?: string; log_type: string; operator_id?: string; created_at: string }[]>([])

const logTotalPages = computed(() => Math.max(1, Math.ceil(logTotal.value / LOG_PAGE_SIZE)))

async function open(taskId: string, taskName: string) {
  logTaskId.value = taskId
  logTaskName.value = taskName
  showLogs.value = true
  showSystemLogs.value = false
  logPage.value = 1
  logTotal.value = 0
  logSearch.value = ''
  await loadLogs()
}

async function loadLogs() {
  logsLoading.value = true
  try {
    const type = showSystemLogs.value ? '' : 'user'
    const params = new URLSearchParams({ type, limit: String(LOG_PAGE_SIZE), offset: String((logPage.value - 1) * LOG_PAGE_SIZE) })
    const result = await api.get<any[]>('/tasks/' + logTaskId.value + '/logs?' + params)
    if (logSearch.value) {
      const filtered = result.filter((l: any) =>
        (l.message || '').includes(logSearch.value) || (l.status || '').includes(logSearch.value)
      )
      logs.value = filtered
      logTotal.value = filtered.length
    } else {
      logs.value = result
      logTotal.value = result.length < LOG_PAGE_SIZE ? (logPage.value - 1) * LOG_PAGE_SIZE + result.length : (logPage.value + 1) * LOG_PAGE_SIZE
    }
  } catch { logs.value = []; logTotal.value = 0 }
  finally { logsLoading.value = false }
}

async function toggleLogType() {
  showSystemLogs.value = !showSystemLogs.value
  logPage.value = 1
  await loadLogs()
}

function goLogPage(page: number) {
  logPage.value = page
  loadLogs()
}

function onLogSearch() {
  logPage.value = 1
  loadLogs()
}

const LOG_LABELS: Record<string, string> = {
  done: '完成', skipped: '跳过', manual: '手动生成',
  created: '创建', completed: '完成', follow_up: '创建跟进',
  rescheduled: '更新时间', generated: '生成待办',
}
const LOG_CLASSES: Record<string, string> = {
  done: 'text-green-500', skipped: 'text-gray-400', manual: 'text-blue-500',
  created: 'text-green-500', completed: 'text-green-500', follow_up: 'text-purple-500',
}
const LOG_TYPE_LABELS: Record<string, string> = { system: '系统' }

function logTypeLabel(logType: string): string {
  return LOG_TYPE_LABELS[logType] || ''
}

defineExpose({ open })
</script>

<template>
  <Teleport to="body">
    <div v-if="showLogs" class="fixed inset-0 z-50 flex items-center justify-center bg-black/60" v-esc="() => showLogs = false">
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow-2xl w-[90vw] max-w-2xl max-h-[75vh] flex flex-col">
        <div class="flex items-center justify-between px-4 py-3 border-b dark:border-gray-700 flex-shrink-0">
          <h3 class="font-bold dark:text-gray-200 truncate mr-2">📋 {{ logTaskName }}</h3>
          <div class="flex items-center gap-2 flex-shrink-0">
            <input
              v-model="logSearch"
              class="text-xs px-2 py-1 rounded border border-gray-200 dark:border-gray-600 bg-gray-50 dark:bg-gray-700 w-28"
              placeholder="搜索..."
              @input="onLogSearch"
            />
            <label class="text-xs text-gray-400 flex items-center gap-1 cursor-pointer whitespace-nowrap">
              <input type="checkbox" :checked="showSystemLogs" @change="toggleLogType" class="accent-primary" />
              系统
            </label>
            <button class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-lg" @click="showLogs = false">✕</button>
          </div>
        </div>
        <div class="flex-1 overflow-auto p-4" style="min-height: 300px; max-height: 340px">
          <div v-if="logsLoading" class="flex items-center justify-center py-8">
            <LoadingSpinner :text="t('app.loadingLogs')" />
          </div>
          <div v-else-if="logs.length === 0" class="text-center text-gray-400 py-4 text-sm">暂无操作记录</div>
          <template v-else>
            <!-- Header -->
            <div class="flex items-center gap-2 py-1.5 text-xs text-gray-400 border-b dark:border-gray-700">
              <span class="w-32 flex-shrink-0">时间</span>
              <span class="w-20 flex-shrink-0">任务</span>
              <span class="w-16 flex-shrink-0">状态</span>
              <span class="flex-1 min-w-0">内容</span>
            </div>
            <div v-for="log in logs" :key="log.id" class="flex items-start gap-2 py-1.5 text-sm border-b dark:border-gray-700 last:border-0">
              <span class="text-xs text-gray-400 w-32 flex-shrink-0">{{ new Date(log.created_at).toLocaleString() }}</span>
              <span class="text-xs text-primary bg-primary/10 px-1 rounded flex-shrink-0 w-20 truncate" :title="log.task_name">{{ log.task_name || '' }}</span>
              <span class="font-medium w-16 flex-shrink-0" :class="LOG_CLASSES[log.status] || 'text-gray-500'">{{ LOG_LABELS[log.status] || log.status }}</span>
              <span class="text-gray-400 truncate flex-1 min-w-0">{{ log.message || '' }}</span>
              <span v-if="logTypeLabel(log.log_type)" class="text-xs text-gray-400 flex-shrink-0">{{ logTypeLabel(log.log_type) }}</span>
            </div>
          </template>
        </div>
        <!-- Pagination -->
        <div v-if="logTotalPages > 1" class="flex items-center justify-center gap-1 px-4 py-2 border-t dark:border-gray-700 flex-shrink-0">
          <button class="w-7 h-7 rounded text-xs hover:bg-gray-100 dark:hover:bg-gray-700 disabled:opacity-30" :disabled="logPage <= 1" @click="goLogPage(logPage - 1)">◀</button>
          <template v-for="p in logTotalPages" :key="p">
            <button v-if="p <= 3 || p > logTotalPages - 3 || Math.abs(p - logPage) <= 1"
              class="w-7 h-7 rounded text-xs"
              :class="p === logPage ? 'bg-primary text-white' : 'hover:bg-gray-100 dark:hover:bg-gray-700'"
              @click="goLogPage(p)"
            >{{ p }}</button>
            <span v-else-if="p === 4 || p === logTotalPages - 3" class="text-xs text-gray-400">…</span>
          </template>
          <button class="w-7 h-7 rounded text-xs hover:bg-gray-100 dark:hover:bg-gray-700 disabled:opacity-30" :disabled="logPage >= logTotalPages" @click="goLogPage(logPage + 1)">▶</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
