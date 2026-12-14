# keepsess

面向 LLM 的持久 SSH exec / SSH、Telnet 双向流 MCP 工具。纯 Go，最低 Go 版本见 go.mod，发布构建 `CGO_ENABLED=0`，支持 linux/amd64、linux/arm64、windows/amd64。

项目、Go module、MCP 注册名和 skill 名称统一为 **keepsess**，仓库地址为 [zytyan/keepsess](https://github.com/zytyan/keepsess)。工具名继续使用 `*`，句柄继续使用 `s1`、`s2`；安装器直接写入 keepsess 配置，不迁移旧名称。

## Python 自动化 SDK

配套 [Python 库与完整用法](../python/README.md) 复用同一 Go 引擎，提供 31 个 MCP 同名方法、dataclass 点语法结果及同步/异步接口。脚本独立建连，默认加入现有人类 Web 界面。

```sh
python -m pip install ./python
# 或免安装：export PYTHONPATH="$PWD/python${PYTHONPATH:+:$PYTHONPATH}"
# 未将 keepsess 加入 PATH 时：export KEEPSESS_BINARY=/path/to/keepsess
```

## 启动

```sh
keepsess help
keepsess serve
keepsess serve --log /private/path/audit.jsonl
keepsess version
keepsess mcp-skill
keepsess install-skill --dir ./keepsess-skill
```

无子命令只显示帮助；stdout 专供 MCP。配置示例：

```json
{"command":"/path/to/keepsess","args":["serve"]}
```

当前 API 契约为 `2`（`initialize._meta.api_contract` / `list.api_contract`）。服务端工具名删除 `sess_` 前缀，例如 `exec`、`connect`，客户端自动加名前缀后为 `keepsess_exec`、`keepsess_connect`。旧 `sess_*` 不再可调用；升级后刷新 tools/list、重装 skill，并把 Python 方法改成 `client.exec()` / `client.connect()`。Python `close(session="s1")` 关闭一个会话，`close()` 无参数保持关闭整个客户端的生命周期语义。daemon Protobuf 契约未变。

0.3 API 保留完整 31 个工具（含 help、restore、rename、task_rename），`tools/list` 统一展示全部 31 个工具及完整参数说明。CLI version 与 MCP initialize 暴露相同的版本和 Git 构建标识。**这是接口迁移**：旧 interact、read、address/user/key_file、wait/waitfor/timeout、input_id 等参数不再使用；重新获取 tools/list 并安装新版 skill。

## 命名连接 profile

在 `~/.keepsess.toml` 中显式定义配方，Agent 启动时读取：

```toml
[profiles.server]
protocol = "ssh"
host = "server.example"
port = 22
username = "operator"
keyfile = "~/.ssh/id_ed25519"
mode = "exec"

# 可选跳板；近端在前，每跳单独认证/主机校验，最多 8 跳。
# [[profiles.server.ssh_jumps]]
# host = "bastion.example"
# username = "operator"
# keyfile = "~/.ssh/id_ed25519"
# port = 22

[profiles.switch]
protocol = "telnet"
host = "switch.example"
port = 23
mode = "stream"
```

调用 `connect({"profile":"server","mode":"exec","name":"prod"})`，或 Python `client.connect(profile="server", mode="exec", name="prod")`。每次显式调用都创建新 session，不恢复旧连接/终端状态，不重放输入。`initialize._meta.available_profiles` 和 `list.available_profiles` 仅返回名字；未知引用错误也给出可用名字，但不会断言进程重启。最多 64 个 profile，名字 1..64 ASCII alphanumeric/._-，首位 alphanumeric，区分大小写，`last` 保留且不提供“最近一次”选择。修改配方后需重新启动相应 Agent；daemon 重启不加载到已有 Agent。

每个配方必填 protocol/host/port/mode，SSH 必填 username；目标 password/keyfile 可在配方或本次 connect 中提供。调用必须显式传入与配方一致的 mode。profile 不可与 protocol/host/port/username/ssh_jumps/主机校验参数混用，防止无意改变目的地；可同时传 name、顶层配置以及目标 password/keyfile/key_passphrase。目标/跳板的 keyfile、known_hosts 支持 `~/`。配方不存私钥内容或私钥口令；目标口令按调用提供，跳板需使用密码或不需要口令的密钥。配置存在 profile 时 Unix 权限须为 0600；可选目标/跳板 password 是本地明文，不得发布配置。

profile 与 Web 连接资料分开，不自动将历史资料或人工补录、未验证的 Telnet 凭据转换为配方。Telnet 配方不接受目标 SSH 凭据，登录仍由明确的终端输入完成。

## 错误与分页的下一步

未知/缺失参数直接返回正确字段、适用时的默认值/范围以及最小调用示例，校验失败不执行操作。`max_output_tokens` 只提示使用字节参数，不自动换算或接受错误拼写。session/handle 都是单一引用入口，接受各自固定 ID 或当前名字；name 只负责起名/改名。

`busy` 的 guidance 区分同步 exec 竞争与其它操作竞争；先让活动调用返回，再决定下一步，禁止 busy 循环发 exec。任务容量不足时先 task_list，再等待或释放完成且无活动操作的记录。

`output_limit` / `scan_limit` 的 `next_action` + `next_arguments` 是续读提示，不会自动执行。增量调用继续 read_available；read_history/read_tail 继续 read_history(offset=end)，不误切增量游标。过滤/编码选项与最小页面要求会保留。start/end 是原始字节偏移，more 表示尚有未读保留字节；dropped_bytes 表示不可恢复的历史缺口，继续读取不能补回。不得因分页重新执行命令或发送输入。

## 人类 Web 终端与持久历史

`keepsess serve` 默认加入每用户共享 daemon，由 daemon 提供离线打包的 xterm.js 界面，默认监听 `127.0.0.1:8765`。支持桌面端近期稳定版 Chromium 内核浏览器（Chrome、Edge）。

浏览器侧栏新增“连接管理”，跨活动及归档实例查看成功连接的资料。列表以用户名与地址为主，不显示 session；同一用户名、地址、端口和协议跨活动/归档实例合并为一个条目（主机名忽略大小写，用户名区分大小写，不合并 DNS 别名）。最新成功连接更新当前资料和密码，失败不覆盖；密码变化保留旧版本及记录时间，重复相同值不重复增加历史。成功重连更新最近成功时间。详情包括协议、模式、地址、端口、用户名、密钥文件路径、主机校验设置及全部 SSH 跳板。目标及跳板的当前密码和历史密码默认隐藏，勾选“显示密码”才经同源 POST 单独读取；取消勾选、切换记录或关闭窗口后清除页面明文，显示状态不保存。

连接管理打开时定期刷新元数据；检测到变化后刷新条目并重新隐藏密码，不打断尚未保存的人工编辑。底层兼容原有实例/session 文件，变化前的资料另存于 `connections/versions/`；旧版本已覆盖而未保留的密码无法补回。

连接资料位于 `[history] dir` 下的 `<instance>/connections/`，目录 0700、文件 0600，**密码在本机文件内明文保存，无主密码加密**；不保存私钥内容或私钥口令。关闭会话、进程退出及 daemon 重启后仍可查看。旧实例未记录的资料不会从终端历史反推。即使关闭 Web 注册或 daemon 暂时不可用，新成功连接仍尝试保存私有连接资料；保存使用有界异步队列，失败会报告，不能将连接成功视为资料已落盘。容量保护沿用 history.max_bytes 的启动基数语义，人工补录不构成严格多进程配额。

Telnet 可在详情中补录目标用户名和密码，标注“人工填写，未验证”。密码输入留空保留原值，可显式勾选清空。改用户名后原用户名资料保留为只读历史条目。补录仅更新资料，不改变当前连接或 `reconnect` 参数，不向终端发送输入；Telnet 建连不表示登录成功。此功能不提供从记录发起连接、自动登录、导出或删除入口。凭据不进入 localStorage、浏览器设置导出、MCP 结果或普通历史事件；不要发布连接资料文件。

网页“设置 → 外观与终端 → 退格键发送”可选择保持终端默认（默认值）、BS（0x08）或 DEL（0x7F）。Telnet 写入退格后，若当前画面未见光标回退，网页可提示选择退格模式。提示仅供人工判断，不重发按键。可手动选择 BS 或 DEL；配置仅改变无修饰 Backspace 按键，组合键、粘贴和 IME 输入保持原样。设置立即作用于当前浏览器所有网页交互终端，支持刷新保留、跨标签页同步及设置导入导出，不改变 MCP send 的原始字节语义。

网页“本地回显”仅以半透明文字预览输入，不进入终端输出缓冲、复制内容或输出历史。当前终端收到任意非空远程输出字节时，清除全部预览，再显示远程原文，不匹配内容；无关日志、控制序列或分包字符也会清除预览。关闭回显、锁定、切换、断连或发送失败时也会清除。预览不改变发送内容，不自动重试；开启时密码输入同样可见。

界面使用非衬线字体，终端使用 JetBrains Mono（英文）与 Noto Sans SC（中文）；字体内嵌，无需 CDN 或本机安装。终端字号可在设置中调整为 10–24px，默认 14px。导航、工具栏、查找和设置等周边界面可通过“界面字体大小”统一调整（11–18px，默认 13px，各层级按比例缩放），与终端字号独立。实例侧栏在桌面宽度为 248px。

网页支持夜间（默认）、日间和跟随系统三种主题，选择保存在当前浏览器。默认使用离线 WebGL addon 渲染，初始化失败或上下文丢失时回退 DOM，不重放输入/输出。Ctrl+F 打开统一查找面板，列出当前终端已加载内容的匹配行，点击可跳转原文；不会搜索未加载磁盘归档。所有终端页面（含 SSH、Telnet、独立交互终端和归档）都有相同入口。当前 session 使用选中背景和辅助文字区分。右上角“设置”的“关键词高亮”可启停高亮、编辑规则、预览、调整优先级或恢复默认。默认高亮错误、警告、明确上下文中的链路状态、IPv4、MAC 和接口名；颜色仅辅助阅读，不代表执行/认证成功。

自定义支持关键词或浏览器原生 JavaScript Unicode 正则、大小写、前景/背景色及覆盖远端 ANSI 颜色。规则从上到下优先，默认保留远端已有颜色。匹配终端解析后的可见文字，支持终端折行，不跨实际换行；备用屏幕（例如全屏程序）不应用高亮。原始历史、复制内容和 MCP 输出不变。每批扫描最多 200 行、32768 个 UTF-16 单元（64KiB），大视口分帧补齐，匹配数量按可见单元格约束，不再固定截断为 1024 个；相邻同色区域合并绘制。已浏览颜色在 2000 行/65536 段历史缓存预算内复用，当前视口优先保留，文本或几何变化后失效。默认规则、自定义规则与关键词匹配统一使用浏览器原生正则，规则编译后复用。所有终端共用一个 Worker，队列最多 32 项，每终端最多一个待处理扫描。引擎启动时限 10 秒、计算时限 1 秒，超时暂停高亮，修改规则或重新应用后恢复。不引入 WASM、CDN 或新 Go 依赖。浏览器校验本地设置结构、容量和表达式语法。

点击“应用预览”临时应用当前编辑，关闭窗口撤销未保存预览。“保存到浏览器”将规则写入 localStorage，不修改 `~/.keepsess.toml`。首次无本地高亮时，以服务端规则为初值。规则最多 32 条，表达式最多 512 字节。主题、终端与界面字号、滚动历史、回显、查找/过滤、查找面板宽度及来源栏偏好统一保存在 `keepsess.preferences.v1`，同源标签页即时同步；独立浏览器使用“配置管理”导入导出 JSON。导入最大 64KiB，校验通过后整体应用；不支持的版本或无效规则保留旧设置。导出不包含结构化认证、终端历史或解锁状态；查询条件属于设置，会一并导出。实例名称仍由服务端保存。

端口占用时依次尝试后续 100 个端口，再由系统分配。实际入口写入 stderr，
模型可以从 `initialize._meta.web` 或 `list` 的 `web` 查询 URL 和历史记录状态；stdout 仍只输出 MCP。

右上角按钮文字固定为“只读”，按下表示只读、松开表示输入启用；SSH stream、Telnet 的主页面及独立输入页均可点击切换，收到解锁回执后才允许输入。锁定立即清除待发送输入和临时回显，切换/重连恢复只读。SSH exec 主页面和归档的按钮保持按下并禁用；解锁不修改会话级 `read_only`，该保护开启时按钮仍禁用。

主页面默认只读；SSH stream 和 Telnet 可显式解锁后直接输入，操作原会话并与其他操作者共享输入。SSH exec 主页面保持只读，点击“新建 Shell”在当前页打开人类会话。主页面不保留命令输入框或单任务窗口。左侧列出稳定 `sN` 和当前别名，保留已关闭会话。SSH exec 输出按事件顺序缝合进单窗口，命令使用低强调提示行，历史命令默认收起，点击历史条目定位当前显示范围中的命令，并对命令文字显示约 1.4 秒的淡紫色背景提示后淡出，便于快速找到落点；重复点击会重新触发。提示覆盖软折行，适配明暗主题，不改变终端内容、选区或输入。

输出左侧默认只显示窄色带，点击可整栏展开任务、输出流与每个显示行的时间，再次点击收起。详情浮在当前屏幕左侧，不挤窄终端或触发历史换行；展开时文字整体向右显示，保留原换行宽度；右端超出部分在收起后恢复，文字行首保持可见。色带使用 Canvas 随终端当前视口绘制，软折行不断开。暗色使用柔亮色、亮色使用深色调色板。同一 task 的连续输出共用稳定颜色，stdout/stderr 切换不断开；命令与其连续输出连接；换任务、完成边界和过滤省略处以圆角和间隔断开。软折行继承逻辑行的来源和时间。这里的“程序”指命令/task，不推断远端进程树；PTY 显示混合，缺少可靠标识的记录显示未知。

SSH stream/Telnet 主页面及独立输入页也显示窄色带；点击色带或“接收时间”展开，仅显示时间。时间跟随普通/备用屏幕及内存会话缓存；同一屏幕行被后续输出更新时显示最新接收时间，缺失时间显示未知。展开和收起不改变终端列数、历史内容或选区。

时间显示浏览器当地的 `HH:mm:ss.SSS`，悬停查看完整日期、时区和来源。exec 连续视图中，它是该逻辑行首个内容字节对应的 keepsess 接收时间，不是远端程序日志时间；同一个接收事件中的多行可有相同时间。Web `binary-v2` 批次保留原事件时间和字节边界，每批最多 64KiB 原始数据、256 个分段；旧格式继续兼容，缺失时间显示未知，不能以回放时间补造。

右上角查找图标、Ctrl+F 与右键菜单共用一个可收起的右侧面板，默认宽 400px，可在 280..560px 内调整。匹配列表逐逻辑行显示，高亮关键词，同一行多处命中合并计数；点击或键盘选择后跳转原文，不发送输入，也不自动聚焦可输入的终端。支持区分大小写，右键可查找所选内容或限定当前任务；多行选中内容使用首个非空行。关闭面板保留条件，清除查询会移除命中标记。

查找面板的“任务范围”默认折叠，摘要显示全部任务或已选数量；展开后可多选任务，点击“取消任务选择”恢复全部任务，不清除查询文字及其他过滤条件。

主 SSH exec 连续视图支持指定任务、输出流、人类终端和排除文本，并可勾选“仅显示匹配行”。前、后上下文分别为 0..50 行，默认 0；在命中任务内部取上下文，不混入其他并发任务，且上下文仍遵守流和排除条件。重叠上下文合并，省略区显示分隔提示。普通定位模式的任务范围只限定命中，不裁剪其他任务；只有仅匹配模式才按任务范围裁剪。stream/Telnet 和独立终端提供匹配行列表、定位与右键查找，保留原有终端画面，不启用按行裁剪。

SSH exec 连续视图与 SSH stream/Telnet 共用当前页面内的历史缓存，最多 32 项、按估算合计 512MiB 淘汰。stream/Telnet 保留终端实例、普通/备用屏幕、上翻位置及字符解码和 ANSI 解析状态，避免切换时从头读取；连续视图保留已读行和视口；再次进入先显示内存历史并恢复滚动位置，再从已处理游标后台补齐新增事件；补齐中切换会话也保留已处理进度，stream/Telnet 返回后保持只读，新增内容补齐前不可解锁。原文仅驻留内存，不写入 localStorage 或配置导出；刷新页面、缓存淘汰或 daemon 身份变化后重新读取。已浏览的染色结果也有有界缓存，返回同一视口时复用；文本、字号或规则变化后失效。密集匹配按当前屏幕分批完成，邻接相同颜色合并，不再按 1000/1024 个命中截断。

查找与过滤都在浏览器保留的未筛选行缓存上进行，不为修改条件重新拉取全部历史。连续视图按滚动设置保留逻辑行/16KiB 片段，另设 32MiB 字节上限；超出时淘汰最旧内容并提示查询范围缩减，不代表磁盘原始历史丢失。查找分批扫描、可取消，列表虚拟化；未完成行随新数据更新。行被淘汰、交互程序覆盖或备用屏幕切换后，旧结果失效并刷新，不跳转到其他内容。

普通复制不含来源和时间，右键“复制（带来源）”可附加这些信息。过滤、高亮、色带和时间只改变显示，不修改原始历史、MCP 输出或读取游标。

连续视图保留 ANSI 颜色，隔离每个 task/输出流的控制序列，忽略清屏、光标和备用屏幕切换，避免覆盖其他程序输出。不同来源在半行处交错时插入显示换行以明确来源，不推断远端全局写入顺序。原始 PTY 屏幕在独立人类终端保留完整行为。

SSH exec 会话点击“新建 Shell”，会在当前页打开独立登录 Bash/PTY（xterm-256color，启用 ECHO）。每次点击分配独立的 shN，侧栏可切换和恢复，MCP 会话及任务列表对 AI 隐藏这些终端。各终端共用原 SSH 传输，受其 read_only 约束；切换、刷新或关闭网页会恢复只读，显式结束尝试 TERM。SSH stream 和 Telnet 仍操作原会话。

交互程序若忽略 stdin EOF，可能反复输出 prompt；这不等于工具重复发送输入。普通 `exec` 默认非交互并发送 EOF，需交互的程序应显式设置 `interactive=true`，需要终端时同时设置 `pty=true`，用 `collect_output=false` 先取得 handle，再通过 handle 读写。读取不自动发送终端查询回复或补发回车，`task_close_stdin` 才显式结束交互输入。未实测某内部程序时，不能仅凭 prompt 循环断定其具体原因。

停在终端尾部时自动跟随新输出，向上滚动后保持阅读位置；新任务不重建终端、不切换视图。连续输出共享整体滚动历史，默认 **5000 行**，可设为 100..50000 行；磁盘历史独立保留。WS 实时更新和断线补齐不消耗 MCP 输出游标、不重放输入。

每个用户只运行一个共享 Web daemon；首个 `keepsess serve` 自动启动，后续进程主动连接同一入口，不各自监听端口。
daemon 空闲时继续运行，页面列出本用户所有活动实例及 PID，也保留退出实例的归档。
SSH/Telnet 和任务仍在各自 Agent 进程里；daemon 重启后自动注册和补齐观察，不恢复已退出进程的连接，也不重发命令/输入。
本机通信使用随机令牌认证的 WebSocket，令牌只保存在 `~/.keepsess/daemon.json`（0600）；浏览器不持有该令牌。

配置统一从 **`~/.keepsess.toml`** 读取，首次启动生成默认文件（0600）。Agent 命令固定为 `keepsess serve`；升级后重启 MCP 进程即可加入共享入口并发现全部 31 个工具：

```toml
# 可选：AI 输入审计；历史包含终端原始输入，密码也可能被保留。
# audit_log = "~/keepsess-audit.jsonl"

[web]
enabled = true
listen = "127.0.0.1:8765" # 端口占用时自动重试，0 表示系统分配。
base_path = "/"         # 保留反代前缀时设为 /keepsess/；剥离前缀时保持 /。
public_url = ""         # IP/localhost 无需填写；DNS 入口填 https://host/keepsess/。

[history]
dir = ""               # 默认 ~/.keepsess/history；检测到旧默认目录则继续使用。
max_bytes = 0          # 容量保护；0 不限，不自动删除。
```

`web.enabled=false` 禁用本进程的 Web 注册与终端持久历史，但仍保存成功连接的私有连接资料；已运行的共享 daemon 继续供其他进程使用。
除可即时生效的 `web.appearance` 外，Web/history 设置由 daemon 启动时读取，修改后执行 `keepsess daemon stop`；活动 Agent 会重新启动并注册，也可由下一次 `serve` 启动。
改变 `history.dir` 后，已有 Agent 仍持有旧目录，需重启这些 Agent 才能迁移；不会移动或删除原有文件。
`audit_log` 在每个 Agent 启动时读取。旧配置中的 `[tools] profile` 仅兼容读取并忽略，无需手动修改即可升级。旧 Web/history 命令行参数已移除；`--log` 仍作为审计兼容覆盖。

```sh
keepsess serve          # 启动 MCP，自动加入共享入口
keepsess daemon status  # 查询实际 URL/状态，不输出内部令牌
keepsess daemon stop    # 停止当前 daemon；活动 Agent 可自动拉起并重连
keepsess daemon run     # 前台运行，用于诊断；日志默认 ~/.keepsess/daemon.log
```

实例首次连接成功会提示 AI 调用 `configure({"instance_name":"当前任务名称"})`，不用传 `session`。
实例名允许 1..64 个可见 Unicode 字符，显示在活动/归档列表；不改变稳定 `instance_id`，不同实例可重名。
实例下拉列表的编辑图标可独立设置人类名称，活动和归档均支持，刷新或 daemon 重启后保留。人类名称优先显示，AI 名称在下方展示；清空后恢复显示 AI 名称。活动实例优先于归档，页面显示活动状态与本地时间。
未产生 session 记录的实例隐藏；连接失败也算记录。正常退出后清理已完整写入的空实例目录，异常退出仅在确认写入者结束且历史完整时有界清理，无法确认则保留。会话按已连接/连接中、已关闭/断开、首次连接失败排序；失败记录默认折叠，排序不改变当前选择。
全部 31 个工具统一通过 tools/list 可发现，每个工具携带完整参数说明，无需切换发现分组。
`send_escaped` 只解码一层转义，不追加行尾；需要 CR/LF 时在 data 中明确指定。`sendline_escaped` 解码后追加一次配置的行尾。
`help` 提供可选的流程参考；配置查询可用 `configure({"session":"s1"})` 或 `get_config`。

历史写入 `<history.dir>/<instance_id>/`，目录/文件在支持的平台使用 0700/0600；会话关闭、任务淘汰不删除历史。
日志保存命令/cwd、原始终端输入和输出，**终端中输入的密码也会保存**；普通历史日志不写入连接认证参数、私钥或结构化 env 字段；成功连接的目标及跳板密码仅写入上述独立私有连接资料。
历史与 AI 审计相互独立。历史不自动删除，需手动清理不再使用的实例目录；不要发布历史、内部令牌或本地配置。
异步写盘约每秒同步一次，异常退出可能丢失尚未同步的尾部记录；归档目录索引从完整日志重建。
实时输出使用二进制 WS 帧，连续小输出最多合并 20ms / 64KiB，并协商压缩；低频状态与回执保留 JSON。
历史使用压缩批量快照，按会话/任务选择输出，保留已协商的事件时间边界，批量写入 xterm 后一次展示；大归档会内部续取有界快照，不逐条动画回放。
字体文件带内容指纹并使用长缓存，程序与状态接口保持更新。记录队列、浏览器队列和内存滚动历史均有界，慢消费者断连后从历史补齐，不重发输入。

页面资源、API 和 WS 均使用浏览器当前地址的相对路径，访问入口应以 `/` 结尾。
IP（IPv4/IPv6）或 localhost 入口支持不同的外部端口，不必配置 `web.public_url`；HTTPS 在反代终止、后端走 HTTP 也支持。
反代需转发 WebSocket Upgrade，并原样保留浏览器的 **Host（包括端口）**；Nginx 可用 `proxy_set_header Host $http_host;`，避免 `$host` 丢失非默认端口。
WS Origin 与浏览器可见的主机/端口匹配，HTTPS 页面自动使用 WSS；不会盲信 `Forwarded` / `X-Forwarded-*` 改写访问地址。
DNS 域名仍需通过 `web.public_url` 显式声明；代理改写 Host 时也可用该参数声明外部 Origin。此外该参数用于让 MCP 展示外部入口；未配置时 MCP 返回实际本机监听 URL。
本机入口免登录；对外监听通过 `web.listen` 显式设置，对外认证由反代负责。
服务校验 Host/Origin，Web 只读开关用于防误输入，不代替身份认证。
容量保护按启动时现有文件加本实例新增日志计算，多进程共用目录时不作为严格的全目录磁盘配额。
Web 启动失败不阻止 MCP 启动，`web.error` 会报告原因。

可选浏览器验收（需本地 Node.js、Playwright 和 Chromium，不影响正常 Go 构建）：

```sh
KEEPSESS_BROWSER_TEST=1 go test ./internal/web -run 'TestBrowser' -v
# 可用 KEEPSESS_NODE 指定 node 路径，PLAYWRIGHT_MODULE 指定已安装的 playwright 模块路径。
```

## 一键安装到客户端

MCP 标准规定 JSON-RPC、stdio、tools/list/tools/call 和 JSON Schema 工具描述；全部 31 个工具由客户端连接后按需发现，不需要逐个安装或切换发现分组。但 MCP 配置文件和 skill 发现目录由客户端决定，因此安装器按客户端适配。

```sh
# 默认：当前项目的 Claude Code .mcp.json
keepsess install

# 可指定目标 MCP 配置文件，自动识别常见路径或格式
keepsess install .cursor/mcp.json
keepsess install .vscode/mcp.json
keepsess install .codex/config.toml

# 显式选择客户端；省略文件时使用下表默认路径
keepsess install --client cursor
keepsess install --client vscode
keepsess install --client codex
keepsess install /path/to/custom.json --client claude

# 只预览；不创建目录或文件
keepsess install --client codex --dry-run

# 自定义二进制管理目录和 skill 目录
keepsess install /path/to/config.json --client json --dir /private/keepsess --skill-dir /path/to/skills/keepsess
```

`[FILE]` 指目标客户端配置，不是待安装的可执行文件。安装器会：

1. 复制当前运行的 keepsess 二进制到项目 `.keepsess/bin/<内容哈希>/`，配置使用该文件的绝对路径和 `serve` 参数；之后可移动或删除原下载文件。新版本放到新目录，不覆盖仍在运行的 Windows exe。
2. 合并名为 keepsess 的服务项，保留其他服务、字段及注释；已识别的 keepsess serve 项只更新程序路径，保留自定义 args（包括审计）、env、启停和授权设置。Codex 新建项设置 tool_timeout_sec=120，以容纳服务端 115s 硬上限；已有设置不更改。
3. 安装二进制内嵌的完整 SKILL.md；改动已有配置或 skill 前生成同目录、0600 权限的 `.keepsess-backup-*` 备份。相同版本重复安装不改内容，也不反复备份。
4. 先校验、后落盘，配置最后写入；失败则回滚已经修改的文件。现有同名服务不是 keepsess serve 时拒绝覆盖。配置锁避免同时安装覆盖，规划后检测到文件被其他程序改动会拒绝写入。

| `--client` | 默认配置文件 | 配置结构 | 默认项目 skill |
|---|---|---|---|
| claude | `.mcp.json` | `mcpServers.keepsess` | `.claude/skills/keepsess/SKILL.md` |
| cursor | `.cursor/mcp.json` | `mcpServers.keepsess` | `.cursor/skills/keepsess/SKILL.md` |
| vscode | `.vscode/mcp.json` | `servers.keepsess`，type=stdio | `.github/skills/keepsess/SKILL.md` |
| codex | `.codex/config.toml` | `[mcp_servers.keepsess]` | `.agents/skills/keepsess/SKILL.md` |
| json | `.mcp.json` | 通用 `mcpServers.keepsess` | `.agents/skills/keepsess/SKILL.md`，客户端需支持此发现目录 |

默认作用域是项目，不扫描或修改所有客户端的全局配置。指定标准 `.cursor/.codex/.vscode` 目录内的文件时，会以其上一级作为项目根；其他自定义位置以配置所在目录为根。要安装到全局配置或自定义 profile，可指定完整路径，并用 `--dir/--skill-dir` 明确管理和 skill 位置；不会修改 PATH。新建或更新配置文件使用 0600，二进制使用 0755，skill 使用 0644。

JSON/JSONC 合并保留注释、尾逗号与其他字段；TOML 对已识别服务只替换 command 字符串，其余字节保持不变。不能无损扩展的特殊 TOML 布局（如已有 inline mcp_servers 表但尚无 keepsess）会在写入前报错，需先转为普通表。安装目标为目录、符号链接、非法配置或重复 JSON key 时拒绝写入。异常退出遗留 `.keepsess-install.lock` 时，应确认没有安装进程后再处理该锁文件。

安装不会启动后台服务、替你连接设备、修改客户端权限或自动批准工具。重新加载客户端 MCP 配置，并完成客户端自己的项目信任/授权；旧连接属于旧进程，不会迁移。文件落盘和 stdio 握手已验证，不等于验证了每种客户端 GUI 的信任流程。生成的配置包含机器本地绝对路径，不适合直接作为跨机器配置提交；备份可能包含其他服务的秘密，不要发布。

格式参考：[MCP 工具标准](https://modelcontextprotocol.io/specification/2025-11-25/server/tools)、[Claude Code MCP](https://code.claude.com/docs/en/mcp)、[Cursor MCP](https://cursor.com/docs/mcp)、[VS Code MCP](https://code.visualstudio.com/docs/agents/reference/mcp-configuration)、[Codex MCP](https://developers.openai.com/codex/mcp)。Skill 目录参考：[Claude](https://code.claude.com/docs/en/skills)、[Cursor](https://cursor.com/help/customization/skills)、[VS Code](https://code.visualstudio.com/docs/agent-customization/agent-skills)、[Codex](https://learn.chatgpt.com/docs/build-skills)。

## 文件传输与 SSH 隧道

文件传输与隧道复用既有 SSH 连接（exec/stream 均可，支持跳板），Telnet 不支持。路径中的“本机”指 keepsess 所在主机，不一定是浏览器或 Python 调用方所在主机。

`get_file(session, src, dst?)` 下载，`put_file(session, src, dst)` 上传单个普通文件。`backend` 为 auto（默认）、sftp、scp 或 exec；auto 仅探测后端可用性，已启动的传输不重试。`overwrite=false` 默认禁止覆盖，不递归、不续传，传输预算 110s；不使用 PTY 或 Bash login 包装。上传在目标旁暂存后发布，失败/未知结果可能留下 `temporary_path`。SFTP 无覆盖发布需要 hardlink 扩展，覆盖需要 posix-rename。取消可能关闭共享 SSH transport，应检查同连接任务的未知结果，不自动重放。

`tunnel_open` 的 `type` 支持 local、remote、dynamic、remote_dynamic。local/dynamic 在 keepsess 本机监听，从最终 SSH 服务器连接目标；remote/remote_dynamic 在 SSH 服务器监听，从 keepsess 本机连接目标。dynamic 两种模式仅支持 SOCKS5 CONNECT；local/remote 必须提供 `target_host` 和 `target_port`。`bind_host` 默认 127.0.0.1，`bind_port` 默认 0 自动分配，远端绑定受 SSH 服务器 GatewayPorts 限制。返回 `listen_address` 与独立隧道 handle，后者不是 task handle。

每会话最多 16 个监听，全局 64 个，每监听最多 64 个连接。`tunnel_list(session)` 查询，`tunnel_close(session, handle)` 关闭监听及连接。断连/重连关闭旧隧道，不自动恢复。read_only 禁止上传和新建隧道，允许下载，已有隧道流量继续。

## 工具

发送工具默认发送后等待并收集未读输出；`collect_output=false` 时仅发送。`read_history` 是有输出预算的保留历史读取，并非一次返回全部输出。工具名已改为 `send_text`、`sendline_text`、`read_history`；旧工具名不再注册，更新后需刷新客户端 tools/list。

| 旧名 | 新名 |
|---|---|
| send_raw | send_text |
| sendline_raw | sendline_text |
| read_all | read_history |

| 工具 | 参数与用途 |
|---|---|
| help | 无参数列目录；topic 查询工具/主题，topic+parameter 查询单个参数，query 搜索短摘要；limit 默认 3、最大 5 |
| connect | 每次必填 mode。显式 profile 时与配方模式一致，直接连接还必填 protocol、host、port；SSH 还必填 username，password/keyfile 至少一个（可同时提供）；可选 SSH 主机校验、ssh_jumps 和顶层配置 |
| rename | session、name；更新会话别名，稳定 sN ID 保持有效，不重建连接 |
| task_rename | handle、name；更新任务别名，稳定 taskN ID 保持有效，不消费输出 |
| restore | instance_id，空实例显式恢复原实例及离线会话，保留 Web 历史 |
| reconnect | session；显式重建连接，复用原参数与当前配置、保留句柄、丢弃旧输出，不重放输入 |
| configure | session、顶层配置字段；原子更新出现的字段，其余不变；或仅传 instance_name 命名实例，不与会话配置混用 |
| get_config | session；有效配置、单位、说明和平台能力，不包含认证秘密 |
| list | 无参数；列出连接和 exec 状态 |
| exec | session?、command、name?、login?、cwd?、env?、interactive?、pty?、collect_output?、timeout_ms?、term_on_timeout?、其他顶层配置?；SSH exec，独立 timeout_ms 等待协议完成，忽略 read 超时与 end_pattern |
| send_text | session 或 handle（二选一）、data、collect_output?、其他顶层配置?；发送文字并默认收集输出，不解析转义 |
| send_escaped | 同上；显式解码一层转义再发送 |
| sendline_text | 同 text，追加一次配置的 line_end |
| sendline_escaped | 同 escaped，追加一次配置的 line_end |
| read_available | session 或 handle（二选一）、其他顶层配置?；立即读取未读数据，不等待 |
| read_until | session 或 handle（二选一）、其他顶层配置?；按匹配、超时等条件结束读取 |
| read_tail | session 或 handle（二选一）、lines?、其他顶层配置?；最后 N 行，默认 20，不移动增量游标 |
| read_history | session 或 handle（二选一）、offset?、其他顶层配置?；立即分页读取保留历史，不移动增量游标 |
| task_list | session?；列出保留任务，不消费输出 |
| task_status | handle；任务状态、退出信息和 stdin_open |
| task_wait | handle、timeout_ms?、term_on_timeout?、其他顶层配置?；等待任务完成并收集增量输出 |
| task_signal | handle、signal；请求 SSH 信号，不保证退出 |
| task_release | handle；释放已完成且无活动操作的任务记录 |
| task_close_stdin | handle；向 interactive 任务发送 SSH stdin EOF，不消费输出、不关闭连接 |
| close | session；关闭并丢弃该连接和缓冲，不返回终端正文 |
| close_all | 无参数；关闭并丢弃全部连接和缓冲，不返回终端正文 |
| get_file | session、src、dst?、backend?、overwrite?；下载一个普通文件，自动创建缺失的本机父目录，省略 dst 时返回本机绝对临时路径 |
| put_file | session、src、dst、backend?、overwrite?；上传一个普通文件，受 read_only 保护 |
| tunnel_open | session、type、bind_host?、bind_port?、target_host?、target_port?；建立 TCP/SOCKS5 CONNECT 监听，受 read_only 保护 |
| tunnel_list | session；列出隧道句柄、监听地址和活动连接 |
| tunnel_close | session、handle；关闭隧道监听及其连接，handle 为隧道句柄 |

工具发现直接提供完整工具说明及每个适用参数的语义、默认值、取值范围、互斥关系、执行与转义边界，包括 ssh_jumps 内嵌字段；模型获得工具定义后即可构造调用，无需先查 help。发现与 `help` 使用同一套内置定义，只隐藏该操作不适用的配置参数。`help` 继续提供可选的流程参考和排障查询：

```text
help()                                            # 简短主题目录
help(query="RPC 超时")                            # 默认最多 3 条搜索摘要
help(topic="timeouts")                             # 一个操作主题
help(topic="exec")                            # 一个工具的详细 schema
help(topic="exec", parameter="env")           # 仅一个参数
help(topic="configuration", parameter="line_end") # 配置默认值/协议差异
```

内置主题包含 connections、profiles、tasks、timeouts、ssh_jumps、naming、exec_environment、interactive、read_only、output、configuration，也接受全部工具名作为 topic。query 与 topic/parameter 互斥，parameter 必须配合 topic。搜索使用固定代码的关键词/标题/正文匹配及中英文关键词映射，不调用模型、向量库、网络或本地文件，也不搜索会话输出/凭据；query 最长 512 字节，最多处理 16 个搜索词，limit=1..5，每条摘要最多约 220 字符。无匹配明确返回 matched=false；按结果的 topic/parameter 获取细节，避免重复加载全文。

全部工具统一使用完整描述，不再提供 tool_profile 切换；运行时协议和配置默认值保持不变；原来已接受但对该操作无效的配置覆盖保持运行时兼容，发现列表和 help 不再推荐它们。数字配置仍支持整数及算术字符串。完整 skill 是可选流程参考，不要求常驻或每次查 help。

所有工具的配置参数都直接写在顶层，例如 `configure({"session":"s1","read_only":true})`，或 `read_until({"session":"s1","read_total_timeout_ms":10000})`。工具 schema 不再暴露 `config` 对象；返回结果中的 `config` 仍用于展示当前会话配置。

固定参数别名只在 MCP 绑定层归一化，不做模糊拼写、单位换算或自动重试。发现/help 每个含义只展示一个首选字段，说明列出兼容名；旧配置结果及磁盘/daemon 格式不变。

| 首选展示 | 接受的其他名称 |
|---|---|
| exec/task_wait: `timeout_ms` | `exec_timeout_ms`、`execution_timeout_ms`、`exec_total_timeout_ms` |
| connect/configure: `exec_timeout_ms` | `execution_timeout_ms`、`exec_total_timeout_ms` |
| `read_timeout_ms` | `read_total_timeout_ms` |
| `read_idle_timeout_ms` | `read_idle_ms` |
| `session_idle_timeout_ms` | `session_idle_ms` |
| `encode_errors` | `encode_error`、`input_encode_errors`、`input_encode_error_action` |
| `decode_errors` | `decode_error`、`output_decode_errors`、`output_decode_error_action` |
| `include_pattern` / `exclude_pattern` / `end_pattern` | `include_regex` / `exclude_regex` / `end_regex` |
| `command` / `data` / `session` | `cmd` / `text` / `session_id` |
| 任务 `handle` | `task_id`（不用于隧道 handle） |

别名仅适用于原字段允许的工具；`timeout_ms` 仍仅用于 exec/task_wait。多名称同值接受，数字按有界整数表达式求值后比较，字符串精确比较；冲突或非法参数不执行操作、不消费输出。顶层与旧嵌套 config 分层归一化，顶层覆盖嵌套；嵌套 config 只支持配置字段别名。值的含义和范围不变，例如 bytes 不转换成 tokens，编解码策略值不自动映射。Python 同步/异步方法也接受这些别名。


会话和任务命名：connect/exec 可传顶层 `name`，默认仍返回稳定 `sN` / `taskN` ID。`session` 或 `handle` 也接受当前名字作为别名；结果中的 session/handle 始终是稳定 ID，name 单独返回。使用 `rename({"session":"s1","name":"prod"})` 和 `task_rename({"handle":"task1","name":"build"})` 更新别名；旧别名立即失效，稳定 ID 仍有效。名字限 1..64 个 ASCII 字母、数字、点、下划线或短横线，首位须字母/数字，`sN/taskN` 保留。会话名与任务名分别唯一；会话连接期间也预留名字，任务名在发送 exec 请求前原子预留，重复名字不发送。名字只在当前保留记录内有效，释放后可复用；长流程优先保留稳定 ID。

### 实例恢复

新进程启动时生成短随机 Bitcoin Base58 `instance_id`。`initialize._meta` 和每次工具结果均带当前 ID。`tunnel_list` 保留数组格式，ID 在结果的 `_meta.instance_id` 和各非空条目中。空实例引用未知会话、任务或省略会话执行命令时，会得到 `next_action="restore"` 和 `input_state="not_sent"`。这只是提示，句柄缺失也可能是关闭、过期或拼写错误。

1. 从之前的工具结果确认原 ID，也可点击 Web 实例列表中的铅笔图标，在编辑框顶部复制实例 ID。由新进程的 stdio 客户端显式调用 `restore({"instance_id":"7kPm3Wx"})`。不要猜测 ID。当前实例必须为空且没有其他活动调用。原实例仍在运行时会拒绝接管，可通过 Python `Keepsess.attach(instance_id)` 访问仍在运行的实例。
2. 成功结果包含 `restored=true`、原 ID、AI 名称和 `sessions`。Web 沿用原历史及人类名称，后续事件继续编号。会话保留 sN、别名、模式、跳板、信任设置和最近保存的配置（含只读），均为 `connected=false`。恢复不连接远端。显式关闭、close_all 释放和已回收的会话不恢复。
3. 确认目标后，按需调用 `reconnect({"session":"s1"})`。若认证需要未保存的私钥口令，请用 `connect` 显式提供凭据建立新会话。旧任务、终端缓冲、游标、人类 shell、隧道不会恢复。旧命令的远端结果可能未知，不重发命令、凭据或回车。

恢复只读取同一 `history.dir` 下的本地私有数据。即使关闭 Web，仍异步保存连接资料和不含认证信息的 `restore.json` 快照。突然终止可能丢失最近尚未落盘的更改。旧版无快照、资料缺失或历史损坏时拒绝恢复，原归档保留。不要发布这些文件。实例 ID 仅用于定位，不能替代访问控制。

### 会话句柄

每次连接返回短句柄，例如 `{"session":"s1","connected":true}`，不读取、不消费欢迎信息。句柄进程内递增不复用；连接操作明确指定 session；exec 任务操作使用独立 handle（task1、task2……），同样进程内递增不复用。Telnet 登录属于终端流，应观察提示再发送相应信息，不猜测或重放登录流程。

`exec` 可省略 `session`，仅在恰好保留一个会话时推断；结果仍返回实际 `session`。没有会话时可先 connect 或显式 restore，多个会话时必须明确指定，不按在线状态、模式或最近连接筛选。唯一会话已断开时须显式 reconnect，不自动重连；显式指定的会话失效时不回退。任务工具仍须提供 `handle`，`task_list()` 仍列出全部任务。

人类在网页新开的 Shell 默认使用 stream。MCP 的每次 connect 必须显式指定 mode，SSH 可选 exec 或 stream，Telnet 必须传 stream。**exec 仅适配 SSH mode=exec，默认非交互；可用 interactive=true 显式保留任务 stdin。SSH mode=stream 和全部 Telnet 会话直接报错，不发送输入，也不自动回退到交互 shell。**持久终端 shell、console 登录流程和任何 Telnet 会话使用 mode=stream 的 send/read。SSH mode=exec 可显式启动 GDB 等交互任务，再按 task handle 收发。SSH 只是传输协议，不表示 shell 非交互；流静默也不能成为改用 exec 探测或重放的理由。交换机、路由器和 console 使用 stream 模式。Telnet 只能使用 stream。SSH 默认不校验主机密钥，也不自动读取或写入 known_hosts。显式提供 host_key（SHA256 指纹）或 known_hosts 文件路径才启用校验，校验失败直接报错。兼容保留 insecure=true 显式跳过；优先级为 insecure=true、host_key、known_hosts。insecure=false 本身不启用校验。

```json
{"protocol":"ssh","host":"server.example","port":22,"username":"operator","keyfile":"/private/id_ed25519","mode":"exec"}
```

当前 SSH 实现已移除 DSA（`ssh-dss`）支持。只提供 DSA 主机密钥的目标或跳板需要先启用其他主机密钥，例如 Ed25519，才能连接。

SSH 或 Telnet 目标可通过顶层 `ssh_jumps` 数组指定一个或多个跳板，顺序是本机 → ssh_jumps[0] → ssh_jumps[1] → 目标 host/port，最多 8 跳。每跳填写 host、username 和 password/keyfile，port 默认 22；key_passphrase、host_key、known_hosts、insecure 的含义与目标相同，逐跳独立认证和校验。跳板必须允许 SSH TCP 转发（direct-tcpip），不通过远端 shell 执行 ssh 命令。`protocol` 表示最终目标协议：SSH 目标支持 exec/stream，Telnet 目标仅支持 stream 并继续使用内部 Telnet 实现。旧参数 `jumps` 不再接受。

```json
{"protocol":"ssh","mode":"exec","host":"target.internal","port":22,"username":"target-user","keyfile":"/path/to/target_key","ssh_jumps":[{"host":"jump1.example","username":"jump-user","keyfile":"/path/to/jump1_key"},{"host":"jump2.internal","username":"jump-user","keyfile":"/path/to/jump2_key"}],"connect_timeout_ms":30000}
```

Telnet 目标示例（登录仍须观察提示后通过 send/read 显式处理，不自动发送目标凭据；最后一个跳板到 Telnet 目标为明文）：

```json
{"protocol":"telnet","mode":"stream","host":"switch.internal","port":23,"ssh_jumps":[{"host":"bastion.example","username":"jump-user","keyfile":"/path/to/jump_key"}],"connect_timeout_ms":30000}
```

整条链路共用一个 connect_timeout_ms 预算（仍受 RPC 上限约束），失败或取消会关闭已建立的链路，不自动重试。reconnect 私下复用整条跳板链与当前会话配置，保持句柄、不重放命令；close 释放链路与认证参数。SSH 目标的 SSH keepalive 探测目标；Telnet 目标的 SSH keepalive 探测最后一个 SSH 跳板（不检测 Telnet 登录/应用就绪），均穿过前面的跳板；TCP keepalive/排队反压测量本机到第一跳的 TCP 连接。SSH 目标的 connect/reconnect peer 摘要仍描述最终目标；Telnet 目标不返回 peer，不能把跳板身份当作设备身份；跳板认证参数不会进入结果或配置，审计中的密码/私钥口令逐跳脱敏。

```json
{"read_idle_timeout_ms":500,"read_total_timeout_ms":30000,"protocol":"telnet","mode":"stream","host":"switch.example","port":23}
```

跳板失败包含 `hop_index`（从 1 开始、最终目标为跳数加 1）、`host`、`port`、`from_host`、`stage` 和 `target`。第一跳的 from_host 是 local，后续是前一跳配置的主机名，不代表实际出口 IP。SSH direct-tcpip 已用于 SSH/Telnet stream 路由；已有 `ssh -L` 转发也可直接通过其监听地址连接，本轮不新增创建/管理 -L/-R/-D 监听工具。

### 显式重连

```json
{"session":"s1"}
```

上例用于 reconnect：先关闭旧传输连接，再使用原地址、SSH 认证方式、主机校验参数、mode 和当前会话配置建立连接，成功后仍使用 s1。connect_timeout_ms 的当前值用于本次重连。私钥与 known_hosts 文件按原路径重新读取；密码等必要参数仅保留在进程内，不出现在 get_config/list 或重连工具结果中。

重连丢弃旧缓冲和游标，从新连接的偏移 0 开始；新连接欢迎信息保留供显式 read，不消费、不返回终端正文。不发送回车、Telnet 用户名/密码、初始化命令或历史输入；SSH 协议认证正常执行。不保证 shell 目录/环境、设备视图或终端登录状态恢复，重连后应先读取观察。

有读写、任务操作、配置更新、其他重连或活跃 exec 时返回 busy，旧连接不受影响。重连会清空全部旧任务 handle 与历史；断线后仍未知的远端程序不自动重放。连接失败返回 connected=false 和明确错误，保留原参数与配置，可再次显式重连；绝不自动重试。取消或连接超时也保留句柄。close/close_all 会取消进行中的重连并彻底释放参数，已关闭或回收的句柄不能重连，须重新 connect。read_only 会保留，仍禁止应用输入；串口服务端能否恢复原设备状态取决于其实现。

### 连接健康与设备身份

会话默认连续两小时无工具操作才回收（不是连接建立后两小时强制关闭）；活动读写与活跃任务不回收。SSH 默认同时启用 TCP keepalive 和每 30s 的 SSH `keepalive@openssh.com` 协议探测，每次等回复最多 10s，仅一个探测在途。服务端否定回复也算有响应。keepalive 不输入字符、不延长本地会话空闲期限，不能阻止设备重启或终端自身的登录超时。配置更改可唤醒探测调度；已在途探测按原截止时间完成。

断连返回 disconnect_reason 与可用的原始 error：reset_by_peer、transport_timeout、keepalive_timeout、ssh_disconnect、remote_eof、transport_error。EOF 只说明连接关闭，不猜测设备空闲超时或重启；探测超时也不能证明设备一定已死机。保留句柄时优先 next_action=reconnect，绝不重放输入。已回收/关闭时返回 session_idle_expired/explicit_close 与 connect；最多保留 128 条、不含凭据的原因记录两小时，可能提前淘汰。未识别句柄报告 unknown_handle，说明可能关闭/回收/服务重启，不伪造设备原因。

SSH connect/reconnect 仅在该次结果附简短 peer：server（最多 96 字符软件标识）、host_key（SHA256 指纹），与同句柄上次观察值不同则附 host_key_changed=true。不在普通 read/send/list 中重复。失败重连不会把上次身份冒充为本次观测值。默认不校验策略不变；这是对端线索，不能证明镜像版本、物理设备身份或是否重启；不会自动执行 uname 等命令。

## 配置

所有工具的输入参数均位于顶层，不需要嵌套 `config`；connect、configure 与单次操作使用同一套配置校验。未知字段、null、非法正则、超范围值整体拒绝，不部分生效。调用开始时快照配置；read_only 在实际写入前重新检查，其余配置修改不会影响当前调用。单次操作的顶层配置不改变会话默认配置。

| 配置项 | 默认值 | 语义 |
|---|---|---|
| read_only | false | 会话级输入保护，禁止 send、exec、上传、新建隧道及手动/自动信号；只能通过 connect/configure 设置，不能单次覆盖；已有任务和隧道继续 |
| connect_timeout_ms | 10000 | TCP 连接、SSH 认证和初始 shell 建立，总范围 1..110000ms；已建连后修改供下次 reconnect 使用；新 connect 仍需显式传入配置字段 |
| write_timeout_ms | 10000 | 输入写入或 exec channel 建立，1..110000ms |
| session_idle_timeout_ms | 7200000（2h） | 无操作会话回收，0 禁用；最长一年；活动读写或运行中 exec 不回收 |
| read_total_timeout_ms | 30000 | 从读取开始的总时限，1..110000ms；不影响 exec |
| read_idle_timeout_ms | **500** | 从读取开始计算，收到端点字节后重置；0 禁用，最高 110000ms；不影响 exec |
| exec_total_timeout_ms | 120000 | exec/task_wait 等待协议完成的独立总时限，1..300000ms；不受 read 超时与 end_pattern 影响；异步启动不建立后台运行计时器 |
| term_on_timeout | true | 完成等待超时尝试一次 TERM；可单次覆盖；普通 read 超时、取消等待和输出上限不触发 |
| ssh_keepalive_ms | 30000 | SSH 协议探测间隔，0 禁用；不发送终端输入、不刷新本地空闲计时；直连 Telnet 不使用，经 SSH 跳板的 Telnet 探测最后一个跳板 |
| ssh_keepalive_timeout_ms | 10000 | 单次 SSH 探测回复时限，1..110000ms；无回复关闭传输，未完成任务结果未知 |
| tcp_keepalive_ms | 15000 | 系统 TCP keepalive 周期参数，0 禁用，最高一天；实际探测与失效时序取决于 OS |
| line_end | SSH `\r`，Telnet `\r\n` | 可见转义文本，配置时按 UTF-8 与字节转义解码一次，最多 1024 字节；可为空 |
| encoding | utf-8 | utf-8、gbk、shift-jis；支持 utf8、sjis、shift_jis 等别名 |
| input_encode_error_action | error | 无法编码时整条输入拒绝，不进行部分发送 |
| output_decode_error_action | to_escape_bytes | 非法输出字节显示为 `\xNN`；to_hex 显示 `<NN>`；error 报错并保留非法字节 |
| max_input_bytes | 4096 | 实际编码后输入长度，包含行结束符；1..1048576 |
| max_output_bytes | 65536 | 默认 64KiB 分页，返回 UTF-8 文本字节预算，包括非法字节的展示文本；1..524288（最高 512KiB） |
| backpressure_bytes | 0 | 非零时按系统 TCP 队列阈值拒绝新写入，最高 1GiB；需平台支持 |
| end_pattern | 空 | Go RE2，匹配解码后的未读输出；空表示禁用，最多 1024 字节；不影响 exec |
| strip_ansi | false | 仅投影返回文本，移除 ANSI 控制序列；保留原始历史/偏移 |
| include_pattern | 空 | ANSI 投影后按行包含，Go RE2、最多 1024 字节；空禁用 |
| exclude_pattern | 空 | 包含过滤后按行排除，Go RE2、最多 1024 字节；空禁用 |

数字可传整数或只包含整数、四则运算、括号的字符串，例如：

```json
{"session_idle_timeout_ms":"2*60*60*1000","max_output_bytes":"64*1024","read_idle_timeout_ms":500,"session":"s1"}
```

不执行 eval、函数调用或变量；除法必须得到整数，表达式最长 128 字符，数值有界。read_only、connect_timeout_ms、session_idle_timeout_ms、tcp_keepalive_ms、ssh_keepalive_ms、ssh_keepalive_timeout_ms 是会话/连接配置，只能在 connect/configure 中设置；其余可按操作覆盖。

### 多人串口旁观

连接时可在顶层设置 `"read_only":true`，也可显式切换：

```json
{"read_only":true,"session":"s1"}
```

上例用于 configure。开启后四个 send 工具与 exec 返回 `input_state=not_sent`、`error` 以 `read_only:` 开头，不发送应用输入、不消费输出；手动信号被拒绝，自动 TERM 报 skipped_read_only；读取、查看配置、列出会话、关闭连接仍可用。SSH/Telnet 协议协商与系统 keepalive 不受影响。

read_only 不能在任意操作中覆盖，无论 true 或 false 都拒绝。修改 read_only 时若应用写入正在进行，整份 configure 返回 busy 且不修改任何配置；待写入结束后显式重试。开启成功后，先前操作即使持有旧配置，也必须通过写入前的最新只读检查。不会停止已启动的远端命令，其后续输出仍可读取。

这是防误操作开关，AI 仍可通过 configure 关闭，不是权限隔离。每个 keepsess 连接有独立的读取游标；串口服务器能否广播输出、是否抢占连接取决于服务端，read_only 不提供多人广播或输入仲裁。

## 交互 exec 与 stdin

普通 exec 默认 interactive=false、pty=false，stdin 保持 EOF 语义；cat/python 等普通命令不会因隐式保持输入而挂起。显式交互示例（已建立 SSH mode=exec 的 s1）：

```json
{"session":"s1","command":"gdb ./app","interactive":true,"pty":true,"collect_output":false}
```

拿到 task handle 后，依次调用 read_until 观察提示，使用四个 send 工具之一输入；例如 sendline_text：

```json
{"line_end":"\\n","read_idle_timeout_ms":500,"handle":"task1","data":"bt"}
```

interactive=true 在命令启动前保留 stdin，不自动修改 collect_output 或超时策略。通常使用 collect_output=false 启动，再按 handle 收发；同步收集期间也允许其他调用 collect_output=false 向同一任务写入。每任务输入互斥、输出读取互斥，读写可并行；不同任务输入独立。启动时未开启 stdin 的任务不能事后切换。

pty=true 必须搭配 interactive=true，启动前申请 vt100 PTY；默认不申请。PTY 会改变行规程、回显、换行以及 stdout/stderr 表现，服务器可能把双流合并到终端。结束符仍按 line_end 显式配置，工具不猜测或规范化输入。无 PTY 时 Ctrl-C/Ctrl-D 是普通输入字节，信号请用 task_signal。

task_close_stdin({"handle":"task1"}) 发送 SSH stdin EOF，保留输出和退出状态，重复关闭不再发送请求。发送 \x04 与 EOF 不等价；EOF 不保证程序退出，也不关闭 transport。关闭后继续 read/task_wait 收集输出。四种 send 与 EOF 都受当前会话 read_only、写入超时及 RPC 上限保护；卡住或取消正在进行的写入会关闭共享连接、明确报告未知结果，不重放输入。结果中的 interactive、pty、stdin_open 可供检查。

## 发送、转义和编码

四个 send 工具使用 session 操作 stream，或使用 handle 操作显式 interactive=true 的 exec 任务；二者必须且只能指定一个。text 表示文字输入，按 encoding 编码，不解析转义；它不限定 ASCII，可以发送中文、日文等 Unicode 文字。escaped 在 JSON 解码之后显式解码一层，适合模型经过 XML/JSON agent 承载可见转义文本。

- 普通文字、`\uNNNN`、`\UNNNNNNNN` 使用配置的文字编码。
- `\0 \r \n \t \b \f \v \a`、`\xNN`、Go 三位八进制转义产生实际字节，不二次编码。
- `\\` 产生一个反斜杠，支持转义引号；普通引号不需要额外转义。
- HTML 实体不转换；非法/不完整转义在任何写入前报错。

| escaped 的 JSON data 参数 | 实际字节 |
|---|---|
| `"\\r"` | 0D，CR |
| `"\\x03"` | 03，Ctrl-C |
| `"\\0"` | 00，NUL |
| `"\\\\r"` | 5C 72，字面反斜杠+r |
| `"\\u4e2d"`，encoding=gbk | D6 D0，GBK 的“中” |

sendline 无条件追加一次 line_end，不检查已有结尾、不裁剪、不归一化。空 data 合法，因此空 sendline 就是发送一次结束符；分页空格、Ctrl-C 等应使用不追加结尾的 send。

```json
{"end_pattern":"(?m)^<[^>\r\n]+>\\s*$","session":"s1","data":"display version"}
```

上例用于 sendline_text；提示符须按观察结果配置，不能把正文里的括号猜成命令完成。没有自动分页、自动登录、自动 commit/save 或自动确认。

默认 collect_output=true：写入成功后按 read_until 收集未读输出，减少工具往返；false 只返回发送回执。**返回的流不归属于本次输入**：可能包括旧的未读输出、回放或自发日志。

### 发送回执不等于设备接受或认证成功

保留 `input_state=sent`，其严格含义为“**本地写入已完成**”。不改为 `accepted`，因为终端流没有设备应用层确认，accepted 更容易被误解为“设备已接受用户名/密码”。这不是设备认证结果字段。

| 字段或状态 | 能证明 | 不能证明 |
|---|---|---|
| sent（stream） | 本地 writer 完整接受本次应用输入 | 设备收到/处理输入、密码正确、登录成功或 shell 就绪 |
| sent（exec 启动） | SSH exec channel 启动请求成功 | 命令完成、退出码为零或某个终端内的登录结果 |
| sent（task 输入 / EOF） | stdin 本地写入完成 / EOF 请求已写出；EOF 不计入应用字节数 | 程序已消费输入、处理命令或退出 |
| not_sent | 本次尝试未写入新的应用字节 | 之前输入是否已经执行 |
| unknown | 写入/启动失败、超时或取消，可能已经部分发送或执行 | 零字节送达 |
| input_bytes | 编码/转义后的计划输入长度，包含 line_end | 物理 TCP 包大小或执行次数 |
| written_bytes | 本地 writer 确认接受的应用字节数，不含 SSH/Telnet 协议开销 | 远端应用实际消费字节数；unknown 时只能作为已确认下界 |

`sent` 甚至不应笼统解释为“字节已写入 TCP socket”：SSH 还有 channel/流控等传输层。TCP 队列清空、TCP ACK、keepalive 或 connected=true 都不能证明终端程序接受密码。unknown 时 written_bytes=0 或字段省略也不能证明没有送达。接口没有 input_id，不自动重试或重放。

发送用户名/密码后，`output` 为空或省略，且 `start == end`，只表示**本次读取没有消费原始输出字节**。它不说明“密码错误”“登录成功”“一定没送到”或“shell 已准备好”。连续两次空读取也无法区分这些情况；关闭回显的 shell 和密码输入本来就可能静默。检查 reason/error/more：输出可能在此前已读取，也可能存在尚未组成完整字符的未读字节。

不要因空输出重发用户名/密码、换 ID 重试、猜测改 CR/LF 或额外按回车。回车是新输入，可能提交空密码或触发上一命令回放。正常发送后收集静默 500ms 返回不代表执行失败；可改用一次有界、只读等待，而不是多轮空轮询：

```json
{"read_total_timeout_ms":10000,"read_idle_timeout_ms":0,"end_pattern":"(?im)^(<switch>|Password:|Login incorrect)[[:blank:]]*\\r?$","session":"s1"}
```

上例用于 read_until；仅示意等待设备提示符、重新询问密码或失败文本，正则必须按实际观察到的设备输出配置。end_pattern 匹配只是观察到文本，旧未读内容或 console 回放也可能命中，不能把它当作本次密码认证的协议确认。若等待后仍无输出，应报告“本地写入已完成，远端是否收到、是否通过认证和 shell 是否就绪仍未知”，再检查端点/console 服务、已知结束符要求或请求现场证据。不要无限轮询或重连后自动重放凭据。

### 模型参数值与 JSON 展示转义

模型不一定直接生成 MCP JSON。DeepSeek V4.1 的公开参考实现生成 DSML，字符串参数 string="true" 的正文原样保留，服务解析层再用 json.dumps 组装 API arguments，agent 再构造 MCP JSON-RPC；对象/数组等 string="false" 的参数正文仍使用 JSON。参见[官方编码说明](https://huggingface.co/deepseek-ai/DeepSeek-V4.1-Flash/blob/main/encoding/README.md)和[解析器实现](https://huggingface.co/deepseek-ai/DeepSeek-V4.1-Flash/blob/main/encoding/encoding.py)。具体 agent 是否另有转换，须查看其实现。

以 send_escaped 发送 Ctrl-C 为例：逻辑 data 值是四个可见字符 `\x03`；DSML 字符串参数正文写 `\x03`，等价 JSON 参数表示为 `{"data":"\\x03"}`。正常 JSON 序列化/反序列化保留逻辑值；最后由 keepsess 显式解码为一个 03 字节。不要把 JSON 示例里的额外反斜杠直接照搬进原样字符串参数，不要多次预解码。DSML 的 XML 样式不代表 HTML 实体会被解码，`&#13;` 仍是五个字符；不能仅凭最终输入错误就推断模型或 agent 哪一层有问题。

## 读取与结果

read_available 立即返回当前未读数据；read_until 从未读游标开始，等待后续数据。stream 读写可并行，同会话一次只允许一个读取者和一个写入者，竞争直接报 busy，无无限队列。collect_output=true 的 stream 发送必须先获得读取权，否则不发送。exec 的四个 read 工具必须传 handle，每个任务独立缓冲和增量游标；不同任务可并行读取，同一任务读取竞争返回 busy。session 与 handle 不可同时传入，不根据连接猜测任务。

| reason | 含义 |
|---|---|
| exec_finish | SSH exec channel 完成，不保证成功；有可靠协议退出状态才给 exit_code |
| match | 观察到结束正则，仅消费到匹配末尾，后面的字节留待下次读取 |
| total_timeout | 达到读取总时限，或 exec/task_wait 完成等待时限；后者默认尝试 TERM，正常超时不关闭连接 |
| idle_timeout | 本次读取期间无新字节达到静默时限，不关闭连接 |
| aborted | 网络、协议或输出解码错误，附 error；connected 指明连接是否还在 |
| cancelled | 调用方取消；读取取消保留连接，发送期间取消则断连且 input_state=unknown |
| output_limit | 达到输出预算，后续数据保留；若下一个字符放不下，返回 minimum_output_bytes |
| closed | 对端正常结束，或本地主动丢弃连接 |

立即读取耗尽当前数据时可以不带 reason。参数错误、非法正则和 busy 是工具错误，不混入 reason。匹配优先于同批数据的其他结束条件；输出预算以内没有匹配且达到预算时，先返回 output_limit，剩余字节后续读取。

输出统一为有效 UTF-8，不默认剥离 ANSI 或改变换行。跨网络包的半个字符在增量读取中保留；EOF、已完成 exec 或显式历史读取按错误策略处理残缺字节。error 策略不会因解码错误关闭连接，可以换策略再读。必要的字节转义作为整体展示，不切碎。

每个 stream/exec 任务历史保留 1MiB，more 表示后面还有数据；start/end 为原始字节偏移，不是显示字符下标。增量读取推进对应 stream/任务的游标；read_history/read_tail 不推进。read_history 默认从仍保留的最早位置开始，用 offset=end 分页，不会无限等待未来输出。dropped_bytes 明确报告请求位置之前已被覆盖的字节。显式 close 会丢弃全部缓冲，后续读取失败；远端自然关闭后尚可读取保留数据，直到回收或 close。

## exec 登录环境与输出投影

`exec` 默认 `login=true`，通过 `bash --login -c` 运行非交互登录 shell；stdin 仍默认 EOF，无自动 PTY。Bash 不存在时按远端退出结果报错，不回退或重试。登录初始化通常读取 `/etc/profile` 和第一个可用用户登录初始化文件，不保证读取 `.bashrc`，也不代表加载所有 profile。初始化可能产生输出和副作用，计入相同的任务完成等待。

`env` 是最多 128 项的字符串对象，键必须是 shell 标识符；`cwd` 和 env 值正确引用。顺序为登录初始化 → export 显式 env → cd 到 cwd → 执行 command，设置失败就不执行 command，env 审计脱敏。设置仅本任务生效，不影响下次 exec。`login=false` 且没有 cwd/env 时原样提交 command；显式 cwd/env 时仍用 `bash -c` 包装但不加载登录 profile。max_input_bytes 对最终编码后的 exec 请求（含包装）生效。

```json
{"session":"prod","command":"make test","name":"build","cwd":"/srv/project","env":{"BUILD_MODE":"debug"},"collect_output":false}
```

输出工具及 exec/task_wait 支持顶层 `strip_ansi`（默认 false）、`include_pattern`、`exclude_pattern`（默认空，Go RE2，最多 1024 字节）。先清理 ANSI CSI/OSC 等控制序列，再按行包含/排除；这些设置也能通过 connect/configure 设置默认值。原始历史不改写，start/end 仍是原始字节偏移，过滤掉的行推进增量游标。`end_pattern` 继续匹配解码后的原始文本，不受过滤影响，也不会被 exec 使用。

投影每页最多扫描 64KiB 原始数据，返回 `scan_limit` 时按原 handle 继续读取；行超过 16KiB 时按有界片段过滤并返回 `line_fragments=true`，片段边界可能略延伸以保持字符/字节转义完整。未完成行保留到换行、读取结束条件或任务完成；未完成 ANSI 序列保留到后续数据，极长未闭合序列可能返回 `view_incomplete`，可关闭投影查看原始历史。过滤启用时一个可见行/片段整体返回；页面过小时返回 output_limit/minimum_output_bytes，不部分消费该行。

结果报告 `filtered_bytes`（丢弃的清理后 UTF-8 文本字节）、`filtered_lines`（行/片段数）、`stripped_bytes`（移除的 ANSI 文本字节），与原始历史丢失 `dropped_bytes` 区分。空输出会说明过滤/ANSI/不完整文本等原因；现有输出和历史上限继续生效。读取原始历史时显式设置 `strip_ansi=false, include_pattern="", exclude_pattern=""`。

```json
{"handle":"build","strip_ansi":true,"include_pattern":"ERROR|WARN","exclude_pattern":"DEBUG"}
```

## SSH exec 与连接保护

**exec 不使用 read_total_timeout_ms、read_idle_timeout_ms 或 end_pattern。** 无论这些值来自会话配置还是本次顶层参数，命令都不会因静默 500ms、读取时限短或输出碰巧匹配提示符而提前结束等待。它使用独立的 timeout_ms（默认 120000ms，1..300000ms），从命令成功启动后的收集阶段开始计时；channel 建立仍受 write_timeout_ms 约束，整个 RPC 仍有 115s 硬上限。默认完成等待 120s、可设至 300s，但单次 RPC 的 115s 预算先到时仅结束收集、保留 handle，不发送 TERM；继续 task_wait/read。此配置是完成等待读取时限，不是后台命令运行寿命限制，异步启动不建立运行计时器。

`timeout_ms` 是 `exec` / `task_wait` 首选的完成等待参数，兼容旧顶层名称 `exec_total_timeout_ms`；两者同时提供必须求值相等，否则发送前拒绝。两个顶层名称均优先于旧嵌套 `config.exec_total_timeout_ms`。`connect` / `configure` 首选 `exec_timeout_ms`，兼容 `exec_total_timeout_ms` / `execution_timeout_ms`；返回的 `config` 仍使用 `exec_total_timeout_ms`，不接受通用 `timeout_ms`。

`timeout_ms` 和 `term_on_timeout` 是 `exec` / `task_wait` 的顶层参数，只影响本次调用。会话默认值仍通过 connect/configure 的顶层 `exec_total_timeout_ms` / `term_on_timeout` 设置。旧的嵌套 config 调用仅为兼容保留，不再出现在工具 schema；同时提供时顶层值优先。

例如，下面的 exec 最多等待协议完成 60 秒，不改变会话默认设置：

```json
{"session":"s1","command":"sleep 2; uname -a","timeout_ms":60000,"term_on_timeout":false}
```

`collect_output=true`（默认）在同一连接内只允许一个同步 exec 调用，竞争立即返回 busy/not_sent，不排队。同步调用返回时释放名额，包括超时、取消和 output_limit；旧程序仍运行也不阻止下一次同步调用。`collect_output=false` 启动后返回 `handle: "task22"` 与发送回执，不等完成，不启动后台运行计时器；异步任务彼此可并行，也可与同步任务并行。资源上限与服务器 channel 限制仍可能拒绝新任务。

每次 exec 使用独立 SSH channel，合并该任务的 stdout/stderr，按协议退出状态判断完成。cwd、环境不跨命令保留。正常同步完成且输出全部返回时省略 handle；非零退出码也属于完成。提前返回、启动结果不确定或仍有输出时返回 handle，后续按 handle 管理。完成记录仍可在 task_list 找到。缺失 exit-status/exit-signal 返回 warning 与缺省 exit_code，不能假定成功；exit-signal 单独返回 exit_signal，不把合成数字当作远端退出码。

每次 task_wait 均获得新的本次等待预算。结果中的 `wait_elapsed_ms` 表示本次收集耗时，`started_at/task_elapsed_ms` 表示任务启动及累计运行时间（完成后冻结）。`reason=total_timeout` 额外提供 `timeout_source=rpc_budget|exec_wait|caller_deadline`；普通 read 的配置总时限为 read_total。RPC 预算或调用方截止只结束收集，保留 handle，不发送 TERM，也不会把截止时间带入下一次等待。

完成等待超时返回 reason=total_timeout。**term_on_timeout 默认 true**：exec 与 task_wait 在超时后尝试发送一次 TERM，然后返回 handle，不等程序退出、不自动升级 KILL、不重放。设 false 仅结束等待。TERM 请求的 `signal.request_state=sent` 只表示请求已写出，不证明远端处理或程序/子进程树退出。可能返回 not_sent、unknown、skipped_read_only、skipped_finished，并附具体错误。信号写入限时 1s，包含在整个 RPC 115s 预算内；实际完成等待还受剩余 RPC 预算约束。半开连接导致 channel 建立或控制写入卡住时，必须关闭共享 transport 才能解除底层阻塞，会明确报告所有受影响任务的未知结果。

普通 read_until 仍使用 read 的 total/idle/end_pattern 配置，超时**绝不触发 TERM**。取消等待、输出上限和解码错误不发信号。task_wait 不占同步 exec 名额，等待期间可并行查询状态和发信号；同一任务只允许一个输出读取者。

任务状态：starting（启动中）、running（尚未观察到结束）、finished（channel 完成，成功与否看退出信息）、unknown（启动/连接故障导致远端结果未知）。task_status 不消费输出，more 表示还有未读字节，signal 是最近一次信号请求信息。task_release 仅删除已结束且无活动操作的记录；运行中或未知任务返回 busy。close/close_all 丢弃全部关联 handle 和缓冲，但不保证远端程序停止。

示例调用顺序（handle 使用实际返回值）：

```text
exec({"session":"s1","command":"long-job","collect_output":false})
task_status({"handle":"task22"})
read_available({"handle":"task22"})
task_wait({"handle":"task22","timeout_ms":10000,"term_on_timeout":false})
task_signal({"handle":"task22","signal":"TERM"})
task_wait({"handle":"task22"})
task_release({"handle":"task22"})
```

每连接最多 8 个未完成任务、16 条保留记录；全局最多 64 个未完成任务、128 条记录。运行中/未知任务不自动淘汰以腾出容量；完成记录保留 30min，达到容量时可提前淘汰最旧且无活动操作的完成记录。读取被淘汰的 handle 明确报 unknown or expired，不切换到其他任务、不重放。会话被关闭、重连或回收时任务记录一起清理。

**exec 不再有 110 秒无输出保护。** 无活动调用且无活跃任务的会话默认 2h 回收，可设 session_idle_timeout_ms=0 禁用；安静的后台任务不因无输出被关闭。连接/握手/写入截止时间、单次调用上限、TCP keepalive 继续有效。

收集输出但返回空文本时附 `comment`，区分无新数据、等待超时、命令已结束、历史范围为空、不完整字符、输出预算不足及错误/关闭。它解释本次观察，不保证设备没有发送内容，不证明执行或认证成功。collect_output=false 不收集输出，也不会误报“设备没有返回”。结构化 reason/state/退出信息与发送回执仍是判断依据。

Linux 使用 SIOCOUTQ/TIOCOUTQ 查询 TCP 排队字节，包含未确认数据；SSH 测量的是整个加密 transport，不能推断某条命令的积压。Windows 当前明确不支持此查询，非零 backpressure_bytes 被拒绝，get_config 会报告能力。两平台普通发送仍使用 Write/SSH 窗口流控和超时。队列低于阈值只是允许尝试写入，不保证整条消息立刻写完或远端已处理。

最多 32 会话、32 tool workers、64 输出帧；输入 JSON 帧上限 12MiB+128KiB，供转义后的最大输入使用。stdio 调度、远端操作与输出写入分离；stdout 消费者阻塞 3s 后结束服务，避免队头阻塞和无限 writer。重启后可显式 restore，再按需 reconnect。关闭不等待活动操作，且不回吐正文。认证字段审计脱敏、文件权限 0600，但 command/data 仍可能包含秘密。Telnet 是明文。

## 构建与验证

构建使用满足 go.mod 最低版本的 Go 工具链。前端 JS/CSS 和 xterm.js 已用 `go:embed` 打包，不需要 Node.js、npm、前端打包器、CGO 或 C 编译器。首次构建需下载 Go 模块，缓存齐全后可以离线构建。

```sh
CGO_ENABLED=0 go build -o keepsess ./cmd/keepsess
```

三平台脚本另需 `sh` 和 `sha256sum`；Git 仅用于构建标识，缺失时使用 unknown。
普通 Go 测试不需要前端工具；`-race` 需要 CGO 和 C 编译器；可选浏览器验收另需 Node.js、Playwright、Chromium。

```sh
go vet ./...
go test -race ./...
SESSMCP_LONG_TEST=1 go test -race ./... -count=1 -timeout 4m
sh scripts/build.sh
```

产物和 SHA256SUMS 位于 dist/，包括 Linux amd64/arm64 与 Windows amd64。build.sh 注入 Git 标识，工作区有改动则带 dirty。Go 模块版本见 go.mod，Telnet 为内部纯 Go 实现，不引入外部 Telnet 库。

测试覆盖真实 SSH 退出与双流、缺失退出状态、Telnet IAC 分包、交换机模式/分页/慢输出、输入转义与线上字节、Unicode/GBK/Shift-JIS 分包与错误策略、超时/取消、读写并发、TCP 满缓冲/队列阈值、stdio 慢消费者及 race。长测试验证真实静默端点的读取在两分钟内结束且 transport 保留。Windows/ARM64 在本地只验证交叉编译；docs/ci.yml 是包含 Windows 短测试的 CI 模板，未自动启用。

[验证记录](../VALIDATION.md) · [现场反馈与迁移说明](../docs/field-report.md) · [AI skill](../skills/keepsess/SKILL.md)

### 文件传输与 SSH 隧道

这五个工具均复用已有 SSH 连接及跳板链路，适用于 SSH exec/stream，不支持 Telnet。

- `get_file(session, src, dst?, backend?, overwrite?)`：远端普通文件下载到 keepsess 所在机器。指定 `dst` 时必须包含文件名，例如 `reports/router/config.txt`。缺失的本地父目录会逐级创建（Unix 权限 0700），已有目录权限不变。传入目录或以路径分隔符结尾会报错，即使 `overwrite=true` 也一样。下载失败时新建的父目录可能保留。省略 dst 时创建系统临时目录，返回 JSON 中的绝对 dst。文件由调用者使用后删除。
- `put_file(session, src, dst, backend?, overwrite?)`：上传本地普通文件。远端目标必须包含文件名，不自动创建远端父目录，不支持目录递归或续传。
- backend 默认 auto：探测 SFTP，随后传统 SCP，最后 SSH exec 原始字节流。无覆盖上传在 auto 下优先使用 exec 而非 SCP。远端分别需要 SFTP subsystem、scp 命令或 POSIX shell/cat/wc；发布还需 mv 或 ln/rm。无 PTY、无 Bash login 包装，不污染终端历史。只在传输开始前选择后端，失败不自动重传。
- overwrite 默认 false。上传先写同目录临时文件，再发布；失败返回 temporary_path 供检查/清理，可能保留部分临时文件。SFTP 无覆盖发布需要 hardlink 扩展，覆盖需要 posix-rename 扩展，不支持时明确失败。下载先写本地临时文件，成功才发布；无覆盖发布需要本地硬链接支持。
- 单次传输最多 110 秒；超时/取消可能关闭共享 SSH transport，影响其他任务，须检查状态并显式 reconnect。bytes_transferred 是本地复制确认数，不是远端持久化证明；缺失 SSH exit-status 返回失败/未知，不假定成功。
- read_only 阻止上传及新建隧道，允许下载。既有隧道继续运行；read_only 不检查隧道中的应用协议。

`tunnel_open` 参数为 session、type、bind_host（默认 127.0.0.1）、bind_port（默认 0 自动分配），固定转发还需 target_host/target_port。返回 handle 和 listen_address：

| type | 监听位置 | 目标连接位置 |
|---|---|---|
| local | keepsess 本地 | 最终 SSH 服务器 |
| remote | 最终 SSH 服务器 | keepsess 本地 |
| dynamic | keepsess 本地 SOCKS5 | 最终 SSH 服务器 |
| remote_dynamic | 最终 SSH 服务器 SOCKS5 | keepsess 本地 |

例如 `tunnel_open({"session":"s1","type":"local","target_host":"127.0.0.1","target_port":5556})` 后，本地 Python 可连接返回的 listen_address 访问远端 QMP。动态模式仅支持 SOCKS5 无认证 CONNECT（TCP），不支持 UDP、TUN/TAP 或 Unix socket；远程绑定范围受 SSH 服务器配置影响。

`tunnel_list(session)` 查看监听与连接状态；`tunnel_close(session, handle)` 关闭监听、连接并释放记录。每会话最多 16 个记录，全局最多 64 个监听，每监听最多 64 个 socket。建连/握手/写阻塞有界，空闲读取上限 2h，活跃连接阻止会话空闲回收。断线/reconnect 关闭旧隧道，不自动恢复，关闭的记录可显式释放。SSH 转发建连阻塞超时时可能关闭共享 transport。
