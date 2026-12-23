<script setup lang="ts">
import { computed, inject, onMounted, ref, type Ref, watch } from 'vue'
import { useI18n } from '@/i18n'
import { api } from '@/api/client'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import TaskCard from '@/components/tasks/TaskCard.vue'
import TaskFormModal from '@/components/tasks/TaskFormModal.vue'
import TaskLogModal from '@/components/tasks/TaskLogModal.vue'
import { useToast } from '@/composables/useToast'
import { useLoading } from '@/composables/useLoading'
import { useErrorHandler } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import PageHeader from '@/components/PageHeader.vue'
import PageContainer from '@/components/PageContainer.vue'
import NotificationEventSettingsModal from '@/components/NotificationEventSettingsModal.vue'
import { scheduleLabel } from '@/components/schedule/registry'
import { archivedFilterActions, disabledFilterActions, getTriStateFilterAction, type TriStateFilter } from '@/composables/useTriStateFilters'
import { useConfirm } from '@/composables/useConfirm'
import { initTaskKinds } from '@/components/tasks/init'
import TemplatePickerDialog from '@/components/taskTemplate/TemplatePickerDialog.vue'
import { useAuthStore } from '@/stores/auth'
import { useFamilyStore } from '@/stores/family'
import type { Task, FamilyGroup, TaskTemplate } from '@/types'

// Initialize plugin task kinds
initTaskKinds()

const auth = useAuthStore()
const familyStore = useFamilyStore()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()
const { t, td } = useI18n()

// Reload on tab activation
const refreshKey = inject<Ref<string>>('refreshKey', ref(''))
watch(refreshKey, (newVal) => {
  if (newVal === 'tasks') withLoading(async () => { await loadTasks(); await loadGroups(); await loadLocations() })
})

const tasks = ref<Task[]>([])
const groups = ref<FamilyGroup[]>([])
const locations = ref<{ id: string; name: string; color: string; floor_plan_id?: string }[]>([])
const { loading, withLoading } = useLoading()

const taskFormRef = ref<InstanceType<typeof TaskFormModal> | null>(null)
const notificationSettingsModalRef = ref<InstanceType<typeof NotificationEventSettingsModal> | null>(null)
const logModalRef = ref<InstanceType<typeof TaskLogModal> | null>(null)
const showTemplatePicker = ref(false)

const familyTimezone = computed(() => familyStore.timezone)

onMounted(() => {
  withLoading(async () => {
    await loadFamilyTimezone()
    await loadTasks()
    await loadGroups()
    await loadLocations()
  })
})

watch(() => auth.activeFamilyId, () => { void loadFamilyTimezone() })

async function loadFamilyTimezone() {
  await familyStore.ensureActiveFamily(auth.activeFamilyId)
}

// Filters — three-state: 'unset' (no filter) / 'true' (only) / 'false' (hide).
// Default unset → no query param → backend returns all (no filter).
const archivedFilter = ref<TriStateFilter>('unset')
const disabledFilter = ref<TriStateFilter>('unset')
const filteredTasks = computed(() => tasks.value)
const archivedAction = computed(() => getTriStateFilterAction(archivedFilterActions, archivedFilter.value))
const disabledAction = computed(() => getTriStateFilterAction(disabledFilterActions, disabledFilter.value))

function cycleArchivedFilter() {
  archivedFilter.value = archivedAction.value.Next()
}

function cycleDisabledFilter() {
  disabledFilter.value = disabledAction.value.Next()
}

// Reload when filters change
watch([archivedFilter, disabledFilter], () => {
  withLoading(loadTasks)
})

async function loadLocations() {
  try {
    locations.value = await api.get<any[]>('/locations')
  } catch { locations.value = [] }
}

async function loadGroups() {
  try { groups.value = await api.get<FamilyGroup[]>('/groups') } catch { groups.value = [] }
}

async function loadTasks() {
  try {
    const params = new URLSearchParams()
    const archivedQuery = archivedAction.value.QueryValue()
    const disabledQuery = disabledAction.value.QueryValue()
    if (archivedQuery) params.set('archived', archivedQuery)
    if (disabledQuery) params.set('disabled', disabledQuery)
    const qs = params.toString()
    tasks.value = await api.get<Task[]>('/tasks' + (qs ? '?' + qs : ''))
  } catch { tasks.value = [] }
}

function openCreate(kind?: string) {
  taskFormRef.value?.openCreate(kind)
}

