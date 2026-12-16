# SPEC.md — OpenWith

**项目名称：** OpenWith  
**项目类型：** macOS 默认打开方式管理器（CLI 优先，TUI 为辅）  
**文档版本：** 2.0.0（基于 macOS 26/27 实测重写，见附录 A）  
**开发语言：** Go（核心逻辑）+ Swift/AppKit（写入 helper）  
**目标平台：** macOS 12+（实测于 macOS 27.2.1 / arm64）  
**项目状态：** 待 Phase 0 验证

---

## 0. 版本 2.0 的变更摘要（为什么推翻 1.0）

1.0 版的旗舰功能是「声明式配置 + 热加载 + 自动同步」。**在当前 macOS 上该功能不成立**：任何把默认打开方式改到非系统默认 app 的操作都会弹出系统确认框，必须由用户点击，未点击则 7～11 秒后返回 `userCanceledErr`。因此：

| 1.0 的设计 | 2.0 的处理 |
|---|---|
| `duti` 作为 MVP 适配器 | **删除**。`duti` 在新系统上 `rc=0` 但静默无效，是不可用路径 |
| 旧 C API（`LSSetDefaultRoleHandlerForContentType`） | **删除**。同样 `noErr` 且静默无效，行为不可预测 |
| `fsnotify` 热加载 → 自动 apply | **删除**。写入在首次授权后确实静默（见 §2），但「无人值守自动改系统关联」风险不可接受；改为用户显式执行 `apply` |
| `conflict_policy`（`config_wins`/`manual`） | **删除**。冲突策略由系统弹窗承载，程序无权选择 |
| 补偿式回滚 | **降级** 为「快照 + 逐条重写（每条同样需要确认）+ 无法自动恢复时提示手动处理」 |
| 无法枚举，只能管配置里声明的类型 | **改为全量枚举**（803 个 UTI 有默认处理程序，57ms 查完），这是 TUI/审计存在的前提 |
| `ListCandidates` MVP 不做 | **改为必做**。原生 API 直接可用，`.md` 有 15 个候选 |
| `Handler.Role` | **保留只读展示，禁止写入**。唯一可用的写入 API 没有 role 语义 |
| TUI 是主入口 | **CLI 是主入口**（只读能力优先），TUI 作为浏览/交互层 |

**新的价值定位：** macOS 没有 `xdg-mime`，也没有任何 CLI 能回答「这台机器上 803 条关联分别归谁、哪些指向已卸载的 app、导出成 YAML 做迁移」。**只读侧是主要价值，写入侧是「Finder 的键盘替代」，一次一条。**

---

## 1. 项目目标

### 1.1 目标

- 列出、搜索、导出 macOS 上**全部**已知文件类型 / UTI / URL Scheme 的默认处理应用。
- 给出单个目标的默认应用、候选应用、以及「无处理程序」的明确状态。
- 以声明式 YAML 表达期望状态，并提供 `diff`（只读）与 `apply`（逐条写入、逐条确认）。
- 写入经由系统唯一支持的 API，并把系统确认框的结果（允许 / 拒绝 / 超时）作为一等领域状态。
- 提供审计能力：多 app 覆盖统计、指向已卸载 app 的绑定、失效绑定。
- 业务逻辑与 macOS 系统调用完全解耦，可在非 macOS 环境做单元测试。

### 1.2 非目标

- Desktop GUI、Web UI、菜单栏常驻 app。
- 后台守护进程、配置热加载、自动同步。
- 绕过系统确认、免弹窗批量修改、`sudo` 路径。
- 直接改写 LaunchServices 内部数据库或 `LSHandlers` 偏好文件。
- 修改 `Role`（`viewer`/`editor`/`shell`）：读取展示可以，写入不支持。
- 安装/下载目标应用，跨平台支持。
- 复刻 Finder 的 `Get Info → Change All` 行为（那是逐文件级绑定，语义不同）。

---

## 2. 实测事实（架构的前提，务必遵守）

以下是本机（macOS 27.2.1, build 26B131, arm64）的实测结论，复现脚本见附录 A。

