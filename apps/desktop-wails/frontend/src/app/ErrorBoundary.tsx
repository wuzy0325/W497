// W497 应用顶层错误边界。
//
// 职责：
//   - 捕获子组件渲染期间的同步错误，避免整个应用白屏；
//   - 提供重试按钮与错误简述，引导用户恢复或上报。
//
// 设计说明：
//   - 使用 React class 组件实现（hooks 暂无错误边界等价 API）；
//   - 仅捕获渲染期 / 生命周期内的同步错误，事件回调中的异步异常
//     仍需在调用方自行 try/catch；
//   - 重试按钮通过重置 hasError 状态触发下一帧重新渲染子树。

import { Component, type ErrorInfo, type ReactNode } from 'react'

interface ErrorBoundaryProps {
  children: ReactNode
}

interface ErrorBoundaryState {
  hasError: boolean
  error?: Error
}

/**
 * ErrorBoundary 顶层错误边界组件。
 *
 * 在 AppShell 中包裹 Outlet，捕获路由子树渲染期间的异常，
 * 防止单个页面错误导致整个控制台白屏。
 */
export class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  state: ErrorBoundaryState = { hasError: false }

  /**
   * 渲染抛错时由 React 调用，返回新的 state 触发降级 UI 渲染。
   */
  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { hasError: true, error }
  }

  /**
   * 错误边界捕获到异常时由 React 调用，副作用阶段记录日志。
   *
   * 此处仅输出到 console，未来可接入上报通道。
   */
  componentDidCatch(error: Error, info: ErrorInfo): void {
    console.error('[ErrorBoundary] 捕获未处理错误', error, info)
  }

  /**
   * 重试按钮回调：清空错误状态，触发下一帧重新渲染子树。
   */
  handleReset = (): void => {
    this.setState({ hasError: false, error: undefined })
  }

  render(): ReactNode {
    if (this.state.hasError) {
      return (
        <div style={{ padding: 24, textAlign: 'center' }}>
          <h2>应用发生异常</h2>
          <p style={{ color: '#888' }}>{this.state.error?.message ?? '未知错误'}</p>
          <button onClick={this.handleReset} style={{ marginTop: 12 }}>
            重试
          </button>
        </div>
      )
    }
    return this.props.children
  }
}
