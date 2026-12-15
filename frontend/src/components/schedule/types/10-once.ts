import type { ScheduleTypeDef } from '../definition'
import { applyCommonTemplate, fmtDate } from '../definition'
import OnceScheduleFields from '../fields/OnceScheduleFields.vue'

const def: ScheduleTypeDef = {
  order: 10,
  value: 'once',
  labelKey: 'schedule.once',
  fieldComponent: OnceScheduleFields,
  summary: (sd, t) => `${t('schedule.once')}${t('schedule.separator')}${fmtDate(sd.date, t)} ${sd.time || ''}`.trim(),
  compactSummary: sd => `${sd.date || '?'} ${sd.time || ''}`.trim(),
  buildData: state => ({ date: state.date, time: state.time }),
  applyTemplate: applyCommonTemplate,
  isOneShot: () => true,
}

export default def
