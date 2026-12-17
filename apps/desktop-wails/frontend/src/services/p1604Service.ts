// W497 DAQ-P-1604 压力扫描阀前端服务（前端 → Wails 后端）
//
// 通过共享 Wails 运行时封装 runtimeCall 调用后端 P1604Service 暴露的方法：
//   - P1604GetSnapshot  ：读取 18 通道实时快照
//   - P1604ZeroCalibrate：全部 16 路压力通道零点校准（h 命令）
//   - P1604SetUnit      ：切换压力单位（v01101 写入 EU 系数）
//   - P1604ScanDevices  ：UDP 广播 psi9000 发现局域网设备
import type { P1604ScanResult, P1604Snapshot } from '../shared/types/p1604'
import { runtimeCall } from '../shared/wailsRuntime'

// 后端 P1604Service 在 Wails 路由中的服务名前缀
const SVC_P1604 = 'w497/desktop-wails/adapters/inbound/wails.P1604Service'

/** 读取 18 通道实时快照。 */
export function getSnapshot(id: string): Promise<P1604Snapshot> {
  return runtimeCall<P1604Snapshot>(SVC_P1604, 'P1604GetSnapshot', id)
}

/** 全部 16 路压力通道零点校准（执行前务必确认通道处于零压状态）。 */
export function zeroCalibrate(id: string): Promise<void> {
  return runtimeCall<void>(SVC_P1604, 'P1604ZeroCalibrate', id)
}

/** 切换压力单位（psi / Pa / kPa / MPa / kgf/cm²）。 */
export function setUnit(id: string, unit: string): Promise<void> {
  return runtimeCall<void>(SVC_P1604, 'P1604SetUnit', id, unit)
}

/** 局域网设备发现（UDP 广播 psi9000，最长等待约 3 秒）。 */
export function scanDevices(): Promise<P1604ScanResult[]> {
  return runtimeCall<P1604ScanResult[]>(SVC_P1604, 'P1604ScanDevices')
}
