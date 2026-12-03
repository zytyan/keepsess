# 验证记录索引

本文是按功能追加的历史实测记录，不是当前 API 规范。各节中的“当前”“默认”“新增”仅指当时构建；旧工具数量、standard/full/tool_profile、input_id、旧超时及输出上限均不应作为现行调用依据。当前规范见 [使用参考](docs/usage.md)、[AI skill](skills/keepsess/SKILL.md) 与 [开发约束](AGENTS.md)。

当前实现：全部 30 工具固定发现、完整参数说明；无 tool_profile 参数，旧 TOML `[tools].profile` 兼容读取但忽略；会话空闲默认 2h，read 默认 total=30000ms/idle=500ms，exec 完成等待默认 120000ms（最高 300000ms），RPC 上限 115s；输出默认 64KiB、最高 512KiB，exec 无无输出静默保护。分发 skill 与 CLI 内嵌 skill 应保持一致。

## 工具引用与冷启动改进（2026-11-13）

- API 契约 2 保持 30 工具，公开名称去掉 sess_，客户端可加 keepsess_；错误、帮助、CLI、两份 skill、Python 生成方法和示例同步迁移。固定 ID 与当前别名继续共用 session/handle，保留命名模式限制。
- 未知/缺失参数提供确定性纠正和无用户数据的最小示例；busy/任务容量与 output_limit/scan_limit 提供 guidance/next_action/next_arguments。真实 SSH 分页测试逐页使用返回参数，保留过滤条件，重建完整输出且确认命令仅执行一次；历史续读参数保持 offset=end。
- ~/.keepsess.toml 显式命名配方，connect(profile=..., mode=...) 创建新连接；限制目的地/路由/信任覆盖，不恢复 live session、不选择 last、不重放。配置重载、权限、非法配置、密码不泄漏及跨 Agent 进程新建连接均覆盖。initialize/list 展示 api_contract 与配方名字，未知引用不冒称进程重启。
- 本机真实 SSH 协议模拟器拒绝一次 exec 后，同一 transport 后续命令仍返回双流和退出状态；未声称复现外部厂商设备问题。
- Go 1.22.1 全仓 CGO_ENABLED=0 普通测试、全仓 race、go vet 通过；linux/amd64、linux/arm64、windows/amd64 CGO_ENABLED=0 构建通过。Buf FILE 比较冻结基线及修改前 HEAD 契约均通过；本地未提供发布 tag，未声称另行比较未知发布产物。
- Python 3.13 全部 26 项测试通过，包含真实引擎 SSH/Telnet、交互任务、Web 归档、profile 跨进程及 sync/async close(session=...) 不关闭客户端。close() 无参数仍关闭客户端。generate.py --check、skill validator、两份 skill 一致性与 git diff --check 通过。
- 测试需本机 socket，受限沙箱会拒绝；允许本地测试 socket 后通过。Windows/ARM64 仅交叉编译，未进行目标平台或真实外部设备实测。

2026-11-11 文档校准：按当前代码修正文档，不代表重新运行下文全部历史验收，也不增加真实设备或目标平台实测结论。

本次文档校准检查：工具目录与运行时导出的30工具、配置表与Config全部22字段一致；两份skill逐字一致且skill validator通过，git diff --check通过。Go1.22.1、CGO_ENABLED=0的internal/mcp测试及CLI命令/skill安装导出相关测试通过。CLI全包的TestServeWebDiscoveryAndStdioIsolation/default遇到daemon startup timed out；Python generate.py --check未通过，现有_methods.py仍保留旧tool_profile签名及旧描述。本次仅更新文档与内嵌skill正文，未修改生成API或daemon实现，以上失败未宣称修复。


后续 Python 代码同步：重新运行 python/tools/generate.py，_methods.py 的同步/异步30方法按当前工具定义更新，移除 tool_profile 参数并更新完整说明；集成测试改为直接命名实例。generate.py --check 与 git diff --check 通过，4项异步客户端测试和30方法签名测试通过；当前Go1.22.1构建引擎的异步集成用例通过。完整Python测试在同步客户端start阶段停滞，单独用例35s外部截止仍未完成；因此未宣称全套通过，未修改客户端传输实现。此前“生成API过期”已由本次重新生成解决，daemon测试超时仍未修复。

Python停滞排查与最终复核：受限沙箱拒绝Unix socket写入（socketpair.send返回PermissionError），asyncio.call_soon_threadsafe无法唤醒同步客户端后台线程；独立事件循环示例同样复现。允许本地socket后，同步启动/关闭与超时测试正常，无需修改SDK线程/传输代码。另修正Web归档集成测试：按当前隐藏空实例的规则，先建立本机Telnet会话，再验证命名、活动展示与退出归档。最终Python3.13.5全部23项测试通过（包含当前引擎、本机SSH/Telnet模拟端点及Web归档），generate.py --check和git diff --check通过；Go1.22.1、CGO_ENABLED=0的internal/cli及internal/mcp全包非缓存复跑通过。此前同步启动停滞和CLI daemon超时不再作为未解决的产品缺陷；不据此声称真实设备或其他平台实测。

---

# 本地回显临时预览（2026-11-09）

- 本地输入以 45% 不透明度的独立 DOM 层展示，不写入 xterm 缓冲、输出历史或复制选择；预览最多保留 4096 个 UTF-16 单元，仅渲染可见网格，支持字素退格与控制序列隐藏。
- 当前 session/task 的任意非空远程输出字节均在解码前清除全部预览，不匹配内容；其他会话、空事件与正常写入回执不触发清除。关闭回显、锁定、切换、断连或失败回执清除预览，不增加发送或重试。
- Chromium 实测键盘/中文输入的线上字节保持原样、本地文字不进入终端缓冲、无关文本/控制序列/不完整 UTF-8 清除、分包 CSI/应用方向键/OSC 不泄漏预览、退格/关闭/失败回执/锁定清理与预览容量上限。网页全套（含 IP 反代、显示高亮、任务跟随、总览及批量回放）和 Go 1.22.1 `CGO_ENABLED=0 go test ./...`、`go test -race ./...` 通过；使用本机 SSH 模拟器，未实测外部设备。

---

# Python 自动化 SDK（2026-11-09）

- 新增独立 `python/` 包：Python 3.10+、零运行时依赖，30 个 MCP 同名显式方法、同步/异步客户端、dataclass 嵌套结果和保留实际字段的 `to_dict()`。方法从 Go 定义生成，并以 `generate.py --check` 检查一致性。
- 单客户端持有一个 `keepsess serve`；125s 本地响应预算与 115s 服务端 RPC 预算分离，不自动重启、重连或重放。覆盖本地在途上限、乱序响应、取消/迟到响应、写管道卡住、启动超时/版本拒绝、退出清理和有界 stderr。
- Python 3.13.5 下 23 项 SDK 测试通过：真实 SSH 协议退出/双流/interactive EOF/缺失退出状态、Telnet IAC 分包/只读/线上字节、共享 Web 命名实例与退出归档。已确认普通 Python `"\r"`、`"\x03"` 通过 text 方法发送实际控制字符，raw string 保留字面反斜杠；两份 skill 同步约束 Python 优先 text，并保留 `line_end` 与精确字节的区别。
- 临时独立 venv 中默认构建隔离的 `pip install ./python` 成功；从仓库外分别验证已安装包与 `PYTHONPATH` 直接导入、`KEEPSESS_BINARY` 选取引擎和实际工具调用。Python 3.10 已做语法检查，未声称实测所有 Python 版本或 Windows Python 运行时。
- Go 1.22.1 全仓 `go test -race ./...`、`go vet ./...` 通过；更新内嵌 skill 后 CLI 测试和 skill validator 通过。`CGO_ENABLED=0` 三目标交叉编译通过；SSH/Telnet 使用本地协议模拟器，未实测外部厂商设备。

