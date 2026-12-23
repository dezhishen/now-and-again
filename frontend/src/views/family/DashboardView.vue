<script setup lang="ts">
import {computed, inject, onMounted, ref, type Ref, watch} from 'vue'
import { useI18n } from '@/i18n'
import { getTodoStatusAction, todoStatusToastKey } from '@/composables/useTodoStatuses'
import { api } from '@/api/client'
import LoadingSpinner from '@/components/LoadingSpinner.vue'
import { useToast } from '@/composables/useToast'
import { useLoading } from '@/composables/useLoading'
import { useErrorHandler } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import NotificationEventSettingsModal from '@/components/NotificationEventSettingsModal.vue'
import PageHeader from '@/components/PageHeader.vue'
import PageContainer from '@/components/PageContainer.vue'
import { getTodoActions, getTodoInfo, getTodoBadgeKey } from '@/composables/useTaskKinds'
import { initTaskKinds } from '@/components/tasks/init'
import { useAuthStore } from '@/stores/auth'
import TodoCalendarView from '@/components/TodoCalendarView.vue'
import type { Todo, UserOverview, TodoViewStyle, TodoCalendarView as TodoCalendarViewMode, User } from '@/types'

initTaskKinds()

const { t, td, locale } = useI18n()
const auth = useAuthStore()
const localeCode = computed(() => locale.value)
const toast = useToast()

// Reload on tab activation — loading spinner shown automatically
const refreshKey = inject<Ref<string>>('refreshKey', ref(''))

const activeTab = ref<'todos' | 'overview'>('todos')
const notificationSettingsModalRef = ref<InstanceType<typeof NotificationEventSettingsModal> | null>(null)
const { loading, withLoading } = useLoading()
const { error, setError, clearError } = useErrorHandler()
const overview = ref<UserOverview | null>(null)
const overviewLoading = ref(false)
const todoViewStyle = ref<TodoViewStyle>(auth.user?.todo_view_style ?? 'list')
const todoCalendarView = ref<TodoCalendarViewMode>(auth.user?.todo_calendar_view ?? 'today')
const todos = ref<Todo[]>([])
const locations = ref<{ id: string; name: string }[]>([])
const showAll = ref(false)
const PAGE_SIZE = 5

const displayTodos = computed(() => showAll.value ? todos.value : todos.value.slice(0, PAGE_SIZE))
const hasMore = computed(() => todos.value.length > PAGE_SIZE)

async function completeTodo(todo: Todo, _status: string) {
  remarkTodo.value = todo
  remarkStatus.value = _status
  remarkText.value = ''
  showRemark.value = true
}

// ─── Remark modal ──────────────────────────────────────────────

const showRemark = ref(false)
const remarkTodo = ref<Todo | null>(null)
const remarkStatus = ref<string>('done')
const remarkText = ref('')
const remarkSubmitting = ref(false)

async function submitRemark() {
  const todo = remarkTodo.value
  if (!todo || remarkSubmitting.value) return
  remarkSubmitting.value = true
  try {
    const status = remarkStatus.value as 'done' | 'skipped'
    await api.put('/todos/' + todo.id, { todo: { status, remark: remarkText.value } })
    await withLoading(loadTodos)
    toast.success(t(todoStatusToastKey(status)))
    showRemark.value = false
  } catch (e: any) { setError(e) }
  finally { remarkSubmitting.value = false }
}

const processingTodos = ref<Set<string>>(new Set())

async function completeTodoDirect(todo: Todo, status: string) {
  if (processingTodos.value.has(todo.id)) return
  processingTodos.value = new Set([...processingTodos.value, todo.id])
  try {
    await api.put('/todos/' + todo.id, { todo: { status: status as 'done' | 'skipped' } })
    await withLoading(loadTodos)
    toast.success(t(todoStatusToastKey(status)))
  } catch (e: any) { setError(e) }
  finally {
    const next = new Set(processingTodos.value)
    next.delete(todo.id)
    processingTodos.value = next
  }
}

async function loadTodos() {
  todos.value = await api.get<Todo[]>('/todos?status=pending')
}

async function saveTodoPreference(patch: Partial<Pick<User, 'todo_view_style' | 'todo_calendar_view'>>) {
  const previousStyle = todoViewStyle.value
  const previousCalendar = todoCalendarView.value
  if (patch.todo_view_style) todoViewStyle.value = patch.todo_view_style
  if (patch.todo_calendar_view) todoCalendarView.value = patch.todo_calendar_view
  try {
    await api.put('/users/me', patch)
    if (auth.user) Object.assign(auth.user, patch)
  } catch (e: any) {
    todoViewStyle.value = previousStyle
    todoCalendarView.value = previousCalendar
    setError(e)
  }
}