| 能力 | 结论 |
|---|---|
| 读取单目标默认应用 | ✅ `LSCopyDefaultRoleHandlerForContentType` / `LSCopyDefaultHandlerForURLScheme` 可靠 |
| 读取候选应用 | ✅ `LSCopyAllRoleHandlersForContentType`，`.md` 返回 15 个 |
| 全量枚举 | ✅ `_UTCopyDeclaredTypeIdentifiers`（私有符号，需 `dlopen`）：2746 个 UTI，803 个有默认 handler，57ms 全查 |
| 写入（旧 C API） | ❌ 返回 `noErr` 但**静默无效**，偶发延迟生效 → **不可信，禁止使用** |
| 写入（`duti -s`） | ❌ 返回 `0` 但静默无效（4/4 未生效）→ **禁止使用** |
| 写入（`NSWorkspace.setDefaultApplication(at:toOpen:)`, macOS 12+） | ✅ 唯一有效路径 |
| 写入时的系统行为（**由 helper.app 发起**） | ✅ 确认框正常显示并**等待用户点击**；实测 `.txt: Sublime → TextEdit` **17.6s 后点击** → 生效并读回验证通过 |
| 写入时的系统行为（**裸 CLI 直接调 API**） | ❌ 弹窗无法被正常响应，6708～10955ms 后返回 `userCanceledErr(-128)`（外层 `NSCocoaErrorDomain 256`） |
| 弹窗文案 | `Do you want all documents with the extension "log" to open with "Code", or to keep using "TextEdit"?` `[Use "Code"]` `[Keep "TextEdit"]` |
| 「改成当前已有的 app」 | no-op，无弹窗，~100ms 返回成功。**这种结果不构成写入验证** |
| 目标为 TextEdit（系统默认文本 app） | 早期从裸 CLI 调用时静默成功过；helper 路径下同样会弹窗。**不要假设任何目标免弹窗** |
| URL Scheme 写入 | 同样的确认机制；用空字符串可清除绑定 |
| `role` 维度 | 可读（role mask），**不可写** |

**推论（必须写进代码）：**

1. 写入是 **有 GUI 依赖的异步操作**，必须由 `.app` bundle 发起（纯 CLI 进程下弹窗出现但无法被正常响应）。**Phase 0 已验证 helper 方案成立**。
   - **授权按请求方 app 记忆**：`com.openwith.helper` 被用户允许过一次之后，后续写入静默通过（实测连续 6 次、耗时 1.1～2.4s，重建 helper 二进制后仍静默）。因此 `apply` 可以批量执行，不会弹出 N 个框。
2. 写入失败是**常态**，不是异常分支：`Denied` 与 `Failed` 必须是不同的领域状态。
3. 批量写入 = N 次确认。产品文案必须提前告知，不得静默循环。
4. 弹窗不会自动消失，会一直等到用户点击；超时完全由客户端控制（本项目取 60s）。所以 CLI 的等待时间必须明确、可 Ctrl-C。
5. 校验写入结果时，必须先排除「目标值本来就等于当前值」的假成功。

---

## 3. 技术选型

| 模块 | 技术 | 说明 |
|---|---|---|
| 核心逻辑 / CLI / TUI | Go 1.26+ | 分层可测、单文件分发、Bubble Tea 生态 |
| TUI | Bubble Tea + Bubbles + Lip Gloss | 仅用于浏览与单条交互 |
| CLI 框架 | Cobra | 子命令 + 退出码 |
| 配置 | YAML（`go.yaml.in/yaml/v3`） | 读写同构，`export` 出的文件即 `apply` 的输入 |
| 日志 | `log/slog` | 结构化，TUI 期间只写文件 |
| 系统读取 | Go + cgo（CoreServices）**或** helper 的只读 RPC | 二选一，见 §5.2 |
| 系统写入 | **helper.app（Swift + AppKit）** | 唯一写入通道，负责弹窗与结果回传 |
| 测试 | Go `testing` + Go 侧 Fake | 业务逻辑不依赖 macOS |

**明确的取舍：**

- 不引入 `duti` 依赖（已实测不可用）。
- 不用纯 Go 静态二进制宣传自己：写入必须带一个 `.app`，分发是两个产物（主二进制 + 内嵌 helper）。
- 不使用私有 API 做写入；私有 API 仅在**枚举**这一处使用，且有降级路径（§7.3）。

---

## 4. 架构

