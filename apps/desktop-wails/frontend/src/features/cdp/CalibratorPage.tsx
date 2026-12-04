// W497 CDP 模块式压力校验仪页面（spec add-cdp-pressure-calibrator Task 13）
//
// 整体布局：栅格结构
//   Row 0：连接设置折叠区（直接修改 CDP 串口号/地址/波特率/自动连接，保存后需重启）
//   Row 1：错误告警横幅（仅 lastError 非空时渲染）
//   Row 2：设备信息卡片（span=24）—— 设备 ID / 连接状态 / 软件版本 / 传感器类型 / 量程 / 精度
//   Row 3：测量值大数字（span=16）+ 操作按钮组（span=8）—— 清零 / 取消清零 / 波特率切换
//   Row 4：历史曲线（span=24）—— 60s 滚动窗口，X 轴 HH:MM:SS，Y 轴 Pa
//
// 主组件仅负责：
//   - 解析 deviceId（来自 settingsStore，缺失时回退默认）；
//   - 通过 useCalibratorLifecycle 管理订阅 / 轮询 / 卸载清理副作用；
//   - 编排子组件布局，渲染顶部错误告警横幅。
//
// 各卡片的数据订阅与交互逻辑封装在对应的子组件中，主组件保持精简。

import { Alert, Col, Row } from 'antd'
import { useSettingsStore } from '@/stores/settingsStore'
import { useCDPStore } from '@/stores/cdpStore'
import { CDP_DEFAULT_DEVICE_ID } from '@/shared/types/cdp'
import { CDPDeviceInfoCard } from './CDPDeviceInfoCard'
import { CDPMetricCard } from './CDPMetricCard'
import { CDPOperationsCard } from './CDPOperationsCard'
import { CDPTrendChart } from './CDPTrendChart'
import { CDPConnectionConfigCard } from './CDPConnectionConfigCard'
import { useCalibratorLifecycle } from './useCalibratorLifecycle'

/** CDP 压力校验仪页面：布局编排 + 生命周期管理。 */
export function CalibratorPage(): JSX.Element {
  // 设备 ID：优先取 settings.cdpDeviceId，缺失时回退到默认 cdp-1
  const settingsDeviceId = useSettingsStore((s) => s.cdpDeviceId)
  const deviceId = settingsDeviceId || CDP_DEFAULT_DEVICE_ID

  // 生命周期副作用（订阅 / 轮询 / 错误自动消失 / 卸载 reset）封装在 hook 中
  // 返回 lastError 用于顶部 Alert 横幅展示
  const lastError = useCalibratorLifecycle(deviceId)

  // 清空错误回调：供 Alert onClose 调用
  const clearError = useCDPStore((s) => s.clearError)

  return (
    <Row gutter={[12, 12]}>
      {/* Row 0：连接设置折叠区（直接在校验仪页内修改 CDP 连接参数） */}
      <Col span={24}>
        <CDPConnectionConfigCard />
      </Col>

      {/* Row 1：错误告警横幅（仅在 lastError 非空时渲染） */}
      {lastError && (
        <Col span={24}>
          <Alert
            type="error"
            showIcon
            banner
            message={`CDP 校验仪通信异常：${lastError}`}
            closable
            onClose={() => clearError()}
          />
        </Col>
      )}

      {/* Row 2：设备信息卡片 */}
      <Col span={24}>
        <CDPDeviceInfoCard deviceId={deviceId} />
      </Col>

      {/* Row 3 左：测量值大数字 */}
      <Col xs={24} lg={16}>
        <CDPMetricCard />
      </Col>

      {/* Row 3 右：操作按钮组 */}
      <Col xs={24} lg={8}>
        <CDPOperationsCard deviceId={deviceId} />
      </Col>

      {/* Row 4：历史曲线 */}
      <Col span={24}>
        <CDPTrendChart />
      </Col>
    </Row>
  )
}
