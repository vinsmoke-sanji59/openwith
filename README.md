# OpenWith

macOS 默认打开方式管理器（CLI 优先）。

> **先读这条：** 从 macOS 26 起，程序化修改默认打开方式必须经过系统授权：
> **首次**写入会弹出系统确认框，需要你点一次允许；之后同一 helper（`com.openwith.helper`）的写入静默完成
> （本机实测 1.1～2.4s，重建二进制也不重置授权）。
> 即便授权后可以批量执行，`openwith` 仍不做「配置热加载自动改系统」——每次修改都要你显式发起。详见 `writing-block.md`。

## TUI

直接运行 `openwith`（需要 TTY）进入交互界面：搜索 / 列表 / 看候选 / 选应用 / 看配置差异。无 TTY 时回退为打印 help。

```
↑↓ 选择   / 搜索   Enter 选择应用   d 差异   a 应用配置   r 刷新   ? 帮助   q 退出
# 候选页里也可以按 / 搜索应用
```

## 能力

只读（不触发任何弹窗）：

| 命令 | 说明 |
|---|---|
| `openwith doctor` | 环境探测：macOS 版本、枚举模式、helper 与写入是否可用 |
| `openwith ls` | 列出全部有默认处理程序的关联（本机 803 条） |
| `openwith which .md` | 某个扩展名/UTI/scheme 当前归谁 |
| `openwith candidates .md` | 谁能打开它（本机 15 个候选） |
| `openwith audit` | 分布统计 + 指向已卸载应用的绑定 |
| `openwith export` | 导出为可直接 `apply` 的 YAML |
| `openwith diff` | 配置期望 vs 系统现状（只读） |
| `openwith validate` | 只校验配置 |

写入（首次需要系统授权，之后静默）：

| 命令 | 说明 |
|---|---|
| `openwith set .md com.microsoft.VSCode` | 改一条 |
| `openwith apply` | 按配置逐条改（首次弹一次授权，之后静默）；`--dry-run` 只看计划，`--only` 过滤 |
| `openwith backup` | 备份当前关联为快照（`--out` / `--only` / `--stdout`） |
| `openwith restore` | 按快照恢复（`--dry-run` / `--only` / `--yes`） |

## 安装

### 直接下载（普通用户，推荐）

从 [Releases](https://github.com/vinsmoke-sanji59/openwith/releases) 下载对应架构的单文件：

| 平台 | 文件 |
|---|---|
| Apple Silicon | `openwith-darwin-arm64` |
| Intel | `openwith-darwin-amd64` |

```sh
curl -LO https://github.com/vinsmoke-sanji59/openwith/releases/latest/download/openwith-darwin-arm64
chmod +x openwith-darwin-arm64
sudo mv openwith-darwin-arm64 /usr/local/bin/openwith
openwith doctor
```

不需要下载源码，也不需要装 Go——helper 已 `go:embed` 在二进制里。
用浏览器下载会被 Gatekeeper 加 quarantine 标记，执行 `xattr -d com.apple.quarantine ./openwith` 即可（`curl` 下载不会）。

### 从源码构建 / 安装

```sh
git clone https://github.com/vinsmoke-sanji59/openwith.git
cd openwith
make build              # 产出单文件 build/openwith（helper 已内嵌）
make test
make install            # 装到 /usr/local/bin/openwith（PREFIX=~/.local 可改）
make uninstall
make release            # 生成 dist/openwith-darwin-{arm64,amd64} + SHA256SUMS
```

依赖：Go 1.26+（受 `golang.org/x/sys` 约束）、Xcode command line tools（编译 helper）、macOS 12+。

> 说明：`go install github.com/vinsmoke-sanji59/openwith@latest` 也能装上，但仓库里只提交了 `PLACEHOLDER` 占位（helper 是构建时由 swiftc 编译的），走 `go install` 出来的二进制不含内嵌 helper，只读功能可用、写入不可用——需要写入请用 Release 二进制或 `make build`。

**内嵌 helper 的工作方式**：`make build` 先把 Swift helper 编译到 `internal/helperasset/OpenWithHelper.app` 再打进主二进制。运行时首次需要写入时，会把内嵌的 `OpenWithHelper.app` 释放到 `~/Library/Caches/openwith/OpenWithHelper.app`（按内容哈希幂等，`OPENWITH_CACHE_DIR` 可改位置）。也可以用 `OPENWITH_HELPER=/path/to/OpenWithHelper` 指定外部 helper（优先于内嵌）。

**分发与 Gatekeeper**：本机 `make build` 的产物没有 quarantine 属性，直接能跑；如果把二进制发给别人，Mach-O 会被 Gatekeeper 拦（未做 Developer ID 签名与公证），对方可用 `xattr -d com.apple.quarantine ./openwith` 或自行 `go build`。

## 快速开始

```sh
./build/openwith doctor
./build/openwith ls | head
./build/openwith which .md
./build/openwith audit --top 10
./build/openwith export > ~/defaults.yaml
./build/openwith diff ~/defaults.yaml
./build/openwith validate init      # 在默认路径写一份示例配置
```

## 结构

```
cmd/openwith          CLI 入口
internal/app          cobra 命令层
internal/domain       Target / Handler / Binding / Plan / Result
internal/engine       Planner（只读差异）、Applier（逐条写入 + 读回验证）
internal/config       YAML 加载、校验、原子写
internal/platform     HandlerManager：cgo 只读 + helper 写入 + Fake
internal/helperasset  内嵌 OpenWithHelper.app（go:embed + 内容哈希）
internal/report       表格 / JSON 输出
helper/OpenWithHelper 唯一写入通道（Swift + AppKit，NSWorkspace）
```

## 已知限制

- 写入必须由 `.app` 发起：优先用 `OPENWITH_HELPER` 指定的外部 helper，其次用同目录的 `OpenWithHelper.app`，最后回退到内嵌 helper（释放到 `~/Library/Caches/openwith/`）。
- 首次写入会等你在系统弹窗里点允许（不会自己消失）；未处理时超过 60s 视为超时（退出码 2）。
- 授权是按 helper 的 bundle id 记忆的；换了 helper 身份/换机器需要重新点一次。
- Ctrl-C 中断后，已执行项不会回滚；`timeout` 表示**结果未确认**（系统可能已改），需要 `which` 复核。
- `role`（viewer/editor）只能读不能写。
- 全量枚举依赖私有符号 `_UTCopyDeclaredTypeIdentifiers`，符号消失时 `doctor` 会显示降级模式。

## License

MIT © sanji