```text
┌──────────────────────────────────────────────┐
│  cmd/openwith  (CLI: ls/which/audit/export/   │
│                 diff/set/apply/backup/doctor) │
├──────────────────────────────────────────────┤
│  internal/app       用例编排、退出码、确认    │
├──────────────────────────────────────────────┤
│  internal/domain    Handler / Plan / Result   │
│  internal/engine    Plan → Apply → Verify     │
│  internal/config    YAML 解析、校验、atomic 写│
│  internal/report    表格 / JSON / YAML 输出   │
├──────────────────────────────────────────────┤
│  internal/platform  HandlerManager 实现       │
│    ├─ lsread.go     cgo 只读（或 RPC 只读）   │
│    ├─ helper.go     写入：spawn helper.app    │
│    └─ fake.go       测试用（!darwin 也能跑）  │
└───────────────┬──────────────────────────────┘
                │ stdin/stdout JSON lines（见 §5.3）
┌───────────────▼──────────────────────────────┐
│  helper/OpenWithHelper.app  (Swift + AppKit)  │
│    read  : LSCopy*                            │
│    write : NSWorkspace.setDefaultApplication  │
│            → 系统确认框 → 允许/拒绝/超时       │
└───────────────┬──────────────────────────────┘
                │
        macOS LaunchServices
```

### 4.1 架构约束

1. TUI / CLI 不得直接调用 AppKit，也不得拼接 shell 命令。
2. 写入只能经由 helper，且必须逐条回传结果（含 `Denied`）。
3. 只读路径与写入路径必须独立降级：helper 不可用时**只读功能仍须完整可用**。
4. 所有领域逻辑必须能在无 macOS 环境下用 Fake 覆盖。
5. 未验证的写入不得标记为成功（`apply` 后必须 `Verify`）。

---

## 5. 平台能力接口

### 5.1 接口定义

```go
type HandlerManager interface {
    // Capabilities 报告本机可用的能力，供 CLI 与 TUI 做降级。
    Capabilities(ctx context.Context) (Capabilities, error)

    // ListBindings 枚举全部已知绑定（source 标注数据来源）。
    ListBindings(ctx context.Context) ([]Binding, error)

    // Get 返回单个目标的默认处理程序。
    // 必须区分：未设置 / 查询失败 / 不支持该类型。
    Get(ctx context.Context, t Target) (Handler, error)

    // Candidates 返回可以打开该目标的全部应用。
    Candidates(ctx context.Context, t Target) ([]App, error)

    // Set 发起一次写入，可能触发系统确认框。
    // 返回 nil error 只代表系统返回成功，仍需 Verify。
    Set(ctx context.Context, t Target, app App) error
}

type Capabilities struct {
    OSVersion      string
    EnumerateMode  EnumerateMode // uti-private | lsregister-dump | config-only
    WriteSupported bool          // helper 可用且有 GUI 会话
    RoleWritable   bool          // 恒为 false（保留字段以便将来探测）
}
```

### 5.2 只读实现

优先 **cgo 直调 CoreServices**（无 subprocess、57ms 全量、最简单）。若 cgo 在目标构建链上带来麻烦，退化为「helper 的 `read` 命令 + JSON lines」，**行为必须等价**，由同一层接口封装，切换不影响上层。

### 5.3 写入通道（helper 协议）

helper 是一个最小 `.app`（`LSUIElement=true`，无窗口，仅 `NSApplication` 跑 loop），通过 **stdin/stdout 的 JSON lines** 一次一条处理请求：

```json
{"id":1,"op":"set","kind":"uti","value":"public.json","app":"com.apple.dt.Xcode"}
→ {"id":1,"ok":true}
→ {"id":1,"ok":false,"code":-128,"reason":"userCanceled"}
```

- Go 侧为每条请求设置 **60s 超时**（实测自动消失 7～11s，留足余量给用户点击）。
- helper 必须能被 Go 侧取消：关闭 stdin 即让 helper 退出。
- **Phase 0 必须验证**：从 `.app/Contents/MacOS/` 直接 `exec` 时，弹窗能否被正常点击并返回结果。若不能，改用 unix socket + `open -a`。这一点决定写入可用性，是本项目最高风险项。

---

## 6. 领域模型

