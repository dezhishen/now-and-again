import type { ScheduleTypeDef } from '../definition'
import IntervalScheduleFields from '../fields/IntervalScheduleFields.vue'

const def: ScheduleTypeDef = {
  order: 60,
  value: 'interval',
  labelKey: 'schedule.interval',
  fieldComponent: IntervalScheduleFields,
  summary: (sd, t) => `${t('schedule.interval')}${sd.days || 1}${t('schedule.dayUnitInterval')}${t('schedule.separator')}${sd.time}`,
  compactSummary: sd => `每${sd.days || sd.days?.[0] || '?'}天${sd.time || ''}`,
  buildData: state => ({ days: state.days[0] || 1, time: state.time }),
  applyTemplate: (data, state) => {
    state.time = data.time || '09:00'
    state.date = data.date || ''
    if (typeof data.days === 'number') {
      state.days = [data.days]
    } else if (Array.isArray(data.days)) {
      state.days = [...data.days]
    } else if (data.day !== undefined) {
      state.days = [data.day]
    } else {
      state.days = []
    }
    if (data.day !== undefined) state.yearDay = data.day
  },
  isOneShot: () => false,
}

export default def
