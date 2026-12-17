import { ref } from 'vue'
import {
  applyTemplateForType,
  buildScheduleDataForType,
  scheduleStateFromData,
  type ScheduleFormState,
} from '@/components/schedule/registry'

export type ScheduleType = 'once' | 'daily' | 'weekly' | 'monthly' | 'yearly' | 'interval'

export interface ScheduleData {
  date?: string
  time?: string
  days?: number[] | number
  day?: number
}

/**
 * Shared scheduler form state and schedule_data conversion.
 *
 * Keeps the schedule shape rules in one place so task creation, editing and
 * template prefilling all produce the same backend payload.
 */
export function useScheduleBuilder(initialType: string = 'daily') {
  const schedule = ref<string>(initialType)
  const time = ref('09:00')
  const date = ref('')
  const days = ref<number[]>([])
  const yearDay = ref(1)

  function currentState(): ScheduleFormState {
    return {
      date: date.value,
      time: time.value,
      days: days.value,
      yearDay: yearDay.value,
    }
  }

  function applyState(state: ScheduleFormState) {
    date.value = state.date
    time.value = state.time
    days.value = state.days
    yearDay.value = state.yearDay
  }

  function reset() {
    schedule.value = 'daily'
    applyState(scheduleStateFromData('daily'))
  }

  function setScheduleType(type: string | undefined) {
    schedule.value = type || 'daily'
  }

  function openTemplate(data: ScheduleData = {}) {
    const state = applyTemplateForType(schedule.value, data as Record<string, any>, currentState())
    applyState(state)
  }

  function loadData(data: ScheduleData = {}) {
    const state = scheduleStateFromData(schedule.value, data as Record<string, any>)
    applyState({ ...state, yearDay: state.yearDay || 1 })
  }

  function toggleDay(day: number) {
    const idx = days.value.indexOf(day)
    if (idx >= 0) days.value.splice(idx, 1)
    else days.value.push(day)
  }

  function buildScheduleData(): Record<string, any> {
    return buildScheduleDataForType(schedule.value, currentState())
  }

  return {
    schedule,
    time,
    date,
    days,
    yearDay,
    reset,
    setScheduleType,
    openTemplate,
    loadData,
    toggleDay,
    buildScheduleData,
  }
}
