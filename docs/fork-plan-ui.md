# UI 迁移计划：shadcn-svelte 渐进重写

> 上下文保险文档。用户已拍板：shadcn-svelte 渐进迁移；暗色为主+亮色可选；靛紫强调（类T3）；桌面优先+移动适配保留；M3 并行。

## 核心架构决策

1. **作用域隔离**：shadcn token 全部定义在 `.ui-next` 作用域（而非 :root），避免与上游同名变量（--card/--border/--muted…）冲突。新组件必须位于 `.ui-next` 容器内。迁移完成后作用域上提到根。
2. **不引入 preflight**：上游 app.css 自带 normalization，Tailwind preflight 会造成双重重置。box-sizing 上游已全局 border-box（已验证 app.css `html` 规则）。shadcn 的 `@layer base` 全局选择器也跳过，组件自带完整工具类。
3. **构建改名器**：vite.config.ts 的 compactReleaseStyleNames 会把 --background→--bg 等重写——全局一致替换则无害，但必须在首次构建后验证 shadcn token 引用完整性（特别是 --color-* 间接引用）。
4. **依赖 pinned**：tailwindcss/@tailwindcss/vite/tw-animate-css/bits-ui/clsx/tailwind-merge/tailwind-variants，全部精确版本、发布>7天。

## 里程碑

- **U1（本会话）**：Tailwind v4 接入 + token 层 + cn() 工具 + Button/Card/Badge 原语 + 构建验证
- **U2**：桌面外壳（侧边栏+顶栏）+ 首屏 agents 列表重写——门面立起来，截图评审
- **U3**：设置/设备管理迁移（含邀请流程中文化）
- **U4**：对话/终端换皮（保留逻辑）；亮色主题开关进设置
- **U5**：移动端适配走查；M3 向导用新体系实现

## 遗留挂载点
- i18n：新组件一律 $i18n()，key 进 zh-CN/en 双字典
- 单测：UI 重写会破坏 DOM 断言，同步更新；tests/setup.ts 已 pin 'en'
- 预算：check-size.mjs 限额随迁移按需提额+注释（上游惯例）
