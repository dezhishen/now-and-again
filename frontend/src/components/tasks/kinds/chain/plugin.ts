import { registerTaskKind, getDefaultTaskKind } from '@/composables/useTaskKinds'
import ChainTaskBody from './ChainTaskBody.vue'
import ChainTodoActions from './ChainTodoActions.vue'
import ChainForm from './ChainForm.vue'

export default function register() {
  registerTaskKind('chain', {
    order: 2,
    calendarColorClass: 'bg-purple-500',
    card: ChainTaskBody,
    todoActions: ChainTodoActions,
    formComponent: ChainForm,
    labelKey: 'taskKind.chain',
    createLabelKey: 'taskKind.createChain',
    todoBadgeKey: 'taskKind.chain',
    buildDisplaySummary({ extra }) {
      const steps: any[] = extra?.steps || []
      if (steps.length === 0) return ''
      const names = steps.map((s: any) => s.name).filter(Boolean)
      if (names.length <= 3) {
        return names.join(' → ')
      }
      return names.slice(0, 3).join(' → ') + ` → 等${steps.length}项`
    },
    serializeExtra(formData) {
      return {
        steps: (formData || []).map((s: any) => ({
          name: s.task?.task?.name || '',
          kind: s.task?.task?.kind || getDefaultTaskKind(),
          group_id: s.task?.task?.group_id || '',
          location_id: s.task?.task?.location_id || '',
          extra: s.task?.extra || null,
        }))
      }
    },
    parseExtra(extra) {
      return (extra?.steps || []).map((s: any) => ({
        task: {
          task: {
            name: s.name,
            kind: s.kind || getDefaultTaskKind(),
            schedule_type: 'once',
            schedule_data: { time: '09:00' },
            group_id: s.group_id || '',
            location_id: s.location_id || '',
          },
          extra: s.extra || null,
        },
      }))
    },
    defaultCheckItems: [],
  })
}