---

# 离线非衬线字体

- 界面、表单、命令和回执、单任务 xterm、会话总览统一使用 JetBrains Mono 2.304 + Noto Sans SC 2.004，最后回退 sans-serif；移除可见文字的系统字体/通用 monospace 覆盖。
- 内嵌可变字体与完整 OFL 授权，英文覆盖 100–800、中文覆盖 100–900 字重。Noto Sans SC 压缩为 WOFF2，已校验字符映射与官方原字体一致；正常 Go 构建不需要字体转换工具、Python、npm、CDN 或系统字体安装。
- 初始化等待字体加载有界；字体稍后加载完成时重新测量 xterm 单元格，不重放输入/输出。总览独立终端同步应用相同字体。
- Chromium 验收使用浏览器实际字体报告核对英文 JetBrains Mono、中文 Noto Sans SC 均来自内嵌 Web 字体，同时检查终端/总览配置，并回归滚动、中文输入、分页与 HTTPS IP 反代。

---

# IP 反代与相对路径入口

- 修复 HTTP Host 白名单绑定后端监听 IP/端口导致内网 IP 反代和端口转发被误拒绝的问题；允许合法 IPv4/IPv6/localhost 入口的实际访问端口，仍拒绝未声明的 DNS 名称。
- Origin 按浏览器可见的主机和端口规范化比较，支持 IPv6 等价写法、大小写、默认端口与 HTTPS/WSS 在反代终止后走 HTTP；不依赖后端 socket 的协议或信任任意 Forwarded 头。
- 页面资源/API/WS 继续使用相对路径；保留浏览器 Host（含端口）时，通过 IP 的反代无需 --web-public-url。保留前缀用 --web-base-path，剥离前缀内部维持 /；MCP 未配置公开地址时仍诚实返回本机监听入口。
- 测试包含 Chromium 通过保留 Host 的 IP HTTPS 反代访问完整页面/API/WS（不配置 public URL），并覆盖 IPv4/IPv6/localhost 与不同外部端口、默认端口和 IPv6 规范化、跨 IP/端口拒绝、DNS/非法 Host 与转发头伪造拒绝，以及无公开 URL 的 HTTP/HTTPS 反代保留/剥离前缀、相对资源/API 和 WS/WSS。

---

# SSH exec 会话连续视图

- 默认单终端按历史事件顺序显示全部命令、输出和完成状态；移除命令卡片、20 条分页及每任务显示配额，保留整体 5000 行（可配 100..50000）和磁盘历史边界。
- 默认折叠任务详情，保留单任务交互/PTY 与返回连续视图入口；新命令不切换终端，尾部跟随、上翻停留，刷新/重连补齐且不重放输入。
- Chromium + 真实 SSH 模拟器覆盖超过 20 条命令、长输出、交错 UTF-8 分包、整体滚动上限、查询不写入、任务切换、PTY 输入入口与完整历史回放。

---

# 二级任务侧栏与自动跟随

- exec 任务从顶部标签移到会话旁的二级侧栏，展示 ID、别名、状态和命令摘要；按 taskN 创建顺序排列。stream 隐藏任务侧栏，仍使用会话列表。
- 输出前记录是否位于尾部，写入完成时仅在用户未改变滚动位置的情况下滚到底部。采用 xterm 实际单元格尺寸适配终端高度，避免最后一行被裁切。
- 只有查看最后一个 task 且停在尾部时，新任务才自动选中；查看旧任务、上翻历史、存在待发送输入或待回执操作时不抢占。自动切换仍恢复只读，批量新建任务时继续跟随最新任务。
- 可选 Chromium 用真实 SSH 输出验证二级侧栏位置、尾部跟随、上翻后保持、写入回调期间滚动不被抢回、旧任务尾部不跳转、最新任务尾部自动切换、连续任务和网页执行命令的条件跟随；普通构建仍仅需 Go 1.22.1，构建依赖说明已补充到 README。

---

# 内置 Web 终端与持久历史

- `serve` 默认启动本机免登录 Web，浏览器/服务端默认只读，解锁与每个 WS 连接绑定，仍遵守会话 `read_only`。xterm.js 5.5.0 离线嵌入，前端滚动历史默认 5000 行，可调并保存在浏览器；纯 Go 构建无需 Node。
- core 独立事件出口记录生命周期、原始输入/输出与写入回执，不消费 MCP 输出游标。私有分段日志跨进程保留，关闭/淘汰不删除历史；归档索引可从完整记录重建，旧实例只读、未完成任务标为未知。结构化认证/env 不保存；x/crypto 拒绝 exec 时包含包装命令的错误只在历史投影中隐藏，避免 env 随错误落盘。按用户选择，终端输入（包括密码）和输出原样保存。
- 覆盖日志分页/跨段无缺口、索引恢复与损坏尾部、文件权限、容量/队列故障不阻塞实时输出、慢订阅者上限；覆盖关闭已断开会话、任务 transport 故障未知结果、输入编码覆盖和凭据排除。
- Web/WS 覆盖端口自动重试、默认只读/重新连接只读、会话只读保护、exec 双流及 MCP 独立游标、关闭记录、增量补齐、Host/Origin 和无效根路径；真实 TLS 反代覆盖保留与剥离前缀、HTTPS/WSS。浏览器携带实例标识，服务进程替换后拒绝旧页面写入，不重放输入。
- Chromium 验收覆盖滚动历史默认值与修改持久化、exec 退出码、已关闭会话、stream 键盘操作、精确输入字节无重复、Unicode 输入、快速切换终端时取消旧回放且不污染新游标、旧实例回放和分包 GBK；终端查询自动回复不作为远端输入。SSH 模拟器无 PTY 行规程，明确区分 Enter 的原始 CR 与测试中补充的 LF，不据此推断真实设备行为。
- 已运行 Go 1.22.1 全量测试、全量 race、含 110s 等待的长时间 race、go vet，并完成 CGO_ENABLED=0 的 linux/amd64、linux/arm64、windows/amd64 编译。可选浏览器测试通过 `KEEPSESS_BROWSER_TEST=1 go test ./internal/web -run 'TestBrowser(Acceptance|Following|Overview)' -v` 运行，需要单独安装的 Node/Playwright/Chromium。

---

# 精简发现与渐进帮助

