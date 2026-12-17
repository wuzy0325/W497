// W497 压力扫描阀连接配置 Hook
//
// 封装连接设置表单、设备状态推导、保存/ discovery / 立即连接 / 切到模拟等交互逻辑，
// 使 PressureScannerConfigCard 组件保持纯布局。
import { Form, message } from 'antd'
import type { FormInstance } from 'antd'
import { useMemo, useState } from 'react'
import { useSettingsStore, type SettingsState } from '@/stores/settingsStore'
import { useDeviceStore, type DeviceStatus } from '@/stores/deviceStore'
import {
  P1604_DEFAULT_DEVICE_ID,
  type P1604ScanResult,
  type PressureScannerFormValues
} from '@/shared/types/p1604'
import * as connectionService from '@/services/connectionService'
import * as p1604Service from '@/services/p1604Service'
import { fetchDeviceRows } from '@/services/deviceService'
import { isWailsReady } from '@/shared/wailsRuntime'
import {
  deriveConnectionUiState,
  type ConnectionButtonProps
} from './pressureUtils'

/** 等待 device.status 事件到达后读取最新 status 的窗口期（与 env/CDP 页面一致）。 */
const STATUS_STABLE_MS = 1500

export interface PressureScannerConnectionState {
  settings: SettingsState
  form: FormInstance<PressureScannerFormValues>
  deviceId: string
  deviceStatus: DeviceStatus | undefined
  isMockDriver: boolean
  connecting: boolean
  disconnecting: boolean
  scanning: boolean
  scanResults: P1604ScanResult[]
  selectedScanId: string | undefined
  connButtonProps: ConnectionButtonProps
  statusTag: { color: string; text: string }
  handleSave: (values: PressureScannerFormValues) => void
  handleDiscover: () => Promise<void>
  handlePickScanResult: (id: string) => void
  handleConnect: () => Promise<void>
  handleDisconnect: () => Promise<void>
}

/** 等待状态稳定并刷新设备列表（同步 driver 字段：真实/mock 来源）。 */
async function waitStatusStable(deviceId: string): Promise<DeviceStatus | undefined> {
  await new Promise((resolve) => setTimeout(resolve, STATUS_STABLE_MS))
  try {
    const rows = await fetchDeviceRows()
    useDeviceStore.getState().setList(rows)
    return rows.find((d) => d.id === deviceId)?.status
  } catch {
    return useDeviceStore.getState().list.find((d) => d.id === deviceId)?.status
  }
}

/** 校验 Wails 运行时是否就绪；未就绪时提示用户并返回 false。 */
function ensureWailsReady(): boolean {
  if (isWailsReady()) return true
  void message.warning('Wails 运行时未就绪，请在桌面应用中操作')
  return false
}

/** 扫描局域网设备并更新扫描结果状态与提示。 */
async function runDeviceDiscovery(
  setScanResults: (results: P1604ScanResult[]) => void,
  setSelectedScanId: (id: string | undefined) => void
): Promise<void> {
  try {
    const results = await p1604Service.scanDevices()
    setScanResults(results)
    setSelectedScanId(undefined)
    if (results.length === 0) {
      void message.info(
        '未发现 DAQ-P-1604 设备，请确认设备与电脑在同一网段且 UDP 7000/7001 端口未被防火墙拦截'
      )
    } else {
      void message.success(`发现 ${results.length} 台设备，请在下拉框中选择以填入 IP / 端口`)
    }
  } catch (err) {
    void message.error(`设备扫描失败：${err instanceof Error ? err.message : String(err)}`)
  }
}

/** 局域网发现状态与操作（扫描设备 / 选择扫描结果填入表单）。 */
function usePressureScannerDiscovery(form: FormInstance<PressureScannerFormValues>) {
  const [scanning, setScanning] = useState(false)
  const [scanResults, setScanResults] = useState<P1604ScanResult[]>([])
  const [selectedScanId, setSelectedScanId] = useState<string | undefined>(undefined)

  const handleDiscover = async (): Promise<void> => {
    if (!ensureWailsReady()) return
    setScanning(true)
    try {
      await runDeviceDiscovery(setScanResults, setSelectedScanId)
    } finally {
      setScanning(false)
    }
  }

  const handlePickScanResult = (id: string): void => {
    setSelectedScanId(id)
    const result = scanResults.find((r) => r.id === id)
    if (!result) return
    form.setFieldsValue({ p1604Host: result.address, p1604Port: result.port })
    void message.success(`已填入设备地址 ${result.address}:${result.port}`)
  }

  return { scanning, scanResults, selectedScanId, handleDiscover, handlePickScanResult }
}

