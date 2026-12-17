<script lang="ts">
// ── Types & helpers exported for consumers ────────────────────────

export interface SubTaskModel {
  name: string
  kind: string
  schedule_type: string
  schedule_data: {
    time?: string
    date?: string
    days?: number[]
  }
  group_id?: string
  location_id?: string
}

/** The full data shape this component edits via v-model. */
export interface SubTaskData {
  task: SubTaskModel
  extra?: any
}

export function scheduleSummary(task: SubTaskModel): string {
  return compactScheduleLabel(task.schedule_type, task.schedule_data || {})
}

/** One-line description: "任务名 (每天09:00)" */
export function subTaskOneLiner(task: SubTaskModel): string {
  const name = task.name || '未命名'
  return name + ' (' + scheduleSummary(task) + ')'
}
</script>

<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useI18n } from '@/i18n'
import type { FamilyGroup } from '@/types'
import { getTaskKinds, getFormComponent, getDefaultCheckItems, getDefaultTaskKind, serializeExtra, parseExtra } from '@/composables/useTaskKinds'
import { compactScheduleLabel, getScheduleTypes } from '@/components/schedule/registry'
import ScheduleDataFields from '@/components/schedule/ScheduleDataFields.vue'

const { t } = useI18n()

const model = defineModel<SubTaskData>({ required: true })

const props = defineProps<{
  groups: FamilyGroup[]
  locations: { id: string; name: string }[]
  startExpanded?: boolean
}>()

const SCHEDULE_TYPES = getScheduleTypes()

const allKinds = computed(() => getTaskKinds())
const showModal = ref(props.startExpanded ?? false)
const openingModal = ref(false)

// ── Working draft (snapshot taken on modal open, written back on confirm) ──

const draft = reactive<SubTaskData>({
  task: { name: '', kind: getDefaultTaskKind(), schedule_type: 'daily', schedule_data: { time: '09:00' } },
})
const draftExtra = ref<any[]>([])

async function openModal() {
  openingModal.value = true

  // Deep-clone model value into draft
  const snap = cloneDeep(model.value)
  draft.task = snap.task
  // Ensure schedule_data
  if (!draft.task.schedule_data || typeof draft.task.schedule_data !== 'object') {
    draft.task.schedule_data = {}
  }
  // Load draft extra
  const kind = draft.task.kind || getDefaultTaskKind()
  if (snap.extra !== undefined) {
    draftExtra.value = cloneDeep(parseExtra(kind, snap.extra))
  } else {
    draftExtra.value = getDefaultCheckItems(kind) ? cloneDeep(getDefaultCheckItems(kind))! : []
  }
  showModal.value = true

  // Prevent kind watcher from resetting parsed extra during open tick.
  await nextTick()
  openingModal.value = false
}

// Reset draft extra only when user changes kind inside modal.
watch(() => draft.task.kind, (kind, prevKind) => {
  if (!showModal.value || openingModal.value) return
  if (kind === prevKind) return
  draftExtra.value = getDefaultCheckItems(kind) ? cloneDeep(getDefaultCheckItems(kind))! : []
})

// Commit draft back to model
function confirm() {
  model.value.task = cloneDeep(draft.task)
  model.value.extra = serializeExtra(draft.task.kind || getDefaultTaskKind(), draftExtra.value)
  showModal.value = false
}

// Close without saving
function cancel() {
  showModal.value = false
}

// ── Helpers ─────────────────────────────────────────────────────

function cloneDeep<T>(obj: T): T {
  if (obj === undefined || obj === null) return obj
  return JSON.parse(JSON.stringify(obj))
}

const kindLabel = computed(() => {
  const k = allKinds.value.find(k => k.kind === model.value.task?.kind)
  return k ? t(k.labelKey) : model.value.task?.kind || ''
})



const task = computed(() => model.value.task)

defineExpose({ scheduleSummary, subTaskOneLiner })
</script>

