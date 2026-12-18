<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n, type I18nKey } from '@/i18n'
import { api } from '@/api/client'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import { useToast } from '@/composables/useToast'
import { useErrorHandler } from '@/composables/useErrorHandler'
import { getDefaultCheckItems, getTaskKinds, getFormComponent, getDefaultTaskKind, buildDisplaySummary, serializeExtra, parseExtra } from '@/composables/useTaskKinds'
import { buildScheduleDataForType, getScheduleTypes, isOneShotSchedule, scheduleStateFromData, applyTemplateForType } from '@/components/schedule/registry'
import ScheduleDataFields from '@/components/schedule/ScheduleDataFields.vue'
import { COMMON_TIMEZONES, formatInstantInTimezone, getDeviceTimezone, isValidTimezone, wallTimeToInstant } from '@/composables/timezone'
import WebhookListEditor from '@/components/WebhookListEditor.vue'
import NotificationSettingEditor from '@/components/NotificationSettingEditor.vue'
import { formToWebhookInput, validateWebhookForms, webhookValidationErrorKey, webhooksToForms, type WebhookForm } from '@/composables/useWebhookForm'
import { ApiRequestError, type FamilyGroup, type Task, type TaskTemplate, type Webhook } from '@/types'

const props = defineProps<{
  familyTimezone: string
  locations: { id: string; name: string; color: string; floor_plan_id?: string }[]
  groups: FamilyGroup[]
}>()

const emit = defineEmits<{ saved: [] }>()

const { t } = useI18n()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()

const open = ref(false)
const editingTask = ref<Task | null>(null)
const taskName = ref('')
const taskTimezoneSource = ref<'family' | 'device' | 'custom'>('family')
const taskCustomTimezone = ref('')
const taskDuration = ref('')
const taskPreviousTodoStrategy = ref('keep')
const taskGroupID = ref('')
const taskLocationID = ref('')
const taskKind = ref(getDefaultTaskKind())
const checkItems = ref<any[]>([])
const webhookForms = ref<WebhookForm[]>([])
const configTab = ref<'general' | 'advanced'>('general')
const saving = ref(false)

const taskSchedule = ref('daily')
const taskScheduleData = ref<Record<string, any>>({ time: '09:00' })

function resetSchedule() {
  taskSchedule.value = 'daily'
  taskScheduleData.value = { time: '09:00' }
}

function setScheduleType(type: string | undefined) {
  taskSchedule.value = type || 'daily'
}

function openTemplate(data: Record<string, any> = {}) {
  const state = applyTemplateForType(taskSchedule.value, data, scheduleStateFromData(taskSchedule.value, data))
  taskScheduleData.value = buildScheduleDataForType(taskSchedule.value, state)
}

function loadScheduleData(data: Record<string, any> = {}) {
  const state = scheduleStateFromData(taskSchedule.value, data)
  taskScheduleData.value = buildScheduleDataForType(taskSchedule.value, state)
}

function buildScheduleData() {
  const state = scheduleStateFromData(taskSchedule.value, taskScheduleData.value)
  return buildScheduleDataForType(taskSchedule.value, state)
}

interface PolicyOption {
  name: string
  description: string
}

const POLICY_LABEL_KEYS: Record<string, I18nKey> = {
  keep: 'taskForm.policyKeep',
  update_time: 'taskForm.policyUpdateTime',
  skip: 'taskForm.policySkip',
  allow_multiple: 'taskForm.policyAllowMultiple',
}

const policies = ref<PolicyOption[]>([
  { name: 'keep', description: '' },
  { name: 'update_time', description: '' },
  { name: 'skip', description: '' },
  { name: 'allow_multiple', description: '' },
])

function policyLabel(p: PolicyOption): string {
  const key = POLICY_LABEL_KEYS[p.name]
  return key ? t(key) : (p.description || p.name)
}

onMounted(async () => {
  try {
    const list = await api.get<PolicyOption[]>('/task-policies')
    if (Array.isArray(list) && list.length > 0) policies.value = list
  } catch { /* keep built-in fallback */ }
})

const allKinds = computed(() => getTaskKinds())
const SCHEDULE_TYPES = getScheduleTypes()
const DURATION_OPTIONS = [
  { value: '15m', label: '15分钟' },
  { value: '30m', label: '30分钟' },
  { value: '1h', label: '1小时' },
  { value: '2h', label: '2小时' },
  { value: '4h', label: '4小时' },
  { value: '8h', label: '8小时' },
  { value: '1d', label: '1天' },
]

