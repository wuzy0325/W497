// W497 压力扫描阀独立页面（DAQ-P-1604）
//
// 布局：
//   Row 0：连接设置折叠区（IP / 端口 / 采样周期 / 压力单位 / 自动连接 / 局域网发现）
//   Row 1：操作错误告警 + 设备状态告警
//   Row 2：设备信息卡片
//   Row 3：CH17 大气压力 / CH18 大气温度摘要卡片 + 设备操作卡片（切单位 / 零点校准）
//   Row 4：CH1~CH16 压力通道网格（16 通道实时值）
//
// 数据来源：
//   - 18 通道快照：P1604Service.P1604GetSnapshot 每 500ms 轮询（p1604Store）
//   - 设备状态：useDeviceStore.list 中按 p1604DeviceId 查找（WS device.status + 挂载拉取）
//   - 连接配置：useSettingsStore.p1604* 字段（update 时自动同步磁盘文件）
import { Alert, Col, Row } from 'antd'
import { useEffect, useMemo } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'
import { useDeviceStore } from '@/stores/deviceStore'
import { useP1604Store } from '@/stores/p1604Store'
import { P1604_DEFAULT_DEVICE_ID } from '@/shared/types/p1604'
import { fetchDeviceRows } from '@/services/deviceService'
import { isWailsReady } from '@/shared/wailsRuntime'
import { PressureScannerConfigCard } from './PressureScannerConfigCard'
import { PressureScannerInfoCard } from './PressureScannerInfoCard'
import { PressureSummaryCards } from './PressureSummaryCards'
import { PressureOperationsCard } from './PressureOperationsCard'
import { PressureChannelGrid } from './PressureChannelGrid'

/** 快照轮询周期（毫秒）：设备默认数据流周期 100ms，500ms 刷新 UI 足够平滑。 */
const POLL_INTERVAL_MS = 500

export function PressureScannerPage(): JSX.Element {
  const settingsDeviceId = useSettingsStore((s) => s.p1604DeviceId)
  const deviceId = settingsDeviceId || P1604_DEFAULT_DEVICE_ID
  const deviceRow = useDeviceStore((s) => s.list.find((d) => d.id === deviceId))
  const deviceStatus = deviceRow?.status
  const setDeviceList = useDeviceStore((s) => s.setList)
  const pollSnapshot = useP1604Store((s) => s.pollSnapshot)
  const reset = useP1604Store((s) => s.reset)
  const lastError = useP1604Store((s) => s.lastError)
  const clearError = useP1604Store((s) => s.clearError)

  // 进入页面时主动拉取设备列表，同步当前设备状态
  useEffect(() => {
    if (!isWailsReady()) return
    void fetchDeviceRows()
      .then((rows) => setDeviceList(rows))
      .catch((err) => {
        console.warn('[PressureScannerPage] 拉取设备列表失败', err)
      })
  }, [setDeviceList])

  // 按 500ms 节拍轮询 18 通道快照；切换设备或卸载时清理定时器
  useEffect(() => {
    reset()
    if (!isWailsReady()) return
    void pollSnapshot(deviceId)
    const timer = window.setInterval(() => {
      void pollSnapshot(deviceId)
    }, POLL_INTERVAL_MS)
    return () => window.clearInterval(timer)
  }, [deviceId, pollSnapshot, reset])

  // 设备状态告警派生（与温湿度计页面一致）
  const statusAlert = useMemo(() => {
    if (deviceStatus === 'error') {
      return {
        type: 'error' as const,
        message: `压力扫描阀通信异常：设备 ${deviceId} 处于 error 状态`
      }
    }
    if (deviceStatus === 'disconnected') {
      return {
        type: 'warning' as const,
        message: `压力扫描阀未连接：设备 ${deviceId} 处于 disconnected 状态，请在连接设置中检查 IP / 端口配置后点击"立即连接"`
      }
    }
    return null
  }, [deviceStatus, deviceId])

  return (
    <Row gutter={[12, 12]}>
      {/* Row 0：连接设置折叠区 */}
      <Col span={24}>
        <PressureScannerConfigCard />
      </Col>

      {/* Row 1：操作错误告警（置零/切单位失败） */}
      {lastError && (
        <Col span={24}>
          <Alert
            type="error"
            showIcon
            banner
            message={`压力扫描阀操作失败：${lastError}`}
            closable
            onClose={() => clearError()}
          />
        </Col>
      )}

      {/* Row 1b：设备状态告警 */}
      {statusAlert && (
        <Col span={24}>
          <Alert type={statusAlert.type} showIcon banner message={statusAlert.message} />
        </Col>
      )}

      {/* Row 2：设备信息卡片 */}
      <Col span={24}>
        <PressureScannerInfoCard
          deviceId={deviceId}
          status={deviceStatus}
          driver={deviceRow?.driver}
        />
      </Col>

      {/* Row 3 左：大气压力 / 大气温度摘要卡片 */}
      <Col xs={24} lg={16}>
        <PressureSummaryCards />
      </Col>

      {/* Row 3 右：设备操作卡片（压力单位切换 / 零点校准） */}
      <Col xs={24} lg={8}>
        <PressureOperationsCard deviceId={deviceId} />
      </Col>

      {/* Row 4：CH1~CH16 压力通道网格 */}
      <Col span={24}>
        <PressureChannelGrid />
      </Col>
    </Row>
  )
}
