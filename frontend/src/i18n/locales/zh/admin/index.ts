import overview from './overview'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import audit from './audit'
import promptAudit from './promptAudit'
import promptTemplates from './promptTemplates'
import plugins from './plugins'
import codex from './codex'
import pricingSync from './pricingSync'
import balanceNotifyLogs from './balanceNotifyLogs'

export default {
  ...overview,
  ...channels,
  ...accounts,
  ...resources,
  ...ops,
  ...settings,
  ...audit,
  ...promptAudit,
  ...promptTemplates,
  ...plugins,
  ...codex,
  ...pricingSync,
  ...balanceNotifyLogs,
}
