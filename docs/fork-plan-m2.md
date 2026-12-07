# M2 本地即用 Implementation Plan

> **For agentic workers:** Steps use checkbox (`- [ ]`) syntax for tracking. 按顺序执行，每个 Task 完成后打勾。

**Goal:** 本地浏览器打开 `127.0.0.1:8377` 零仪式直接使用——配对在后台静默完成（E2EE 保留），首屏关键界面中文化，桌面宽度下布局可读。

**Architecture:** 复用现有配对机械（`saveInvitation` → WS 自动兑换 credential），服务端只新增一个 loopback-only 的邀请签发接口；前端注入点是独立的 `silent-pairing.ts` 模块，对上游 `store.ts` 的改动压到最小。本地化用 M1 的 i18n 框架，zh-CN 默认、en 保留原文。

**Spec:** `docs/fork-design.md` 的 M2 行：「首页 agents 总览本地化 + 桌面布局适配 + 静默配对（本地）；验收：本地打开直接用，无任何仪式」

## Global Constraints

- 上游 AGENTS.md 规则继续适用：commit 用 `type(scope): summary`；不手改 `web/`；未经允许不 commit（用户已授权本里程碑整体提交节奏除外）
- 新代码集中：`internal/adminapi/`（Go）、`frontend/src/lib/silent-pairing.ts`、`frontend/src/lib/i18n/`（字典扩充）
- 对上游文件的改动必须 additive/最小化，每个改动点注释原因
- 中文文案先行进 zh-CN 字典；en 字典保留上游原文（`t()` 替换处英文用户体验逐字节不变）
- gzip 预算沿用上游提额惯例：实测增量 + 32B drift，注释记录原因

## Review Focus（安全红线）

1. **CF 头伪造/缺失**：pairing-offer 必须走 `RequireDirectLocal`——它是能签发 controller 凭证的接口，泄露=远程攻击者拿到完整控制权
2. **CSRF**：任何网站都能在用户浏览器里向 `127.0.0.1:8377` 发 simple-request POST（无预检）。pairing-offer 是写操作，必须防御：
   - 要求自定义头 `X-Herdr-Admin: 1`（跨源 simple request 无法携带，预检又不会被我们应答）
   - 校验 `Sec-Fetch-Site` 不为 `cross-site`（双保险，现代浏览器全支持）
3. **DNS rebinding**：`/api/admin/*` 全部校验 Host 头必须是 `127.0.0.1` / `localhost` / `[::1]`（含端口），否则 403——否则攻击者可借 rebinding 绕过同源策略读响应。隧道流量 Host 是用户域名，但本就因 CF 头被排除，无影响
4. **邀请是一次性、短寿命**：复用 `invitationLifetime`，不发明新语义；签发量不做限流（loopback 威胁模型内）但不得写日志泄露 secret
5. **本地化不得改变英文用户任何行为**：`t()` 的 en 字典值必须与替换前的硬编码字符串逐字节一致

---

### Task 1: 服务端 pairing-offer 接口（TDD）

**Files:**
- Modify: `internal/adminapi/local.go`（Host 校验 + Sec-Fetch-Site/自定义头校验加入中间件）
- Modify: `internal/adminapi/local_test.go`
- Modify: `internal/app/admin.go`（handlePairingOffer）
- Modify: `internal/app/admin_test.go`
- Modify: `internal/app/server.go`（挂载一条）

**Interfaces:**
- `POST /api/admin/pairing-offer` → 200 `{invitation_id, version, secret, expires_at, label}` ｜ 403/405
- 签发：`deviceAuth.CreateInvitation(name, RoleController, locale)`，name 固定 `本机浏览器`，locale 从 `Accept-Language` 取（zh 优先）
- 中间件增强：`RequireDirectLocal` 增加 Host 白名单 + 对**非 GET** 请求要求 `X-Herdr-Admin: 1` 且 `Sec-Fetch-Site` != `cross-site`

- [ ] **Step 1: 先写失败测试**