const deviceTimezone = getDeviceTimezone()
const timezoneOptions = computed(() => Array.from(new Set([deviceTimezone, ...COMMON_TIMEZONES])))
const taskTimezone = computed(() => {
  if (taskTimezoneSource.value === 'family') return props.familyTimezone
  if (taskTimezoneSource.value === 'device') return deviceTimezone
  return taskCustomTimezone.value.trim() || props.familyTimezone
})
const taskTimezoneIsValid = computed(() => isValidTimezone(taskTimezone.value))
const taskOncePreview = computed(() => {
  if (!isOneShotSchedule(taskSchedule.value) || !taskScheduleData.value.date || !taskScheduleData.value.time) return ''
  if (!taskTimezoneIsValid.value) return ''
  const instant = wallTimeToInstant(taskScheduleData.value.date, taskScheduleData.value.time, taskTimezone.value)
  if (!instant) return t('taskForm.timezoneInvalidLocal')
  return formatInstantInTimezone(instant.toISOString(), deviceTimezone)
})

function close() {
  open.value = false
}

function openCreate(kind?: string) {
  kind = kind || getDefaultTaskKind()
  editingTask.value = null
  taskName.value = ''
  resetSchedule()
  taskTimezoneSource.value = 'family'
  taskCustomTimezone.value = ''
  taskDuration.value = ''
  taskPreviousTodoStrategy.value = 'keep'
  taskGroupID.value = ''
  taskLocationID.value = ''
  taskKind.value = kind
  checkItems.value = getDefaultCheckItems(kind) ? [...getDefaultCheckItems(kind)!] : []
  webhookForms.value = []
  configTab.value = 'general'
  clearError()
  open.value = true
}

/** Called when user confirms a template → pre-fill the task form. */
function applyTemplate(tmpl: TaskTemplate, taskDefaults: any, extraSchema: any) {
  editingTask.value = null
  taskName.value = taskDefaults?.name || ''
  setScheduleType(taskDefaults?.schedule_type || 'daily')
  taskDuration.value = taskDefaults?.duration || ''
  taskPreviousTodoStrategy.value = typeof taskDefaults?.previous_todo_strategy === 'string' && taskDefaults.previous_todo_strategy
    ? taskDefaults.previous_todo_strategy
    : 'keep'
  taskGroupID.value = taskDefaults?.group_id || ''
  taskLocationID.value = taskDefaults?.location_id || ''
  webhookForms.value = []
  configTab.value = 'general'
  taskKind.value = tmpl.kind
  if (typeof taskDefaults?.timezone === 'string' && isValidTimezone(taskDefaults.timezone)) {
    taskTimezoneSource.value = 'custom'
    taskCustomTimezone.value = taskDefaults.timezone
  } else {
    taskTimezoneSource.value = 'family'
    taskCustomTimezone.value = ''
  }
  openTemplate(taskDefaults?.schedule_data || {})

  // Populate kind-specific extra fields from template extra_schema.
  const parsedExtra = parseExtra(tmpl.kind, extraSchema)
  if (parsedExtra && parsedExtra.length > 0) {
    checkItems.value = JSON.parse(JSON.stringify(parsedExtra))
  } else {
    checkItems.value = getDefaultCheckItems(tmpl.kind) ? [...getDefaultCheckItems(tmpl.kind)!] : []
  }
  clearError()
  open.value = true
}

async function openEdit(task: Task) {
  editingTask.value = task
  taskName.value = task.name
  setScheduleType(task.schedule_type)
  taskGroupID.value = task.group_id || ''
  taskLocationID.value = task.location_id || ''
  taskPreviousTodoStrategy.value = task.previous_todo_strategy || 'keep'
  taskKind.value = task.kind || getDefaultTaskKind()
  const tz = task.timezone || ''
  if (isValidTimezone(tz)) {
    if (tz === props.familyTimezone) {
      taskTimezoneSource.value = 'family'
      taskCustomTimezone.value = ''
    } else if (tz === deviceTimezone) {
      taskTimezoneSource.value = 'device'
      taskCustomTimezone.value = ''
    } else {
      taskTimezoneSource.value = 'custom'
      taskCustomTimezone.value = tz
    }
  } else {
    taskTimezoneSource.value = 'family'
    taskCustomTimezone.value = ''
  }
  checkItems.value = []
  webhookForms.value = []
  configTab.value = 'general'

  const editKind = task.kind || getDefaultTaskKind()
  if (getFormComponent(editKind)) {
    try {
      const res = await api.get<{ extra: any }>('/tasks/' + task.id + '?with_extra=true')
      checkItems.value = parseExtra(editKind, res.extra)
    } catch { /* non-critical */ }
  }
  try {
    const hooks = await api.get<Webhook[]>('/tasks/' + task.id + '/webhooks')
    webhookForms.value = webhooksToForms(Array.isArray(hooks) ? hooks : [])
  } catch { webhookForms.value = [] }

  open.value = true
  loadScheduleData(task.schedule_data || {})
  taskDuration.value = task.duration || ''
  clearError()
}

