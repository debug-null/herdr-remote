# M1 骨架 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** fork herdr-mobile-relay 并跑通基线，加出 `/admin` 中文骨架页（localhost 免配对直访）+ `/api/admin/status` 接口，为后续所有里程碑打底。

**Architecture:** 新代码全部集中在新增文件/目录（`internal/adminapi/`、`frontend/src/admin/`、`frontend/src/i18n/`），不改动存量逻辑，降低追上游成本。admin UI 复用现有 Svelte 应用的路由（同一 bundle），不建第二个前端工程。

**Tech Stack:** Go 1.27.3、Svelte + Bun 1.4.4 + Vite、上游 Makefile 构建体系。

**Spec:** `/Users/user/github/herdr-remote/DESIGN.md`（本计划实现其 M1 里程碑）

## Global Constraints

- 上游 AGENTS.md 规则全部适用：从 `dev` 分支切工作分支；`make check` 必须过；**绝不手改 `web/`**（由 `make web-release` 生成）；commit message 用 `type(scope): summary` 格式；未经允许不 commit
- 不引入新依赖，除非有充分理由；前端 i18n 用轻量自实现（不引 svelte-i18n 库）
- `frontend/dist` 与 `web/` 必须保持一致（web-release 负责）
- 所有面向用户的新增文案：中文（zh-CN）为默认，en 为 fallback
- 170 KiB gzip 体积预算：M1 增量必须控制在 +5 KiB 以内

## Review Focus

1. **cloudflared 转发的远程流量也来自 127.0.0.1** —— localhost 免配对绝不能只看源 IP，必须排除带 `CF-Connecting-IP` / `Cf-Connecting-Ip` / `Cf-Ray` 头的请求，否则远程未认证用户白捡管理员权限
2. **`/api/admin/` 绝不能泄露 relay token** —— status 接口返回前必须显式剔除敏感字段（token、密钥、设备凭证）
3. **admin 路由不能破坏现有手机端路由** —— `/`、`/app` 等存量路径行为逐字节不变
4. **上游合并兼容性** —— 不修改 `internal/web/handler.go` 的存量函数签名，只做 additive 挂载
5. **无 cloudflared 环境下构建/测试** —— 所有测试不得依赖外网或 CF 凭证

---

### Task 1: Fork 与基线构建验证

**Files:**
- Create: `~/github/herdr-remote/`（fork checkout，本身即仓库）

**Interfaces:**
- Produces: 可构建的工作区；`git remote -v` 含 upstream 与 origin

- [ ] **Step 1: 全量克隆上游（非 shallow），检出 dev 分支**

```bash
git clone https://github.com/0cv/herdr-mobile-relay.git ~/github/herdr-remote
cd ~/github/herdr-remote && git checkout dev && git log --oneline -3
```

预期：dev 分支存在且与 main 有共同历史；工作区非 shallow（`git rev-parse --is-shallow-repository` 输出 false）

- [ ] **Step 2: 验证基线构建**

Run: `cd ~/github/herdr-remote && make go-check 2>&1 | tail -5`
Expected: PASS（若 Go 版本不符，先 `go version` 确认 1.27.x；不符则记录差异并继续，不阻塞）

Run: `cd ~/github/herdr-remote && make frontend-check 2>&1 | tail -5`
Expected: PASS（需要 Bun 1.4.4；`which bun || echo missing`，missing 则 `brew install oven-sh/bun/bun` 或按官方文档装）

- [ ] **Step 3: 验证基线运行**

```bash
cd ~/github/herdr-remote && go build -o /tmp/hr-test ./cmd/herdr-mobile-relay && echo build-ok
```

Run: `ls -la /tmp/hr-test`
Expected: 二进制存在

- [ ] **Step 4: 保留 DESIGN.md 入仓库 docs**

把 `/Users/user/github/herdr-remote/DESIGN.md` 复制为 `~/github/herdr-remote/docs/fork-design.md`（避开与上游 docs/ 冲突的命名），本计划文件复制为 `~/github/herdr-remote/docs/fork-plan-m1.md`。

---

### Task 2: i18n 轻量框架（前端）

**Files:**
- Create: `frontend/src/i18n/index.ts`
- Create: `frontend/src/i18n/zh-CN.ts`
- Create: `frontend/src/i18n/en.ts`
- Test: `frontend/src/i18n/i18n.test.ts`

