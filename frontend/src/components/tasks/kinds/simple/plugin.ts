import { registerTaskKind } from '@/composables/useTaskKinds'
import SimpleTaskBody from './SimpleTaskBody.vue'
import SimpleTodoActions from './SimpleTodoActions.vue'

export default function register() {
  registerTaskKind('simple', {
    order: 0,
    card: SimpleTaskBody,
    todoActions: SimpleTodoActions,
    labelKey: 'taskKind.simple',
    createLabelKey: 'taskKind.create',
  })
}