```go
type Target struct {
    Kind  TargetKind // extension | uti | url_scheme
    Value string     // "md" / "public.json" / "https"
}

type Handler struct {
    Target  Target
    BundleID string
    AppName  string
    AppPath  string
    Source   BindingSource // user | system-default | declared-config | none
}

type Binding struct {
    Target      Target
    Handler     Handler // 可能为 none
    Extensions  []string // UTI → 扩展名映射（列表展示用）
    Candidates  int      // 候选数量（懒加载，-1 表示未查）
    Stale       bool     // 指向的应用已不存在/无法解析
}

type Change struct {
    Target  Target
    Before  Handler // 可能为 none
    After   App
}

type Plan struct {
    Changes []Change
    Skipped []Skip        // 未安装 app / 不在候选 / 不支持的类型
    Errors  []error
    Warnings []string     // 例如「将弹出 N 个系统确认框」
}

type Result struct {
    Change   Change
    Outcome  Outcome // applied-verified | applied-unverified | denied | timeout | failed | skipped
    Err      error
    Duration time.Duration
} 
```

**状态（写入必然产生，必须一等公民）：**

| Outcome | 触发条件 |
|---|---|
| `applied-verified` | 系统返回成功且读回比对一致 |
| `applied-unverified` | 系统返回成功但读回不一致或无法读回 |
| `denied` | `-128 userCanceledErr`（用户点了 Keep） |
| `timeout` | 60s 内未收到 completion |
| `failed` | 其他错误（app 不存在、类型不支持等） |
| `skipped` | Plan 阶段被排除 |

**禁止**用单个 bool 表达批量结果。

---

## 7. 枚举与查询

### 7.1 枚举来源优先级

1. **`_UTCopyDeclaredTypeIdentifiers`**（`dlopen` + `dlsym`，符号缺失时自动降级）：2746 个 UTI，其中 839 个有扩展名 tag、803 个有默认 handler。
2. **`lsregister -dump` 解析**（公开二进制，输出约 29.6 万行，慢但稳定）：仅当 1 不可用时启用，且必须缓存。
3. **配置内声明的类型 + 内置常见扩展名清单**：纯离线兜底。

`Capabilities.EnumerateMode` 必须如实报告当前使用的模式，`openwith doctor` 打印。

### 7.2 展示主键

用户理解的是扩展名，系统的主键是 UTI。列表以「首选扩展名（UTI 的 `kUTTagClassFilenameExtension` 首选 tag）」为主键，UTI 与全部扩展名作为详情展示。URL Scheme 单独分组。

### 7.3 明确的状态区分

- **未设置**：无默认 handler（`Handler.Source == none`）。
- **不支持**：该 target 不是合法的 UTI/extension/scheme。
- **查询失败**：底层错误（必须带 err 上抛，不得当作 `未设置`）。
- **Stale**：handler bundle id 无法解析到磁盘上的 app。

---

## 8. 配置文件

### 8.1 路径

```text
~/.config/openwith/config.yaml     # 兼容 XDG（保留，便于 dotfiles 管理）
```
macOS 优先建议 `~/Library/Application Support/openwith/config.yaml`，两者都支持，查找顺序：`$OPENWITH_CONFIG` → XDG → Application Support。

### 8.2 格式

```yaml
version: 2

defaults:
  require_confirm: true     # 系统确认框无法绕过；此开关仅控制「发起前是否再问一次」
  stop_on_denied: true      # 遇到 Denied 是否中止后续项
  verify_after_apply: true  # 恒为 true，保留字段以便未来弱化

handlers:
  - type: extension
    value: md
    app: com.microsoft.VSCode
  - type: uti
    value: public.json
    app: com.apple.dt.Xcode
  - type: url_scheme
    value: ircs
    app: com.hnc.Discord
```

### 8.3 规则

- `version` 必须存在且受支持（当前 `2`）；未知版本拒绝执行写入，仅允许 `validate`。
- `handlers` 内不允许重复 target。
- 目标 app 必须在 `Candidates` 中（否则 `Skipped` + 警告，`--force` 可越过）。
- 目标 app 必须存在（bundle id 可解析到磁盘 app）。
- 配置未声明的关联 **不受管理**，`apply` 绝不删除它们。
- 配置写入使用临时文件 + 原子替换；权限 `0600`。
- `export` 产出的文件必须能被 `apply` 直接消费（往返一致）。

---

## 9. 执行流程

### 9.1 `diff`（只读）

