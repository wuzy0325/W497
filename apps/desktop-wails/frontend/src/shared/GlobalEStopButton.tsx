// GlobalEStopButton：全局悬浮急停按钮（UI-Design §3.7、FR-EXC-01/02）
//
// 关键约束：
//   - 右下角悬浮 fixed，z-index 最高，永不被业务面遮挡
//   - 霓虹危险色圆形 72px + 同色辉光；激活时闪烁
//   - 触发后弹出全屏半透明红色遮罩 + 复位按钮
//   - 复位需用户二次确认（防误操作）
import { useState } from 'react'
import { Button, Modal, Typography, message } from 'antd'
import { ExclamationCircleOutlined } from '@ant-design/icons'
import { useTaskStore } from '@/stores/taskStore'
import { emergencyStop, resetEmergencyStop } from '@/services/testService'
import { semantic, withAlpha } from '@/theme/colors'

const { Title, Paragraph } = Typography

export function GlobalEStopButton(): JSX.Element {
  const estopActive = useTaskStore((s) => s.estopActive)
  const setEstopActive = useTaskStore((s) => s.setEstopActive)
  const [pending, setPending] = useState(false)

  // 触发急停（FR-EXC-01）
  //
  // 设计取舍：后端调用失败时仍把本地 UI 置为急停态，避免操作员
  // 在异常通讯链路下误以为系统未急停而做出后续操作；同时给出
  // 显式 toast 让操作员可见后端故障并立即上报。
  const handleTrigger = async (): Promise<void> => {
    setPending(true)
    try {
      await emergencyStop()
      // 后端会再次推送 estop.status 把状态同步回来；本地先乐观置位
      setEstopActive(true)
    } catch (err) {
      // 安全相关功能：失败必须用户可见（规范 §6.3）
      void message.error(
        '急停接口调用失败：' + (err instanceof Error ? err.message : String(err))
      )
      setEstopActive(true)
    } finally {
      setPending(false)
    }
  }

  // 复位（FR-EXC-02）。失败时保持 estopActive=true，禁止静默吞错。
  const handleReset = async (): Promise<void> => {
    setPending(true)
    try {
      await resetEmergencyStop()
      setEstopActive(false)
    } catch (err) {
      void message.error(
        '急停复位失败：' + (err instanceof Error ? err.message : String(err))
      )
    } finally {
      setPending(false)
    }
  }

  const danger = semantic.danger
  const dangerDark = '#7a1a26'

  return (
    <>
      {/* 悬浮急停按钮 */}
      <button
        type="button"
        aria-label="紧急停机"
        title="紧急停机"
        onClick={handleTrigger}
        disabled={estopActive || pending}
        style={{
          position: 'fixed',
          right: 24,
          bottom: 24,
          width: 72,
          height: 72,
          borderRadius: '50%',
          border: '3px solid rgba(255, 255, 255, 0.92)',
          background: estopActive ? dangerDark : danger,
          color: '#fff',
          fontSize: 13,
          fontWeight: 700,
          letterSpacing: '0.04em',
          cursor: estopActive || pending ? 'not-allowed' : 'pointer',
          boxShadow: estopActive
            ? `0 0 18px ${withAlpha(danger, 0.4)}`
            : `0 8px 24px ${withAlpha(danger, 0.45)}, 0 0 18px ${withAlpha(danger, 0.55)}`,
          animation: estopActive ? 'w497-blink 1s ease-in-out infinite' : 'none',
          zIndex: 9999
        }}
      >
        E-STOP
      </button>

      {/* 全屏红色遮罩（急停激活时显示，UI-Design §3.7） */}
      <Modal
        open={estopActive}
        closable={false}
        maskClosable={false}
        keyboard={false}
        footer={null}
        centered
        width={420}
        styles={{
          mask: { backgroundColor: withAlpha(danger, 0.62) },
          content: { borderTop: `6px solid ${danger}` }
        }}
      >
        <Title level={3} style={{ color: danger, marginTop: 0 }}>
          <ExclamationCircleOutlined /> 紧急停机已触发
        </Title>
        <Paragraph>
          已向风机下发停止、向运动轴下发急停，并停止 PID 调频。当前点表没有运行/急停反馈点，现场是否真正停机请以 PLC 或设备面板为准。
        </Paragraph>
        <Paragraph type="secondary">
          复位仅解除软件急停锁，不会自动恢复输出，也不会复位 PLC 故障。复位前需确认所有设备已恢复安全位置。
        </Paragraph>
        <Button
          danger
          type="primary"
          block
          size="large"
          loading={pending}
          onClick={handleReset}
        >
          复位（确认现场安全）
        </Button>
      </Modal>
    </>
  )
}
