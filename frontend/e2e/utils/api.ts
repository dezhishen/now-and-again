/**
 * Low-level API helpers for backend interaction.
 * Used by fixtures for setup/teardown, and by specs for assertions.
 *
 * All family-scoped endpoints require X-Family-Id header.
 */
const API_BASE = 'http://localhost:8080/api';

let authToken = '';
let currentFamilyId = '';

export function setToken(token: string) { authToken = token; }
export function getToken() { return authToken; }
export function setFamilyId(id: string) { currentFamilyId = id; }
export function getFamilyId() { return currentFamilyId; }

export interface RawRequestOptions {
  token?: string;
  apiKey?: string;
  familyId?: string;
  headers?: Record<string, string>;
}

/** Low-level request with explicit auth context (never uses module globals). */
export async function rawRequest<T = any>(
  method: string,
  path: string,
  body?: any,
  opts: RawRequestOptions = {},
): Promise<{ status: number; data: T }> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(opts.headers || {}),
  };
  if (opts.token) headers['Authorization'] = `Bearer ${opts.token}`;
  if (opts.apiKey) headers['X-API-Key'] = opts.apiKey;
  if (opts.familyId) headers['X-Family-Id'] = opts.familyId;

  const res = await fetch(`${API_BASE}${path}`, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  let data: any = null;
  const text = await res.text();
  try { data = JSON.parse(text); } catch { data = text; }

  return { status: res.status, data };
}

export async function request<T = any>(
  method: string,
  path: string,
  body?: any,
): Promise<{ status: number; data: T }> {
  const familyId = currentFamilyId && !path.startsWith('/auth') && !path.startsWith('/users')
    ? currentFamilyId
    : undefined;
  return rawRequest<T>(method, path, body, { token: authToken || undefined, familyId });
}

export function resetAuthState() {
  authToken = '';
  currentFamilyId = '';
}

// ─── Auth ─────────────────────────────────────────────────────────
export async function login(username: string, password: string) {
  const res = await request<any>('POST', '/auth/login', { username, password });
  const token = res.data?.data?.access_token || res.data?.access_token || '';
  if (token) setToken(token);
  return { status: res.status, data: res.data, token };
}

// ─── Families ─────────────────────────────────────────────────────
export async function listMyFamilies() {
  return request('GET', '/users/me/families');
}

export async function createFamily(name: string) {
  const res = await request<any>('POST', '/families', { name });
  const id = res.data?.data?.id || res.data?.id || '';
  if (id) setFamilyId(id);
  return { status: res.status, data: res.data, familyId: id };
}

// ─── Tasks (family-scoped) ────────────────────────────────────────
export async function createTask(familyId: string, task: {
  name: string;
  kind?: string;
  scheduleType?: string;
  scheduleData?: any;
  duration?: string;
  groupId?: string;
  locationId?: string;
  displaySummary?: string;
  timezone?: string;
  extra?: any;
}) {
  setFamilyId(familyId);
  return request('POST', '/tasks', {
    task: {
      name: task.name,
      kind: task.kind || 'simple',
      schedule_type: task.scheduleType || 'daily',
      schedule_data: task.scheduleData || { time: '09:00' },
      timezone: task.timezone || 'UTC',
      duration: task.duration || '',
      group_id: task.groupId || '',
      location_id: task.locationId || '',
      display_summary: task.displaySummary || '',
    },
    extra: task.extra || null,
  });
}

export async function listTasks(familyId: string) {
  setFamilyId(familyId);
  return request('GET', '/tasks');
}

export async function triggerTask(familyId: string, taskId: string) {
  setFamilyId(familyId);
  return request('POST', `/tasks/${taskId}/trigger`);
}

export async function deleteTask(familyId: string, taskId: string) {
  setFamilyId(familyId);
  return request('DELETE', `/tasks/${taskId}`);
}

