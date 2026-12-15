// 自动加载 components/tasks/kinds/<kind>/plugin.ts。
// 新增任务类型只需新增子目录与 plugin.ts（默认导出注册函数），无需修改此文件。
const pluginModules = import.meta.glob('./kinds/*/plugin.ts', { eager: true }) as Record<string, { default: () => void }>

let initialized = false

export function initTaskKinds() {
  if (initialized) return
  initialized = true
  Object.values(pluginModules).forEach(mod => mod.default())
}