- 新增 sess_help，共 25 工具。发现列表独立投影完整运行时定义，保留关键类型/默认值/互斥/安全提示，只隐藏不适用配置并压缩重复说明；现有运行时参数接受/校验、协议行为和默认值不变。数字配置的 integer|string 联合保留算术字符串能力，初始化说明仅保留常用全局约束。
- sess_help 无参数返回主题/工具目录，topic 或 topic+parameter 返回一份文档/字段；参数详情从相同定义派生，配置默认值来自 core.DefaultConfig。静态全文索引按名称/标题/关键词/正文确定性排序，支持常见中英文映射；query <=512字节、最多16词，默认3条、limit1..5，摘要约220字符。无匹配明确返回；不访问会话、凭据、文件或网络，不改变状态。
- 官方 DeepSeek-V4.1-Flash tokenizer 与 encoding.py（revision 314113f8a7dadb388215396ba5fbee2c610a04d6）本地计数：工具+初始化说明由 20,486 降到 9,337 tokens（-54.42%，新增 help 已包含）。此范围不含可选完整 skill、其他系统提示/历史，不等同线上 API usage。独立 JSON 帮助正文样例：目录392、RPC超时搜索234、env单字段61、timeouts主题308 tokens；客户端包装另算。未调用收费推理 API，也未做实际模型成功率 A/B。
- 覆盖所有发现字段的帮助/默认值一致性、静态定义不变性、查询排序/中英文/长度/结果上限/无匹配/错误组合、无 Manager 的只读帮助，以及“搜索→单字段→SSH connect→异步 exec→task_wait 双流退出”的 stdio 流程。全量测试、race、go vet 通过；Go1.22.1、CGO_ENABLED=0 三目标构建通过。README、CLI、两份 skill 与开发约束已同步。

---

# 命名、实例诊断、exec 环境与输出投影

- 新增 sess_rename/sess_task_rename，共 24 工具；connect/exec 的 name 是可变别名，稳定 sN/taskN ID 仍有效。会话名覆盖待连接预留，任务名在 exec 请求前原子预留，重复不发送；引用、配置、列表、关闭和重连支持别名。任务名进程内全局唯一，别名随保留记录释放，长期操作推荐稳定 ID。
- 每进程 8 字符随机 instance_id，在 initialize._meta、connect/reconnect、列表和未知句柄错误显示；不增加 expected_instance_id，也不要求 sess_expect。未知句柄提示记录关闭/过期或实例变化、先 list 不重放。
- task_wait 每次独立预算，新增 wait_elapsed_ms、started_at、task_elapsed_ms（完成后冻结）及 timeout_source。绑定层标记实际 RPC 截止，即使关闭 TERM 保留也能区分 rpc_budget/caller_deadline；只允许配置的 exec_wait 超时尝试 TERM。模拟预算耗尽后第二次 wait 收到新增输出并正常完成，确认只启动一次、不发送 TERM；未复现“沿用上次 deadline”的持久状态问题，不据此宣称已复现现场故障。
- exec 默认 Bash 非交互登录 shell（login=true），仍默认 stdin EOF/无 PTY；profile 后应用已引用的 env/cwd，设置失败不执行 command，env 审计脱敏；login=false 且无 cwd/env 原样提交，否则 Bash 非登录包装，不重试或自动回退。真实 SSH 协议加本机 Bash 测试验证 login_shell、引号/特殊字符、cwd 失败和退出码；普通模拟器仅解包命令标签，不能冒充远端真实 Bash 验证。
- 跳板错误新增 hop_index/host/port/from_host/stage/target 与近端到远端顺序说明；来源是配置逻辑主机而非出口 IP。read 同传 session/handle 时明确提示 exec 删除 session，stream 删除 handle；不静默忽略。现有 SSH/Telnet stream direct-tcpip 支持保留，没有新增 -L/-R/-D 监听管理。
- strip_ansi/include_pattern/exclude_pattern 只投影返回值，保持原始历史和偏移，end_pattern 仍匹配解码原文。投影原始扫描每页 64KiB，长行约 16KiB 片段，过滤行整体返回；控制序列/字符分包、超时保留、history 独立投影、过滤空输出、扫描预算推进、过小页面及原始历史恢复均有测试。超长不完整 ANSI 或匹配截断控制序列返回 view_incomplete，提示显式 raw 检查；不虚构完整终端渲染。
- 新增命名并发/待连接去重、MCP 新参数与实例诊断、结构化路由错误、env 审计脱敏测试；原交互测试改为等待实际回显，避免依赖 10ms 到达假设。Go 1.22.1 全量测试、race、go vet 及 CGO_ENABLED=0 三目标构建通过；两份 skill、README、CLI、MCP 和开发约束同步。未实测用户 QEMU/外部设备现场。

---

# ssh_jumps 与 SSH 跳板到 Telnet 目标

- 跳板参数统一改名 ssh_jumps，schema/运行时均不接受旧 jumps（包括两者同时出现）。protocol 表示最终目标：SSH 支持 exec/stream，Telnet 仅 stream，复用内部 Telnet 实现；不自动发送目标登录凭据。
- 提取共用 SSH 路由建立逻辑，SSH 握手与最后一级到 Telnet 的 direct-tcpip 共用连接预算及取消保护。Telnet 的 SSH 保活探测最后一个 SSH 跳板，不推断 Telnet 应用就绪，不返回跳板 peer 冒充目标身份。
- 为不支持原生 deadline 的 SSH 转发通道提供 Telnet 写 deadline 适配，协商回复和应用写入卡住时关闭共享根 transport，返回超时与未知输入结果；普通读取超时不关闭链路。
- 新增真实协议模拟器与 MCP 测试：单/双跳 Telnet、IAC 分包/字面 IAC/准确输入字节、只读仍允许协商、模式与分页、读超时保留链路、exec 拒绝、重连、SSH 保活否定回复/超时、最后一级转发超时/取消/close_all、写 deadline，以及新旧参数/schema 校验。原 SSH 跳板回归仍通过。未实测外部真实设备。
- Go 1.22.1 全量测试、race、go vet，以及 CGO_ENABLED=0 的 linux/amd64、linux/arm64、windows/amd64 构建通过；构建缓存/临时文件迁入项目忽略目录以避开 /tmp 容量限制。README、CLI、MCP 和两份 skill 已同步。

---

# 全部参数扁平化与 SSH 跳板

- 22 个工具的输入 schema 均不再暴露 config 对象；原配置字段在适用工具顶层展开，连接级/read_only 参数只在 connect/configure 暴露。旧嵌套调用仅兼容接收，顶层优先；结果中的 config 仍表示当前会话配置。会话默认值与操作覆盖不互相污染。
- MCP stdio 覆盖顶层 connect/configure、四种 send、四种 read、exec/task_wait 参数、表达式/false/非法值、旧调用优先级、只读拒绝和配置持久性；schema 遍历检查无 config 参数。
- SSH jumps 为近端在前的最多 8 跳 direct-tcpip 链，每跳独立认证/主机校验，默认端口 22；整链共用连接超时，根 TCP 关闭可中断转发与内层握手。显式 reconnect 复用私有参数，close 释放整链。
- 真实 SSH 协议模拟器覆盖单跳/双跳的 exec 双流与 stream、重连、调用方参数隔离、密码/加密私钥、跳板与目标主机密钥失败、第一/第二跳认证失败、转发拒绝、卡住的转发/握手及取消、close_all 取消双跳无句柄复活、断开保留未知结果且重连不重放、失败链路释放。审计验证数组内跳板密码/口令递归脱敏。未实测外部真实跳板主机。
- Go 1.22.1 全量测试、race、go vet 通过；CGO_ENABLED=0 的 linux/amd64、linux/arm64、windows/amd64 构建通过。两份 skill 内容一致，README/CLI/MCP/现场说明及开发约束已同步。

---

# exec 唯一会话推断

