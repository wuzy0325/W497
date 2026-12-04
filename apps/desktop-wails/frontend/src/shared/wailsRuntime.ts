// Wails v3 运行时调用统一封装。
//
// 职责：
//   - 以官方 @wailsio/runtime 包为唯一运行时访问入口，暴露统一
//     runtimeCall(serviceName, methodName, ...args) 方法；
//   - 各 service 模块共享此工具，避免在多个文件中重复实现 Call.ByName
//     探测与错误处理逻辑（参考成熟项目 daq-p1604 的 @wailsio/runtime + bridge 模式）。
//
// 设计说明：
//   - Wails v3 将后端 Service 通过 ByName(name, ...args) 形式绑定到前端；
//   - 本工具统一依赖 @wailsio/runtime 提供的 Call.ByName，取代原先手搓的
//     window.wails / window._wails 探测，避免运行时注入方式变更时多点维护；
//   - 调用时完整方法名形如：
//       w497/desktop-wails/adapters/inbound/wails.MotionService.MotionConnect
//   - 我们将 serviceName 与 methodName 拆分传入，由本工具拼接，
//     便于调用方书写并减少字符串拼接错误。

import { Call } from '@wailsio/runtime'

/**
 * 判断 Wails 运行时是否已注入到 window。
 *
 * 在 Wails WebView（桌面窗口）内为 true；在普通浏览器 / 独立 Vite 开发服务器中为 false。
 * 供页面在调用前做环境检查，避免在非 Wails 环境下抛出生硬的"运行时未就绪"错误。
 *
 * 检测依据：Wails v3 原生宿主在 webview 启动时注入 `window._wails.flags`
 * （来自 main.go 的 Flags 配置，如 wsPort/appVersion）。该对象由原生层注入，
 * 非纯 JS 运行时挂载，是判断"是否在桌面应用内"的可靠信号。
 *
 * 历史教训：原实现检测 `window.wails?.Call` / `window._wails?.Call`，但
 * @wailsio/runtime@3.0.0-alpha.95 的 Call.ByName 走 HTTP fetch 到 /wails/runtime
 * 端点，**完全不读这两个属性**——导致桌面应用内 isWailsReady() 恒为 false，
 * 触发"Wails 运行时未就绪"误报。与 ws.ts getWsPort() 的检测方式保持一致。
 *
 * @returns 运行时是否就绪
 */
export function isWailsReady(): boolean {
  const w = window as Window & {
    _wails?: { flags?: Record<string, unknown> }
  }
  // window._wails.flags 由 Wails 原生宿主注入（非 JS 运行时挂载），
  // 存在即说明当前在桌面 webview 内；flags 可能为空对象（未配置 Flags），故只判存在
  return !!w._wails?.flags
}

/**
 * runtimeCall 调用 Wails 绑定方法并返回结果。
 *
 * 入参：
 *   - serviceName：后端 Service 完整名（如 "w497/desktop-wails/adapters/inbound/wails.MotionService"）；
 *   - methodName：方法名（如 "MotionMoveTo"）；
 *   - args：参数列表，由 Wails 运行时自动序列化为 JSON 转发到后端。
 *
 * 内部将 serviceName 与 methodName 以 "." 拼接为完整方法名，
 * 委托 @wailsio/runtime.Call.ByName 执行调用。
 *
 * 失败时（后端返回错误 / 运行时未就绪）由 @wailsio/runtime 抛出
 * RuntimeError / ReferenceError 等，由调用方在 try/catch 中处理。
 *
 * @typeParam T 期望的返回类型，默认 unknown
 */
export async function runtimeCall<T = unknown>(
  serviceName: string,
  methodName: string,
  ...args: unknown[]
): Promise<T> {
  return Call.ByName(`${serviceName}.${methodName}`, ...args) as Promise<T>
}
