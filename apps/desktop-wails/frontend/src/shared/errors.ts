// W497 共享错误处理工具
//
// 提供统一的未知错误（unknown）转字符串方法，供 catch 子句安全提取错误信息。
// 替代 `(err as Error).message` 断言：当 err 不是 Error 实例时该断言会得到 undefined，
// 进而把字符串 "undefined" 渲染到 UI 上。

/**
 * toErrorMessage 将未知错误对象转换为字符串消息。
 *
 * 用于 catch 子句（err 类型为 unknown）安全提取错误信息，
 * 避免 `as Error` 断言在 err 非 Error 实例时返回 undefined。
 *
 * 处理顺序：
 *   1. Error 实例 → 取 message；
 *   2. 字符串 → 直接返回；
 *   3. 含 message 字段的对象 → 取 message（若为字符串）；
 *   4. 其他 → String(err) 兜底。
 */
export function toErrorMessage(err: unknown): string {
  if (err instanceof Error) return err.message
  if (typeof err === 'string') return err
  if (err && typeof err === 'object' && 'message' in err) {
    const msg = (err as { message: unknown }).message
    if (typeof msg === 'string') return msg
  }
  return String(err)
}
