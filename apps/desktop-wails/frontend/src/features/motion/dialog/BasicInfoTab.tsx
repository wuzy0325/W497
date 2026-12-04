// W497 运动控制器配置弹窗 - 基本信息区
//
// 渲染基本信息表单字段：名称 / 地址 / 端口 / 自动连接。
// 采用 4 列网格紧凑布局，与轴配置卡片视觉密度对齐。
//
// 设计要点：
//   - W497 项目运动控制仅使用 B140 一种型号，型号选择 UI 已移除，
//     type 字段通过隐藏 Form.Item 固定为 'B140-MC'，保证表单提交包含正确值；
//   - 地址字段始终必填且可编辑；
//   - 端口范围 1-65535，默认 23（B140 控制器 ASCII 协议默认端口）；
//   - 使用 size="small" 控件 + 收紧 Form.Item 外边距，适配密集网格。

import { Col, Form, Input, InputNumber, Row, Switch } from 'antd'

/** 紧凑型 Form.Item 样式：收紧默认外边距以适配密集网格布局。 */
const compactFormItemStyle: React.CSSProperties = { marginBottom: 8 }

/**
 * 基本信息 Tab Props。
 *
 * 不再需要 form / onTypeChange：型号选择 UI 已移除，type 字段由隐藏 Form.Item
 * 通过 initialValue 固定为 'B140-MC'，无需父组件联动。
 */
export interface BasicInfoTabProps {}

/** 基本信息 Tab：名称 / 地址 / 端口 / 自动连接。 */
export function BasicInfoTab(_props: BasicInfoTabProps): JSX.Element {
  return (
    <Row gutter={12}>
      {/*
        隐藏的 type 字段：W497 项目仅使用 B140 一种型号，前端不再暴露型号选择 UI。
        通过 initialValue 固定值保证表单提交时 type 字段始终为 'B140-MC'，
        与后端 MotionControllerProfile.Type 字段对齐。
      */}
      <Form.Item name="type" initialValue="B140-MC" hidden>
        <Input />
      </Form.Item>
      <Col span={6}>
        <Form.Item
          label="名称"
          name="name"
          rules={[{ required: true, message: '请输入控制器名称' }]}
          style={compactFormItemStyle}
        >
          <Input placeholder="例如：主转盘控制器" maxLength={64} size="small" />
        </Form.Item>
      </Col>
      <Col span={6}>
        <Form.Item
          label="地址（IP / 主机名）"
          name="address"
          rules={[{ required: true, message: '请输入控制器地址' }]}
          style={compactFormItemStyle}
        >
          <Input placeholder="例如：192.168.1.100" size="small" />
        </Form.Item>
      </Col>
      <Col span={6}>
        <Form.Item
          label="端口"
          name="port"
          rules={[
            { required: true, message: '请输入端口' },
            { type: 'number', min: 1, max: 65535, message: '端口范围 1-65535' }
          ]}
          style={compactFormItemStyle}
        >
          <InputNumber min={1} max={65535} precision={0} style={{ width: '100%' }} size="small" />
        </Form.Item>
      </Col>
      <Col span={6}>
        <Form.Item label="自动连接" name="autoConnect" valuePropName="checked" style={compactFormItemStyle}>
          <Switch size="small" />
        </Form.Item>
      </Col>
    </Row>
  )
}