```
读配置 → 校验 → 枚举/查询当前状态 → 计算差异 → 输出（表格/JSON）
```
不产生任何系统写入，不弹窗。差异含 `Skipped` 与 `Warnings`（含「本次将有 N 项需要系统确认」）。

### 9.2 `set`（单条）

```
校验 app 存在且在候选内
→ 备份该项当前值（内存 + 日志）
→ helper.Set（可能弹框）
→ 读回验证
→ 输出 Outcome
```

### 9.3 `apply`（批量）

```
diff（展示计划）
→ 若无 --yes：交互确认「将修改 N 项（首次可能需要你在弹窗点一次允许）」
→ 串行逐条：备份 → Set → Verify → 记录 Outcome
→ stop_on_denied 生效时中止剩余项
→ 汇总表 + 退出码
```

实测（§A.8）：同一 helper 获得授权后，连续写入 1.1～2.4s 静默完成，**不会弹出 N 个确认框**。但仍必须：
- 保留 `Denied`/`Timeout` 分支（更换 helper 身份、换机器、系统策略收紧时仍会出现）；
- 不使用 `fsnotify` 自动触发（不做无人值守修改）。

- **串行**，不并发：系统确认框无法并行交互。
- 每条前若 `require_confirm`：在 CLI 上打一行提示（TUI 上显示状态）。
- `--only <glob>`：只执行匹配的目标（精确值、`.ext`、`kind:value` 或 `*` 通配），过滤后**重新统计**提示数量。
- 中断（Ctrl-C）：SIGINT → 取消上下文 → 未执行项标记 `skipped`（原因「已中断」），**已执行项不回滚**，退出码 `130`。
- 中断/超时后**必须读回确认**（并允许 500ms 后重试一次）：系统侧可能已经完成修改，不能把「已生效」误报成未生效。实测出现过 Go 侧超时但系统已改的情况。
- `timeout` 的语义是「**结果未确认**」，不是「没改」。汇总时必须这样措辞。

### 9.4 回滚

- `backup` 生成的快照包含每条 target 的原值（含「原本无 handler」的显式标记 `handler:""`、读取失败标记 `readable:false`）。
- `restore` 逐条重写：首次可能需要系统授权，之后静默（与 `apply` 一致）；支持 `--dry-run` / `--only` / `--yes`。
- 原值为空或 `readable:false` 的目标：**不得**擅自指定 app，标记 `skipped` 并给出原因，由用户手动处理。
- 与快照已一致的条目不产生写入（`restore` 先 diff 再写）。
- 无法可靠恢复的项目必须列出并提示手动处理（Finder 的 `Get Info → Change All` 是可靠的人工兜底路径）。

---

## 10. CLI

```text
openwith                        # 进入 TUI
openwith doctor                 # 能力探测：OS 版本、枚举模式、helper 状态、写入可用性
openwith ls [--kind ext|uti|scheme] [--app <bundle-id>] [--stale] [--json]
openwith which <ext|uti|scheme> [--json]
openwith candidates <ext|uti|scheme>
openwith audit [--stale] [--top N]      # 统计 + 可疑绑定
openwith export [--format yaml|json]    # 输出可直接用于 apply 的配置
openwith diff [config.yaml] [--json]
openwith set <ext|uti|scheme> <bundle-id|app-path> [--force] [--yes]
openwith apply [config.yaml] [--dry-run] [--yes] [--only <glob>]
openwith validate [config.yaml]
openwith backup [--out <path>]
openwith restore <backup.json> [--yes]
```

**退出码：**

| 码 | 含义 |
|---|---|
| 0 | 全部成功（或只读命令成功） |
| 1 | 部分失败（含 `applied-unverified`） |
| 2 | 用户拒绝 / 超时（`denied`/`timeout`） |
| 3 | 参数或配置错误 |
| 4 | 环境不支持（helper 不可用、非 macOS、无 GUI 会话） |

只读命令（`ls`/`which`/`candidates`/`audit`/`export`/`diff`/`validate`/`doctor`）**绝不写入系统**。

---

## 11. TUI

### 11.1 主界面

