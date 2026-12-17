import type { ScheduleTypeDef } from '../definition'
import { applyCommonTemplate } from '../definition'
import MonthlyScheduleFields from '../fields/MonthlyScheduleFields.vue'

const def: ScheduleTypeDef = {
  order: 40,
  value: 'monthly',
  labelKey: 'schedule.monthly',
  fieldComponent: MonthlyScheduleFields,
  summary: (sd, t) => {
    const days = (sd.days || []).join('、')
    return `${t('schedule.monthly')} ${days}${t('schedule.dayUnit')}${t('schedule.separator')}${sd.time}`
  },
  compactSummary: sd => {
    const days = (sd.days || []).join(',')
    return `每月${days}日${sd.time || ''}`
  },
  buildData: state => ({ days: state.days, time: state.time }),
  applyTemplate: applyCommonTemplate,
  isOneShot: () => false,
}

export default def
