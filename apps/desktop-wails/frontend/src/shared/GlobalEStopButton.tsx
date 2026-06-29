// GlobalEStopButton：全局悬浮急停按钮（UI-Design §3.7、FR-EXC-01/02）
//
// 关键约束：
//   - 右下角悬浮 fixed，z-index 最高，永不被业务面遮挡
//   - 红色圆形 72px
//   - 触发后弹出全屏半透明红色遮罩 + 复位按钮
//   - 复位需用户二次确认（防误操作）
import { useState } from 'react'
import { Button, Modal, Typography, message } from 'antd'
import { ExclamationCircleOutlined } from '@ant-design/icons'
import { useTaskStore } from '@/stores/taskStore'
import { emergencyStop, resetEmergencyStop } from '@/services/testService'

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
          border: '4px solid #fff',
          background: estopActive ? '#7a0000' : '#cf1322',
          color: '#fff',
          fontSize: 14,
          fontWeight: 700,
          cursor: estopActive || pending ? 'not-allowed' : 'pointer',
          boxShadow: '0 8px 24px rgba(207, 19, 34, 0.45)',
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
          mask: { backgroundColor: 'rgba(207, 19, 34, 0.65)' },
          content: { borderTop: '6px solid #cf1322' }
        }}
      >
        <Title level={3} style={{ color: '#cf1322', marginTop: 0 }}>
          <ExclamationCircleOutlined /> 紧急停机已触发
        </Title>
        <Paragraph>
          系统已切断变频器输出并锁定运动控制器。请排查现场异常后再点击下方按钮复位。
        </Paragraph>
        <Paragraph type="secondary">复位前需确认所有设备已恢复安全位置。</Paragraph>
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
