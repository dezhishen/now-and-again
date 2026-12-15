import type { ScheduleTypeDef } from '../definition'
import { applyCommonTemplate } from '../definition'
import DailyScheduleFields from '../fields/DailyScheduleFields.vue'

const def: ScheduleTypeDef = {
  order: 20,
  value: 'daily',
  labelKey: 'schedule.daily',
  fieldComponent: DailyScheduleFields,
  summary: (sd, t) => `${t('schedule.daily')}${t('schedule.separator')}${sd.time || ''}`,
  compactSummary: sd => `每天${sd.time || ''}`,
  buildData: state => ({ time: state.time }),
  applyTemplate: applyCommonTemplate,
  isOneShot: () => false,
}

export default def
