export type FamilyRole = 'owner' | 'admin' | 'member'
export type GroupRole = 'owner' | 'member'
export type MemberStatus = 'active' | 'pending' | 'rejected'
export type TodoViewStyle = 'list' | 'calendar'
export type TodoCalendarView = 'today' | 'week' | 'month'

export interface User {
  id: string
  display_name: string
  email: string
  phone?: string
  avatar_url?: string
  default_family_id?: string
  todo_view_style?: TodoViewStyle
  todo_calendar_view?: TodoCalendarView
  roles: string[]
  created_at: string
  updated_at: string
}

export interface Family {
  id: string
  name: string
  invite_code: string
  created_by: string
  timezone: string
  archived: boolean
  cover_image_id?: string
  thumbnail_url?: string
  created_at: string
  updated_at: string
}

export interface FamilyMember {
  id: string
  family_id: string
  user_id: string
  role: FamilyRole
  status: MemberStatus
  joined_at: string
  user?: User
}

export interface FamilyGroup {
  id: string
  family_id: string
  name: string
  description?: string
  created_by: string
  created_at: string
  updated_at: string
}

export interface FamilyGroupMember {
  id: string
  group_id: string
  user_id: string
  role: GroupRole
  status: MemberStatus
  joined_at: string
  user?: User
}

export interface OverviewFamilyStats {
  total: number
  active: number
  archived: number
  owned: number
}

export interface OverviewTaskStats {
  total: number
  enabled: number
  archived: number
}

export interface OverviewTodoStats {
  pending: number
  overdue: number
}

export interface OverviewGroupStats {
  total: number
  joined: number
}

export interface UserOverview {
  families: OverviewFamilyStats
  tasks: OverviewTaskStats
  todos: OverviewTodoStats
  groups: OverviewGroupStats
}

export interface ApiKey {
  id: string
  name: string
  key_prefix: string
  raw_key?: string
  scopes?: string[]
  last_used_at?: string
  expires_at?: string
  created_at: string
}

// ─── Unified error types ─────────────────────────────────────────

export type ErrorCode = 'BAD_REQUEST' | 'VALIDATION_ERROR' | 'UNAUTHORIZED' | 'FORBIDDEN' | 'NOT_FOUND' | 'FAMILY_NOT_FOUND' | 'CONFLICT' | 'INTERNAL_ERROR'

const KNOWN_ERROR_CODES: ErrorCode[] = [
  'BAD_REQUEST',
  'VALIDATION_ERROR',
  'UNAUTHORIZED',
  'FORBIDDEN',
  'NOT_FOUND',
  'FAMILY_NOT_FOUND',
  'CONFLICT',
  'INTERNAL_ERROR',
]

export function isKnownErrorCode(code: unknown): code is ErrorCode {
  return typeof code === 'string' && KNOWN_ERROR_CODES.includes(code as ErrorCode)
}

export function normalizeErrorCode(code: unknown, status?: number): ErrorCode {
  if (isKnownErrorCode(code)) return code
  if ((status || 0) >= 500) return 'INTERNAL_ERROR'
  if ((status || 0) >= 400) return 'BAD_REQUEST'
  return 'INTERNAL_ERROR'
}

export interface FieldError {
  field: string
  message: string
}

export interface ApiError {
  code: ErrorCode | string
  summary: string
  details?: FieldError[]
}

export class ApiRequestError extends Error {
  code: ErrorCode
  status: number
  rawCode?: string
  details: FieldError[]
  summary: string
  constructor(err: ApiError, status: number = 0) {
    super(err.summary || (status >= 500 ? '服务器内部错误，请稍后重试' : '请求参数有误'))
    this.name = 'ApiRequestError'
    this.status = status
    this.rawCode = typeof err.code === 'string' ? err.code : undefined
    this.code = normalizeErrorCode(err.code, status)
    this.summary = err.summary || this.message
    this.details = err.details || []
  }
}

// ── ErrorCode → plain-text message (no i18n, for toast/log fallback) ──

type MessageBuilder = (err: ApiError) => string

