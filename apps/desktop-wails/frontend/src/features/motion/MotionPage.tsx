// W497 运动控制页（UI-Design §4.4，FR-MOT 系列）
//
// 提供多轴 jog / 绝对定位 / 软件急停。受 FR-MOT-02 约束：角度仅正向（≥ 0°）。
// 同时附带 PID 实时曲线面板，订阅 metricStore 中的 vCalc/vTarget/freq/error 字段，
// 维护本地环形缓冲并使用 recharts 渲染双 Y 轴折线图。
import { Button, Card, Col, InputNumber, Row, Space, Tag, Typography, message } from 'antd'
import { useEffect, useRef, useState } from 'react'
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis
} from 'recharts'
import { useMetricStore } from '@/stores/metricStore'
import { useDeviceStore } from '@/stores/deviceStore'
import { jog, moveTo, emergencyStop } from '@/services/testService'

interface AxisRow {
  id: string
  label: string
}

// 4 轴控制器（FR-MOT-01）。后端注册的 axisId 形如 motion-1.axis{N}
const axes: AxisRow[] = [
  { id: 'motion-1.axis0', label: '轴 0（主转盘）' },
  { id: 'motion-1.axis1', label: '轴 1' },
  { id: 'motion-1.axis2', label: '轴 2' },
  { id: 'motion-1.axis3', label: '轴 3' }
]

export function MotionPage(): JSX.Element {
  const snapshot = useMetricStore((s) => s.snapshot)
  const devices = useDeviceStore((s) => s.list)
  const motionDevice = devices.find((d) => d.type === 'motion' || d.id.startsWith('motion'))
  const [estopPending, setEstopPending] = useState(false)

  const handleEstop = async (): Promise<void> => {
    setEstopPending(true)
    try {
      await emergencyStop()
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '软件急停失败')
    } finally {
      setEstopPending(false)
    }
  }

  return (
    <Row gutter={[12, 12]}>
      <Col span={24}>
        <Space align="center">
          <Typography.Title level={4} style={{ margin: 0 }}>运动控制</Typography.Title>
          <Tag color={motionDevice?.status === 'online' ? 'success' : 'error'}>
            控制器 {motionDevice?.status ?? 'disconnected'}
          </Tag>
        </Space>
        <Typography.Paragraph type="secondary" style={{ marginTop: 8 }}>
          角度范围仅正向（FR-MOT-02）。点击下方按钮调用 DeviceService.Jog / MoveTo / EmergencyStop。
          当前主轴角度：<b>{formatNumber(snapshot.angle)}°</b>
        </Typography.Paragraph>
      </Col>

      <Col span={24}>
        <PidLiveChart />
      </Col>

      <Col span={24}>
        {axes.map((axis) => (
          <AxisCard key={axis.id} axis={axis} />
        ))}
      </Col>

      <Col span={24}>
        <Card title="软件急停" size="small">
          <Button
            danger
            type="primary"
            loading={estopPending}
            disabled={estopPending}
            onClick={() => void handleEstop()}
          >
            软件急停（与全局急停按钮等效）
          </Button>
        </Card>
      </Col>
    </Row>
  )
}

function AxisCard({ axis }: { axis: AxisRow }): JSX.Element {
  const [target, setTarget] = useState<number>(0)
  const [pending, setPending] = useState(false)

  const doJog = async (delta: number): Promise<void> => {
    setPending(true)
    try {
      await jog({ axisId: axis.id, deltaDeg: delta })
    } catch (err) {
      void message.error(err instanceof Error ? err.message : 'jog 调用失败')
    } finally {
      setPending(false)
    }
  }

  const doMoveTo = async (): Promise<void> => {
    if (target < 0) {
      void message.error('角度必须 ≥ 0°（FR-MOT-02）')
      return
    }
    setPending(true)
    try {
      await moveTo(axis.id, target)
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '绝对定位失败')
    } finally {
      setPending(false)
    }
  }

  return (
    <Card title={axis.label} size="small" style={{ marginBottom: 8 }}>
      <Space wrap>
        <Button size="small" disabled={pending} onClick={() => void doJog(-10)}>-10°</Button>
        <Button size="small" disabled={pending} onClick={() => void doJog(-1)}>-1°</Button>
        <Button size="small" disabled={pending} onClick={() => void doJog(1)}>+1°</Button>
        <Button size="small" disabled={pending} onClick={() => void doJog(10)}>+10°</Button>
        <span style={{ marginLeft: 16 }}>绝对定位：</span>
        <InputNumber
          min={0}
          precision={2}
          value={target}
          onChange={(v) => setTarget(typeof v === 'number' ? v : 0)}
          suffix="°"
          style={{ width: 120 }}
        />
        <Button size="small" type="primary" loading={pending} onClick={() => void doMoveTo()}>
          移动到
        </Button>
      </Space>
    </Card>
  )
}

