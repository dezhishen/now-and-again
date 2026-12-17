import type { ScheduleTypeDef } from '../definition'
import { applyCommonTemplate, WEEKDAYS } from '../definition'
import WeeklyScheduleFields from '../fields/WeeklyScheduleFields.vue'

const def: ScheduleTypeDef = {
  order: 30,
  value: 'weekly',
  labelKey: 'schedule.weekly',
  fieldComponent: WeeklyScheduleFields,
  summary: (sd, t) => {
    const wd = t('schedule.weekdays').split(',')
    const days = (sd.days || []).map((n: number) => wd[n - 1] || n).join('、')
    return `${t('schedule.weekly')} ${days}${t('schedule.separator')}${sd.time}`
  },
  compactSummary: sd => {
    const days = (sd.days || []).map((n: number) => WEEKDAYS[n - 1] || n).join(',')
    return `每周${days}${sd.time || ''}`
  },
  buildData: state => ({ days: state.days, time: state.time }),
  applyTemplate: applyCommonTemplate,
  isOneShot: () => false,
}

export default def