export const ERROR_MESSAGES: Record<ErrorCode, MessageBuilder> = {
  BAD_REQUEST:       (e) => e.summary,
  VALIDATION_ERROR:  (e) => e.details?.map(d => d.field + ': ' + d.message).join('; ') || e.summary,
  UNAUTHORIZED:      () => '请先登录',
  FORBIDDEN:         () => '没有权限执行此操作',
  NOT_FOUND:         () => '请求的资源不存在',
  FAMILY_NOT_FOUND:  () => '家庭不存在或已解散',
  CONFLICT:          () => '数据冲突',
  INTERNAL_ERROR:    () => '服务器内部错误，请稍后重试',
}

/** Build a plain-text message from an ApiError, using ERROR_MESSAGES registry. */
export function formatError(err: ApiError): string {
  const h = ERROR_MESSAGES[normalizeErrorCode(err.code)]
  return h ? h(err) : err.summary
}

export interface APIResponse<T> {
  success: boolean
  data: T
  error?: ApiError
}

// ─── Floor Plan ──────────────────────────────────────────────────

export interface Point {
  x: number
  y: number
}

export interface FloorPlan {
  id: string
  family_id: string
  label: string
  image_id?: string
  image_url: string
  is_cover: boolean
  width: number
  height: number
  locations?: Location[]
  created_at: string
  updated_at: string
}

export interface Location {
  id: string
  family_id: string
  floor_plan_id?: string
  kind: string
  name: string
  color: string
  created_at: string
  updated_at: string
}

export interface Task {
  id: string
  family_id: string
  root_task_id?: string
  group_id?: string
  location_id?: string
  parent_task_id?: string
  is_root: boolean
  name: string
  schedule_type: string
  schedule_data: any
  /** Concrete IANA timezone used to interpret schedule_data wall-clock values. */
  timezone: string
  /** UTC instant for one-shot tasks (derived server-side from date/time+timezone). */
  scheduled_at?: string
  duration?: string
  /** Strategy name for handling previous pending todo when next trigger fires. */
  previous_todo_strategy?: string
  enabled: boolean
  kind: string
  display_summary?: string
  archived: boolean
  last_todo_at?: string
  created_by: string
  created_at: string
  updated_at: string
}

export interface CheckItem {
  id?: string
  name: string
  sort_order?: number
  branches: BranchItem[]
}

export interface BranchItem {
  id?: string
  name: string
  create_todo: boolean
  branch_task_id?: string
  sort_order?: number
  /** 创建参数（输入）/ 已创建的子任务（输出）。复用 TaskWithExtra。 */
  branch_task?: TaskWithExtra
}

export interface TaskWithExtra {
  task: Task
  extra?: any
}

export interface CompleteTodoRequest {
  todo?: {
    status: 'done' | 'skipped'
    remark?: string
  }
  extra?: any
}

export interface Todo {
  id: string
  task_id: string
  family_id: string
  location_id?: string
  assigned_to?: string
  status: 'pending' | 'done' | 'skipped'
  remark?: string
  display_summary?: string
  task_name?: string
  task_kind?: string
  due_start: string
  due_date: string
  completed_at?: string
  completed_by?: string
  task?: Task
  user?: User
  created_at: string
  updated_at: string
}

// ─── Task Template ────────────────────────────────────────────────

export interface TemplateParameter {
  key: string
  label: string
  type: 'string' | 'int' | 'float' | 'bool' | 'select' | 'time' | 'location' | 'schedule' | 'group' | 'array'
  description?: string
  required?: boolean
  default?: any
  options?: { label: string; value: string }[]
  placeholder?: string
}

export interface TaskTemplate {
  id: string
  family_id?: string | null
  provider_code: string
  template_code: string
  name: string
  description?: string
  kind: string
  icon?: string
  sort_order: number
  enabled: boolean
  parameters?: TemplateParameter[]
  task_defaults?: any
  extra_schema?: any
  version?: string
  created_at: string
  updated_at: string
}

export interface TemplateProvider {
  code: string
  name: string
  description?: string
  last_sync_at?: string
  sync_status: string
}

export interface RenderedTask {
  task_defaults: any
  extra_schema?: any
}

