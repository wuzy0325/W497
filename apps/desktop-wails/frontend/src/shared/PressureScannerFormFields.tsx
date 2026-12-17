// 压力扫描阀（DAQ-P-1604）连接配置表单字段（共享组件）
//
// 同时用于：
//   - 系统设置页「压力扫描阀（DAQ-P-1604）配置」卡片（deviceIdEditable=true）
//   - 压力扫描阀页连接设置折叠区（deviceIdEditable=false，仅展示当前设备 ID）
//
// 字段与 settingsStore.p1604* 字段严格对齐，校验规则/提示文案集中维护。
import { Form, Input, InputNumber, Select, Switch } from 'antd'
import {
  P1604_DEFAULT_DEVICE_ID,
  P1604_DEFAULT_HOST,
  P1604_PORT_MAX,
  P1604_PORT_MIN,
  P1604_SAMPLE_PERIOD_MAX_MS,
  P1604_SAMPLE_PERIOD_MIN_MS,
  P1604_UNITS
} from './types/p1604'

interface PressureScannerFormFieldsProps {
  /** 设备 ID 是否允许编辑（系统设置页可编辑，扫描阀页仅展示）。 */
  deviceIdEditable?: boolean
  /** 不可编辑时展示的设备 ID。 */
  deviceId?: string
}

export function PressureScannerFormFields({
  deviceIdEditable = false,
  deviceId
}: PressureScannerFormFieldsProps): JSX.Element {
  return (
    <div className="pressure-scanner-form-grid">
      {deviceIdEditable ? (
        <Form.Item
          label="设备 ID"
          name="p1604DeviceId"
          rules={[{ required: true, message: '请输入设备 ID' }]}
          tooltip="与后端注册的设备 ID 一致，/pressure-scanner 页面通过该 ID 查询"
        >
          <Input placeholder={P1604_DEFAULT_DEVICE_ID} />
        </Form.Item>
      ) : (
        <Form.Item
          label="设备 ID"
          tooltip="与后端注册的设备 ID 一致；修改需到系统设置页保存后重启生效"
        >
          <Input placeholder={P1604_DEFAULT_DEVICE_ID} value={deviceId} disabled />
        </Form.Item>
      )}
      <Form.Item
        label="设备 IP"
        name="p1604Host"
        rules={[{ required: true, message: '请输入设备 IP' }]}
        tooltip={`DAQ-P-1604 出厂默认 IP 为 ${P1604_DEFAULT_HOST}`}
      >
        <Input placeholder={P1604_DEFAULT_HOST} />
      </Form.Item>
      <Form.Item
        label="TCP 端口"
        name="p1604Port"
        rules={[
          { required: true, message: '请输入 TCP 端口' },
          {
            type: 'number',
            min: P1604_PORT_MIN,
            max: P1604_PORT_MAX,
            message: `端口范围 ${P1604_PORT_MIN}..${P1604_PORT_MAX}`
          }
        ]}
      >
        <InputNumber
          min={P1604_PORT_MIN}
          max={P1604_PORT_MAX}
          precision={0}
          style={{ width: '100%' }}
        />
      </Form.Item>
      <Form.Item
        label="采样周期（ms）"
        name="p1604SamplePeriodMs"
        rules={[
          { required: true, message: '请输入采样周期' },
          {
            type: 'number',
            min: P1604_SAMPLE_PERIOD_MIN_MS,
            max: P1604_SAMPLE_PERIOD_MAX_MS,
            message: `采样周期范围 ${P1604_SAMPLE_PERIOD_MIN_MS}..${P1604_SAMPLE_PERIOD_MAX_MS} ms`
          }
        ]}
        tooltip="设备数据流推送周期（c 00 命令 per 参数），默认 100ms（10Hz），范围 10..1000 ms"
      >
        <InputNumber
          min={P1604_SAMPLE_PERIOD_MIN_MS}
          max={P1604_SAMPLE_PERIOD_MAX_MS}
          step={10}
          precision={0}
          style={{ width: '100%' }}
        />
      </Form.Item>
      <Form.Item
        label="压力单位"
        name="p1604Unit"
        rules={[{ required: true, message: '请选择压力单位' }]}
        tooltip="连接后设备返回硬件当前 EU 系数，以硬件实际单位为准；可连接后在操作卡片中切换"
      >
        <Select
          options={P1604_UNITS.map((u) => ({ value: u, label: u }))}
          popupMatchSelectWidth={false}
        />
      </Form.Item>
      <Form.Item
        label="启动自动连接"
        name="p1604AutoConnect"
        valuePropName="checked"
        tooltip="开启后应用启动时会按上述 IP/端口注册真实 p1604 驱动；关闭则注册 mock 驱动（无硬件联调）"
      >
        <Switch />
      </Form.Item>
    </div>
  )
}