- sess_exec 的 session 改为可选，仅在恰好保留一个会话时推断；断开和 stream 会话均参与计数，不按模式、在线状态或最近连接筛选。显式无效 session 不回退，显式空值/null 拒绝，唯一断开会话不自动重连。
- 真实 SSH 与 MCP stdio 测试覆盖零/单/多会话、双流输出、实际 session 返回、显式指定与失效、断开会话、stream 模式拒绝、拒绝时不启动任务；任务 handle 必填和 task_list() 全部任务语义保持。
- Go 1.22.1 全量测试、race、go vet 通过；CGO_ENABLED=0 的 linux/amd64、linux/arm64、windows/amd64 构建通过。README、CLI 帮助、MCP schema/初始化说明及两份 skill 同步。

---

# 显式交互 exec

- sess_exec 新增 interactive/pty，默认均 false；interactive 保留 stdin，pty 必须搭配 interactive，启动前配置，不能事后启用。不改变 collect_output、超时和普通 stdin EOF 默认语义。
- 四个 send 工具支持 session（stream）或 handle（interactive exec）二选一，复用编码/转义/结束符/输入上限/OS 反压/收集语义。每任务单写者和独立读者；同步收集期间可并行 collect_output=false 输入。
- 新增第 22 个工具 sess_task_close_stdin(handle)，发送 SSH EOF、幂等、不消费输出，不以 Ctrl-D 代替；输出/退出状态仍可读取。status/list/结果报告 interactive、pty、stdin_open。
- 输入/EOF 都检查当前会话 read_only，写入期间修改保护返回 busy；写入超时或取消关闭共享 transport、报告 unknown，不重放。普通任务输入错误保持 transport 可用并将 stdin 标为不可用。
- 真实 SSH 测试覆盖默认 EOF、四种发送与字节、PTY 请求、显式 EOF 与 Ctrl-D 区别、只读/非法参数/无 stdin/已结束拒绝、同步读写并行、写入/EOF 超时与取消、PTY 拒绝不启动；新增 MCP 端到端与 schema 目标选择验证。未实测真实 GDB 或操作系统 PTY 行规程，模拟器确认 SSH 请求/字节行为。
- 完整 go test -race ./...、go vet ./...、Linux amd64/arm64 与 Windows amd64 交叉构建、skill 校验及内嵌一致性检查通过；可选 110s 静默测试未重跑。README、CLI、MCP、skill、现场说明和开发约束已同步。

---

# 连接健康、身份摘要与新预算

- 会话空闲保留默认 7200000ms（2h），活跃任务/读写排除；不是固定连接年龄。SSH 协议探测默认 30000ms、单回复截止 10000ms，至多一个在途；否定回复仍为健康，不输入终端字符、不刷新本地空闲，Telnet 保持 TCP keepalive。
- 新增 disconnect_reason 与原始错误保留，区分 reset_by_peer、transport_timeout、keepalive_timeout、ssh_disconnect、remote_eof、transport_error；保留句柄优先 reconnect。释放原因记录最多 128 条/2h，不保留凭据；回收/关闭与 unknown_handle 明确区分，不能把未知归因为设备 reset。
- SSH connect/reconnect 返回一次 peer.server（96 字符上限）、host_key（SHA256），重连变化标记 host_key_changed；不执行命令、不更改默认校验策略，不在普通读写/list 重复。不把旧身份冒充失败重连后的新观测。
- exec/task_wait 完成等待默认 120000ms、最高 300000ms；RPC 仍最多 115s，RPC/调用截止先到只返回任务 handle、不发 TERM。仅配置的完成等待超时适用 term_on_timeout；异步无后台运行计时器。
- 输出默认分页 65536（64KiB）、最高 524288（512KiB），历史仍 1MiB；验证核心分页及实际 MCP 最大页传输（测试客户端有界扫描上限相应扩展）。
- 新增真实 SSH 探测否定回复/无回复/禁用与重连、任务未知结果、密钥切换、重连身份变化、断连分类、原因记录容量/过期、MCP 配置/身份/关闭原因、RPC 截止不 TERM 测试。长空闲和 RPC 上限采用模拟时间/缩短测试预算，未实等两小时或 115s。
- 完整 go test -race ./...、go vet ./...、Linux amd64/arm64 与 Windows amd64 交叉构建、skill 校验与内嵌一致性检查通过；可选 110s 静默测试未重跑，未实测用户嵌入式设备。
- README、CLI、MCP 描述和开发约束同步；修复独立 skill 落后于内嵌版的问题，保留现有 21 工具、task 与信号/空输出说明。第 4 项 exec 交互输入未修改。

---

# 显式重连

- 新增第 16 个工具 sess_reconnect(session)，复用私有原连接参数与当前配置（包括 read_only、connect_timeout_ms），保留句柄，不自动重试或重放应用输入。
- 替换整个连接实例，丢弃旧缓冲/游标，新欢迎信息保持未读；失败、超时或取消保留参数供显式重试。旧协程不写入新连接历史。
- 读写、配置、其他重连及运行中 exec 返回 busy；close/close_all 取消进行中的重连并防止句柄复活。关闭/回收时清除保留的参数；get_config/list/reconnect 结果不包含认证字段。
- 新增真实 SSH exec/stream、Telnet 不重放与历史隔离、只读与配置保留、失败重试、当前连接超时、取消、busy、close/close_all 取消，以及 MCP 端到端测试。
- 完整 go test -race ./...、go vet ./...、Linux amd64/arm64 与 Windows amd64 交叉构建、skill 校验和副本一致性检查通过。可选 110s 静默测试未重跑；未验证真实共享串口服务器的状态恢复。
- README、CLI、MCP 描述、现场说明入口、开发约束与两份 skill 已同步。

---

# SSH 主机密钥默认行为

- 默认不校验主机密钥，不自动读取/写入 known_hosts；显式 host_key 或 known_hosts 才启用校验，失败不回退。
- 保留原优先级：insecure=true > host_key > known_hosts > 默认跳过。insecure=false 本身不启用校验。
- 新增真实 SSH 测试覆盖默认连接执行、默认文件不自动使用/修改、显式无效/缺失文件、正确/错误指纹及兼容优先级。
- 完整 go test -race ./...、go vet ./...、Linux amd64/arm64 与 Windows amd64 交叉构建、skill 校验及内嵌副本一致性检查通过。可选 110s 静默测试未重跑。
- README、CLI、MCP 参数描述、开发约束和两份 skill 已同步。

---

# 会话只读配置

- 新增 read_only 布尔配置，默认 false；connect/configure 可设置，get_config 返回值和说明，所有操作级覆盖（包括 true）都拒绝。
- 开启后四种 send 与 SSH exec 返回 not_sent/read_only，既不发送应用输入，也不消费输出；读取、查询、关闭及必要协议协商/keepalive 保持可用。
- 切换与应用写入互斥：写入中 configure 返回 busy，整份 patch 不生效；实际写入前检查实时只读状态，防止旧快照绕过。已运行命令不停止。
- 新增核心和 MCP 测试，覆盖默认值、非法类型、覆盖拒绝、四种发送、SSH exec、读写恢复、旧配置检查、并发切换原子性及 MCP 错误标记与 Telnet 旁观读取。
- 修正已有 SSH 测试模拟器：hang 等待 channel 关闭，不能把非交互 exec 的 stdin EOF 误认为命令结束。
- 完整 go test -race ./...、go vet ./...、Linux amd64/arm64 与 Windows amd64 交叉构建、skill 校验及副本一致性检查通过；只读测试和 SSH 取消测试重复 5 次通过。未设置 SESSMCP_LONG_TEST，未重跑可选 110s 静默等待测试。同步 README、CLI、MCP 描述、开发约束及内嵌/独立 skill。未验证真实串口服务器的多人广播行为。

