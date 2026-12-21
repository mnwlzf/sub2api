export default {
  balanceNotifyLogs: {
    title: 'Balance Notify Logs',
    description: 'Review delivery attempts, trigger sources, and failure reasons for low balance reminder emails. Email bodies are not included in the list and are loaded only when you view a record.',
    empty: 'No balance reminder logs yet',
    loadFailed: 'Failed to load balance reminder logs',
    detailLoadFailed: 'Failed to load email details',
    retry: 'Reload',
    view: 'View',
    recordedAt: 'Recorded at {time}',
    filters: {
      q: 'Keyword',
      qPlaceholder: 'Username / account email / recipient / subject',
      status: 'Delivery Status',
      triggerSource: 'Trigger'
    },
    status: {
      sent: 'Sent',
      failed: 'Failed'
    },
    triggerSource: {
      usage: 'Real-time after usage',
      scheduled: 'Scheduled reconciliation'
    },
    thresholdType: {
      fixed: 'Fixed amount',
      percentage: 'Percentage'
    },
    columns: {
      sentAt: 'Sent At',
      user: 'User',
      recipientEmail: 'Recipient',
      balance: 'Balance',
      threshold: 'Alert Threshold',
      triggerSource: 'Trigger',
      status: 'Status',
      error: 'Error Summary',
      subject: 'Subject',
      actions: 'Actions'
    },
    detail: {
      title: 'Balance Reminder Email Detail',
      loading: 'Loading email details...',
      empty: 'No email details available',
      id: 'Record ID',
      createdAt: 'Recorded At',
      sentAt: 'Sent At',
      notSent: 'Not sent',
      user: 'User Information',
      userId: 'User ID',
      username: 'Username',
      accountEmail: 'Account Email',
      recipientEmail: 'Recipient Email',
      balance: 'Balance',
      threshold: 'Alert Threshold',
      thresholdType: 'Threshold Type',
      triggerSource: 'Trigger',
      status: 'Delivery Status',
      subject: 'Subject',
      errorMessage: 'Error Message',
      emailBody: 'HTML Email Body',
      bodyHint: 'Rendered in an isolated sandboxed iframe',
      frameTitle: 'Balance reminder email body',
      bodyEmpty: 'This email has no HTML body to display'
    }
  }
}