async function saveTask() {
  if (saving.value) return
  const timezone = taskTimezone.value
  if (!isValidTimezone(timezone)) {
    setError(new ApiRequestError({ code: 'VALIDATION_ERROR', summary: t('taskForm.timezoneInvalid') }, 400))
    return
  }
  const webhookError = validateWebhookForms(webhookForms.value)
  if (webhookError) {
    configTab.value = 'advanced'
    const key = webhookValidationErrorKey(webhookError)
    setError(new ApiRequestError({ code: 'VALIDATION_ERROR', summary: key ? t(key) : webhookError }, 400))
    return
  }
  saving.value = true
  const data = buildScheduleData()
  const taskFields: any = {
    name: taskName.value,
    schedule_type: taskSchedule.value,
    schedule_data: data,
    timezone,
    duration: taskDuration.value || undefined,
    previous_todo_strategy: taskPreviousTodoStrategy.value || 'keep',
    kind: taskKind.value,
    enabled: editingTask.value?.enabled ?? true,
  }
  if (taskGroupID.value) taskFields.group_id = taskGroupID.value
  if (taskLocationID.value) taskFields.location_id = taskLocationID.value

  const body: any = { task: taskFields }
  const extra = serializeExtra(taskKind.value, checkItems.value)
  if (extra !== undefined) {
    body.extra = extra
  }
  const displaySummary = buildDisplaySummary(taskKind.value, { task: taskFields, extra })
  if (displaySummary) {
    taskFields.display_summary = displaySummary
  }

  const webhooksBody = { webhooks: webhookForms.value.map(formToWebhookInput) }
  try {
    if (editingTask.value) {
      await api.put('/tasks/' + editingTask.value.id, body)
      await api.put('/tasks/' + editingTask.value.id + '/webhooks', webhooksBody)
      toast.success('任务已更新')
    } else {
      const created = await api.post<Task>('/tasks', body)
      editingTask.value = created
      if (webhookForms.value.length > 0) {
        await api.put('/tasks/' + created.id + '/webhooks', webhooksBody)
      }
      toast.success('任务已创建')
    }
    open.value = false
    emit('saved')
  } catch (e: any) { setError(e) }
  finally { saving.value = false }
}

