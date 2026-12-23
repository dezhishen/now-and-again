<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from '@/i18n'
import type { Todo, TodoCalendarView } from '@/types'
import TodoCalendarItem from '@/components/TodoCalendarItem.vue'

const props = defineProps<{
  todos: Todo[]
  view: TodoCalendarView
}>()

const emit = defineEmits<{
  (e: 'done', todo: Todo): void
  (e: 'skip', todo: Todo): void
}>()

const { t, locale } = useI18n()
const localeCode = computed(() => locale.value === 'en' ? 'en-US' : 'zh-CN')

function startOfDay(date: Date): Date {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate())
}

function addDays(date: Date, days: number): Date {
  const next = new Date(date)
  next.setDate(next.getDate() + days)
  return next
}

function dateKey(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${day}`
}

function parseDateKey(key: string): Date {
  const [year, month, day] = key.split('-').map(Number)
  return new Date(year, month - 1, day)
}

function weekStart(date: Date): Date {
  const result = startOfDay(date)
  const offset = (result.getDay() + 6) % 7
  result.setDate(result.getDate() - offset)
  return result
}

function todoDueDate(todo: Todo): Date | null {
  const raw = todo.due_date || todo.due_start
  if (!raw) return null
  const date = new Date(raw)
  return Number.isNaN(date.getTime()) ? null : date
}

function todoTitle(todo: Todo): string {
  return todo.task?.name || todo.task_name || todo.task_id
}

const today = computed(() => startOfDay(new Date()))
const todayKey = computed(() => dateKey(today.value))
const anchor = ref(startOfDay(new Date()))
const selectedKey = ref(dateKey(new Date()))

const todosByDay = computed(() => {
  const grouped = new Map<string, Todo[]>()
  for (const todo of props.todos) {
    const due = todoDueDate(todo)
    if (!due) continue
    const key = dateKey(due)
    const list = grouped.get(key)
    if (list) list.push(todo)
    else grouped.set(key, [todo])
  }
  for (const list of grouped.values()) {
    list.sort((a, b) => (todoDueDate(a)?.getTime() ?? 0) - (todoDueDate(b)?.getTime() ?? 0))
  }
  return grouped
})

const overdueTodos = computed(() =>
  props.todos
    .filter(todo => {
      const due = todoDueDate(todo)
      return due !== null && due.getTime() < today.value.getTime()
    })
    .sort((a, b) => (todoDueDate(a)?.getTime() ?? 0) - (todoDueDate(b)?.getTime() ?? 0)),
)

const todayTodos = computed(() => todosByDay.value.get(todayKey.value) ?? [])

const weekDays = computed(() => {
  const start = weekStart(anchor.value)
  return Array.from({ length: 7 }, (_, index) => addDays(start, index))
})

const weekdayLabels = computed(() =>
  weekDays.value.map(day => day.toLocaleDateString(localeCode.value, { weekday: 'short' })),
)

const monthCells = computed(() => {
  const monthStart = new Date(anchor.value.getFullYear(), anchor.value.getMonth(), 1)
  const monthEnd = new Date(anchor.value.getFullYear(), anchor.value.getMonth() + 1, 0)
  const gridStart = weekStart(monthStart)
  const gridEnd = addDays(weekStart(monthEnd), 6)
  const cells: {
    date: Date
    key: string
    inMonth: boolean
    isToday: boolean
    todos: Todo[]
  }[] = []
  for (let cursor = gridStart; cursor <= gridEnd; cursor = addDays(cursor, 1)) {
    const key = dateKey(cursor)
    cells.push({
      date: cursor,
      key,
      inMonth: cursor.getMonth() === monthStart.getMonth(),
      isToday: key === todayKey.value,
      todos: todosByDay.value.get(key) ?? [],
    })
  }
  return cells
})

const selectedTodos = computed(() => todosByDay.value.get(selectedKey.value) ?? [])
const selectedDate = computed(() => parseDateKey(selectedKey.value))

const periodLabel = computed(() => {
  if (props.view === 'today') {
    return today.value.toLocaleDateString(localeCode.value, {
      weekday: 'long',
      year: 'numeric',
      month: 'long',
      day: 'numeric',
    })
  }
  if (props.view === 'week') {
    const days = weekDays.value
    const start = days[0].toLocaleDateString(localeCode.value, { month: 'short', day: 'numeric' })
    const end = days[6].toLocaleDateString(localeCode.value, { month: 'short', day: 'numeric' })
    return `${start} – ${end}`
  }
  return anchor.value.toLocaleDateString(localeCode.value, { year: 'numeric', month: 'long' })
})

const selectedDateLabel = computed(() =>
  selectedDate.value.toLocaleDateString(localeCode.value, {
    weekday: 'long',
    month: 'long',
    day: 'numeric',
  }),
)

function dayNumber(date: Date): number {
  return date.getDate()
}

function formatMonthDay(date: Date): string {
  return date.toLocaleDateString(localeCode.value, { month: 'numeric', day: 'numeric' })
}

function selectDay(key: string) {
  selectedKey.value = key
}

function shiftPeriod(delta: number) {
  if (props.view === 'week') {
    anchor.value = addDays(anchor.value, delta * 7)
    return
  }
  if (props.view === 'month') {
    const next = new Date(anchor.value.getFullYear(), anchor.value.getMonth() + delta, 1)
    anchor.value = next
    const now = today.value
    if (now.getFullYear() === next.getFullYear() && now.getMonth() === next.getMonth()) {
      selectedKey.value = dateKey(now)
    } else {
      selectedKey.value = dateKey(next)
    }
  }
}

function goToday() {
  anchor.value = today.value
  selectedKey.value = todayKey.value
}
</script>

<template>
  <div data-testid="todo-calendar-view">
    <template v-if="view === 'today'">
      <div class="flex items-center justify-between mb-3">
        <p class="text-sm font-medium text-gray-600 dark:text-gray-300">{{ periodLabel }}</p>
      </div>
      <div v-if="overdueTodos.length || todayTodos.length" class="space-y-4">
        <section v-if="overdueTodos.length" data-testid="calendar-overdue">
          <p class="text-xs font-medium text-red-500 mb-2">{{ t('dashboard.calendarOverdue') }} ({{ overdueTodos.length }})</p>
          <div class="space-y-2">
            <TodoCalendarItem
              v-for="todo in overdueTodos"
              :key="todo.id"
              :todo="todo"
              show-date
              @done="emit('done', $event)"
              @skip="emit('skip', $event)"
            />
          </div>
        </section>
        <section v-if="todayTodos.length" data-testid="calendar-today-list">
          <div class="space-y-2">
            <TodoCalendarItem
              v-for="todo in todayTodos"
              :key="todo.id"
              :todo="todo"
              @done="emit('done', $event)"
              @skip="emit('skip', $event)"
            />
          </div>
        </section>
      </div>
      <div v-else class="empty-state">{{ t('dashboard.calendarNoTodos') }}</div>
    </template>

    <template v-else-if="view === 'week'">
      <div class="flex items-center justify-between gap-2 mb-3">
        <button type="button" class="btn-secondary !px-2 !py-1 text-sm" :title="t('dashboard.calendarPrev')" :aria-label="t('dashboard.calendarPrev')" @click="shiftPeriod(-1)">‹</button>
        <div class="flex items-center gap-2">
          <p class="text-sm font-medium text-gray-600 dark:text-gray-300" data-testid="calendar-period-label">{{ periodLabel }}</p>
          <button type="button" class="text-xs text-primary hover:underline" @click="goToday">{{ t('dashboard.calendarGoToday') }}</button>
        </div>
        <button type="button" class="btn-secondary !px-2 !py-1 text-sm" :title="t('dashboard.calendarNext')" :aria-label="t('dashboard.calendarNext')" @click="shiftPeriod(1)">›</button>
      </div>
      <div class="overflow-x-auto">
        <div class="grid grid-cols-7 gap-2 min-w-[760px]" data-testid="calendar-week-grid">
          <div
            v-for="(day, index) in weekDays"
            :key="dateKey(day)"
            class="rounded-lg border border-gray-200 dark:border-gray-700 p-1.5 min-h-[180px]"
            :class="dateKey(day) === todayKey ? 'bg-primary/5 border-primary/40' : ''"
            :data-testid="'calendar-day-' + dateKey(day)"
          >
            <div class="text-center mb-2">
              <p class="text-[11px] text-gray-400">{{ weekdayLabels[index] }}</p>
              <p class="text-sm font-medium" :class="dateKey(day) === todayKey ? 'text-primary' : 'dark:text-gray-200'">{{ formatMonthDay(day) }}</p>
            </div>
            <div class="space-y-1.5">
              <TodoCalendarItem
                v-for="todo in todosByDay.get(dateKey(day)) || []"
                :key="todo.id"
                :todo="todo"
                @done="emit('done', $event)"
                @skip="emit('skip', $event)"
              />
              <p v-if="!(todosByDay.get(dateKey(day)) || []).length" class="text-center text-[10px] text-gray-300 dark:text-gray-600">—</p>
            </div>
          </div>
        </div>
      </div>
    </template>

    <template v-else>
      <div class="flex items-center justify-between gap-2 mb-3">
        <button type="button" class="btn-secondary !px-2 !py-1 text-sm" :title="t('dashboard.calendarPrev')" :aria-label="t('dashboard.calendarPrev')" @click="shiftPeriod(-1)">‹</button>
        <div class="flex items-center gap-2">
          <p class="text-sm font-medium text-gray-600 dark:text-gray-300" data-testid="calendar-period-label">{{ periodLabel }}</p>
          <button type="button" class="text-xs text-primary hover:underline" @click="goToday">{{ t('dashboard.calendarGoToday') }}</button>
        </div>
        <button type="button" class="btn-secondary !px-2 !py-1 text-sm" :title="t('dashboard.calendarNext')" :aria-label="t('dashboard.calendarNext')" @click="shiftPeriod(1)">›</button>
      </div>
      <div class="overflow-x-auto">
        <div class="min-w-[700px]">
          <div class="grid grid-cols-7 mb-1">
            <p v-for="label in weekdayLabels" :key="label" class="text-center text-xs text-gray-400 py-1">{{ label }}</p>
          </div>
          <div class="grid grid-cols-7 border-l border-t border-gray-200 dark:border-gray-700" data-testid="calendar-month-grid">
            <div
              v-for="cell in monthCells"
              :key="cell.key"
              class="border-r border-b border-gray-200 dark:border-gray-700 p-1 min-h-[104px] cursor-pointer transition-colors"
              :class="[
                cell.key === selectedKey ? 'ring-1 ring-inset ring-primary bg-primary/5' : 'hover:bg-gray-50 dark:hover:bg-gray-800/40',
                cell.inMonth ? '' : 'bg-gray-50/70 dark:bg-gray-900/30',
              ]"
              :data-testid="'calendar-cell-' + cell.key"
              @click="selectDay(cell.key)"
            >
              <p
                class="text-xs mb-1 w-5 h-5 flex items-center justify-center rounded-full"
                :class="[
                  cell.isToday ? 'bg-primary text-white font-medium' : '',
                  cell.inMonth ? 'text-gray-600 dark:text-gray-300' : 'text-gray-300 dark:text-gray-600',
                ]"
              >{{ dayNumber(cell.date) }}</p>
              <div class="space-y-0.5">
                <p
                  v-for="todo in cell.todos.slice(0, 2)"
                  :key="todo.id"
                  class="text-[10px] leading-tight truncate rounded px-1 py-0.5 bg-primary/10 text-primary"
                  :title="todoTitle(todo)"
                >{{ todoTitle(todo) }}</p>
                <p v-if="cell.todos.length > 2" class="text-[10px] text-gray-400">
                  {{ t('dashboard.calendarMore', { count: cell.todos.length - 2 }) }}
                </p>
              </div>
            </div>
          </div>
        </div>
      </div>
      <section class="mt-4" data-testid="calendar-selected-day">
        <p class="text-sm font-medium text-gray-600 dark:text-gray-300 mb-2">{{ selectedDateLabel }}</p>
        <div v-if="selectedTodos.length" class="space-y-2">
          <TodoCalendarItem
            v-for="todo in selectedTodos"
            :key="todo.id"
            :todo="todo"
            @done="emit('done', $event)"
            @skip="emit('skip', $event)"
          />
        </div>
        <div v-else class="empty-state !py-6">{{ t('dashboard.calendarNoDayTodos') }}</div>
      </section>
    </template>
  </div>
</template>