---

# 发送回执与静默登录说明

- 同步两份 skill、README、CLI 帮助及 MCP tools/list/initialize 描述：交互式 Bash/shell、console 登录和任意 Telnet 均不使用 sess_exec。
- 保留 input_state=sent，不改为 accepted；明确 stream 本地写入与远端送达/认证/shell 就绪的区别，exec 启动回执与完成状态分开说明。
- 补充 output 为空/start=end、密码不回显、连续空读取的证据限制，以及不补发回车/不重发凭据的一次有界只读等待示例。
- 澄清 DSML 原样字符串参数与 JSON 展示层转义，逻辑参数值与执行字节的区别；没有调用真实模型 API 或特定设备验证认证行为。
- 验证通过：CLI/MCP race 测试、go vet ./...、Linux amd64/arm64 与 Windows amd64 交叉构建、skill 校验及两份 skill 一致性；登录示例正则经 Go RE2 编译和代表性提示文本匹配检查。

---

# 工具命名与 exec 模式限制

- 工具与内部操作统一为 sess_send_text、sess_sendline_text、sess_read_history；15 工具数量不变，旧名称不再注册或接受调用。
- sess_exec 仅允许非交互 SSH mode=exec；SSH/Telnet stream 在获取读写锁或发送输入前直接报错，无 shell 回退。测试验证读写方向均占用时仍返回模式错误，输入缓冲与会话状态不变。
- JSON-RPC 测试覆盖新工具发现、旧别名拒绝、两种协议 stream 的 exec 拒绝，以及拒绝后文字发送仍正常。
- 默认发送并收集输出的说明已前置，Unicode、GBK、Shift-JIS 和字节转义测试保持通过；不增加 ASCII 限制。
- Go 1.22.1 全量短 race、go vet、skill 校验和三目标 CGO_ENABLED=0 构建通过；Windows/ARM64 仍仅验证编译。

---

# exec 等待与读取配置隔离

- sess_exec 使用独立 exec_total_timeout_ms，默认 30000ms，范围 1..110000ms；read_total_timeout_ms、read_idle_timeout_ms、end_pattern 对 exec 等待无效。
- 真实 SSH quiet 命令静默 650ms 后退出，默认 500ms read idle 不会截断 exec；会话级和单次级 read total/idle=1ms、正则匹配 first 的配置也不会提前返回。
- 独立 exec 截止返回 total_timeout/running=true，保留连接与发送回执；单次覆盖不污染持久配置。随后显式 read_until 仍使用自身 read 配置并可读取原命令的后续输出。
- 保留取消、输出预算、缺失 exit-status、非零退出和双流测试；JSON-RPC 端到端验证配置传递与 collect_output=false 跳过等待。
- Go 1.22.1 全量短 race、go vet、skill 校验及 CGO_ENABLED=0 三目标构建通过。Windows/ARM64 仅验证编译，未运行实测。

---

# 0.3.2 keepsess 命名统一

程序入口 cmd/keepsess、Go module github.com/zytyan/keepsess、MCP serverInfo.name、注册项 keepsess、skills/keepsess、安装目录 .keepsess、三平台产物和仓库引用统一改名。按用户要求不实现旧安装器配置迁移；15 个 sess_* 工具名与短句柄保持原语义。

Go 1.22.1 全量 race、go vet、skill 校验及 CGO_ENABLED=0 的 linux/amd64、linux/arm64、windows/amd64 构建通过。四客户端真实安装端到端通过：注册项、程序路径和 skill 全部为 keepsess，删除原下载后仍可 initialize（serverInfo.name=keepsess）并发现原有 15 个 sess_* 工具。Windows/ARM64 未运行实测。

---

# 0.3.1 安装器验证

- 覆盖 Claude Code / Cursor 的 mcpServers JSON、VS Code servers JSONC、Codex mcp_servers TOML。
- 保留其他服务、自定义日志参数、env、启停设置、注释与 TOML 多行文本；对新 Codex 项设置 120s 客户端工具时限。
- 二进制、skill、配置一次安装；相同内容重复执行不产生更新/备份，新二进制写入不同内容哈希目录；原配置备份内容完整，Linux 权限 0600。
- dry-run 零写入；冲突/非法配置拒绝；配置写入失败时回滚先前 skill 更新；file 参数在 flags 前后均可使用。
- 真实二进制端到端验证四种客户端布局：安装后删除原始下载，仍可从配置路径启动并完成 initialize 与 tools/list（15 个工具）。完整 race、go vet 与 Go 1.22.1 CGO_ENABLED=0 三目标构建通过。客户端 GUI 授权与 Windows/ARM64 运行尚未实测。

---

# 0.3 验证记录

环境：Linux amd64，实际 Go **1.22.1**，发布构建 CGO_ENABLED=0。SSH 使用 x/crypto v0.33.0，字符编码 x/text v0.22.0（go 1.18），Linux TCP 队列查询 x/sys v0.30.0；Telnet 使用内部纯 Go 实现。

- 15 工具 tools/list、严格参数校验、新连接参数、配置读取与原子修改、每次调用覆盖不污染默认值。
- 验证默认读取总时限 30000ms、静默 **500ms**；实际静默读取用例不少于 480ms；整数数学表达式、除零/非整数/函数调用拒绝。
- 真实 SSH exit-status 0/7、stdout/stderr 合并、慢命令后台读取、缺失退出状态保留 transport 并报告未知结果、主机密钥验证；stream 与 exec 入口限制。
- SSH/Telnet 交换机模拟器：模式切换、分包提示符、分页、慢输出和正常关闭；Telnet IAC 分包/子协商/字面 IAC 与写入期限测试保留。
- raw/escaped/sendline 的精确线上字节，NUL、CR、Ctrl-C、可见反斜杠、HTML 实体、编码前拒绝非法转义和无法表示的文字。
- UTF-8、GBK、Shift-JIS 跨包字符；非法字节 escape/hex/error 策略；输出预算不拆字符，原始偏移、增量游标、历史分页/尾部与覆盖字节数。
- 读取并发拒绝、读写并行、配置快照、取消保留已收集输出、显式关闭唤醒读取并丢弃缓冲、unknown 写入状态不自动重试。
- 真实满 TCP 缓冲写入有界超时；Linux 实际查询 TCP 排队字节并验证阈值拒绝零发送；系统 keepalive 配置更新。
- stdio 跨会话/控制请求调度、取消、EOF 排空、stdout 慢消费者 3s 截止和全量 race。

Go 1.22.1 全量 race 与 SESSMCP_LONG_TEST=1 长测试通过：core 包 112.674s、MCP 包 114.125s，真实读取调用本身小于 120s，返回 total_timeout 且保留 transport。close_all 取消在途握手的后续回归也通过全量短 race。go vet、skill 校验与 CGO_ENABLED=0 的三个目标构建均通过。Windows/ARM64 仅交叉编译，未在目标系统运行；Windows 非零 backpressure_bytes 明确拒绝，CI 模板包含 Windows 短测试。

---

## 历史验证（0.1 / 0.2，非当前 API）

# 本次验证

环境：Linux amd64；实际使用 Go **1.22.1**（go.mod 最低 1.22.1），SSH 依赖固定版本，Telnet 为内部实现，无外部 Telnet 依赖。

