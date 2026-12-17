// W497 压力扫描阀连接设置折叠区（布局组件）
//
// 字段与 settingsStore.p1604* 字段严格对齐，提供两种生效方式：
//   1. "保存连接设置"：写入 localStorage + 同步 %APPDATA%/W497/p1604-settings.json，
//      供后端 App.Startup 下次启动读取（需重启应用生效）；
//   2. "立即连接 / 切到模拟"：调用后端 ConnectionService.P1604Connect / P1604Disconnect，
//      运行时 Close + Register 切换真实/mock 驱动（无需重启即时生效）。
//
// 额外提供"扫描发现设备"：UDP 广播 psi9000 发现局域网内 DAQ-P-1604，
// 选中后自动填入设备 IP 与 TCP 端口。
//
// 交互逻辑封装在 usePressureScannerConnection Hook 中，本组件仅负责渲染布局。
import { SearchOutlined } from '@ant-design/icons'
import { Button, Collapse, Form, Select, Space, Tag, Tooltip } from 'antd'
import type { PressureScannerFormValues } from '@/shared/types/p1604'
import { PressureScannerFormFields } from '@/shared/PressureScannerFormFields'
import { usePressureScannerConnection } from './usePressureScannerConnection'

export function PressureScannerConfigCard(): JSX.Element {
  const {
    settings,
    form,
    deviceId,
    deviceStatus,
    connecting,
    disconnecting,
    scanning,
    scanResults,
    selectedScanId,
    connButtonProps,
    statusTag,
    handleSave,
    handleDiscover,
    handlePickScanResult,
    handleConnect,
    handleDisconnect
  } = usePressureScannerConnection()

  return (
    <Collapse
      defaultActiveKey={[]}
      items={[
        {
          key: 'conn',
          label: (
            <Space size={12} align="center">
              <span>连接设置（设备 IP / TCP 端口 / 采样周期 / 压力单位 / 自动连接）</span>
              <Tag color={statusTag.color} style={{ margin: 0 }}>
                {statusTag.text}
              </Tag>
            </Space>
          ),
          children: (
            <Form<PressureScannerFormValues>
              form={form}
              layout="vertical"
              initialValues={{
                p1604Host: settings.p1604Host,
                p1604Port: settings.p1604Port,
                p1604SamplePeriodMs: settings.p1604SamplePeriodMs,
                p1604Unit: settings.p1604Unit,
                p1604AutoConnect: settings.p1604AutoConnect
              }}
              onFinish={handleSave}
            >
              <PressureScannerFormFields deviceId={deviceId} />

              <Form.Item label="局域网发现（UDP 广播 psi9000）">
                <Space wrap>
                  <Button
                    icon={<SearchOutlined />}
                    loading={scanning}
                    onClick={() => void handleDiscover()}
                  >
                    扫描发现设备
                  </Button>
                  {scanResults.length > 0 && (
                    <Select
                      style={{ minWidth: 300 }}
                      placeholder="选择扫描到的设备填入 IP / 端口"
                      value={selectedScanId}
                      onChange={handlePickScanResult}
                      options={scanResults.map((r) => ({
                        value: r.id,
                        label: `${r.address}:${r.port}${r.serialNumber ? ` · SN ${r.serialNumber}` : ''}`
                      }))}
                    />
                  )}
                  {scanning && (
                    <span style={{ color: 'var(--fg-tertiary)', fontSize: 12 }}>
                      正在等待设备响应（最长约 3 秒）…
                    </span>
                  )}
                </Space>
              </Form.Item>

              <Space>
                <Button type="primary" htmlType="submit">
                  保存连接设置
                </Button>
                <Tooltip title="使用当前表单中的 IP/端口/采样周期立即连接真实设备；连接后等待 1.5s 根据设备实际状态反馈结果">
                  <Button
                    type="primary"
                    ghost={connButtonProps.ghost}
                    danger={connButtonProps.danger}
                    loading={
                      connecting ||
                      deviceStatus === 'connecting' ||
                      deviceStatus === 'reconnecting'
                    }
                    disabled={connButtonProps.disabled}
                    onClick={handleConnect}
                  >
                    {connButtonProps.text}
                  </Button>
                </Tooltip>
                <Tooltip title="切换到模拟数据模式（不真正断开设备槽位，页面仍有 18 通道模拟数据）">
                  <Button
                    danger
                    ghost
                    loading={disconnecting}
                    disabled={connecting || disconnecting}
                    onClick={handleDisconnect}
                  >
                    切到模拟
                  </Button>
                </Tooltip>
                <Button onClick={() => form.resetFields()}>重置</Button>
              </Space>
            </Form>
          )
        }
      ]}
    />
  )
}