<template>
  <div class="space-y-1.5">
    <!-- Compact row: name + kind badge + config button (reads from model) -->
    <div class="flex items-center gap-2">
      <input
        v-model="task.name"
        data-testid="subtask-name-input"
        class="input text-xs flex-1 min-w-[100px]"
        :placeholder="t('taskForm.taskName')"
      />
      <span class="text-[10px] px-1.5 py-0.5 rounded bg-blue-100 dark:bg-blue-900/30 text-blue-600 dark:text-blue-400 flex-shrink-0">{{ kindLabel }}</span>
      <button
        data-testid="subtask-config-btn"
        class="text-xs text-blue-500 hover:text-blue-600 flex-shrink-0 whitespace-nowrap"
        @click="openModal"
      >
        配置 ▸
      </button>
    </div>

    <!-- Summary pill (reads from model) -->
    <div v-if="task.name" class="text-xs text-blue-400 bg-blue-50 dark:bg-blue-900/20 rounded px-2 py-0.5">
      📋 {{ subTaskOneLiner(task) }}
    </div>

    <!-- Modal editor (works on draft snapshot) -->
    <Teleport to="body">
      <div v-if="showModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/60" v-esc="() => showModal = false">
        <div class="bg-white dark:bg-gray-800 rounded-xl shadow-2xl w-[90vw] max-w-lg max-h-[85vh] flex flex-col">
          <div class="flex items-center justify-between px-4 py-3 border-b dark:border-gray-700">
            <h3 class="font-bold dark:text-gray-200">📋 编辑子任务</h3>
            <button class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-lg" @click="cancel">✕</button>
          </div>
          <div class="flex-1 overflow-auto p-4 space-y-3">
            <!-- Kind selector -->
            <div class="flex items-center gap-2">
              <label class="text-xs text-gray-400 w-12 flex-shrink-0">类型</label>
              <select v-model="draft.task.kind" data-testid="subtask-kind-select" class="input text-xs flex-1">
                <option v-for="k in allKinds" :key="k.kind" :value="k.kind">{{ t(k.labelKey) }}</option>
              </select>
            </div>

            <!-- Schedule type -->
            <div class="flex items-center gap-2">
              <label class="text-xs text-gray-400 w-12 flex-shrink-0">{{ t('taskForm.schedule') }}</label>
              <select v-model="draft.task.schedule_type" class="input text-xs flex-1">
                <option v-for="s in SCHEDULE_TYPES" :key="s.value" :value="s.value">{{ t(s.labelKey) }}</option>
              </select>
            </div>

            <!-- Time -->
            <div class="flex items-center gap-2">
              <label class="text-xs text-gray-400 w-12 flex-shrink-0">{{ t('taskForm.time') }}</label>
              <input v-model="draft.task.schedule_data.time" type="time" class="input text-xs flex-1" />
            </div>

            <!-- Schedule-specific fields -->
            <ScheduleDataFields v-model="draft.task.schedule_data" :type="draft.task.schedule_type" />

            <!-- Group -->
            <div class="flex items-center gap-2">
              <label class="text-xs text-gray-400 w-12 flex-shrink-0">{{ t('taskForm.group') }}</label>
              <select v-model="draft.task.group_id" class="input text-xs flex-1">
                <option value="">{{ t('taskForm.allMembers') }}</option>
                <option v-for="g in props.groups" :key="g.id" :value="g.id">{{ g.name }}</option>
              </select>
            </div>

            <!-- Location -->
            <div class="flex items-center gap-2">
              <label class="text-xs text-gray-400 w-12 flex-shrink-0">{{ t('taskForm.location') }}</label>
              <select v-model="draft.task.location_id" class="input text-xs flex-1">
                <option value="">{{ t('taskForm.noLocation') }}</option>
                <option v-for="loc in props.locations" :key="loc.id" :value="loc.id">{{ loc.name }}</option>
              </select>
            </div>

            <!-- Kind-specific extra fields (works on draftExtra) -->
            <component
              :is="getFormComponent(draft.task.kind)"
              v-if="getFormComponent(draft.task.kind)"
              v-model="draftExtra"
              :groups="props.groups"
              :locations="props.locations"
            />
          </div>
          <div class="flex gap-2 px-4 py-3 border-t dark:border-gray-700">
            <button class="btn-primary flex-1 text-sm" data-testid="subtask-confirm" @click="confirm">确定</button>
            <button class="btn-secondary text-sm" data-testid="subtask-cancel" @click="cancel">取消</button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>
