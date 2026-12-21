export default {
  balanceNotifyLogs: {
    title: '余额提醒记录',
    description: '查看余额不足提醒邮件的发送记录、触发来源与失败原因。列表不包含邮件正文，点击“查看”后可加载完整邮件内容。',
    empty: '暂无余额提醒记录',
    loadFailed: '加载余额提醒记录失败',
    detailLoadFailed: '加载邮件详情失败',
    retry: '重新加载',
    view: '查看',
    recordedAt: '记录于 {time}',
    filters: {
      q: '关键词',
      qPlaceholder: '用户名 / 账号邮箱 / 收件邮箱 / 主题',
      status: '发送状态',
      triggerSource: '触发方式'
    },
    status: {
      sent: '发送成功',
      failed: '发送失败'
    },
    triggerSource: {
      usage: '用量后实时',
      scheduled: '定时补偿'
    },
    thresholdType: {
      fixed: '固定金额',
      percentage: '百分比'
    },
    columns: {
      sentAt: '发送时间',
      user: '用户',
      recipientEmail: '收件邮箱',
      balance: '余额',
      threshold: '提醒阈值',
      triggerSource: '触发方式',
      status: '状态',
      error: '错误摘要',
      subject: '主题',
      actions: '操作'
    },
    detail: {
      title: '余额提醒邮件详情',
      loading: '正在加载邮件详情...',
      empty: '当前没有可查看的邮件详情',
      id: '记录 ID',
      createdAt: '记录时间',
      sentAt: '发送时间',
      notSent: '未发送',
      user: '用户信息',
      userId: '用户 ID',
      username: '用户名',
      accountEmail: '账号邮箱',
      recipientEmail: '收件邮箱',
      balance: '余额',
      threshold: '提醒阈值',
      thresholdType: '阈值类型',
      triggerSource: '触发方式',
      status: '发送状态',
      subject: '邮件主题',
      errorMessage: '错误信息',
      emailBody: 'HTML 邮件正文',
      bodyHint: '正文在沙箱 iframe 中隔离渲染',
      frameTitle: '余额提醒邮件正文',
      bodyEmpty: '这封邮件没有可展示的 HTML 正文'
    }
  }
}