export async function updateTask(familyId: string, taskId: string, task: {
  name?: string;
  kind?: string;
  scheduleType?: string;
  scheduleData?: any;
  groupId?: string;
  locationId?: string;
  displaySummary?: string;
  timezone?: string;
  extra?: any;
}) {
  setFamilyId(familyId);
  const body: any = {
    task: {
      name: task.name || '',
      kind: task.kind || '',
      schedule_type: task.scheduleType || 'daily',
      schedule_data: task.scheduleData || { time: '09:00' },
    },
  };
  if (task.timezone !== undefined) body.task.timezone = task.timezone;
  if (task.groupId !== undefined) body.task.group_id = task.groupId;
  if (task.locationId !== undefined) body.task.location_id = task.locationId;
  if (task.displaySummary !== undefined) body.task.display_summary = task.displaySummary;
  if (task.extra !== undefined) body.extra = task.extra;
  return request('PUT', `/tasks/${taskId}`, body);
}

// ─── Todos (family-scoped) ────────────────────────────────────────
export async function listTodos(familyId: string) {
  setFamilyId(familyId);
  return request('GET', '/todos');
}

export async function completeTodo(familyId: string, todoId: string, status: string = 'done', remark?: string) {
  setFamilyId(familyId);
  return request('PUT', `/todos/${todoId}`, {
    todo: { status, remark: remark || '' },
    extra: null,
  });
}

/** Complete a todo with raw body (for inspection selections, etc.). */
export async function completeTodoRaw(familyId: string, todoId: string, body: any) {
  setFamilyId(familyId);
  return request('PUT', `/todos/${todoId}`, body);
}

// ─── Task templates (family-scoped) ──────────────────────────────
export async function listTaskTemplates(familyId: string, kind?: string) {
  setFamilyId(familyId);
  const suffix = kind ? `?kind=${encodeURIComponent(kind)}` : '';
  return request('GET', `/task-templates${suffix}`);
}

export async function renderTaskTemplate(familyId: string, code: string, params: Record<string, any>) {
  setFamilyId(familyId);
  return request('POST', `/task-templates/${encodeURIComponent(code)}/render`, params);
}

export async function createFamilyTemplate(familyId: string, payload: {
  template_code: string;
  name: string;
  description?: string;
  kind: string;
  icon?: string;
  sort_order?: number;
  enabled: boolean;
  parameters?: any[];
  task_defaults?: any;
  extra_schema?: any;
}) {
  setFamilyId(familyId);
  return request('POST', '/task-templates', payload);
}

// ─── Auth / User helpers ──────────────────────────────────────────
export function makeUsername(prefix: string) {
  return `${prefix}_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 8)}`;
}

export async function registerUser(payload: {
  username: string;
  email: string;
  password: string;
  display_name: string;
  phone?: string;
}) {
  return rawRequest('POST', '/auth/register', payload);
}

export async function loginAs(username: string, password: string) {
  const res = await rawRequest<any>('POST', '/auth/login', { username, password });
  const token = res.data?.data?.access_token || res.data?.access_token || '';
  const user = res.data?.data?.user || res.data?.user || null;
  return { status: res.status, data: res.data, token, user };
}

export async function registerAndLogin(prefix: string, password = 'E2ePass123!') {
  const username = makeUsername(prefix);
  const displayName = `E2E ${prefix} ${Date.now()}`;
  const email = `${username}@example.com`;
  const reg = await registerUser({ username, email, password, display_name: displayName });
  if (reg.status !== 201 && reg.status !== 200) {
    throw new Error(`Register failed: ${reg.status} ${JSON.stringify(reg.data)}`);
  }
  const loginRes = await loginAs(username, password);
  if (!loginRes.token) {
    throw new Error(`Login failed: ${loginRes.status} ${JSON.stringify(loginRes.data)}`);
  }
  return {
    username,
    password,
    email,
    displayName,
    token: loginRes.token,
    user: loginRes.user || reg.data?.data,
  };
}