- 搜索框（匹配扩展名 / UTI / app 名）。
- 列表：扩展名（主键）、当前 app、来源（`user`/`none`）。
- 详情行：UTI、全部扩展名、来源、配置期望值（一致时标注）。
- 状态栏：最近一次操作结果 + `doctor` 摘要（写入是否可用、枚举模式、总数/过滤后数量）。
- 底栏（分隔线 / 详情 / 状态 / 提示）**固定在终端底部**：列表不足一屏时用空行补齐，避免底栏跟随内容上下漂移。
- 候选数不预先枚举：按 `Enter` 时才查询并展示（避免 803 次候选查询）。

### 11.2 快捷键

| 键 | 行为 |
|---|---|
| `↑`/`↓` | 移动 |
| `/` | 搜索 |
| `Enter` | 打开候选应用列表（确认后写入） |
| `/`（候选页） | 搜索候选应用（匹配名称 / bundle id / 路径；Esc 清空，Enter 确认） |
| `d` | 查看配置差异（只读） |
| `a` | 应用当前项的配置差异（**会弹系统确认框**） |
| `r` | 重新查询 |
| `q` | 退出 |

### 11.3 状态

状态分三处呈现（与实现一致）：

- **提示行**：最近一次操作结果 —— 已加载 N 条 / ✅ 已生效并验证 / ⚠️ 已提交但未能确认 / ✋ 被拒绝 / ⏱ 结果未确认 / ❌ 失败 / 已跳过。
- **详情行**：扩展名、UTI、来源、配置期望值（一致时标注）。
- **状态栏**：总数、过滤后数量、写入可用性、选中位置。

`AwaitingConsent` 由系统弹窗承载，不在 TUI 内建模；`Synced/Pending` 这类批量同步状态属于后续目标（当前以「提示行 + `d` 期望对比」表达）。

后台任务只通过 Bubble Tea 消息更新模型；TUI 活跃时 `slog` 只写文件。

---

## 12. 备份与审计

### 12.1 备份

```text
~/Library/Application Support/openwith/backups/<timestamp>.json
```

```json
{"version":1,"created":"2026-12-12T15:09:21+08:00","os":"27.2.1","entries":[
  {"target":"uti:public.plain-text","kind":"uti","value":"public.plain-text","handler":"com.apple.TextEdit","readable":true},
  {"target":"uti:com.apple.log","kind":"uti","value":"com.apple.log","handler":"","readable":true}
]}
```
- `handler:""` = 备份时该目标本来就没有关联；`readable:false` = 备份时读取失败。
- 文件权限 `0600`，临时文件 + 原子替换；恢复前必须 `Validate()` 校验版本与条目完整性。
- `readable:false` 表示该条读取失败，恢复时不得猜测。
- `handler:null` 表示原本无关联。

### 12.2 审计

`openwith audit` 输出：
- 总绑定数、涉及 app 数；
- 每个 app 覆盖的 target 数 Top N；
- `stale` 列表（指向已卸载/无法解析 app 的绑定）；
- 「同一 UTI 有多候选但当前选中非系统默认」的可疑清单。

实测参考值（本机）：803 条有 handler、70 个 app，Xcode 144 / Preview 84 / TextEdit 66 / QuickTime 47 / WPS 47。

---

## 13. 错误与安全

必须覆盖：helper 不可用、无 GUI 会话（SSH）、`userCanceledErr`、app 不存在、app 不在候选、YAML 解析失败、版本不支持、UTI 非法、枚举降级、读回不一致、备份损坏、快照版本不匹配。

安全约束：

1. 不拼接 shell 命令，不 `sudo`。
2. 不修改 `LSHandlers` 偏好或 LaunchServices 数据库。
3. 不尝试绕过系统确认框（不做点击模拟、不打无障碍补丁）。
4. 未验证的写入不得报告为成功。
5. 配置与备份文件权限 `0600`。
6. 只读命令不得触发任何写入路径（包括 helper 的 `set`）。
7. 私有 API 仅用于枚举，且必须可降级、必须由 `doctor` 如实报告。

---

## 14. 测试

### 14.1 单元（无 macOS 依赖）

YAML 往返、校验规则、重复 target、差异计算、`Plan` 生成、Outcome 状态转换（含 `denied`/`timeout`）、部分成功汇总、退出码映射、备份读写与版本校验。

### 14.2 契约测试（Fake ↔ 真机行为一致性）

为 `HandlerManager` 定义行为契约（如「Get 对未知 target 返回 `Unsupported`」），Fake 与 macOS 实现共用同一套测试。