**Interfaces:**
- Produces:
  - `t(key: string): string` — 按当前 locale 查文案，缺失时回落 en，再缺失返回 key 本身
  - `locale(): "zh-CN" | "en"` — 由 `navigator.language` 决定（`zh*` → zh-CN，其余 en），模块级单例
  - 文案表类型 `type Messages = Record<string, string>`

- [ ] **Step 1: 写失败测试**

```typescript
// frontend/src/i18n/i18n.test.ts
import { describe, it, expect } from "bun:test";
import { t, locale } from "./index";

describe("i18n", () => {
  it("falls back to key when missing everywhere", () => {
    expect(t("nonexistent.key.xyz")).toBe("nonexistent.key.xyz");
  });
  it("returns zh-CN string for known key when locale is zh-CN", () => {
    if (locale() === "zh-CN") {
      expect(t("admin.status")).toBe("状态");
    }
  });
});
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd ~/github/herdr-remote/frontend && bun test src/i18n/i18n.test.ts 2>&1 | tail -3`
Expected: FAIL（模块不存在）

- [ ] **Step 3: 实现三个文件**

`zh-CN.ts` 与 `en.ts` 各 export default 一个 `Messages`，M1 只需要这几个 key（后续里程碑往里加）：

```
admin.status / admin.version / admin.backend / admin.devices / admin.transport / admin.local
```

中文值：状态/版本/后端/设备/传输/本地访问；英文：Status/Version/Backend/Devices/Transport/Local access。

`index.ts`：locale 检测 + t() 查表 + 回落链（zh-CN → en → key）。

- [ ] **Step 4: 跑测试确认通过 + 全量前端检查**

Run: `cd ~/github/herdr-remote/frontend && bun test src/i18n/ 2>&1 | tail -3`
Expected: PASS

Run: `cd ~/github/herdr-remote/frontend && bun run lint 2>&1 | tail -3`
Expected: 无新增告警

---

### Task 3: `/api/admin/status` 后端接口

**Files:**
- Create: `internal/adminapi/status.go`
- Create: `internal/adminapi/status_test.go`
- Modify: 挂载点（先读 `internal/web/handler.go` 与 `cmd/herdr-mobile-relay/main.go` 的 serve 链路，找到 mux/router 注册位置，做 additive 挂载）

**Interfaces:**
- Consumes: 现有的 readiness/health 数据源（复用 healthz 已用的内部状态访问器，**不复制逻辑**；若健康信息是包内私有，则在 adminapi 中调用同一来源函数）
- Produces:
  - `func StatusHandler(deps Deps) http.Handler` — GET 返回 JSON：`{version, revision, readiness, backend, devices_paired, transport_hint, instance}`
  - `func IsDirectLocal(r *http.Request) bool` — 源 IP 是 loopback **且**无任何 CF 头（`Cf-Connecting-Ip`、`Cf-Ray`、`Cf-Visitor`、`Cf-Worker`）时 true
  - 中间件 `RequireDirectLocal(next http.Handler) http.Handler` — 非直连返回 403 JSON `{"error":"local_only"}`

关键安全规则：
- 响应 JSON **显式字段白名单**，不从 healthz 原样转发（healthz 本身无 token 但防患于未然）
- `devices_paired` 只给数量，不给设备名/凭证

- [ ] **Step 1: 写失败测试**

```go
// internal/adminapi/status_test.go
func TestRequireDirectLocalRejectsCloudflareForwarded(t *testing.T) {
    req := httptest.NewRequest("GET", "/api/admin/status", nil)
    req.RemoteAddr = "127.0.0.1:12345"
    req.Header.Set("Cf-Connecting-Ip", "1.2.3.4")
    rec := httptest.NewRecorder()
    RequireDirectLocal(ok200()).ServeHTTP(rec, req)
    if rec.Code != 403 { t.Fatalf("want 403, got %d", rec.Code) }
}

func TestRequireDirectLocalAllowsPlainLoopback(t *testing.T) { /* 无 CF 头 → 200 */ }
func TestRequireDirectLocalRejectsNonLoopback(t *testing.T) { /* 192.168.x → 403 */ }
func TestStatusWhitelistsFields(t *testing.T) { /* 响应不含 token/secret 字样的 key */ }
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd ~/github/herdr-remote && go test ./internal/adminapi/ 2>&1 | tail -3`
Expected: FAIL（包不存在）