export async function getMe(token = authToken) {
  return rawRequest('GET', '/users/me', undefined, { token });
}

export async function updateMe(token: string, patch: Record<string, any>) {
  return rawRequest('PUT', '/users/me', patch, { token });
}

export async function changePassword(token: string, oldPassword: string, newPassword: string) {
  return rawRequest('PUT', '/users/me/password', {
    old_password: oldPassword,
    new_password: newPassword,
  }, { token });
}

// ─── Family / Member helpers ──────────────────────────────────────
export async function createFamilyAs(token: string, name: string) {
  const res = await rawRequest<any>('POST', '/families', { name }, { token });
  const family = res.data?.data || res.data;
  return { status: res.status, data: res.data, family, id: family?.id || '' };
}

export async function getFamily(token: string, familyId: string) {
  return rawRequest('GET', `/families/${familyId}`, undefined, { token });
}

export async function joinFamilyByCode(token: string, inviteCode: string) {
  return rawRequest('POST', '/families/join', { invite_code: inviteCode }, { token });
}

export async function listMyFamiliesAs(token: string) {
  return rawRequest('GET', '/users/me/families', undefined, { token });
}

export async function listMembers(token: string, familyId: string) {
  return rawRequest('GET', '/members', undefined, { token, familyId });
}

export async function listJoinRequests(token: string, familyId: string) {
  return rawRequest('GET', '/family/join-requests', undefined, { token, familyId });
}

export async function reviewJoinRequest(
  token: string,
  familyId: string,
  userId: string,
  action: 'active' | 'rejected',
) {
  return rawRequest('PUT', '/family/join-requests', { user_id: userId, action }, { token, familyId });
}

export async function updateMemberRole(token: string, familyId: string, userId: string, role: string) {
  return rawRequest('PUT', `/members/${userId}/role`, { role }, { token, familyId });
}

export async function removeMember(token: string, familyId: string, userId: string) {
  return rawRequest('DELETE', `/members/${userId}`, undefined, { token, familyId });
}

// ─── Groups ───────────────────────────────────────────────────────
export async function createGroup(token: string, familyId: string, name: string, description = '') {
  return rawRequest('POST', '/groups', { name, description }, { token, familyId });
}

export async function listGroups(token: string, familyId: string) {
  return rawRequest('GET', '/groups', undefined, { token, familyId });
}

export async function deleteGroup(token: string, familyId: string, groupId: string) {
  return rawRequest('DELETE', `/groups/${groupId}`, undefined, { token, familyId });
}

export async function joinGroup(token: string, familyId: string, groupId: string) {
  return rawRequest('POST', `/groups/${groupId}/join`, undefined, { token, familyId });
}

export async function leaveGroup(token: string, familyId: string, groupId: string) {
  return rawRequest('POST', `/groups/${groupId}/leave`, undefined, { token, familyId });
}

export async function listGroupMembers(token: string, familyId: string, groupId: string) {
  return rawRequest('GET', `/groups/${groupId}/members`, undefined, { token, familyId });
}

export async function listGroupJoinRequests(token: string, familyId: string, groupId: string) {
  return rawRequest('GET', `/groups/${groupId}/join-requests`, undefined, { token, familyId });
}

export async function reviewGroupJoinRequest(
  token: string,
  familyId: string,
  groupId: string,
  userId: string,
  action: 'active' | 'rejected',
) {
  return rawRequest('PUT', `/groups/${groupId}/join-requests`, { user_id: userId, action }, { token, familyId });
}

export async function removeGroupMember(token: string, familyId: string, groupId: string, userId: string) {
  return rawRequest('DELETE', `/groups/${groupId}/members/${userId}`, undefined, { token, familyId });
}

// ─── Locations / Floor plans ──────────────────────────────────────
export async function listLocations(token: string, familyId: string) {
  return rawRequest('GET', '/locations', undefined, { token, familyId });
}

