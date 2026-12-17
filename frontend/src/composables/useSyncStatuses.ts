export interface SyncStatusAction {
  BadgeClass(): string
}

const registry = new Map<string, SyncStatusAction>()

registry.set('idle', {
  BadgeClass: () => 'bg-green-100 text-green-700 dark:bg-green-900 dark:text-green-300',
})
registry.set('syncing', {
  BadgeClass: () => 'bg-yellow-100 text-yellow-700 dark:bg-yellow-900 dark:text-yellow-300',
})

const fallbackAction: SyncStatusAction = {
  BadgeClass: () => 'bg-red-100 text-red-700 dark:bg-red-900 dark:text-red-300',
}

export function getSyncStatusAction(status: string): SyncStatusAction {
  return registry.get(status) || fallbackAction
}

export function syncStatusBadgeClass(status: string): string {
  return getSyncStatusAction(status).BadgeClass()
}
