// W497 运动控制器配置弹窗 - 轴配置区
//
// 渲染 X / Y / Z / U 四张轴配置卡片，采用 2×2 网格布局展示。
// 每张卡片由 AxisConfigCard 实现，本组件仅负责遍历 AXIS_NAMES 与栅格布局。

import { Col, Row } from 'antd'
import type { FormInstance } from 'antd'
import { AXIS_NAMES } from '@/shared/types/motion'
import { AxisConfigCard } from './AxisConfigCard'
import type { FormValues } from './dialogUtils'

/** 轴配置 Tab Props。 */
interface AxesConfigTabProps {
  form: FormInstance<FormValues>
}

/** 轴配置 Tab：X / Y / Z / U 四张配置卡片，2×2 网格布局。 */
export function AxesConfigTab(props: AxesConfigTabProps): JSX.Element {
  const { form } = props
  return (
    <Row gutter={[12, 12]}>
      {AXIS_NAMES.map((axisName, index) => (
        <Col key={axisName} span={12}>
          <AxisConfigCard axisName={axisName} axisIndex={index} form={form} />
        </Col>
      ))}
    </Row>
  )
}