function setTodoViewStyle(style: TodoViewStyle) {
  if (todoViewStyle.value === style) return
  saveTodoPreference({ todo_view_style: style })
}

function setTodoCalendarView(view: TodoCalendarViewMode) {
  if (todoCalendarView.value === view) return
  saveTodoPreference({ todo_calendar_view: view })
}

function completeTodoFromCalendar(todo: Todo) {
  completeTodoDirect(todo, 'done')
}

function skipTodoFromCalendar(todo: Todo) {
  completeTodoDirect(todo, 'skipped')
}

watch(() => auth.user?.todo_view_style, (style) => {
  if (style) todoViewStyle.value = style
})
watch(() => auth.user?.todo_calendar_view, (view) => {
  if (view) todoCalendarView.value = view
})

async function loadOverview() {
  if (overviewLoading.value) return
  overviewLoading.value = true
  try {
    overview.value = await api.get<UserOverview>('/users/me/overview')
  } catch (e: any) {
    overview.value = null
    setError(e)
  } finally {
    overviewLoading.value = false
  }
}

async function loadAll() {
  await withLoading(async () => {
    await Promise.all([
      loadTodos().catch((e) => setError(e)),
      loadLocations().catch((e) => setError(e)),
      loadOverview(),
    ])
  })
}

function openOverviewTab() {
  activeTab.value = 'overview'
  if (!overview.value) loadOverview()
}