`local_test.go` 新增：
- `TestRequireDirectLocalRejectsForeignHost`：Host 为 `evil.com`/`attacker.example` → 403（即使 127.0.0.1 直连）
- `TestRequireDirectLocalAllowsLocalHosts`：`127.0.0.1:8377`、`localhost:8377`、`[::1]:8377` → 放行
- `TestRequireDirectLocalPostRequiresAdminHeader`：POST 无 `X-Herdr-Admin` → 403；带 `X-Herdr-Admin: 1` 且 Sec-Fetch-Site 非 cross-site → 放行；`Sec-Fetch-Site: cross-site` 即使带自定义头也 → 403
- GET 不要求自定义头（读操作靠 SOP 保护）

`admin_test.go` 新增：
- `TestPairingOfferReturnsUsableInvitation`：调用 handler，响应含全部必需字段，secret 非空，expires_at 在未来
- `TestPairingOfferMethodNotAllowed`：GET 请求该路径 → 405

Run: `cd /Users/user/github/herdr-remote && GOTOOLCHAIN=auto go test ./internal/adminapi/ ./internal/app/ -run "TestRequireDirectLocal|TestPairingOffer" 2>&1 | tail -3`
Expected: FAIL（接口还不存在）

- [ ] **Step 2: 实现中间件增强 + handler**

- `local.go`：`RequireDirectLocal` 内增加 `hostIsLocal(r.Host)` 校验；非 GET 方法再校验两个头
- `admin.go`：`handlePairingOffer`——仅 POST；调 CreateInvitation；JSON 响应；`Cache-Control: no-store`；**日志不得打印 secret**
- `server.go`：`mux.Handle("POST /api/admin/pairing-offer", adminapi.RequireDirectLocal(http.HandlerFunc(s.handlePairingOffer)))`

- [ ] **Step 3: 测试转绿 + gofmt + vet**

Run: `GOTOOLCHAIN=auto go test ./internal/adminapi/ ./internal/app/ 2>&1 | tail -3 && gofmt -l internal/adminapi/ internal/app/`
Expected: PASS + gofmt 无输出

- [ ] **Step 4: 端到端 curl 验证**

起测试实例（8399 端口、独立 XDG_CONFIG_HOME）：
```bash
curl -s -X POST -H "X-Herdr-Admin: 1" http://127.0.0.1:8399/api/admin/pairing-offer   # 期望 200 + JSON
curl -s -X POST http://127.0.0.1:8399/api/admin/pairing-offer                          # 期望 403（缺自定义头）
curl -s -X POST -H "X-Herdr-Admin: 1" -H "CF-Connecting-IP: 1.2.3.4" http://127.0.0.1:8399/api/admin/pairing-offer  # 期望 403
```

---

### Task 2: 前端静默配对（TDD）

**Files:**
- Create: `frontend/src/lib/silent-pairing.ts`
- Create: `frontend/tests/unit/silent-pairing.test.ts`
- Modify: `frontend/src/lib/store.ts`（initialize 末尾追加一次调用，additive ≤10 行）

**Interfaces:**
```ts
// silent-pairing.ts
export function shouldAttemptSilentPairing(
  relays: RelayConfig[],
  locationValue: Pick<Location, 'hash'>,
): boolean   // 无任何已配置 relay 且 URL 无 setup/invite 参数时 true

export async function fetchPairingOffer(
  fetchImpl: typeof fetch,
): Promise<PairingOffer | null>   // POST /api/admin/pairing-offer 带 X-Herdr-Admin 头；非 200/异常 → null（静默放弃，绝不影响正常流程）

export function relayConfigFromOffer(offer, locationValue): Omit<RelayConfig,'id'>
export function invitationFromOffer(offer): Omit<RelayInvitation,'kind'>
```

- [ ] **Step 1: 失败测试先行**

vitest 用例：
- 无 relay 无 hash → shouldAttempt true；有 relay → false；hash 带 setup → false
- fetchPairingOffer：mock 200 → 解析正确；403 → null；网络异常 → null； malformed JSON → null
- relayConfigFromOffer：url 从 location host 推导（http→ws, https→wss），label 用返回值

Run: `cd frontend && ~/.bun/bin/bun x vitest run tests/unit/silent-pairing.test.ts 2>&1 | tail -3`
Expected: FAIL

- [ ] **Step 2: 实现 silent-pairing.ts + store 注入**

store.ts 的 `initialize()` 末尾（`if (connect) this.connectAll();` 之后）追加：

```ts
// Fork: local browsers pair silently — mint a one-use invitation from the
// loopback-only endpoint and let the normal enrollment machinery redeem it.
if (shouldAttemptSilentPairing(relays, location)) void this.attemptSilentPairing();
```