function formatNumber(value?: number): string {
  return typeof value === 'number' ? value.toFixed(2) : '—'
}

// ===== PID 实时曲线 =====
//
// 设计要点：
//   - 数据来源：metricStore.snapshot 中的 vCalc / vTarget / freq / pidError
//   - 本地维护 ring buffer（默认 300 点，按 10Hz 推送约保留 30 秒）
//   - 双 Y 轴：左轴风速（m/s），右轴频率/误差
//   - useRef 缓冲 + setState 通知，避免每帧创建巨大数组导致重渲染抖动

interface PidPoint {
  t: number // 相对开始时间的秒数（图表 X 轴用，便于阅读）
  vCalc?: number
  vTarget?: number
  freq?: number
  err?: number
}

const PID_BUFFER_MAX = 300

function PidLiveChart(): JSX.Element {
  // 仅订阅相关字段，避免无关字段更新触发重渲
  const vCalc = useMetricStore((s) => s.snapshot.vCalc)
  const vTarget = useMetricStore((s) => s.snapshot.vTarget)
  const freq = useMetricStore((s) => s.snapshot.freq)
  const pidError = useMetricStore((s) => s.snapshot.pidError)
  const ts = useMetricStore((s) => s.snapshot.ts)

  // 本地缓冲，避免每次都重新分配大数组
  const startRef = useRef<number | null>(null)
  const bufferRef = useRef<PidPoint[]>([])
  const [points, setPoints] = useState<PidPoint[]>([])

  // 每次快照更新时间戳变化，就追加一个点
  useEffect(() => {
    if (ts === undefined) return
    if (startRef.current === null) {
      startRef.current = ts
    }
    const t = (ts - startRef.current) / 1000
    const next: PidPoint = {
      t: Number(t.toFixed(2)),
      vCalc,
      vTarget,
      freq,
      err: pidError
    }
    const buf = bufferRef.current
    buf.push(next)
    if (buf.length > PID_BUFFER_MAX) {
      buf.splice(0, buf.length - PID_BUFFER_MAX)
    }
    // 拷贝触发渲染
    setPoints([...buf])
  }, [ts, vCalc, vTarget, freq, pidError])

  const handleReset = (): void => {
    startRef.current = null
    bufferRef.current = []
    setPoints([])
  }

  return (
    <Card
      title="PID 实时曲线（FR-PID-06）"
      size="small"
      extra={
        <Space>
          <Tag color="processing">点数：{points.length}</Tag>
          <Button size="small" onClick={handleReset}>清空曲线</Button>
        </Space>
      }
    >
      <div style={{ width: '100%', height: 320 }}>
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={points} margin={{ top: 8, right: 24, bottom: 8, left: 0 }}>
            <CartesianGrid strokeDasharray="3 3" />
            <XAxis
              dataKey="t"
              type="number"
              domain={['dataMin', 'dataMax']}
              tickFormatter={(v: number) => `${v.toFixed(0)}s`}
              minTickGap={20}
            />
            <YAxis yAxisId="v" label={{ value: '风速 m/s', angle: -90, position: 'insideLeft' }} />
            <YAxis
              yAxisId="f"
              orientation="right"
              label={{ value: '频率 Hz / 误差', angle: 90, position: 'insideRight' }}
            />
            <Tooltip
              formatter={(value, name) => [
                typeof value === 'number' ? value.toFixed(3) : String(value),
                name as string
              ]}
              labelFormatter={(label) =>
                typeof label === 'number' ? `t = ${label}s` : ''
              }
            />
            <Legend />
            <Line
              yAxisId="v"
              type="monotone"
              dataKey="vTarget"
              name="目标 vTarget"
              stroke="#1677ff"
              strokeDasharray="4 2"
              dot={false}
              isAnimationActive={false}
            />
            <Line
              yAxisId="v"
              type="monotone"
              dataKey="vCalc"
              name="实测 vCalc"
              stroke="#52c41a"
              dot={false}
              isAnimationActive={false}
            />
            <Line
              yAxisId="f"
              type="monotone"
              dataKey="freq"
              name="变频器频率"
              stroke="#fa8c16"
              dot={false}
              isAnimationActive={false}
            />
            <Line
              yAxisId="f"
              type="monotone"
              dataKey="err"
              name="PID 误差"
              stroke="#cf1322"
              dot={false}
              isAnimationActive={false}
            />
          </LineChart>
        </ResponsiveContainer>
      </div>
    </Card>
  )
}
