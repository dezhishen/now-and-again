import type { ScheduleTypeDef } from '../definition'
import YearlyScheduleFields from '../fields/YearlyScheduleFields.vue'

const def: ScheduleTypeDef = {
  order: 50,
  value: 'yearly',
  labelKey: 'schedule.yearly',
  fieldComponent: YearlyScheduleFields,
  summary: (sd, t) => {
    const months = (sd.days || []).join('、')
    return `${t('schedule.yearly')} ${months}${t('schedule.monthUnit')} ${sd.day || 1}${t('schedule.dayUnit')}${t('schedule.separator')}${sd.time}`
  },
  compactSummary: sd => `每年${(sd.days || []).join(',')}月${sd.day || 1}日${sd.time || ''}`,
  buildData: state => ({ day: state.yearDay, days: state.days, time: state.time }),
  applyTemplate: (data, state) => {
    state.time = data.time || '09:00'
    state.date = data.date || ''
    state.days = Array.isArray(data.days) ? [...data.days] : []
    state.yearDay = data.day !== undefined ? data.day : 1
  },
  isOneShot: () => false,
}

export default def