### 14.3 真机集成（opt-in，默认跳过）

`OPENWITH_INTEGRATION=1` 时运行，且**只使用自建的测试扩展名**（如 `.openwithtest`，测试前后自行清理），**不得修改用户已有绑定**。

必须覆盖：枚举三模式各一次、单条写入成功、单条写入被拒绝、超时、读回不一致（构造不可能目标）、`https` 类敏感 scheme 的写入必须 skip（默认拒绝以防误改浏览器）。

### 14.4 验收标准

- `ls`/`audit`/`export` 在任何 macOS 12+ 上可用，且不触发弹窗。
- `export` → `apply` 往返一致。
- `apply` 前必须展示「N 项 / 需确认 M 次」。
- `denied`/`timeout` 必须单独统计，不与 `failed` 合并。
- 写入后必定读回验证。
- helper 缺失时只读功能完整可用，写入命令退出码 4。
- `backup` → 改动 → `restore` 能回到一致状态；`restore --dry-run` 在一致时应输出「无需恢复」。
- `--only` 过滤后数量与提示一致；`kind:value` / `.ext` / `*` 三种写法都命中。
- Ctrl-C 中断后：已执行项结果保留、未执行项 `skipped`、退出码 130。

---

## 15. 开发阶段

### Phase 0：验证（已完成，结论见附录 A.7 / A.8）

1. **helper 弹窗可用性**：从 `.app/Contents/MacOS/` 直接 exec，弹窗能否被点击并正确回传（§5.3）。不行则改 unix socket。
2. **确认框是否记住授权**：同一 (helper, 目标 app) 第二次写入是否仍弹窗 → 决定 `apply` 的可用性叙事（这一条要真人点击验证）。
3. `_UTCopyDeclaredTypeIdentifiers` 在目标发布的最低版本上是否存在（12/13/14/15/26/27 各测）。
4. `lsregister -dump` 解析可行性与耗时。

**结论**：helper 通道可用；弹窗等待用户点击、不会自我超时；授权按请求方 app 记忆，授权后批量写入静默（1～2.4s）。详见附录 A.7/A.8。

### Phase 1：只读核心（3～4 天，先发布）

`doctor` / `ls` / `which` / `candidates` / `audit` / `export`，cgo 只读 + 降级路径，Fake 单测。**此阶段结束即可对外发布 v0.1。**

### Phase 2：写入（已完成）

helper.app、`set`、`apply --dry-run/--yes`、Outcome 全状态、读回验证、退出码。

### Phase 3：配置与备份（已完成）

YAML 规范、`diff`、`validate`、`backup`/`restore`（快照版本校验、`--dry-run`、`--only`）。

### Phase 4：TUI（已完成，见 §11）

列表/搜索/详情/候选/写入状态机/`AwaitingConsent`。

### Phase 5：发布（已完成；brew tap 未做，改用 make install）

- `internal/helperasset`：`go:embed` 内嵌 `OpenWithHelper.app`（构建时由 `scripts/build-helper.sh` 生成到 `internal/helperasset/`，未构建时只有 `Contents/Resources/PLACEHOLDER` 占位，`Available()` 为 false）。
- 运行期首次需要 helper 时释放到 `~/Library/Caches/openwith/OpenWithHelper.app`（内容哈希幂等；`OPENWITH_CACHE_DIR` 可覆盖；`OPENWITH_HELPER` 指定外部 helper 优先）。
- `make build` 产出单文件 `build/openwith`；`make install PREFIX=~/.local` 安装；`make uninstall` 卸载。
- README 更新：构建/安装/分发 Gatekeeper 说明、首次写入需系统确认的醒目提示、已知限制。
- 不做：Developer ID 签名与公证（本地构建不需要；对外分发需自行处理）、brew tap（用 make install 替代）。

**可发布最小版本 = Phase 0 + Phase 1（约 1 周）。当前完整可发布（Phase 0–5 完成）。**

---

## 16. 设计原则（最终）

1. 系统只有一个可靠的写入 API，尊重它的确认语义，不与之对抗。
2. 只读能力是产品价值主体，写入是逐条交互，不是同步引擎。
3. 每次写入都必须读回验证；`Denied` 与 `Failed` 必须分离。
4. 未声明的关联永不被触碰。
5. 无法查询/修改/恢复的状态必须显式报告，绝不推测。
6. 平台能力通过接口抽象，业务逻辑必须能在非 macOS 上测试。
7. 私有 API 只用于枚举，且降级路径必须随时可用。
8. 对外文案不得暗示「配置文件改完自动生效」。

