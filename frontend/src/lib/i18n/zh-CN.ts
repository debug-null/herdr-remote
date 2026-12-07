import type { Dictionary } from './index';

const zhCN: Dictionary = {
  'admin.title': '管理后台',
  'admin.status': '状态',
  'admin.version_line': '版本 {version}',
  'admin.loading': '加载中…',
  'admin.load_failed': '状态加载失败',
  'admin.retry': '重试',
  'admin.status.version': '版本',
  'admin.status.revision': '修订',
  'admin.status.instance': '实例',
  'admin.status.backend': '后端',
  'admin.status.readiness': '就绪状态',
  'admin.status.devices_paired': '已配对设备',
  'admin.status.transport_hint': '传输模式',
  'admin.readiness.ready': '就绪',
  'admin.readiness.starting': '启动中',
  'admin.readiness.degraded': '异常',
  'admin.transport.local': '仅本地',
  'admin.m1_notice': '这是 M1 骨架页面，更多管理功能即将到来。',

  // Agent 状态标签
  'agents.status.needs_input': '需要输入',
  'agents.status.needs_inspection': '需要检查',
  'agents.status.working': '工作中',
  'agents.status.new_result': '新结果',
  'agents.status.idle': '空闲',
  'agents.status.status_unknown': '状态未知',
  'agents.status.done': '已完成',

  // 连接状态
  'conn.connecting': '连接中',
  'conn.disconnected': '已断开',
  'conn.connected': '已连接',
  'conn.inventory_loading': '已连接；agent 清单加载中',
  'conn.inventory_unavailable': '已连接；agent 清单不可用',

  // 主页
  'home.agents_aria': 'Agents',
  'home.show_servers': '显示服务器',
  'home.hidden_attention': '{count} 个隐藏的服务器需要关注',
  'home.inventory_unavailable': '{label} 已连接，但它的 Herdr agent 清单不可用。',
  'home.inventory_refresh_hint': '请检查那台电脑上的 Herdr，然后刷新。',
  'home.inventory_stale': '此前上报的 agent 显示为过期状态。',
  'home.all_hidden': '所有服务器都被隐藏。',
  'home.tagline': '在手机上监控和审批你的 agents。',
  'home.setup_step1': '在每台电脑上运行 relay。',
  'home.setup_step2a': '为每台电脑配置独立的 ',
  'home.setup_step2b': ' 地址。',
  'home.setup_step3': '使用每台电脑的配对码，或在设置中添加 relay。',
  'home.loading_agents': '正在加载 agents…',
  'home.no_chat_agents': '没有运行中的聊天 agent。',
  'home.deferred_step1': '将 Herdr 添加到主屏幕，然后从那里打开以完成配对。',
  'home.deferred_step2': '此标签页保留配对链接未使用，以便安装后的应用兑换它。',
  'home.waiting_relays': '正在等待 relays…',
  'home.workspaces_aria': '工作区',
  'shell.nav.home': '首页',
  'shell.nav.settings': '设置',
  'shell.relays': '中继 {connected}/{total} 已连接',
};

export default zhCN;
