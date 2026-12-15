import type { I18nKey } from '@/i18n'

export const DEFAULT_FAMILY_ROLE = 'member'

export interface FamilyRoleDef {
  Role(): string
  LabelKey(): I18nKey
  BadgeClass(): string
  GroupLabel(): string
  GroupBadgeClass(): string
  CanManage(): boolean
  IsOwner(): boolean
  IsAssignable(): boolean
}

interface RoleDefOptions {
  role: string
  labelKey: I18nKey
  badgeClass: string
  groupLabel: string
  groupBadgeClass: string
  canManage: boolean
  isOwner: boolean
  isAssignable: boolean
}

class RoleDef implements FamilyRoleDef {
  constructor(private readonly options: RoleDefOptions) {}

  Role() { return this.options.role }
  LabelKey() { return this.options.labelKey }
  BadgeClass() { return this.options.badgeClass }
  GroupLabel() { return this.options.groupLabel }
  GroupBadgeClass() { return this.options.groupBadgeClass }
  CanManage() { return this.options.canManage }
  IsOwner() { return this.options.isOwner }
  IsAssignable() { return this.options.isAssignable }
}

const registry = new Map<string, FamilyRoleDef>()

function registerRole(def: FamilyRoleDef) {
  if (registry.has(def.Role())) {
    throw new Error(`duplicate family role: ${def.Role()}`)
  }
  registry.set(def.Role(), def)
}

const ownerRole = new RoleDef({
  role: 'owner',
  labelKey: 'members.role_owner',
  badgeClass: 'bg-yellow-100 text-yellow-700 dark:bg-yellow-900 dark:text-yellow-300',
  groupLabel: '组长',
  groupBadgeClass: 'bg-yellow-100 text-yellow-700 dark:bg-yellow-900 dark:text-yellow-300',
  canManage: true,
  isOwner: true,
  isAssignable: false,
})

const adminRole = new RoleDef({
  role: 'admin',
  labelKey: 'members.role_admin',
  badgeClass: 'bg-blue-100 text-blue-700 dark:bg-blue-900 dark:text-blue-300',
  groupLabel: '成员',
  groupBadgeClass: 'bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-400',
  canManage: true,
  isOwner: false,
  isAssignable: true,
})

const memberRole = new RoleDef({
  role: 'member',
  labelKey: 'members.role_member',
  badgeClass: 'bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-400',
  groupLabel: '成员',
  groupBadgeClass: 'bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-400',
  canManage: false,
  isOwner: false,
  isAssignable: true,
})

registerRole(ownerRole)
registerRole(adminRole)
registerRole(memberRole)

export function getDefaultFamilyRole(): string {
  return DEFAULT_FAMILY_ROLE
}

export function getFamilyRoleDef(role?: string): FamilyRoleDef {
  if (role) {
    const def = registry.get(role)
    if (def) return def
  }
  return registry.get(DEFAULT_FAMILY_ROLE) || memberRole
}

export function getAssignableFamilyRoles(): FamilyRoleDef[] {
  return Array.from(registry.values()).filter(def => def.IsAssignable())
}
