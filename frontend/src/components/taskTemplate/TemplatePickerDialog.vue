<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from '@/i18n'
import { useLoading } from '@/composables/useLoading'
import { useErrorHandler } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import { api } from '@/api/client'
import { listTemplates, renderTemplate } from '@/api/task-templates'
import type { TaskTemplate, TemplateParameter, Location } from '@/types'
import ScheduleInput from '@/components/schedule/ScheduleInput.vue'
import { buildScheduleDataForType, scheduleLabel as buildScheduleLabel, scheduleStateFromData } from '@/components/schedule/registry'
import ParamField from '@/components/taskTemplate/fields/ParamField.vue'
import { defaultValueForParam } from '@/components/taskTemplate/paramRegistry'
import { getTaskKind, getTaskKindBadgeClass } from '@/composables/useTaskKinds'

const { td } = useI18n()
const { loading, withLoading } = useLoading()
const { error, setError, clearError } = useErrorHandler()

function taskKindLabel(kind: string): string {
  const key = getTaskKind(kind)?.labelKey
  return key ? td(key) : kind
}

const emit = defineEmits<{
  close: []
  apply: [template: TaskTemplate, taskDefaults: any, extraSchema: any]
}>()

// ── Step state ────────────────────────────────────────────────────

type Step = 'select' | 'params' | 'preview'

const step = ref<Step>('select')
const templates = ref<TaskTemplate[]>([])
const locations = ref<Location[]>([])
const groups = ref<any[]>([])
const selectedTemplate = ref<TaskTemplate | null>(null)
const params = ref<Record<string, any>>({})
const rendered = ref<any>(null)
const rendering = ref(false)

onMounted(() => {
  withLoading(async () => {
    try { templates.value = await listTemplates() } catch { templates.value = [] }
    try { locations.value = await api.get<Location[]>('/locations') } catch { locations.value = [] }
    try { groups.value = await api.get<any[]>('/groups') } catch { groups.value = [] }
  })
})

// ── Step: select template ─────────────────────────────────────────

// Standard parameters auto-appended to every template
const STANDARD_PARAMS: TemplateParameter[] = [
  { key: '_schedule_type', label: '调度方式', type: 'schedule', required: true },
  { key: '_location', label: '执行地点', type: 'location', required: false },
  { key: '_group',    label: '指派小组', type: 'group',    required: false },
]

// Schedule sub-state (mirrors task form)
const scheduleType = ref('daily')
const scheduleData = ref<Record<string, any>>({ time: '09:00' })

/** Merge standard params into template params (auto-append if not already defined) */
function mergedParams(tmpl: TaskTemplate | null): TemplateParameter[] {
  if (!tmpl) return STANDARD_PARAMS.filter(p => p.key !== '_schedule_type')
  const existing = new Set((tmpl.parameters || []).map(p => p.key))
  const extras = STANDARD_PARAMS.filter(p => !existing.has(p.key))
  return [...(tmpl.parameters || []), ...extras].filter(p => p.key !== '_schedule_type')
}

function selectTemplate(tmpl: TaskTemplate) {
  selectedTemplate.value = tmpl
  const allParams = mergedParams(tmpl)
  // Initialize params with defaults
  const p: Record<string, any> = {}
  allParams.forEach(param => {
    p[param.key] = defaultValueForParam(param)
  })
  params.value = p

  // Initialize schedule from template defaults
  const td = tmpl.task_defaults || {} as any
  scheduleType.value = td.schedule_type || 'daily'
  const sd = td.schedule_data || {} as any
  const scheduleState = scheduleStateFromData(scheduleType.value, sd)
  scheduleData.value = buildScheduleDataForType(scheduleType.value, scheduleState)

  rendered.value = null
  step.value = 'params'
}

function backToSelect() {
  step.value = 'select'
  selectedTemplate.value = null
  rendered.value = null
}

// ── Step: fill params & render ────────────────────────────────────

const hasParameters = computed(() => mergedParams(selectedTemplate.value).length > 0)

const scheduleLabel = computed(() => {
  const td2 = rendered.value?.task_defaults
  if (!td2) return ''
  return buildScheduleLabel(td2.schedule_type || 'daily', td2.schedule_data || {}, td)
})

async function handleRender() {
  if (!selectedTemplate.value) return
  rendering.value = true
  try {
    const renderParams: Record<string, any> = { ...params.value }
    // Merge schedule fields into params so the preview reflects user selections
    const scheduleState = scheduleStateFromData(scheduleType.value, scheduleData.value)
    renderParams['_schedule_type'] = scheduleType.value
    renderParams['_schedule_time'] = scheduleState.time
    renderParams['_schedule_date'] = scheduleState.date
    renderParams['_schedule_days'] = scheduleState.days
    renderParams['_schedule_year_day'] = scheduleState.yearDay
    // Parse array params from JSON string → actual array for Go template range
    for (const [key, val] of Object.entries(renderParams)) {
      if (typeof val === 'string' && val.startsWith('[')) {
        try { renderParams[key] = JSON.parse(val) } catch {}
      }
    }
    const result = await renderTemplate(selectedTemplate.value.template_code, renderParams)
    rendered.value = result
    step.value = 'preview'
  } catch (e: any) {
    setError(e)
  } finally {
    rendering.value = false
  }
}

// ── Step: apply ───────────────────────────────────────────────────