- `GOTOOLCHAIN=go1.22.1 go test ./...` 通过。
- `GOTOOLCHAIN=go1.22.1 go vet ./...` 通过。
- `GOTOOLCHAIN=go1.22.1 SESSMCP_LONG_TEST=1 go test -race ./... -count=1 -timeout 4m -v` 通过。
- 实际无输出半开 TCP 端点经 JSON-RPC stdio 调用，**110.00350824 秒**返回 endpoint_idle 错误；等待过程中另一个 ping 及时返回。
- stdout 消费者不读取：**3.00 秒**触发独立输出超时，无 stdio 死锁。
- 后续新增阻塞输入超时、静默端点写完后继续输入测试，并再次通过全套短测试与 race。
- 真实 SSH 协议服务验证 exit-status 0/7、双流、增量、后台命令不重复提交、主机密钥校验、交互 shell。
- 新增独立 Telnet 线上字节测试：分包 IAC、字面 IAC、重复协商/拒绝、禁用后重启选项、终端类型与窗口大小、子协商转义/超限/损坏、半截控制序列前的输出、应用写入和协商回复超时。
- SSH / Telnet 交换机模拟器验证模式切换、分页、ANSI、分包提示符、慢速串口式输出。
- `CGO_ENABLED=0` 交叉编译 Linux amd64、Linux arm64、Windows amd64。ARM64 / Windows 产物在本环境仅验证编译与文件格式，未在目标系统运行；CI 模板包含 Windows 短测试。

构建命令与 CI 详见 README.md、scripts/build.sh、docs/ci.yml（模板，未启用 Actions）。日志中的时间是本次实测，CI 重跑允许正常调度偏差，但必须小于 120 秒。

本次现场反馈更新另外验证：SSH 缺失退出状态后保留 transport 并可继续执行；一个 SSH 输入只出现一次线上字节；CR/LF 分别触发 Enter 的模拟终端产生双警告而单 CR 仅一次；延迟输出通过 sess_read 取回；input_id 重试去重、改变输入拒绝、部分发送状态未知时仍不重放；新参数经 MCP JSON 解码与 schema 暴露。仍未连接真实华为设备，具体 diagnose 双警告根因未证实。


2026-11-04 背压与会话更新：

- 删除依赖回显的输入限制及 running=true 的交互背压提示；不主动查询 TCP 队列，依据完整 Write 返回放行下一次调用。
- 真实本地 TCP 套接字缩小发送/接收缓冲，验证发送堵塞后有界超时、断连、unknown 状态及 input_id 去重；net.Pipe 验证阻塞、busy 和恢复后再次写入。
- 验证 8192 字节自定义输入限制、超限不发送、非法配置拒绝、短句柄 s1/s2 关闭后不复用。
- SSH/Telnet 显式设置 TCP keepalive 周期参数 15s；未通过抓包验证探测时序，Windows 未运行实测。
- Go 1.22.1 全量短测试和 race 通过；一次 race 首轮出现既有输出静默计时用例调度抖动，复跑通过，后续 keepalive 更新后的全量 race 也通过。
- CGO_ENABLED=0 的 linux/amd64、linux/arm64、windows/amd64 构建通过。

0.2.0 交互与转义更新（2026-11-04）：

- 空闲会话与活动操作分开计时：默认空闲 30min，可设 idle_timeout=0；验证无活动交互连接不受 110s 限制、配置到期回收、禁用回收，以及活动调用和后台 SSH exec 继续受静默保护。空闲回收使用会话操作锁防止与新调用竞争。
- 关闭保留大量未读输出的会话，不返回终端正文、不推进读游标、不报告正常关闭为错误；MCP 路径验证 isError=false。
- 单次输出默认 8KiB，max_output_bytes 上限 64KiB；验证多次增量读取无丢失/重复、显式 offset 不推进默认游标、非法上限拒绝。
- JSON-RPC 到实际 TCP 字节端到端验证 enter、Ctrl-C/D/Z、Esc、Tab、空 line、原始 CR、可见反斜杠-r、HTML 实体，以及 data_escaped 的 CR、十六进制控制字符和只解码一次行为。
- 验证显式解码的 Unicode、任意字节、引号、八进制及非法转义；按解码后字节限制大小，并跨 data/data_escaped 使用相同 input_id 去重。错误不回显输入内容。
- 验证 busy 未发送输入可以沿用相同 ID 重试；常规静默交互不再重复 hint 或强制 next_action=sess_read。
- Go 1.22.1 全量 race（含 SESSMCP_LONG_TEST=1）通过：真实无输出端点仍在 120s 内经 stdio 返回错误，ping 不被阻塞。最终空闲回收并发保护更新后全量短 race 通过；go vet 与 skill 校验通过。
- 三目标 CGO_ENABLED=0 构建通过。CLI/MCP 使用同一 0.2.0+构建标识；Windows/ARM64 仍仅验证交叉编译，未运行实测。

文件传输和 SSH 转发新增验证：
- 真实 SSH 下 exec / 传统 SCP / auto 二进制往返，含 NUL、非法 UTF-8、CR/LF 与引号路径。
- SFTP 上传、自动下载到临时目录、无覆盖发布；取消传输有界返回。
- local / remote / dynamic / remote_dynamic 实际监听及字节往返、SOCKS5 协商、只读拒绝新建、重连关闭旧监听。
- Go 1.22.1 全量 race 回归、go vet；CGO_ENABLED=0 编译 linux/amd64、linux/arm64、windows/amd64。
- 测试使用本机 SSH 协议模拟服务；未实测厂商嵌入式设备。

2026-11-09 共享 Web daemon、配置与传输更新：

- Go 1.22.1 全量短测试、全量 race 和 go vet 通过；并发修正后再次对 daemon/history/settings/web/mcp 运行 race 通过。
- 两个真实 Agent 子进程在同一个 Web 入口注册；同为 s1 的会话独立路由，只读/解锁操作不串实例。daemon 重启后实例 ID、SSH 连接及任务保留，Agent 退出后名称和历史保留，最后一个 Agent 退出不停止 daemon。
- 实际可执行文件的自动启动测试通过：两 MCP 进程共享一个监听端口，父进程退出后 daemon 继续运行，status 不泄露令牌，stop 生效。8 个并发启动者只得到一个 daemon；私有 IPC 拒绝无令牌请求。
- ~/.keepsess.toml 私有模板原子创建（32 个并发读取者）；未知字段/无效类型/负容量拒绝，复用已有旧默认历史目录。配置区分 Agent 级偏好与 daemon 设置。
- 首次成功 connect 仅提示一次，用 sess_configure(instance_name=...) 命名；失败 connect 不消耗提示，非法或混合实例/会话配置不部分应用。未增加工具。
- 默认发现 17 个工具 / 24752 字节，完整 30 个工具 / 35751 字节（本次 JSON 编码）；tool_profile 切换发送 tools/list_changed，旧接口继续接受调用。
- 二进制 WS 实测：80 条小输出由 19760 字节 JSON 合为 427 字节二进制帧（压缩前、测试数据），原始字节/顺序/编码不变。600 条历史输出合为一个输出帧；超过单快照上限的 240 × 48KiB 原始历史有界续取，无缺口或重复。
- Chromium 实测：1200 条历史只请求一个快照、一次 xterm.write，恢复期间隐藏终端，结束后一次展示；字体刷新传输 0 字节。回归通过只读、输入回执、独立 UTF-8/GBK 解码、并行命令总览、滚动跟随、切换取消和 IP/HTTPS 反代路径。
- CGO_ENABLED=0 交叉编译 linux/amd64、linux/arm64、windows/amd64；运行验证在 Linux amd64，Windows/ARM64 仅验证编译，不宣称目标系统运行实测。