/** 连接真实设备并根据最终设备状态反馈结果；在线时回写表单配置到 store。 */
async function connectP1604Device(
  deviceId: string,
  values: PressureScannerFormValues,
  onSaveSettings: (values: PressureScannerFormValues) => void
): Promise<void> {
  try {
    await connectionService.p1604Connect(
      deviceId,
      values.p1604Host,
      values.p1604Port,
      values.p1604SamplePeriodMs,
      values.p1604Unit
    )
    const finalStatus = await waitStatusStable(deviceId)
    if (finalStatus === 'online') {
      void message.success(
        `已连接真实设备（${values.p1604Host}:${values.p1604Port} / 采样周期 ${values.p1604SamplePeriodMs} ms）`
      )
      onSaveSettings(values)
    } else if (finalStatus === 'error') {
      void message.error(
        '设备通信异常：真实驱动已注册但握手失败，请检查设备 IP / 端口 / 网线与供电'
      )
    } else {
      void message.info('连接请求已发送，设备状态尚未稳定，请观察设备状态指示灯')
    }
  } catch (err) {
    void message.error(`连接失败：${err instanceof Error ? err.message : String(err)}`)
  }
}

/** 切换到模拟驱动并根据最终设备状态反馈结果。 */
async function disconnectP1604Device(deviceId: string): Promise<void> {
  try {
    await connectionService.p1604Disconnect(deviceId)
    const finalStatus = await waitStatusStable(deviceId)
    if (finalStatus === 'online') {
      void message.success('已切换到模拟数据模式')
    } else {
      void message.info('已发送切换到模拟模式请求')
    }
  } catch (err) {
    void message.error(`切换失败：${err instanceof Error ? err.message : String(err)}`)
  }
}

/** 压力扫描阀连接配置主 Hook。 */
export function usePressureScannerConnection(): PressureScannerConnectionState {
  const settings = useSettingsStore()
  const [form] = Form.useForm<PressureScannerFormValues>()
  const [connecting, setConnecting] = useState(false)
  const [disconnecting, setDisconnecting] = useState(false)
  const discovery = usePressureScannerDiscovery(form)
  const deviceId = settings.p1604DeviceId || P1604_DEFAULT_DEVICE_ID
  const deviceRow = useDeviceStore((s) => s.list.find((d) => d.id === deviceId))
  const deviceStatus = deviceRow?.status
  const isMockDriver = deviceRow?.driver === 'mock'

  const handleSave = (values: PressureScannerFormValues): void => {
    // settingsStore.update 检测到 p1604* 字段会自动调用 settingsService.saveP1604Config
    settings.update(values)
    void message.success('连接设置已保存，重启应用后生效')
  }

  const handleConnect = async (): Promise<void> => {
    if (!ensureWailsReady()) return
    let values: PressureScannerFormValues
    try {
      values = await form.validateFields()
    } catch {
      return
    }
    setConnecting(true)
    try {
      await connectP1604Device(deviceId, values, (v) => settings.update(v))
    } finally {
      setConnecting(false)
    }
  }

  const handleDisconnect = async (): Promise<void> => {
    if (!ensureWailsReady()) return
    setDisconnecting(true)
    try {
      await disconnectP1604Device(deviceId)
    } finally {
      setDisconnecting(false)
    }
  }

  const { connButtonProps, statusTag } = useMemo(
    () => deriveConnectionUiState(deviceStatus, isMockDriver, connecting),
    [deviceStatus, isMockDriver, connecting]
  )

  return {
    ...discovery,
    settings,
    form,
    deviceId,
    deviceStatus,
    isMockDriver,
    connecting,
    disconnecting,
    connButtonProps,
    statusTag,
    handleSave,
    handleConnect,
    handleDisconnect
  }
}
