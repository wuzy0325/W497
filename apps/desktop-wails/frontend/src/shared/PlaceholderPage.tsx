// W497 占位页通用模板
import { Card, Typography } from 'antd'

interface Props {
  title: string
  description?: string
}

export function PlaceholderPage({ title, description }: Props) {
  return (
    <Card title={title}>
      <Typography.Paragraph type="secondary">
        {description ?? '本页面将在下一计划补全。'}
      </Typography.Paragraph>
    </Card>
  )
}