export async function createLocation(
  token: string,
  familyId: string,
  payload: { name: string; kind?: string; floor_plan_id?: string; color?: string },
) {
  return rawRequest('POST', '/locations', payload, { token, familyId });
}

export async function updateLocation(
  token: string,
  familyId: string,
  locationId: string,
  payload: { name?: string; kind?: string; floor_plan_id?: string | null; color?: string },
) {
  return rawRequest('PUT', `/locations/${locationId}`, payload, { token, familyId });
}

export async function deleteLocation(token: string, familyId: string, locationId: string) {
  return rawRequest('DELETE', `/locations/${locationId}`, undefined, { token, familyId });
}

export async function listFloorPlans(token: string, familyId: string) {
  return rawRequest('GET', '/floor-plans', undefined, { token, familyId });
}

export async function uploadFloorPlan(
  token: string,
  familyId: string,
  file: { name: string; mimeType: string; buffer: Buffer },
  label?: string,
  isCover = false,
) {
  const form = new FormData();
  const bytes = new Uint8Array(file.buffer);
  form.append('file', new Blob([bytes], { type: file.mimeType }), file.name);
  if (label) form.append('label', label);
  if (isCover) form.append('is_cover', 'true');
  const headers: Record<string, string> = { 'X-Family-Id': familyId };
  if (token) headers['Authorization'] = `Bearer ${token}`;
  const res = await fetch(`${API_BASE}/floor-plans`, { method: 'POST', headers, body: form });
  const text = await res.text();
  let data: any = null;
  try { data = JSON.parse(text); } catch { data = text; }
  return { status: res.status, data };
}

export async function setFloorPlanCover(token: string, familyId: string, planId: string) {
  return rawRequest('PUT', `/floor-plans/${planId}/cover`, undefined, { token, familyId });
}

export async function deleteFloorPlan(token: string, familyId: string, planId: string) {
  return rawRequest('DELETE', `/floor-plans/${planId}`, undefined, { token, familyId });
}

export async function listFloorPlanLocations(token: string, familyId: string, planId: string) {
  return rawRequest('GET', `/floor-plans/${planId}/locations`, undefined, { token, familyId });
}

// ─── Task extras ──────────────────────────────────────────────────
export async function createTaskAs(
  token: string,
  familyId: string,
  task: {
    name: string;
    kind?: string;
    scheduleType?: string;
    scheduleData?: any;
    timezone?: string;
    duration?: string;
    groupId?: string;
    locationId?: string;
    displaySummary?: string;
    extra?: any;
  },
) {
  return rawRequest('POST', '/tasks', {
    task: {
      name: task.name,
      kind: task.kind || 'simple',
      schedule_type: task.scheduleType || 'daily',
      schedule_data: task.scheduleData || { time: '09:00' },
      timezone: task.timezone || 'UTC',
      duration: task.duration || '',
      group_id: task.groupId || '',
      location_id: task.locationId || '',
      display_summary: task.displaySummary || '',
    },
    extra: task.extra ?? null,
  }, { token, familyId });
}

export async function createFamilyTemplateAs(
  token: string,
  familyId: string,
  payload: Parameters<typeof createFamilyTemplate>[1],
) {
  return rawRequest('POST', '/task-templates', payload, { token, familyId });
}

export async function renderTaskTemplateAs(
  token: string,
  familyId: string,
  code: string,
  params: Record<string, any>,
) {
  return rawRequest('POST', `/task-templates/${encodeURIComponent(code)}/render`, params, { token, familyId });
}

export async function listTodosAs(token: string, familyId: string) {
  return rawRequest('GET', '/todos', undefined, { token, familyId });
}

export async function triggerTaskAs(token: string, familyId: string, taskId: string) {
  return rawRequest('POST', `/tasks/${taskId}/trigger`, undefined, { token, familyId });
}

