// W497 系统设置页 - 压力扫描阀（DAQ-P-1604）配置分类卡片
//
// 复用共享组件 PressureScannerFormFields，字段与扫描阀页连接设置保持一致。
import { Card, Typography } from 'antd'
import { PressureScannerFormFields } from '@/shared/PressureScannerFormFields'

export function P1604SettingsCard(): JSX.Element {
  return (
    <Card
      title="压力扫描阀（DAQ-P-1604）配置"
      size="small"
      extra={
        <Typography.Text type="secondary" style={{ fontSize: 11 }}>
          修改后需重启应用生效
        </Typography.Text>
      }
    >
      <PressureScannerFormFields deviceIdEditable />
    </Card>
  )
}