---

## 附录 A：实测记录（2026-12-10，macOS 27.2.1 / 26B131 / arm64）

```text
# 1) duti 无效
$ duti -s com.apple.TextEdit public.json all ; echo $?     → 0
$ duti -x json                                            → Xcode（未变）

# 2) 旧 C API 无声失败
$ LSSetDefaultRoleHandlerForContentType("public.json", all, "com.apple.TextEdit") → 0 (noErr)
$ LSCopyDefaultRoleHandlerForContentType("public.json")   → com.apple.dt.Xcode（未变）

# 3) 新 API 有效，但第三方目标弹确认框
$ NSWorkspace.setDefaultApplication(.json, TextEdit)       → success，立即生效
$ NSWorkspace.setDefaultApplication(com.apple.log, VSCode) → 弹窗 → 8856ms 后
                                                             -128 userCanceledErr
$ NSWorkspace.setDefaultApplication(com.apple.log, Console)→ 弹窗 → 6708ms 后 -128

# 4) 弹窗内容（截图确认）
Do you want all documents with the extension "log" to open with "Code",
or to keep using "TextEdit"?   [Use "Code"] [Keep "TextEdit"]

# 5) 枚举能力
_UTCopyDeclaredTypeIdentifiers()      → 2746 个 UTI（5ms）
  其中有扩展名 tag                     → 839（其中 729 有默认 handler）
  其中有默认 handler                   → 803（全查 57ms）
  handler app 数量                     → 70
LSCopyAllRoleHandlersForContentType("net.daringfireball.markdown") → 15 个候选
lsregister -dump                      → 295,788 行

# 7) Phase 0 写入通道验证（2026-12-12，由 build/OpenWithHelper.app 发起）
$ ./build/openwith set .txt com.apple.TextEdit      # 从 com.sublimetext.4
  → 系统弹窗 → 用户在 17.6s 时点击允许 → ✅ 已生效并验证，读回 com.apple.TextEdit
$ ./build/openwith set .txt com.sublimetext.4      # 目标 == 当前值
  → 无弹窗，102ms 返回成功（no-op，不算验证）

结论：helper.app 通道可用；弹窗等用户点击，不会自我超时；写入后读回验证必须排除「目标==当前」的假成功。

# 8) 授权记忆实验（2026-12-12，Phase 0 Q2）
$ sh scripts/phase0-write.sh
  第 1 次 .txt -> com.sublimetext.4    ✅ 1.956s
  第 2 次 .txt -> com.apple.TextEdit   ✅ 1.773s
  第 3 次 .txt -> com.sublimetext.4    ✅ 1.509s   ← 同一目标第二次，仍静默
  第 4 次 .txt -> com.apple.TextEdit   ✅ 1.458s
$ make helper && ./build/openwith set .txt com.sublimetext.4   → ✅ 1.661s（重建 helper 后仍静默）
$ ./build/openwith set .md /Applications/Xcode.app             → ✅ 2.433s
$ ./build/openwith set .json /Applications/Xcode.app           → ✅ 1.137s
$ ./build/openwith set .log Console.app                        → ✅ 1.126s
$ ./build/openwith set .sh /Applications/iTerm.app             → ✅ 1.177s

结论：一旦用户对 com.openwith.helper 点过一次允许，后续写入不再弹窗，也不按「目标 app」逐个授权
（Xcode/Console/iTerm 都是首次改就静默）。cdhash 变化（重编 helper）也不重置 → 授权按 bundle id 记忆。
影响：apply 可批量；仍不做无人值守自动同步。

# 6) 环境
go version                            → 未安装（需 brew install go）
clang/swiftc                          → Apple clang 21.0.0 / Xcode 26 SDK（macOS 27.2 SDK 可用）
```

**残留清理（已执行）：** 移除 `duti`；删除临时 `~/Applications/OWTest.app`；清除 3 个测试 URL scheme（`openwithtest*`）。文件关联还原见 `sh /tmp/restore.sh`（每条需点确认框）或 Finder `Get Info → Change All`。