export interface CreateTaskTemplateRequest {
  template_code: string
  name: string
  description?: string
  kind: string
  icon?: string
  sort_order?: number
  enabled?: boolean
  parameters?: TemplateParameter[]
  task_defaults?: any
  extra_schema?: any
}

export interface UpdateTaskTemplateRequest {
  name?: string
  description?: string
  kind?: string
  icon?: string
  sort_order?: number
  enabled?: boolean
  parameters?: TemplateParameter[]
  task_defaults?: any
  extra_schema?: any
}

export interface TaskTemplateSubscription {
  id: string
  family_id?: string | null
  provider_code: string
  url: string
  name: string
  auto_refresh: boolean
  refresh_interval_hours: number
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface CreateSubscriptionRequest {
  provider_code: string
  url: string
  name: string
  auto_refresh?: boolean
  refresh_interval_hours?: number
}

export interface UpdateSubscriptionRequest {
  url?: string
  name?: string
  auto_refresh?: boolean
  refresh_interval_hours?: number
  enabled?: boolean
}

// ─── Webhook ──────────────────────────────────────────────────────

export interface Webhook {
  id: string
  family_id: string
  task_id?: string | null
  name: string
  enabled: boolean
  url: string
  method: string
  headers?: Record<string, string>
  timeout_seconds: number
  events?: string[]
  excluded_task_ids?: string[]
  created_at?: string
  updated_at?: string
}

export interface WebhookInput {
  name: string
  enabled: boolean
  url: string
  method: string
  headers?: Record<string, string>
  timeout_seconds: number
  events?: string[]
  excluded_task_ids?: string[]
}

// ─── Notification ────────────────────────────────────────────────

export interface NotificationConfigOption {
  label: string
  value: string
}

export interface NotificationConfigField {
  key: string
  label: string
  type: string
  required?: boolean
  default?: string
  placeholder?: string
  description?: string
  min?: string
  max?: string
  step?: string
  options?: NotificationConfigOption[]
}

export interface NotificationChannelPlugin {
  name: string
  display_name: string
  description?: string
  config_schema: NotificationConfigField[]
}

export interface NotificationChannel {
  id: string
  user_id: string
  name: string
  channel: string
  enabled: boolean
  config: Record<string, any>
  sort_order: number
  created_at?: string
  updated_at?: string
}

export interface NotificationChannelInput {
  name: string
  channel: string
  enabled: boolean
  config: Record<string, any>
  sort_order?: number
}

export interface NotificationChannelTestRequest {
  title?: string
  content?: string
}

export interface NotificationSendResult {
  channel_id: string
  channel_name: string
  channel: string
  success: boolean
  error?: string
}

export interface NotificationQuietHours {
  enabled: boolean
  start?: string
  end?: string
  timezone?: string
}

export type NotificationEventKey =
  | 'family_join_request'
  | 'family_join_result'
  | 'group_join_request'
  | 'group_join_result'
  | 'chain_next_todo'
  | 'todo_due_soon'
  | 'todo_overdue'
  | 'daily_digest'

export type NotificationEventOptions = Record<string, boolean | number | string>

export interface NotificationEventSetting {
  event: NotificationEventKey
  enabled: boolean
  channel_ids: string[]
  quiet_hours?: NotificationQuietHours | null
  options: NotificationEventOptions
}

export interface NotificationEventSettingInput {
  event: NotificationEventKey
  enabled: boolean
  channel_ids: string[]
  quiet_hours?: NotificationQuietHours | null
  options?: NotificationEventOptions
}

export interface NotificationEventDefinition {
  event: NotificationEventKey
  options: NotificationConfigField[]
  defaults: NotificationEventOptions
}

export interface NotificationEventCatalog {
  definitions: NotificationEventDefinition[]
  settings: NotificationEventSetting[]
}

export interface NotificationSetting {
  id: string
  user_id: string
  enabled: boolean
  channel_ids: string[]
  quiet_hours: NotificationQuietHours
  created_at?: string
  updated_at?: string
}

export interface NotificationSettingInput {
  enabled: boolean
  channel_ids: string[]
  quiet_hours: NotificationQuietHours
}