`attemptSilentPairing` 私有方法：fetchPairingOffer → 成功则构造 relay config 写入 relayConfigs+saveRelayConfigs → `deviceCredentials.saveInvitation` → `connectAll()`。任何一步失败静默放弃（用户回到手动扫码流程，行为与上游一致）。

- [ ] **Step 3: 单测转绿 + lint + svelte-check**

Run: `cd frontend && ~/.bun/bin/bun x vitest run tests/unit/silent-pairing.test.ts 2>&1 | tail -2 && ~/.bun/bin/bun run lint 2>&1 | tail -2`

- [ ] **Step 4: 端到端浏览器验证（核心验收）**

`make web-release` 后用 ego-browser：
1. 新开 browser 上下文（localStorage 干净）访问 `http://127.0.0.1:8399/`
2. 期望：**不出现扫码/配对引导**，直接进入 agents 界面
3. localStorage 里应有配对凭证（evaluate 检查 herdr 相关 key）
4. 服务端 device-auth 目录出现 credential 记录
5. 截图存档

---

### Task 3: 首屏本地化（bounded scope）

**Files:**
- Modify: `frontend/src/lib/i18n/zh-CN.ts`、`en.ts`（扩充词条）
- Modify: `frontend/src/components/AgentList.svelte`（仅首屏字符串）
- Modify: `frontend/src/lib/agents.ts`（状态词：Needs input/Working/New result/Idle 等）
- Create/Modify: `frontend/tests/unit/i18n-coverage.test.ts`（zh-CN/en 字典 key 集一致性）

**Scope 硬边界**（防蔓延）：只翻**首屏 5 分钟可见**的字符串——
- AgentList：区块标题（Workspaces/Servers 等）、空状态、状态词、待处理提示
- agents.ts 的状态词函数返回
- 配对引导页标题类（scan/add 入口）
- **不做**：Settings 全页、Terminal 内UI、对话框二级页面、toast 细节——留给 M6

**做法**：硬编码英文 → `$i18n('key')`；en 字典值=原字符串逐字节；zh-CN 字典=中文翻译。注意：这批改动碰上游文件，是已知的合并成本点，接受（集中在文案行）。

- [ ] **Step 1: i18n-coverage 测试先行**——两个字典 key 集合必须完全一致（防漏翻）

- [ ] **Step 2: 逐组件替换 + 词条入库**，每组件改完跑 `vitest run` 相关既有测试（组件测试若断言英文原文需同步调整——改测试为断言 key 或按 locale 注入）

- [ ] **Step 3: 全量 frontend-check** + 实测尺寸，按需提额（注释记录：M2 本地化词条增量）

- [ ] **Step 4: 浏览器截图**——首屏中文渲染；英文 locale（localStorage `herdr.locale=en`）逐字节回归

---

### Task 4: 桌面布局基础适配（CSS-only，bounded）

**Files:**
- Modify: `frontend/src/components/AgentList.svelte` 或 `app.css`（视现有结构定，一处）

**Scope 硬边界**：仅首屏 agents 列表——
- ≥900px 宽度：列表容器 max-width 放宽、卡片网格 2 列
- ≥1400px：3 列
- 不动 Terminal/Conversation/Settings 布局（留给 M6/专门里程碑）

- [ ] **Step 1: 定位现有宽度约束**（app.css 的 --terminal-content-width / 布局变量），additive 加 media query

- [ ] **Step 2: 截图验证三档宽度**（390px 手机 / 1280px 桌面 / 1600px 宽屏），手机档逐像素不劣化

---

### Task 5: 收尾

- [ ] **Step 1:** `make web-release` 全绿（lint/check/vitest/build/size）
- [ ] **Step 2:** `GOTOOLCHAIN=auto go vet ./...` + 改动包测试全过
- [ ] **Step 3:** CHANGELOG.md Unreleased 追加（用户视角：打开即用无配对仪式、首屏中文、桌面宽屏适配）
- [ ] **Step 4:** 完整浏览器回归：/admin 骨架页未劣化 + 移动端首页 + 桌面端首页
- [ ] **Step 5:** 提交（feat 拆分：pairing-offer 后端 / 静默配对前端 / 首屏本地化 / 桌面适配）+ 推送 origin dev
