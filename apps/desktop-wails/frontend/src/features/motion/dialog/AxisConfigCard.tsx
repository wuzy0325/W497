// W497 运动控制器配置弹窗 - 单轴配置卡片
//
// 渲染一张轴配置卡片，采用紧凑型 4 列 × 3 行网格布局：
//   - 第 1 行：类型 / 动态字段（导程或传动比） / 方向反转 / 编码器方向反转
//   - 第 2 行：每转脉冲数 / 细分数 / 最大速度（旋转轴显示"最大转速"） / 位置来源
//   - 第 3 行：最小限位 / 最大限位 / 编码器刻度
//
// 字段命名与 motion-controller 参考项目对齐：
//   - 类型 / 导程 mm / 传动比 / 方向反转 / 细分数 / 位置来源（寄存器/编码器）
//   - 最大速度：旋转轴显示"最大转速"，直线轴显示"最大速度"
//   - 每转脉冲数：保留 W497 后端字段物理含义（脉冲/转，如 200），
//     不沿用参考项目的"步距角 °"标签，避免用户误填 1.8 导致脉冲当量计算错误。
//
// 视觉设计：
//   - 卡片头部使用轴主题色徽章 + 浅色背景，X/Y/Z/U 四色区分；
//   - 底部信息栏实时显示脉冲当量计算结果，辅助用户判断参数合理性。
//
// 文件内提供 NumberField / SelectField / SwitchField 三个字段包装组件，
// 统一处理 Col + Form.Item + 控件 的样板代码，保持卡片函数简洁。

import { Col, Form, Input, InputNumber, Row, Switch } from 'antd'
import type { FormInstance } from 'antd'
import type { AxisName } from '@/shared/types/motion'
import {
  AXIS_KIND_OPTIONS,
  AXIS_THEME_COLORS,
  POSITION_SOURCE_OPTIONS,
  getAxisSoftColor
} from './dialogConstants'
import { computePulsesPerUnit, getAxisInfoLabel } from '../motionUtils'
import type { FormValues } from './dialogUtils'

/** Form.Item name 路径类型（ ['axes', index, field] ）。 */
type FieldPath = (string | number)[]

/** 原生 select 样式（紧凑高度 + 小字号），与 antd InputNumber size="small" 视觉对齐。 */
const nativeSelectStyle: React.CSSProperties = {
  width: '100%',
  height: 24,
  padding: '0 6px',
  borderRadius: 4,
  border: '1px solid #d9d9d9',
  fontSize: 12,
  background: '#ffffff'
}

/** 紧凑型 Form.Item 样式：收紧默认外边距以适配密集网格布局。 */
const compactFormItemStyle: React.CSSProperties = { marginBottom: 8 }

/** 数值字段 Props。 */
interface NumberFieldProps {
  label: string
  name: FieldPath
  min?: number
  step?: number
  precision?: number
}

/** 数值字段：Col(span=6) + Form.Item + InputNumber(size=small)。 */
function NumberField(props: NumberFieldProps): JSX.Element {
  const { label, name, min, step, precision } = props
  return (
    <Col span={6}>
      <Form.Item label={label} name={name} style={compactFormItemStyle}>
        <InputNumber min={min} step={step} precision={precision} style={{ width: '100%' }} size="small" />
      </Form.Item>
    </Col>
  )
}

/** Select 字段 Props。 */
interface SelectFieldProps {
  label: string
  name: FieldPath
  options: { value: string; label: string }[]
}