2026-11-09 默认转义工具发现调整：

- 标准集恢复 sess_send_escaped（18 个工具），保持 sess_sendline_escaped 仅在 full 展示；运行时完整 30 工具接口与线上字节语义保持。
- MCP/CLI/settings 回归通过；验证 standard → full → standard 后，send_escaped 可发现而 sendline_escaped 继续隐藏，既有接口仍可调用。
- 初始化说明、配置模板、帮助与内置/分发 skill 同步更新：转义 send 不追加行尾，CR/LF 由调用者显式指定。

## 2026-11-12：紧凑 Web 工作台与独立人类终端

- 主观察页移除命令输入和单任务窗口；连续输出增加来源侧栏与来源/输出流/文本过滤，命令历史默认收起。只投影 ANSI 颜色，原始字节继续保留在历史，MCP 双流合并行为保持。
- 独立浏览器标签页使用复用连接上的 Bash/PTY；明确启动、重新解锁、恢复已有任务、窗口尺寸更新和 TERM 请求均已验证。关闭标签页不结束 shell，不自动重发输入。只读拒绝与 resize 取消关闭共享 transport、其他任务结果未知有独立测试。
- 浏览器设置统一 localStorage，支持字号、主题、滚动历史、高亮、过滤、布局与临时回显；JSON 导入导出采用校验后整体应用，网页不回写服务器高亮配置。
- Go 1.22.1 的 `go test ./...`、`go test -race ./... -count=1 -timeout 4m` 和 `go vet ./...` 通过。纯 Go、CGO_ENABLED=0 的 linux/amd64、linux/arm64、windows/amd64 编译通过。
- Chromium 验证来源分流、UTF-8 分包、文本分包过滤、设置导入导出、独立终端恢复、归档、HTTPS 反代、stream 输入、多实例 daemon、尾部跟随、20 条以上命令与 12000 条历史回放。WebGL 与 DOM 回退高亮、中文字体、搜索、右键复制及 50000 行高亮预算回归通过；测试基于模拟 SSH 端点，未声称实测特定厂商设备。
- Buf FILE 同时对冻结基线与改动前 main 的 Protobuf descriptor 比较通过；新增字段不复用编号，人类终端操作使用独立协商能力。MCP 30 工具、Python 生成方法与两份分发 skill 的接口保持不变。
- 截图使用无真实凭据的 SSH 模拟数据，生成在工作区外的截图目录；不提交本地历史、配置、审计文件或令牌。

## 2026-11-12：统一查找面板与逐行来源时间

- 查找和过滤合并为可收起、可调宽的右侧面板；所有终端页面提供匹配行列表、右键查找和原文跳转。主 SSH exec 视图额外支持限定任务、仅匹配行与任务内部前后 0..50 行上下文。查找、设置、各面板关闭按钮使用带可访问名称和悬停提示的内嵌 SVG 图标。
- 来源栏默认只显示按 task 连续的色带，同 task 的 stdout/stderr 切换不断开；展开显示逐行来源和本地格式的接收时间。Web `binary-v2` 在 64KiB/256 分段预算内保留原事件时间与字节边界，旧格式不变，未知时间不补造；没有修改 daemon Protobuf 字段或 MCP 接口。
- 未筛选逻辑行/16KiB 片段按滚动预算保留，另限 32MiB；查询分批执行，结果列表虚拟化。改条件不重新回放磁盘历史；旧结果、终端重排、屏幕切换和终端释放均有失效/清理处理。正在输入的查询不会被实时状态刷新覆盖，清除过滤会恢复保留的完整输出。
- Go 1.22.1：`go test ./...`、`go test -race ./... -count=1 -timeout 4m`、`go vet ./...` 通过；Web v2 实时/回放协商、时间分段、UTF-8 字节边界和分段上限有独立协议测试。两份分发 skill 一致，Python/MCP 30 工具接口未改。
- Chromium 浏览器回归通过 SSH、Telnet、独立 Bash/PTY 与只读归档的查询/跳转，覆盖任务内上下文、Unicode/Tab、字号重排、备用屏幕切换、右键、跨标签页偏好、图标及无远端输入。WebGL/DOM 回退高亮、滚动跟随、20 条以上命令、1200/12000 条历史回放及多 Agent daemon 回归通过。
- 独立行模型检查覆盖上下文合并、排除条件、保留原始行、首段时间、32MiB/行数上限、过期行拒绝跳转、旧设置迁移和损坏时间分段拒绝。截图使用 SSH 模拟数据，未实测具体厂商设备；结果内容不进入配置导出，查询条件作为用户设置导出。
- 最终 `CGO_ENABLED=0` 的 linux/amd64、linux/arm64、windows/amd64 编译通过；Buf FILE 与冻结基线及本次改动前已发布 main 的 descriptor 比较通过。最终补测终端释放清除旧结果，避免空视图残留来源和查找列表。

## 2026-11-12：来源色带与视口性能修复

- 色带按连续区间绘制在 Canvas 上，随 xterm 当前视口更新；长命令和输出的软折行不拆段。来源详情浮层不改变终端宽度、列数或历史换行，点击只绘制本屏。正文在展开时整体右移以保留行首，右端超出部分收起后恢复。明暗主题分别采用柔亮和深色调色板。
- 连续视图用有界缓冲坐标代替每逻辑行两个 xterm marker/监听器，写入与尺寸变化后线性重算位置，复用定位对象；字体变化保留视口逻辑行。回放阶段先组装/裁剪行模型，再一次写入 xterm，避免逐批重建累计历史。
- 字号滑动事件合并为一次更新，不再反复切换字体测量；来源栏开关跳过设置全量同步、主题失效和查找扫描。默认终端字号 16px，界面小字同步放大，已有用户字号保留。
- Chromium 新增来源栏回归：真实 SSH 的长命令折行交界像素连续，3000 行历史上翻后连续开关 20 次文字/列数/视口完全一致，期间终端写入、resize 和查找扫描均为 0；连续字号输入仅提交最终值，原逻辑行保持；缩短滚动历史后定位与缓冲一致。明暗主题截图使用模拟数据。
- 本机模拟端点的观测值（非跨机器性能保证）：20 次来源栏开关约 30ms，3013 行会话重载约 296ms；12000 条历史回放为一次 xterm 写入。完整 Chromium 回归（含 DOM 回退）、Go 1.22.1 全量测试和 race 通过。
- 最终来源栏/搜索/工作区补测通过，`go vet ./...` 与 linux/amd64、linux/arm64、windows/amd64 的 `CGO_ENABLED=0` 编译通过。未修改 MCP、Python SDK 或 daemon Protobuf 契约。

## 2026-11-12：修正周边界面字号

- 用户澄清需要放大的是周边界面文字。导航、实例/会话信息、工具栏、查找筛选、命令历史、设置说明和状态文字统一采用独立的 13–15px 正文字号；来源栏时间/标签为 12px。终端默认恢复 14px，不覆盖浏览器已有终端字号。
- 设置滑块明确命名为“终端字体大小”。搜索结果虚拟行同步增至 92px，容纳放大后的两行摘要，图标按钮增至 34px。
- Chromium 来源栏、搜索和工作区回归通过，覆盖字号设置与导入导出；最终三平台纯 Go 编译和 JS 语法检查通过。截图在独立目录生成，使用模拟数据。

