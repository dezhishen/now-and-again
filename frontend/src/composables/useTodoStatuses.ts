import type { I18nKey } from '@/i18n'

export interface TodoStatusAction {
  ToastKey(): I18nKey
  ShowRemark(): boolean
}

const registry = new Map<string, TodoStatusAction>()

function registerStatus(status: string, action: TodoStatusAction) {
  registry.set(status, action)
}

registerStatus('pending', {
  ToastKey: () => 'dashboard.skipped',
  ShowRemark: () => false,
})

registerStatus('done', {
  ToastKey: () => 'dashboard.completed',
  ShowRemark: () => true,
})

registerStatus('skipped', {
  ToastKey: () => 'dashboard.skipped',
  ShowRemark: () => true,
})

const fallbackAction: TodoStatusAction = {
  ToastKey: () => 'dashboard.skipped',
  ShowRemark: () => true,
}

export function getTodoStatusAction(status: string): TodoStatusAction {
  return registry.get(status) || fallbackAction
}

export function todoStatusToastKey(status: string): I18nKey {
  return getTodoStatusAction(status).ToastKey()
}