- [ ] **Step 3: 实现 adminapi**

实现上述接口；transport_hint 先给 `local`（M3/M5 再丰富）；backend 读 env `HERDR_RELAY_BACKEND`。

- [ ] **Step 4: 挂载并验证**

找到 serve 链路的 mux 注册处，additive 挂载：

```
/api/admin/status → RequireDirectLocal(StatusHandler(...))
```

Run: `cd ~/github/herdr-remote && go test ./internal/adminapi/ -v 2>&1 | tail -8`
Expected: 全部 PASS

Run: `cd ~/github/herdr-remote && go vet ./internal/adminapi/ && gofmt -l internal/adminapi/`
Expected: 无输出

---

### Task 4: `/admin` 骨架页（前端 + 路由）

**Files:**
- Create: `frontend/src/admin/AdminApp.svelte`（骨架页：标题 + 从 `/api/admin/status` 拉数据渲染五六个字段）
- Modify: 前端路由入口（先读 `frontend/src/main.ts` / App 根组件，找现有路由方式——可能是自实现 hash 路由；按其模式加 `/admin` 分支）
- Test: `frontend/src/admin/admin.test.ts`（若项目无组件测试基建，则改为逻辑测试 + 手动浏览器验证）

**Interfaces:**
- Consumes: Task 2 的 `t()`；Task 3 的 `/api/admin/status` JSON
- Produces: 浏览器访问 `http://127.0.0.1:8377/admin`（或 hash 形式 `#/admin`，以现有路由风格为准）可见中文骨架页

- [ ] **Step 1: 摸清现有路由并记录**

Run: `cd ~/github/herdr-remote && head -50 frontend/src/main.ts && ls frontend/src/`
把路由机制写进 commit message 或任务备注，后续 milestone 依赖此结论。

- [ ] **Step 2: AdminApp.svelte 骨架**

纯中文 UI：`Mobile Relay 管理` 标题 + 状态卡片（版本/后端/就绪/设备数/传输/本地访问），`onMount` fetch `/api/admin/status`，失败显示"relay 未运行或无法连接"。样式沿用现有 app 的 CSS 变量/设计令牌，**不引 UI 库**。

- [ ] **Step 3: 构建验证**

Run: `cd ~/github/herdr-remote && make frontend-check 2>&1 | tail -5`
Expected: PASS；关注 size budget 输出，增量 ≤ +5 KiB gzip

- [ ] **Step 4: web-release 生成 + 端到端手测**

Run: `cd ~/github/herdr-remote && make web-release 2>&1 | tail -3`
Expected: `web/` 更新且与 `frontend/dist` 一致

手测（用本机 relay 或以 dev 二进制启动）：
```
open http://127.0.0.1:8377/admin  → 中文骨架页 + 状态数据
curl -s http://127.0.0.1:8377/api/admin/status | python3 -m json.tool → 白名单字段
curl -s -H "Cf-Connecting-Ip: 1.2.3.4" http://127.0.0.1:8377/api/admin/status → 403
```

---

### Task 5: 收尾整合

**Files:**
- Modify: `CHANGELOG.md`（`## [Unreleased]` → `### Added`，按上游风格写用户视角条目）

- [ ] **Step 1: 全量检查**

Run: `cd ~/github/herdr-remote && make check 2>&1 | tail -5`
Expected: PASS

- [ ] **Step 2: 用 ego-browser 或浏览器手测截图**

按用户全局规则：UI 改动必须附真实浏览器截图（中文页面渲染图）。

- [ ] **Step 3: 汇报**

汇总：改了哪些文件、新增多少行、make check 结果、截图。是否 commit 由用户决定（规则：不自动提交）。

---

## M1 完成定义

- [ ] `make check` 全绿
- [ ] 浏览器打开 `127.0.0.1:8377/admin` 看到中文骨架页 + 实时状态
- [ ] CF 头伪造测试返回 403
- [ ] `web/` 与 `frontend/dist` 一致且为 `make web-release` 产物
- [ ] 上游 `dev` 分支可干净 rebase/merge（新代码无存量文件冲突）
