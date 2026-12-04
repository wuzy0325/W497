// W497 温湿度计独立页面（HMP60/HMP110 Modbus RTU）
//
// 设计动机：
//   原本温湿度计数据仅在 Dashboard EnvPanel 一眼概览 + Settings 配置入口，
//   与 CDP 压力校验仪有独立 /calibrator 页面的对称性不一致。新建独立页面
//   让操作员可以集中查看温湿度计的连接配置、设备状态、实时读数与历史趋势。
//
// 布局参考 CalibratorPage：
//   Row 0：连接配置折叠区（串口/从站/波特率/自动连接，保存后需重启生效）
//   Row 1：错误告警横幅（仅设备 status === 'error' 或 'disconnected' 时渲染）
//   Row 2：设备信息卡片（ID / 状态 / 从站 / 波特率 / 数据格式 / 型号）
//   Row 3：3 列测量值大数字（温度 / 湿度 / 露点）
//   Row 4：历史曲线（温度 + 湿度双曲线，60s 滚动窗口）
//
// 数据来源：
//   - 实时读数：useMetricStore.snapshot（WS metric.update 推送，含 temperature/humidity/dewpoint）
//   - 设备状态：useDeviceStore.list 中按 envDeviceId 查找
//   - 连接配置：useSettingsStore.env* 字段（update 时自动同步磁盘文件）
//
// 文件结构：主组件仅做布局编排 + 错误告警派生；具体区块拆到 4 个子组件文件，
//   各子组件 ≤300 行符合编码规范（docs/design/Coding-Standards-v1.md §4.2）。

import { Alert, Col, Row } from 'antd'
import { useEffect, useMemo } from 'react'
import { useSettingsStore } from '@/stores/settingsStore'
import { useDeviceStore } from '@/stores/deviceStore'
import { ENV_DEFAULT_DEVICE_ID } from '@/shared/types/envSensor'
import { fetchDeviceRows } from '@/services/deviceService'
import { isWailsReady } from '@/shared/wailsRuntime'
import { EnvConnectionConfigCard } from './EnvConnectionConfigCard'
import { EnvDeviceInfoCard } from './EnvDeviceInfoCard'
import { EnvMetricCards } from './EnvMetricCards'
import { EnvTrendChart } from './EnvTrendChart'

/** 温湿度计页面：布局编排 + 错误告警。 */
export function EnvSensorPage(): JSX.Element {
  // 设备 ID：优先取 settings.envDeviceId，缺失时回退到默认 env-1
  const settingsDeviceId = useSettingsStore((s) => s.envDeviceId)
  const deviceId = settingsDeviceId || ENV_DEFAULT_DEVICE_ID

  // 设备状态：从 deviceStore 列表中按 ID 查找
  const deviceStatus = useDeviceStore(
    (s) => s.list.find((d) => d.id === deviceId)?.status
  )
  // deviceStore.setList：用于进入页面时主动拉取设备列表覆盖 store
  const setDeviceList = useDeviceStore((s) => s.setList)

  // 进入页面时主动拉取设备列表，同步当前状态到 deviceStore。
  // 原实现纯依赖 WS device.status 事件增量更新，首次进入页面时 list 为空、
  // status 为 undefined，用户看不出当前连接情况。即使后端 watch 已修复为
  // 启动时推送初始 status，页面进入时机仍可能晚于事件推送，主动拉一次最稳妥。
  useEffect(() => {
    if (!isWailsReady()) return
    void fetchDeviceRows()
      .then((rows) => setDeviceList(rows))
      .catch((err) => {
        // 拉取失败不阻塞页面渲染，仅记日志——后续 WS 事件仍会增量更新
        console.warn('[EnvSensorPage] 拉取设备列表失败', err)
      })
  }, [setDeviceList])

  // 错误告警派生：status === 'error' 显示错误；status === 'disconnected' 显示警告
  const alertConfig = useMemo(() => {
    if (deviceStatus === 'error') {
      return {
        type: 'error' as const,
        message: `温湿度计通信异常：设备 ${deviceId} 处于 error 状态`
      }
    }
    if (deviceStatus === 'disconnected') {
      return {
        type: 'warning' as const,
        message: `温湿度计未连接：设备 ${deviceId} 处于 disconnected 状态，请在连接设置中确认串口/从站地址配置后重启应用`
      }
    }
    return null
  }, [deviceStatus, deviceId])

  return (
    <Row gutter={[12, 12]}>
      {/* Row 0：连接设置折叠区 */}
      <Col span={24}>
        <EnvConnectionConfigCard />
      </Col>

      {/* Row 1：错误告警横幅（仅在 deviceStatus 异常时渲染） */}
      {alertConfig && (
        <Col span={24}>
          <Alert
            type={alertConfig.type}
            showIcon
            banner
            message={alertConfig.message}
          />
        </Col>
      )}

      {/* Row 2：设备信息卡片 */}
      <Col span={24}>
        <EnvDeviceInfoCard deviceId={deviceId} status={deviceStatus} />
      </Col>

      {/* Row 3：3 列实时测量值大数字 */}
      <Col span={24}>
        <EnvMetricCards />
      </Col>

      {/* Row 4：历史趋势曲线 */}
      <Col span={24}>
        <EnvTrendChart />
      </Col>
    </Row>
  )
}
