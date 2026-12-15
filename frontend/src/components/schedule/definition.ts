import type { Component } from 'vue'
import type { I18nKey } from '@/i18n'

export type TranslateFn = (key: string) => string

/** Format a YYYY-MM-DD date string using the locale format. */
export function fmtDate(d: string, t: TranslateFn): string {
  if (!d) return ''
  const parts = d.split('-')
  if (parts.length < 2) return d
  const m = parseInt(parts[1], 10)
  const day = parseInt(parts[2], 10)
  return t('schedule.dateFormat').replace('{m}', String(m)).replace('{d}', String(day))
}

export interface ScheduleFormState {
  date: string
  time: string
  days: number[]
  yearDay: number
}

export interface ScheduleTypeDef {
  /** Display order in schedule type selector. */
  order?: number
  value: string
  labelKey: I18nKey
  /** Field editor rendered for this schedule type. */
  fieldComponent: Component
  /** Builds a one-line localized summary. */
  summary: (sd: Record<string, any>, t: TranslateFn) => string
  /** Compact Chinese summary used by subtask rows. */
  compactSummary: (sd: Record<string, any>) => string
  /** Builds backend schedule_data from form state. */
  buildData: (state: ScheduleFormState) => Record<string, any>
  /** Applies template schedule_data into form state. */
  applyTemplate: (data: Record<string, any>, state: ScheduleFormState) => void
  /** Whether this schedule fires only once. */
  isOneShot: () => boolean
}

export function applyCommonTemplate(data: Record<string, any>, state: ScheduleFormState) {
  state.time = data.time || '09:00'
  state.date = data.date || ''
  if (Array.isArray(data.days)) {
    state.days = [...data.days]
  } else if (data.day !== undefined) {
    state.days = [data.day]
  } else {
    state.days = []
  }
  if (data.day !== undefined) state.yearDay = data.day
}

export const WEEKDAYS = ['一', '二', '三', '四', '五', '六', '日']