defineExpose({ openCreate, openEdit, applyTemplate, close })
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="modal-overlay" v-esc="close">
      <div class="modal-panel max-w-5xl p-0 overflow-hidden flex flex-col h-[85vh] max-h-[760px]">
        <div class="flex items-center justify-between px-5 py-3 border-b dark:border-gray-700">
          <h3 class="font-bold dark:text-gray-200 truncate min-w-0 mr-2" data-testid="task-modal-title" :title="editingTask ? taskName : t('taskKind.create')">
            {{ editingTask ? (taskName || t('taskCard.edit')) : t('taskKind.create') }}
          </h3>
          <button class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-lg flex-shrink-0" @click="close">✕</button>
        </div>
        <div class="flex-1 min-h-0 overflow-auto p-5">
          <ErrorDisplay :error="error" @close="clearError" />
          <div class="tabs-sm" role="tablist">
            <button
              type="button"
              role="tab"
              class="tab-sm"
              :class="{ active: configTab === 'general' }"
              data-testid="task-tab-general"
              @click="configTab = 'general'"
            >{{ t('taskForm.generalConfig') }}</button>
            <button
              type="button"
              role="tab"
              class="tab-sm flex items-center gap-1"
              :class="{ active: configTab === 'advanced' }"
              data-testid="task-tab-advanced"
              @click="configTab = 'advanced'"
            >
              <span>{{ t('taskForm.advancedConfig') }}</span>
              <span v-if="webhookForms.length" class="text-[10px] px-1 rounded-full bg-primary/10 text-primary">{{ webhookForms.length }}</span>
            </button>
          </div>
          <div v-if="configTab === 'general'" class="space-y-3">
            <!-- 基本信息 -->
            <section class="rounded-lg border border-gray-200 dark:border-gray-700 bg-gray-50/60 dark:bg-gray-900/20 p-3.5">
              <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400 mb-2.5">{{ t('taskForm.basicInfo') }}</h4>
              <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
                <div>
                  <label class="text-xs text-gray-400 block mb-1">任务类型</label>
                  <select v-model="taskKind" data-testid="task-kind" class="input" :disabled="!!editingTask">
                    <option v-for="k in allKinds" :key="k.kind" :value="k.kind">{{ t(k.labelKey) }}</option>
                  </select>
                </div>
                <div class="md:col-span-2">
                  <label class="text-xs text-gray-400 block mb-1">任务名称</label>
                  <input v-model="taskName" data-testid="task-name" class="input" placeholder="输入任务名称" />
                </div>
              </div>
            </section>

            <!-- 调度设置 -->
            <section class="rounded-lg border border-gray-200 dark:border-gray-700 bg-gray-50/60 dark:bg-gray-900/20 p-3.5">
              <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400 mb-2.5">{{ t('taskForm.scheduleSettings') }}</h4>
              <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
                <div>
                  <label class="text-xs text-gray-400 block mb-1">调度方式</label>
                  <select v-model="taskSchedule" class="input">
                    <option v-for="s in SCHEDULE_TYPES" :key="s.value" :value="s.value">{{ t(s.labelKey) }}</option>
                  </select>
                </div>
                <div>
                  <label class="text-xs text-gray-400 block mb-1">触发时间</label>
                  <input v-model="taskScheduleData.time" type="time" class="input" />
                </div>
                <div>
                  <label class="text-xs text-gray-400 block mb-1">{{ t('taskForm.timezone') }}</label>
                  <div class="space-y-1.5">
                    <select v-model="taskTimezoneSource" data-testid="task-timezone-source" class="input">
                      <option value="family">{{ t('taskForm.tzFamily') }} · {{ familyTimezone }}</option>
                      <option value="device">{{ t('taskForm.tzDevice') }} · {{ deviceTimezone }}</option>
                      <option value="custom">{{ t('taskForm.tzCustom') }}</option>
                    </select>
                    <input
                      v-if="taskTimezoneSource === 'custom'"
                      v-model="taskCustomTimezone"
                      data-testid="task-timezone-custom"
                      list="task-timezone-options"
                      class="input"
                      :placeholder="t('taskForm.tzPlaceholder')"
                    />
                    <datalist id="task-timezone-options">
                      <option v-for="tz in timezoneOptions" :key="tz" :value="tz" />
                    </datalist>
                  </div>
                  <p class="text-xs text-gray-400 mt-1">{{ t('taskForm.timezoneHint') }}</p>
                  <p v-if="!taskTimezoneIsValid" class="text-xs text-danger mt-1">{{ t('taskForm.timezoneInvalid') }}</p>
                  <p v-else-if="taskOncePreview" class="text-xs text-gray-400 mt-1">
                    {{ t('taskForm.timezonePreview') }}: {{ taskOncePreview }}
                  </p>
                </div>
                <div v-if="taskSchedule !== 'daily'" class="md:col-span-3">
                  <ScheduleDataFields v-model="taskScheduleData" :type="taskSchedule" />
                </div>
              </div>
            </section>

            <!-- 执行策略 -->
            <section class="rounded-lg border border-gray-200 dark:border-gray-700 bg-gray-50/60 dark:bg-gray-900/20 p-3.5">
              <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400 mb-2.5">{{ t('taskForm.executionPolicy') }}</h4>
              <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
                <div>
                  <label class="text-xs text-gray-400 block mb-1">{{ t('taskForm.duration') }}（可选）</label>
                  <div class="flex flex-wrap gap-1.5 mb-1.5">
                    <button v-for="opt in DURATION_OPTIONS" :key="opt.value"
                      type="button"
                      data-testid="task-duration-preset"
                      class="text-xs px-2.5 py-1 rounded border transition-colors"
                      :class="taskDuration === opt.value ? 'bg-primary text-white border-primary' : 'border-gray-200 dark:border-gray-600 dark:text-gray-400 hover:border-primary'"
                      @click="taskDuration = taskDuration === opt.value ? '' : opt.value">
                      {{ opt.label }}
                    </button>
                  </div>
                  <div class="flex gap-1.5">
                    <input v-model="taskDuration" data-testid="task-duration" :placeholder="t('taskForm.durationPlaceholder')" class="input flex-1" />
                    <button v-if="taskDuration" type="button" class="text-xs text-gray-400 hover:text-danger flex-shrink-0" @click="taskDuration = ''">{{ t('taskForm.durationClear') }}</button>
                  </div>
                  <p class="text-xs text-gray-400 mt-1">{{ t('taskForm.durationHint') }}</p>
                </div>
                <div>
                  <label class="text-xs text-gray-400 block mb-1">{{ t('taskForm.previousTodoStrategy') }}</label>
                  <select v-model="taskPreviousTodoStrategy" data-testid="task-previous-strategy" class="input">
                    <option v-for="p in policies" :key="p.name" :value="p.name">{{ policyLabel(p) }}</option>
                  </select>
                  <p class="text-xs text-gray-400 mt-1">{{ t('taskForm.previousTodoStrategyHint') }}</p>
                </div>
              </div>
            </section>

            <!-- 分配与地点 -->
            <section class="rounded-lg border border-gray-200 dark:border-gray-700 bg-gray-50/60 dark:bg-gray-900/20 p-3.5">
              <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400 mb-2.5">{{ t('taskForm.assignment') }}</h4>
              <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
                <div>
                  <label class="text-xs text-gray-400 block mb-1">关联地点（可选）</label>
                  <div class="flex gap-2 items-center">
                    <select v-model="taskLocationID" class="input flex-1">
                      <option value="">不关联</option>
                      <option v-for="loc in locations" :key="loc.id" :value="loc.id">{{ loc.name }}</option>
                    </select>
                    <button v-if="taskLocationID" class="text-xs text-gray-400 hover:text-danger flex-shrink-0" @click="taskLocationID = ''">清除</button>
                  </div>
                </div>
                <div>
                  <label class="text-xs text-gray-400 block mb-1">分配给小组（可选）</label>
                  <div class="flex gap-2 items-center">
                    <select v-model="taskGroupID" class="input flex-1">
                      <option value="">全部成员</option>
                      <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
                    </select>
                    <button v-if="taskGroupID" class="text-xs text-gray-400 hover:text-danger flex-shrink-0" @click="taskGroupID = ''">清除</button>
                  </div>
                </div>
              </div>
            </section>

            <!-- 类型专属配置 -->
            <section v-if="getFormComponent(taskKind)" class="rounded-lg border border-gray-200 dark:border-gray-700 bg-gray-50/60 dark:bg-gray-900/20 p-3.5">
              <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400 mb-2.5">{{ t('taskForm.typeSettings') }}</h4>
              <component
                :is="getFormComponent(taskKind)"
                :key="taskKind"
                v-model="checkItems"
                :groups="groups"
                :locations="locations"
              />
            </section>
          </div>

          <!-- Advanced configuration -->
          <div v-else class="space-y-3">
            <section class="rounded-lg border border-gray-200 dark:border-gray-700 bg-gray-50/60 dark:bg-gray-900/20 p-3.5">
              <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400 mb-1">{{ t('taskForm.webhooks') }}</h4>
              <p class="text-xs text-gray-400 mb-3">{{ t('taskForm.webhooksHint') }}</p>
              <WebhookListEditor v-model="webhookForms" />
            </section>
            <section v-if="editingTask" class="rounded-lg border border-gray-200 dark:border-gray-700 bg-gray-50/60 dark:bg-gray-900/20 p-3.5">
              <NotificationSettingEditor scope="task" :task-id="editingTask.id" :show-title="false" />
            </section>
            <p v-else class="text-xs text-gray-400">{{ t('settingsPage.notificationTaskDisabledHint') }}</p>
          </div>
        </div>
        <div class="flex items-center justify-end gap-2 px-5 py-3 border-t dark:border-gray-700">
          <button class="btn-secondary min-w-[84px]" data-testid="task-cancel" @click="close">取消</button>
          <button class="btn-primary min-w-[96px]" data-testid="task-submit" :disabled="saving" @click="saveTask">{{ saving ? t('app.saving') : editingTask ? '保存' : '创建' }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