export async function deleteTaskAs(token: string, familyId: string, taskId: string) {
  return rawRequest('DELETE', `/tasks/${taskId}`, undefined, { token, familyId });
}

export async function getTask(token: string, familyId: string, taskId: string, withExtra = true) {
  const suffix = withExtra ? '?with_extra=true' : '';
  return rawRequest('GET', `/tasks/${taskId}${suffix}`, undefined, { token, familyId });
}

export async function listTasksAs(token: string, familyId: string) {
  return rawRequest('GET', '/tasks', undefined, { token, familyId });
}

export async function setTaskEnabled(token: string, familyId: string, taskId: string, enabled: boolean) {
  return rawRequest('PUT', `/tasks/${taskId}/enabled`, { enabled }, { token, familyId });
}

export async function listTaskLogs(
  token: string,
  familyId: string,
  taskId: string,
  params: { type?: string; limit?: number; offset?: number } = {},
) {
  const query = new URLSearchParams();
  if (params.type) query.set('type', params.type);
  if (params.limit != null) query.set('limit', String(params.limit));
  if (params.offset != null) query.set('offset', String(params.offset));
  const suffix = query.toString() ? `?${query.toString()}` : '';
  return rawRequest('GET', `/tasks/${taskId}/logs${suffix}`, undefined, { token, familyId });
}

// ─── Webhooks ─────────────────────────────────────────────────────
export async function listFamilyWebhooks(token: string, familyId: string) {
  return rawRequest('GET', '/family-webhooks', undefined, { token, familyId });
}

export async function replaceFamilyWebhooks(token: string, familyId: string, webhooks: any[]) {
  return rawRequest('PUT', '/family-webhooks', { webhooks }, { token, familyId });
}

export async function listTaskWebhooks(token: string, familyId: string, taskId: string) {
  return rawRequest('GET', `/tasks/${taskId}/webhooks`, undefined, { token, familyId });
}

export async function replaceTaskWebhooks(token: string, familyId: string, taskId: string, webhooks: any[]) {
  return rawRequest('PUT', `/tasks/${taskId}/webhooks`, { webhooks }, { token, familyId });
}

// ─── Calendar ─────────────────────────────────────────────────────
export async function getCalendar(
  token: string,
  familyId: string,
  year: number,
  month: number,
  groupId?: string,
  timezone?: string,
) {
  const query = new URLSearchParams({ year: String(year), month: String(month) });
  if (groupId) query.set('group_id', groupId);
  const headers = timezone ? { 'X-Timezone': timezone } : undefined;
  return rawRequest('GET', `/calendar?${query.toString()}`, undefined, { token, familyId, headers });
}

// ─── API Keys ─────────────────────────────────────────────────────
export async function createApiKey(
  token: string,
  payload: { name: string; scopes?: string[]; expires_at?: string },
) {
  return rawRequest('POST', '/users/me/api-keys', payload, { token });
}

export async function listApiKeys(token: string) {
  return rawRequest('GET', '/users/me/api-keys', undefined, { token });
}

export async function revokeApiKey(token: string, keyId: string) {
  return rawRequest('DELETE', `/users/me/api-keys/${keyId}`, undefined, { token });
}

// ─── Admin ────────────────────────────────────────────────────────
export async function adminListUsers(token: string, query = '') {
  const params = new URLSearchParams({ page: '1', page_size: '20' });
  if (query) params.set('q', query);
  return rawRequest('GET', `/admin/users?${params.toString()}`, undefined, { token });
}

export async function adminResetPassword(token: string, userId: string) {
  return rawRequest('POST', '/admin/users/reset-password', { user_id: userId }, { token });
}

export async function adminGetSettings(token: string) {
  return rawRequest('GET', '/admin/settings', undefined, { token });
}

// ─── ICS feeds (useful for API key scope checks) ─────────────────
export async function listIcsFeeds(token: string, familyId: string) {
  return rawRequest('GET', '/ics-feeds', undefined, { token, familyId });
}
