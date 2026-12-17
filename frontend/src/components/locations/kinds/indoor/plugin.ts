import { registerLocationKind } from '@/composables/useLocationKinds'

export default function register() {
  registerLocationKind('indoor', {
    label: '室内',
    icon: '🏠',
  })
}