/** Select 字段：Col(span=6) + Form.Item + 原生 select（紧凑高度）。 */
function SelectField(props: SelectFieldProps): JSX.Element {
  const { label, name, options } = props
  return (
    <Col span={6}>
      <Form.Item label={label} name={name} style={compactFormItemStyle}>
        <select style={nativeSelectStyle}>
          {options.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
      </Form.Item>
    </Col>
  )
}

/** Switch 字段 Props。 */
interface SwitchFieldProps {
  label: string
  name: FieldPath
}

/** Switch 字段：Col(span=6) + Form.Item + Switch(size=small)。 */
function SwitchField(props: SwitchFieldProps): JSX.Element {
  const { label, name } = props
  return (
    <Col span={6}>
      <Form.Item label={label} name={name} valuePropName="checked" style={compactFormItemStyle}>
        <Switch size="small" />
      </Form.Item>
    </Col>
  )
}

/** 单轴配置卡片 Props。 */
interface AxisConfigCardProps {
  /** 轴名称。 */
  axisName: AxisName
  /** 轴在 axes 数组中的索引（用于 Form.Item name 路径）。 */
  axisIndex: number
  form: FormInstance<FormValues>
}

/**
 * 单轴配置卡片。
 *
 * 通过 NumberField / SelectField / SwitchField 复用字段样板，仅保留
 * 条件渲染（直线轴 / 旋转轴）与自定义校验（最大限位）的独立逻辑。
 * 视觉风格参考 motion-controller 项目：主题色徽章 + 紧凑网格 + 信息栏。
 */
export function AxisConfigCard(props: AxisConfigCardProps): JSX.Element {
  const { axisName, axisIndex, form } = props
  // 监听轴类型变化以决定显示 lead（直线轴）还是 gearRatio（旋转轴）
  const kind = Form.useWatch(['axes', axisIndex, 'kind'], form)
  // 监听整个轴配置，用于实时计算脉冲当量展示在底部信息栏
  const axisConfig = Form.useWatch(['axes', axisIndex], form)
  const themeColor = AXIS_THEME_COLORS[axisName]
  const softColor = getAxisSoftColor(axisName)
  // 计算脉冲当量，参数不全时为 0
  const pulsesPerUnit = axisConfig ? computePulsesPerUnit(axisConfig) : 0
  const infoLabel = axisConfig ? getAxisInfoLabel(axisConfig) : '脉冲当量'

  /** 校验最大限位不小于最小限位。 */
  const validateMaxLimit = (_rule: unknown, value: number | undefined): Promise<void> => {
    const minLimit = form.getFieldValue(['axes', axisIndex, 'minLimit'])
    if (typeof value === 'number' && typeof minLimit === 'number' && value < minLimit) {
      return Promise.reject(new Error('最大限位不能小于最小限位'))
    }
    return Promise.resolve()
  }

  return (
    <div
      style={{
        display: 'flex',
        flexDirection: 'column',
        borderRadius: 6,
        border: `1px solid ${themeColor}33`,
        background: '#ffffff',
        overflow: 'hidden'
      }}
    >
      {/* 卡片头部：轴徽章 + 类型标签 + 启用开关 */}
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '6px 10px',
          background: softColor,
          borderBottom: `1px solid ${themeColor}33`
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <span
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              justifyContent: 'center',
              width: 22,
              height: 22,
              borderRadius: 4,
              background: themeColor,
              color: '#ffffff',
              fontSize: 12,
              fontWeight: 800
            }}
          >
            {axisName}
          </span>
          <span style={{ fontSize: 12, fontWeight: 600, color: '#595959' }}>
            {kind === 'ROTARY' ? '旋转轴' : '直线轴'}
          </span>
        </div>
        <Form.Item name={['axes', axisIndex, 'enabled']} valuePropName="checked" noStyle>
          <Switch size="small" checkedChildren="启用" unCheckedChildren="禁用" />
        </Form.Item>
      </div>

      {/* 隐藏的轴名字段：validateFields 只返回已注册 Form.Item 的字段，
          若不注册 name，保存后 axes[].name 会丢失（后端收到空轴名无法连接） */}
      <Form.Item name={['axes', axisIndex, 'name']} initialValue={axisName} hidden>
        <Input />
      </Form.Item>

      {/* 卡片主体：4 列网格字段区 */}
      <div style={{ padding: '10px 10px 0' }}>
        <Row gutter={8}>
          {/* 第 1 行：类型 / 动态字段（导程或传动比） / 方向反转 / 编码器方向反转 */}
          <SelectField label="类型" name={['axes', axisIndex, 'kind']} options={AXIS_KIND_OPTIONS} />
          {kind === 'LINEAR' ? (
            <NumberField label="导程 mm" name={['axes', axisIndex, 'lead']} min={0} step={0.1} precision={3} />
          ) : (
            <NumberField label="传动比" name={['axes', axisIndex, 'gearRatio']} min={0} step={0.1} precision={3} />
          )}
          <SwitchField label="方向反转" name={['axes', axisIndex, 'inverted']} />
          <SwitchField label="编码器方向反转" name={['axes', axisIndex, 'encoderInverted']} />

          {/* 第 2 行：每转脉冲数 / 细分数 / 最大速度（旋转轴显示"最大转速"） / 位置来源 */}
          <NumberField label="每转脉冲数" name={['axes', axisIndex, 'stepsPerRev']} min={1} precision={0} />
          <NumberField label="细分数" name={['axes', axisIndex, 'microSteps']} min={1} precision={0} />
          <NumberField
            label={kind === 'ROTARY' ? '最大转速' : '最大速度'}
            name={['axes', axisIndex, 'maxSpeed']}
            min={0}
            step={0.1}
            precision={3}
          />
          <SelectField
            label="位置来源"
            name={['axes', axisIndex, 'positionSource']}
            options={POSITION_SOURCE_OPTIONS}
          />

          {/* 第 3 行：最小限位 / 最大限位 / 编码器刻度 */}
          <NumberField label="最小限位" name={['axes', axisIndex, 'minLimit']} step={0.1} precision={3} />
          <Col span={6}>
            <Form.Item
              label="最大限位"
              name={['axes', axisIndex, 'maxLimit']}
              dependencies={[['axes', axisIndex, 'minLimit']]}
              rules={[{ validator: validateMaxLimit }]}
              style={compactFormItemStyle}
            >
              <InputNumber step={0.1} precision={3} style={{ width: '100%' }} size="small" />
            </Form.Item>
          </Col>
          <NumberField
            label="编码器刻度"
            name={['axes', axisIndex, 'encoderScale']}
            min={0}
            step={0.0001}
            precision={6}
          />
        </Row>
      </div>

      {/* 底部信息栏：脉冲当量实时计算结果 */}
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'flex-end',
          gap: 8,
          padding: '4px 10px',
          borderTop: '1px solid #f0f0f0',
          background: '#fafafa'
        }}
      >
        <span style={{ fontSize: 11, color: '#8c8c8c' }}>{infoLabel}</span>
        <span
          style={{
            fontSize: 12,
            fontWeight: 600,
            fontFamily: 'monospace',
            fontVariantNumeric: 'tabular-nums',
            color: themeColor
          }}
        >
          {pulsesPerUnit.toFixed(4)}
        </span>
      </div>
    </div>
  )
}