## 2026-11-12：密集高亮稳定性与输入锁按钮

- 用真实 SSH 模拟输出 `error: xxx statistic failed` 重复铺满视口，复现查找高亮在静止页面仍反复销毁/创建 decoration 的反馈循环；修复前回归明确失败。投影现按缓冲版本、几何、视口、结果版本和主题复用，绘制本身触发的 onRender 不再重建同一高亮。
- 新 Chromium 回归同时覆盖 WebGL 和 DOM：密集关键词/查找、超过 1000 个可见字符匹配的有界绘制、上翻和回到底部、清除查找后均能稳定停止重建；截图实际像素检查关键词颜色。来源栏像素回归扩展到软折行命令与第一行输出的连续交界。
- 实例侧栏桌面宽度 248px；界面字号独立统一缩放，11–18px、默认 13px，浏览器保存/导入导出，旧设置迁移保留终端字号。搜索虚拟行按界面字号同步缩放。
- 右上角“只读”替代旧状态文字和解锁按钮，固定文字、aria-pressed 与按下外观表达当前状态。观察页保持只读；独立输入页等待回执后才松开，锁定立即清空待发送输入/临时回显，切换/断连恢复只读；在途切换禁用按钮，回执超时关闭 WebSocket 后只恢复观察，不重发输入。
- Chromium 全部浏览器项目通过（含中文 IME、反代、设置弹窗、输入恢复、WebGL/DOM 回退、搜索、来源栏和 12000 条回放）；为现有连接管理弹窗将设置测试选择器限定到设置对话框。Go 1.22.1 全量 race、go vet、JS 语法检查及三平台 CGO_ENABLED=0 编译通过。MCP/SDK/Protobuf 接口未修改。

## 2026-11-12：完整染色、已读历史复用与人类 PTY

- 移除关键词/查找的 1000/1024 个固定命中截断，按可见单元格投影，相邻同色区域合并。每批仍限 200 行/32768 UTF-16 单元，大视口分帧完成；颜色历史按 2000 行/65536 段预算复用，返回已浏览视口无需重算规则。
- 修正 native decoration 的释放顺序：先移除全部色块，再释放共享行 marker，避免破坏 xterm 的按行索引。WebGL 在完整批次变化后刷新，并在提交新视口前准备颜色；静止页面不产生绘制反馈循环。
- 连续视图增加页面内存缓存，最多 4 项、合计估算 64MiB，保留逻辑行、字符解码、ANSI 状态和视口。切换回来只请求缓存游标之后的增量；原文不进入 localStorage/偏好导出，刷新、淘汰或 daemon 身份变化后重读。服务端在同一追加文件中复用最近的较小历史游标，避免任意增量游标重复解码段首，仍检查文件身份和大小。
- 空的人类 exec 页面不扫描无关历史；新 Shell 直接使用启动前游标，不再次加载完整目录和旧会话输出。可选 Web capabilities 字段 history_tail_seq 向旧客户端兼容，缺失时客户端沿用旧读取流程；没有新增 Protobuf 字段或 MCP 参数。
- 新建人类 SSH PTY 使用 xterm-256color、ECHO=1、38400 波特率，普通 MCP PTY 维持 vt100、ECHO=0、9600。真实 SSH 协议测试核对双方模式；MCP exec 的非交互 EOF 默认值、stdin 保护和超时语义不变。
- 用通用 REPL 模拟忽略 EOF 后反复打印 prompt 的情形：普通非交互 exec 会提供 EOF；interactive/PTY 保持 stdin、读取不注入终端应答、一次发送只产生一次处理。未获得内部程序，不能声称复现或确定其具体原因；没有自动补发回车、重试或猜测 prompt。
- Chromium WebGL/DOM 检查超过 1024 个可见匹配的逐单元格覆盖、屏幕底部实际像素、3840×3200 大视口的多批染色、滚动回访和清除查找；双 SSH 会话验证 4005 行缓存、增量请求、上翻定位、UTF-8/ANSI 分包续接、无重复输出/输入。新 Shell 首个 prompt 保留，空页面无 replay、新 Shell 无完整 catalog 重载。
- 全部浏览器回归、共享 daemon 多 Agent/归档回归、Go 1.22.1 全量 race、go vet、JS 语法及 linux/amd64、linux/arm64、windows/amd64 的 CGO_ENABLED=0 编译通过。新增历史缓存边界与 16384 次单字符匹配模型检查通过。截图与本地运行状态未入库，两份分发 skill 一致。

## 2026-11-12：内存历史优先显示与后台增量补齐

- 连续视图命中页面缓存时先渲染已读历史并恢复滚动位置，再查询能力及请求新增事件；补齐使用非阻塞状态提示。首次加载及补齐中切走均保存已处理事件游标、解码/ANSI 状态和保留行，返回继续增量读取。
- 页面缓存扩大为最多32会话、估算合计512MiB，维持单会话滚动行数和32MiB内容限制、最近使用淘汰及仅内存保存。
- Chromium 回归阻塞增量响应，验证历史已显示且原上翻位置可用；补齐中切换后不从零重读、不重复输出，中文/ANSI分片保持，网络失败保留缓存且可再次进入补齐，不重发输入。模型覆盖数量/容量/超大项淘汰。
- Web 包完整测试（含 Chromium）、Web 包 race、前端 JS 语法及 git diff --check 通过。

## 2026-11-12：连接管理按账号地址聚合及历史密码

- 浏览器连接管理按用户名、地址、端口和协议跨实例合并，不显示 session；成功连接的最新资料更新当前密码，变化前私有快照保存至 connections/versions。连续相同密码不增加历史，目标和当前跳板均可查看变更记录；人工用户名变更保留旧条目，纯历史身份只读。
- 列表/详情仅返回脱敏资料及历史数量；当前及历史密码只由同源 POST 按需读取，隐藏、切换、关闭即清空页面明文。元数据定时刷新不打断未保存的人工编辑；不改变认证、重连参数或发送终端输入。密码留空保留聚合条目当前值，不回退到较旧来源。
- 新增存储和 API 回归覆盖跨实例/会话合并、端口/协议/用户名隔离、轮换、重复值、清空、分页、取消、私有文件权限、旧格式读取与脱敏；Chromium 普通入口及 TLS IP 反向代理验证合并、旧密码显示/清除、Telnet 补录与零输入重放，历史缓存专项仍通过。
- Go 1.22.1 全量 race、go vet、JS 语法检查及 linux/amd64、linux/arm64、windows/amd64 的 CGO_ENABLED=0 构建通过；最终密码留空边界经 history/web 专项 race 再次验证。两份 skill 同步，私有快照目录加入忽略规则。

## 2026-11-12：命令历史定位闪亮提示

- 点击命令历史定位成功后，仅在命令文字单元格上叠加约1.4秒的淡紫色背景并淡出，重复点击重新触发；软折行、中文宽字符及明暗主题保持正确。减少动态效果偏好下保留短暂静态提示。
- 提示不写入终端数据、历史、缓存或选区，不接收指针事件；滚动/重排同步位置，过期或销毁视图移除。查找和缓存视口恢复沿用原定位路径，不触发命令提示。
- Chromium WebGL/DOM 回归验证长中文命令多物理行范围、输出不高亮、可见及淡出、重复点击、日间配色、滚动及视图切换清理，原文保持一致。查找、来源色带、缓存恢复及模型回归通过；Web 包 race、JS 语法及三平台 CGO_ENABLED=0 构建通过。