function handleApply() {
  if (!selectedTemplate.value || !rendered.value) return
  // Merge user-selected schedule into rendered task_defaults
  const td = { ...rendered.value.task_defaults }
  td.schedule_type = scheduleType.value
  const scheduleState = scheduleStateFromData(scheduleType.value, scheduleData.value)
  td.schedule_data = buildScheduleDataForType(scheduleType.value, scheduleState)
  // Merge standard params (group, location) into task_defaults
  if (params.value._group) td.group_id = params.value._group
  if (params.value._location) td.location_id = params.value._location
  emit('apply', selectedTemplate.value, td, rendered.value.extra_schema)
}

</script>

<template>
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/50" v-esc="() => emit('close')">
    <div class="bg-white dark:bg-gray-800 rounded-lg shadow-xl w-full max-w-4xl mx-4 max-h-[85vh] flex flex-col">
      <!-- Header -->
      <div class="flex items-center justify-between px-4 py-3 border-b dark:border-gray-700 flex-shrink-0">
        <h3 class="font-bold dark:text-gray-200">
          {{ step === 'select' ? '选择模板' : step === 'params' ? '填写参数' : '确认创建' }}
        </h3>
        <button class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-lg" @click="emit('close')">✕</button>
      </div>

      <div class="flex-1 overflow-auto p-4">
        <ErrorDisplay :error="error" @close="clearError" />
        <LoadingSpinner :text="td('app.loading')" v-if="loading" />

        <!-- Step 1: Template list -->
        <template v-else-if="step === 'select'">
          <div v-if="templates.length === 0" class="text-center text-gray-400 py-8">
            暂无可用模板
          </div>
          <div v-else class="grid grid-cols-2 gap-2">
            <div
              v-for="tmpl in templates" :key="tmpl.id"
              class="relative flex items-center gap-3 p-3 rounded-lg border border-gray-200 dark:border-gray-700 hover:bg-gray-50 dark:hover:bg-gray-700 cursor-pointer transition-colors overflow-hidden"
              @click="selectTemplate(tmpl)"
            >
              <!-- Kind badge (top-right corner) -->
              <div class="absolute -top-0.5 -right-0.5 w-14 h-14 overflow-hidden z-10">
                <div class="absolute top-2.5 -right-[18px] w-16 text-white text-[10px] font-medium text-center leading-4 rotate-45 shadow-sm"
                  :class="getTaskKindBadgeClass(tmpl.kind)"
                >{{ taskKindLabel(tmpl.kind) }}</div>
              </div>
              <span class="text-xl">{{ tmpl.icon || '📋' }}</span>
              <div class="flex-1 min-w-0">
                <div class="font-medium text-sm text-gray-900 dark:text-gray-100">{{ tmpl.name }}</div>
                <div class="text-xs text-gray-400 truncate">{{ tmpl.description || '' }}</div>
              </div>
            </div>
          </div>
        </template>

        <!-- Step 2: Parameters -->
        <template v-else-if="step === 'params' && selectedTemplate">
          <button class="text-xs text-gray-400 hover:text-gray-600 mb-3" @click="backToSelect">← 返回选择</button>

          <div class="mb-3">
            <span class="text-xl mr-2">{{ selectedTemplate.icon || '📋' }}</span>
            <span class="font-medium text-gray-900 dark:text-gray-100">{{ selectedTemplate.name }}</span>
          </div>

          <div v-if="!hasParameters" class="text-sm text-gray-400 mb-4">此模板无需参数</div>
          <div v-else class="space-y-3 mb-4">
            <div v-for="p in mergedParams(selectedTemplate)" :key="p.key" class="flex flex-col gap-1">
              <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                {{ p.label }}<span v-if="p.required" class="text-red-500">*</span>
              </label>
              <p v-if="p.description" class="text-xs text-gray-400">{{ p.description }}</p>

              <ParamField
                v-model="params[p.key]"
                :param="p"
                :locations="locations"
                :groups="groups"
              />
            </div>
          </div>

          <!-- Schedule (matches task creation form) -->
          <ScheduleInput
            v-model:schedule-type="scheduleType"
            v-model:schedule-data="scheduleData"
            class="mb-4"
          />

          <button
            class="w-full py-2 rounded-md bg-green-500 hover:bg-green-600 text-white text-sm font-medium disabled:opacity-50 transition-colors"
            :disabled="rendering"
            @click="handleRender"
          >{{ rendering ? td('app.rendering') : '预览' }}</button>
        </template>

        <!-- Step 3: Preview & Confirm -->
        <template v-else-if="step === 'preview' && rendered">
          <div class="p-3 bg-gray-50 dark:bg-gray-900 rounded-md border border-gray-200 dark:border-gray-700 mb-4">
            <h4 class="text-sm font-medium text-gray-600 dark:text-gray-400 mb-2">任务预览</h4>
            <div v-if="rendered.task_defaults?.name" class="text-sm text-gray-900 dark:text-gray-100 font-medium mb-2">
              {{ rendered.task_defaults.name }}
            </div>
            <div class="text-xs text-gray-500">
              调度：{{ scheduleLabel }}
            </div>
            <div v-if="rendered.task_defaults?.group_id" class="text-xs text-gray-500">小组：已指定</div>
            <div v-if="rendered.task_defaults?.location_id" class="text-xs text-gray-500">地点：已指定</div>
          </div>

          <button
            class="w-full py-2 rounded-md bg-green-500 hover:bg-green-600 text-white text-sm font-medium transition-colors"
            @click="handleApply"
          >填充到任务表单</button>
        </template>
      </div>
    </div>
  </div>
</template>