function fmtRange(start: string, end: string): string {
  const s = new Date(start)
  const e = new Date(end)
  const locale = (localeCode.value === 'en' ? 'en-US' : 'zh-CN')
  const opts: Intl.DateTimeFormatOptions = { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
  return s.toLocaleDateString(locale, opts) + ' → ' + e.toLocaleDateString(locale, opts)
}

function getLocName(id: string) { return locations.value.find(l => l.id === id)?.name || '' }

async function loadLocations() {
  locations.value = await api.get<any[]>('/locations')
}

// Reload on tab activation — loading spinner shown automatically
watch(refreshKey, (newVal) => {
  if (newVal === 'dashboard') withLoading(async () => {
    await Promise.all([
      loadTodos().catch((e) => setError(e)),
      loadLocations().catch((e) => setError(e)),
      loadOverview(),
    ])
  })
})

onMounted(() => { loadAll() })
</script>

<template>
  <PageContainer>
    <LoadingSpinner :text="t('app.loading')" v-if="loading" />

    <template v-else>
    <PageHeader :title="t('dashboard.heading')">
      <template #actions>
        <button class="btn-secondary text-sm" data-testid="notification-settings-btn-todo" @click="notificationSettingsModalRef?.open()">🔔 {{ t('settingsPage.notificationConfigButton') }}</button>
      </template>
    </PageHeader>

    <!-- Tabs -->
    <div class="tabs">
      <button class="tab" :class="{ active: activeTab === 'todos' }"
        @click="activeTab = 'todos'"
      >{{ t('dashboard.todos') }} ({{ todos.length }})</button>
      <button class="tab" :class="{ active: activeTab === 'overview' }"
        data-testid="dashboard-tab-overview"
        @click="openOverviewTab"
      >{{ t('dashboard.overview') }}</button>
    </div>

    <ErrorDisplay :error="error" @close="clearError" />

    <!-- Todos Tab -->
    <div v-if="activeTab === 'todos'">
      <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
        <div class="inline-flex rounded-lg border border-gray-200 dark:border-gray-700 overflow-hidden">
          <button
            type="button"
            data-testid="todo-style-list"
            class="px-3 py-1.5 text-xs font-medium transition-colors"
            :class="todoViewStyle === 'list' ? 'bg-primary text-white' : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
            @click="setTodoViewStyle('list')"
          >{{ t('dashboard.styleList') }}</button>
          <button
            type="button"
            data-testid="todo-style-calendar"
            class="px-3 py-1.5 text-xs font-medium transition-colors"
            :class="todoViewStyle === 'calendar' ? 'bg-primary text-white' : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
            @click="setTodoViewStyle('calendar')"
          >{{ t('dashboard.styleCalendar') }}</button>
        </div>
        <div v-if="todoViewStyle === 'calendar'" class="inline-flex rounded-lg border border-gray-200 dark:border-gray-700 overflow-hidden">
          <button
            type="button"
            data-testid="todo-calendar-today"
            class="px-3 py-1.5 text-xs font-medium transition-colors"
            :class="todoCalendarView === 'today' ? 'bg-primary text-white' : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
            @click="setTodoCalendarView('today')"
          >{{ t('dashboard.calendarToday') }}</button>
          <button
            type="button"
            data-testid="todo-calendar-week"
            class="px-3 py-1.5 text-xs font-medium transition-colors"
            :class="todoCalendarView === 'week' ? 'bg-primary text-white' : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
            @click="setTodoCalendarView('week')"
          >{{ t('dashboard.calendarThisWeek') }}</button>
          <button
            type="button"
            data-testid="todo-calendar-month"
            class="px-3 py-1.5 text-xs font-medium transition-colors"
            :class="todoCalendarView === 'month' ? 'bg-primary text-white' : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
            @click="setTodoCalendarView('month')"
          >{{ t('dashboard.calendarMonth') }}</button>
        </div>
      </div>

      <TodoCalendarView
        v-if="todoViewStyle === 'calendar'"
        :todos="todos"
        :view="todoCalendarView"
        @done="completeTodoFromCalendar"
        @skip="skipTodoFromCalendar"
      />

      <template v-else>
      <div v-if="todos.length === 0" class="empty-state">{{ t('dashboard.noTodos') }}</div>
      <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-3 items-stretch">
        <div v-for="todo in displayTodos" :key="todo.id"
          data-testid="todo-card"
          :data-task-name="todo.task?.name || todo.task_name || ''"
          class="card flex flex-col gap-1.5 hover:shadow-md transition-shadow h-full"
        >
          <!-- Header: name + kind badge -->
          <div class="flex items-start justify-between gap-2">
            <p class="font-medium dark:text-gray-200 text-sm leading-snug line-clamp-2">{{ todo.task?.name || todo.task_name || todo.task_id }}</p>
            <span v-if="getTodoBadgeKey(todo.task_kind || '')"
              class="text-[10px] px-1 py-0.5 rounded bg-purple-100 dark:bg-purple-900/30 text-purple-600 dark:text-purple-300 font-medium"
            >{{ td(getTodoBadgeKey(todo.task_kind || '')) }}</span>
          </div>

          <!-- Meta info -->
          <div class="space-y-0.5">
            <p class="text-xs text-gray-400 flex items-center gap-1 h-5">
              <span class="flex-shrink-0">🕐</span>
              <span class="truncate" :title="fmtRange(todo.due_start, todo.due_date)">{{ fmtRange(todo.due_start, todo.due_date) }}</span>
            </p>
            <!-- System-generated context (carry-over from previous cycle) -->
            <p class="text-xs text-blue-400 flex items-center gap-1 h-5">
              <template v-if="todo.display_summary">
                <span class="flex-shrink-0">↩️</span>
                <span class="truncate" :title="todo.display_summary">{{ todo.display_summary }}</span>
              </template>
              <span v-else class="invisible">.</span>
            </p>
            <component
              :is="getTodoInfo(todo.task_kind || '')"
              v-if="getTodoInfo(todo.task_kind || '')"
              :todo="todo"
            />
            <div v-else class="h-5 invisible">.</div>
            <p class="text-xs text-primary flex items-center gap-1 h-5">
              <template v-if="todo.location_id && getLocName(todo.location_id)">
                <span class="flex-shrink-0">📍</span>
                <span class="truncate" :title="getLocName(todo.location_id)">{{ getLocName(todo.location_id) }}</span>
              </template>
              <span v-else class="invisible">.</span>
            </p>
            <p class="text-xs text-gray-400 dark:text-gray-500 italic h-5 truncate" :title="todo.remark || ''">
              <template v-if="getTodoStatusAction(todo.status).ShowRemark() && todo.remark">💬 {{ todo.remark }}</template>
              <span v-else class="invisible">.</span>
            </p>
          </div>

          <!-- Actions -->
          <div class="flex gap-1.5 pt-1.5 border-t border-gray-100 dark:border-gray-700 mt-auto">
            <component
              :is="getTodoActions(todo.task_kind || '')"
              :todo="todo"
              @done="completeTodoDirect($event, 'done')"
              @remark="completeTodo($event, 'done')"
              @skip="completeTodo($event, 'skipped')"
              @interrupt="completeTodoDirect($event, 'interrupted')"
              @completed="loadTodos"
            />
          </div>
        </div>
      </div>
      <div v-if="hasMore" class="text-center mt-4">
        <button class="text-sm text-primary hover:underline font-medium" @click="showAll = !showAll">
          {{ showAll ? t('dashboard.collapse') : t('dashboard.showAll', { count: todos.length }) }}
        </button>
      </div>
      </template>
    </div>

    <!-- Overview Tab -->
    <div v-if="activeTab === 'overview'" data-testid="dashboard-overview">
      <div v-if="overviewLoading && !overview" class="empty-state">{{ t('app.loading') }}</div>
      <div v-else-if="!overview" class="empty-state">
        <button class="btn-secondary" data-testid="overview-retry" @click="loadOverview">{{ t('dashboard.overviewRetry') }}</button>
      </div>
      <div v-else class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <div class="card" data-testid="overview-families">
          <p class="text-gray-400 text-sm">{{ t('dashboard.overviewFamilies') }}</p>
          <p class="text-2xl font-bold dark:text-gray-200">{{ overview.families.total }}</p>
          <p class="text-xs text-gray-400 mt-1">{{ t('dashboard.overviewFamiliesHint', { active: overview.families.active, archived: overview.families.archived, owned: overview.families.owned }) }}</p>
        </div>
        <div class="card" data-testid="overview-tasks">
          <p class="text-gray-400 text-sm">{{ t('dashboard.overviewTasks') }}</p>
          <p class="text-2xl font-bold dark:text-gray-200">{{ overview.tasks.total }}</p>
          <p class="text-xs text-gray-400 mt-1">{{ t('dashboard.overviewTasksHint', { enabled: overview.tasks.enabled, archived: overview.tasks.archived }) }}</p>
        </div>
        <div class="card" data-testid="overview-todos">
          <p class="text-gray-400 text-sm">{{ t('dashboard.overviewTodos') }}</p>
          <p class="text-2xl font-bold dark:text-gray-200">{{ overview.todos.pending }}</p>
          <p class="text-xs text-gray-400 mt-1">{{ t('dashboard.overviewTodosHint', { overdue: overview.todos.overdue }) }}</p>
        </div>
        <div class="card" data-testid="overview-groups">
          <p class="text-gray-400 text-sm">{{ t('dashboard.overviewGroups') }}</p>
          <p class="text-2xl font-bold dark:text-gray-200">{{ overview.groups.total }}</p>
          <p class="text-xs text-gray-400 mt-1">{{ t('dashboard.overviewGroupsHint', { joined: overview.groups.joined }) }}</p>
        </div>
      </div>
    </div>

    </template>

    <NotificationEventSettingsModal
      ref="notificationSettingsModalRef"
      module-id="todo"
      :events="['todo_due_soon', 'todo_overdue', 'daily_digest']"
      title-key="settingsPage.todoNotificationTitle"
      hint-key="settingsPage.todoNotificationHint"
    />

    <!-- Remark Modal -->
    <Teleport to="body">
      <div v-if="showRemark" class="modal-overlay" v-esc="() => showRemark = false">
        <div class="modal-panel max-w-md p-0 overflow-hidden">
          <div class="modal-header px-4 py-3 border-b border-gray-100 dark:border-gray-700">
            <h3 class="modal-title">📝 {{ t('dashboard.remarkTitle') }}</h3>
            <button class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-lg" @click="showRemark = false">✕</button>
          </div>
          <div class="p-4 space-y-3">
            <ErrorDisplay :error="error" @close="clearError" />
            <p class="text-sm text-gray-500 dark:text-gray-400">{{ remarkTodo?.task?.name }}</p>
            <textarea
              v-model="remarkText"
              class="input w-full h-20 resize-none text-sm"
              :placeholder="t('dashboard.remarkPlaceholder')"
              @keydown.ctrl.enter="submitRemark"
            ></textarea>
            <div class="flex gap-2">
              <button class="btn-primary text-sm flex-1" :disabled="remarkSubmitting" @click="submitRemark">{{ remarkSubmitting ? '...' : t('dashboard.remarkConfirm') }}</button>
              <button class="btn-secondary" @click="showRemark = false">{{ t('dashboard.cancel') }}</button>
            </div>
            <p class="text-[10px] text-gray-400">{{ t('dashboard.ctrlEnter') }}</p>
          </div>
        </div>
      </div>
    </Teleport>
  </PageContainer>
</template>
