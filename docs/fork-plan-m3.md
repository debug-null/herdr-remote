# M3+M4 实施计划：远程连接体验（T3-simple）

> 本文档是会话上下文保险：任何新会话读完它即可无缝继续。M2 已完成（静默配对/中文/多列，全量测试绿，未提交）。

## 已探明的上游架构事实（勿重复调研）

1. **邀请链路已完整存在于上游**：Settings → DeviceSettings.svelte → "Invite Device" → `store.createDeviceInvitation()` → 生成一次性邀请链接 + QR（qr.ts 渲染 svg）。手机扫码打开链接 → `quickSetupInvitation()`（config.ts:248）解析 hash 参数 → 兑换凭证。**链路本身零缺陷**。
2. **唯一断点：邀请链接携带的 relay 地址 = 本浏览器自己的 relay.url**。本地静默配对注册的是 `ws://127.0.0.1:PORT`，链接 base 也是 `location.href`（回环）——手机扫了也连不上。`canInviteFrom`（config.ts:243）只看 url 非空，不拦回环。
3. **pairing-offer 必须拒绝隧道流量**（CF 头 403）——否则互联网上任何人可自取邀请。邀请铸造只能本地，兑换走隧道，这是正确设计。
4. store.createDeviceInvitation 在 store.ts:1658；链接构造在末尾（`link = new URL(location.href)` + hash params）；rendezvous 分支仅用于 gateway 模式。
5. 用户生产服务：launchd `com.herdr-mobile-relay-hc.service`，隧道 `herdr.weilai.info`（cloudflared, protocol http2——本网络卡 QUIC），**当前跑的是上游旧二进制**，演示前需部署 fork 构建。

## M3 范围（两步走）

### Step A（小，先做）：公网地址感知 + 邀请修复
- Go：`HERDR_PUBLIC_URL` env → config.PublicURL；`/api/admin/status` 白名单加 `public_url` 字段
- 前端：
  - silent-pairing.ts 已 fetch status——把 `public_url` 缓存（localStorage `herdr.public_url`）
  - `createDeviceInvitation`：relay.url 为回环且已知 public_url 时——链接 base 用 `https://<host>`，`relay=` 参数用 `wss://<host>`
  - DeviceSettings 邀请区提示文案中文化（M2 范围外漏网的 Settings 区）
- 验证：ego-browser 全新 profile 打开邀请链接 → 自动兑换 → 连接成功（模拟手机）

### Step B（大，M3 主体）：隧道向导
五步向导（粘 token→选域名→子域名→生成→完成）+ setupapi Go 包（cf API client）+ launchd 服务安装编排 + 完成后回写 HERDR_PUBLIC_URL。参照 DESIGN.md M3 节。预估为 M2 两倍工作量，独立会话执行。

## 演示checklist（Step A 完成后即可走）
1. 重建二进制 → 替换 launchd 服务binary → 重启服务
2. 本地 127.0.0.1:8377 打开 → 自动配对（已验证）
3. Settings→设备→Invite Device → QR 的链接 decode 检查 relay=wss://herdr.weilai.info
4. ego-browser 开链接 → 兑换成功 → agents 出现
5. 用户手机实测扫码

## 会话末状态快照（重要）

**已完成未提交**：M2 全部 + Step A 大部分。public_url 链路已验证：
- Go: config.PublicURL(HERDR_PUBLIC_URL) + status 白名单 ✅ curl 实测
- 前端: lib/public-url.ts(7/7测试) + store.ts createDeviceInvitation 回环改写 ✅
- 实测证据: UI 走通 Invite Device 生成的链接 relay=wss://herdr.weilai.info ✅
- **刚修的 bug**: link.host setter 保留旧端口导致 `:8399` 泄漏进链接 base——已加 `link.port=''` 修复，**但未重建未复测**！

**下一步必须按序做**：
1. `cd frontend && bun run build && node scripts/release.mjs`（会跑 size check）
2. 快速浏览器复测邀请链接无 `:8399`（token 模式实例命令在 shell history：`HERDR_RELAY_TOKEN=0123456789abcdef0123456789abcdef HERDR_PUBLIC_URL=https://herdr.weilai.info`）
3. 全量 vitest + lint + svelte-check
4. 部署生产：备份并替换 launchd 服务二进制 + plist 加 HERDR_PUBLIC_URL=https://herdr.weilai.info + 重启（注意：生产是 token 模式，token 在 plist/配置里，别弄丢）
5. 完整走一遍：手机/新浏览器打开邀请链接 → 兑换 → 连接（redemption 针对铸造它的同一 relay，跨实例无效！）
6. 用户授权后提交（用户规则：没明说"提交"不许 commit）

## 2026-12-07 完整走一遍——已全部验证通过 ✅

1. fork 二进制已部署生产：`~/.local/share/herdr-mobile-relay/releases/fork-m2-5d857c2-darwin-arm64/`（binary+web+manifest 自包含），`current` symlink 已翻转。回滚 = symlink 翻回 0.28.0 目录
2. relay.env 已加 `HERDR_PUBLIC_URL='https://herdr.weilai.info'`
3. devices_paired=1 升级后保留（设备存储兼容）✅
4. 端到端：本地 8377 静默配对 ✅ → Invite Device 链接正确 ✅ → 模拟手机经真实隧道兑换连接成功、agents 可见 ✅（截图 /tmp/phone-final.png）
5. **坑重现**：stable-setup 向导重跑会覆盖 cloudflared/config.yml 丢掉 `protocol: http2`——已再次修复。M3 向导实现时必须把 protocol 检测/写入做进产品逻辑（本网络 QUIC 不通）
6. 仍未提交，等用户明确指示

---

## 会话状态快照（2025-12-07 中午）

### 已完成并验证
- M1/M2 全部 + UI 重构两轮 + 公网邀请全链路（生产在跑 fork，隧道已通手机实测）
- 已提交 5 个 commit 到本地 dev（未 push）：docs/tokenless-fix/admin-pairing/home-i18n/ui-shell
- UI v2「任务控制中心」视觉：发光药丸状态、悬浮瓦片、下沉托盘、靛蓝辉光背景（用户说"先这样吧"，不再纠结）
- 中文化进行中：SettingsView/DeviceSettings/LaunchView/QuestionForm/PromptComposer 共 33 处（i18n key 路线，测试钉 en locale）

### 中文化剩余（下个会话继续）
- 长尾还有几百条：Settings 页标题/搜索框/描述行、Invite Device/Rename/Revoke 按钮、Reconnect All/Scan QR Code、对话流、终端、More 菜单等
- 方法已验证：python 批量脚本扫描 `>[^<]{3,55}<` 提取 → 字典增补 → 模板替换 → svelte-check 0 错误 → vitest 验证
- 关键约束：必须走 i18n key（不能直接替换中文），因为 2323 个测试钉在 en locale 断言原文

### M3 未动
- 隧道向导本体（五步 UI + Cloudflare API 编排）一行未写
- 生产注意：stable-setup 重跑会冲掉 cloudflared 的 `protocol: http2` 修复（QUIC 在此网络不通），向导必须把协议检测做进产品逻辑
