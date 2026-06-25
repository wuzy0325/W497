// MetricCard 简单单测
import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MetricCard } from '@/shared/MetricCard'

describe('MetricCard', () => {
  it('value 为 undefined 时显示占位符 —', () => {
    render(<MetricCard label="速度" value={undefined} unit="m/s" />)
    expect(screen.getByText('—')).toBeInTheDocument()
    expect(screen.getByText('速度')).toBeInTheDocument()
  })

  it('value 为数字时格式化显示并附带单位', () => {
    render(<MetricCard label="速度" value={12.345} unit="m/s" />)
    // 12.34 或 12.35（toFixed(2)）
    expect(screen.getByText(/12\.34|12\.35/)).toBeInTheDocument()
    expect(screen.getByText('m/s')).toBeInTheDocument()
  })
})