/** Called when user confirms a template → pre-fill the task form. */
function applyTemplate(tmpl: TaskTemplate, taskDefaults: any, extraSchema: any) {
  showTemplatePicker.value = false
  taskFormRef.value?.applyTemplate(tmpl, taskDefaults, extraSchema)
}

function openEdit(task: Task) {
  taskFormRef.value?.openEdit(task)
}

async function toggleTask(task: Task) {
  try {
    const newEnabled = !task.enabled
    await api.put('/tasks/' + task.id + '/enabled', { enabled: newEnabled })
    task.enabled = newEnabled
  } catch (e: any) { setError(e) }
}

async function deleteTask(id: string) {
  if (!await useConfirm(t('taskCard.deleteConfirm'))) return
  try { await api.delete('/tasks/' + id); await loadTasks(); toast.success('已删除') } catch (e: any) { setError(e) }
}

async function triggerTask(id: string) {
  try { await api.post('/tasks/' + id + '/trigger'); await loadTasks(); toast.success('已生成待办') } catch (e: any) { setError(e) }
}

function viewLogs(taskId: string) {
  const task = tasks.value.find(t => t.id === taskId)
  logModalRef.value?.open(taskId, task?.name || taskId.slice(0, 8))
}

function getLocName(id: string) { return locations.value.find(l => l.id === id)?.name || id }
function getLocColor(id: string) { return locations.value.find(l => l.id === id)?.color || '#888' }
function getGroupName(id: string) { return groups.value.find(g => g.id === id)?.name || id }

function scheduleSummary(task: Task): string {
  const base = scheduleLabel(task.schedule_type, task.schedule_data || {}, td)
  return task.timezone ? `${base} · ${task.timezone}` : base
}
</script>

<template>
  <PageContainer>
    <LoadingSpinner :text="t('app.loading')" v-if="loading" />

    <template v-else>
      <ErrorDisplay :error="error" @close="clearError" />

      <!-- Content -->
      <div>
        <PageHeader :title="t('nav.tasks')">
          <template #actions>
            <button class="btn-secondary text-sm" data-testid="notification-settings-btn-chain" @click="notificationSettingsModalRef?.open()">🔔 {{ t('settingsPage.notificationConfigButton') }}</button>
            <button class="btn-primary text-sm" data-testid="task-create-btn" @click="openCreate()">+ {{ t('taskKind.create') }}</button>
            <button class="btn-secondary text-sm" data-testid="task-template-btn" @click="showTemplatePicker = true">📋 从模板创建</button>
          </template>
        </PageHeader>
        <div class="flex items-center justify-end gap-2 mb-3">
          <button
            class="text-xs px-2 py-1 rounded border transition-colors"
            :class="archivedAction.ButtonClass()"
            @click="cycleArchivedFilter"
            :title="archivedAction.Title(t)"
          >📦 {{ archivedAction.Text(t) }}</button>
          <button
            class="text-xs px-2 py-1 rounded border transition-colors"
            :class="disabledAction.ButtonClass()"
            @click="cycleDisabledFilter"
            :title="disabledAction.Title(t)"
          >🚫 {{ disabledAction.Text(t) }}</button>
        </div>

        <div v-if="filteredTasks.length === 0" class="empty-state">{{ t('taskCard.noTasks') }}</div>
        <div class="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-2 items-start">
          <TaskCard
            v-for="task in filteredTasks" :key="task.id"
            :task="task"
            :loc-name="getLocName"
            :loc-color="getLocColor"
            :group-name="getGroupName"
            :summary="scheduleSummary"
            @edit="openEdit"
            @logs="viewLogs"
            @trigger="triggerTask"
            @toggle="toggleTask"
            @delete="deleteTask"
          />
        </div>

      </div>
    </template>

    <!-- Log Modal -->
    <TaskLogModal ref="logModalRef" />

    <!-- Create/Edit Task Modal -->
    <TaskFormModal
      ref="taskFormRef"
      :family-timezone="familyTimezone"
      :locations="locations"
      :groups="groups"
      @saved="loadTasks"
    />

    <!-- Notification Settings Modal -->
    <NotificationEventSettingsModal
      ref="notificationSettingsModalRef"
      module-id="chain"
      :events="['chain_next_todo']"
      title-key="settingsPage.chainNotificationTitle"
      hint-key="settingsPage.chainNotificationHint"
    />

    <!-- Template Picker Dialog -->
    <TemplatePickerDialog
      v-if="showTemplatePicker"
      @close="showTemplatePicker = false"
      @apply="applyTemplate"
    />
  </PageContainer>
</template>
