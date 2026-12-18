# keepsess Python SDK

复用 keepsess Go 引擎的 Python 库：31 个 MCP 同名方法、显式关键字参数、dataclass 点语法结果，以及同步和异步客户端。零 Python 运行时依赖。

需要 **Python 3.10+** 和独立安装且支持工具 API 契约 2 的 **keepsess 0.3.x** 二进制；库不下载引擎。

## 重启后恢复实例

新客户端可用 `result = client.restore(instance_id=previous_id)` 读取同一历史目录下已退出实例的快照。异步客户端使用 `await client.restore(instance_id=previous_id)`。从此前工具结果或 Web 归档获取 ID。成功后 `client.meta.instance_id` 随之更新，`result.sessions` 中的会话都处于断开状态。需要时显式调用 `client.reconnect(session="s1")`，不要重放输入。旧任务、终端缓冲和隧道不会恢复。原实例仍在线时可用 `Keepsess.attach(previous_id)` 直接共享。

## 安装或直接导入

在目标项目目录用脚本实际使用的解释器运行下列命令（建议使用虚拟环境）。

```sh
python /path/to/checkout/python/keepsess_sdk.py install
python -m keepsess source
python -m keepsess update
```

首次安装把仓库中的 SDK 安装到当前 Python 环境，并写入项目的 `.agents/skills/keepsess-python/SKILL.md`。已安装的 SDK 可用 `python -m keepsess install` 将 skill 安装到另一个项目。两个命令都支持 `--skill-dir DIR`，更新时在同一项目目录运行或指定相同目录。更新使用 Git 临时克隆构建记录的拉取仓库的默认分支，即使包版本号相同也会安装新代码。使用源码导入或可编辑安装的开发者可在原检出目录运行 `git pull --ff-only` 后继续使用开发模式。

构建 wheel、源码分发包和三平台引擎时，使用当前分支跟踪的远端拉取地址，分离 HEAD 时使用 origin。设置 `KEEPSESS_PULL_URL` 可指定对外可用的 HTTP(S) 或 SSH 地址，例如构建机使用本地镜像时。发布地址省略 HTTP 认证信息、查询参数和片段。仅有引擎时可运行 `keepsess source` 或读取 MCP 初始化结果的 `_meta.git_pull_url` 查找源码。直接 `go build` 使用项目默认仓库。

单独安装 Python 包也可以使用 pip。在仓库根目录运行

```sh
python -m pip install ./python
# 开发时：python -m pip install -e ./python
```

也可免安装，通过标准环境变量直接导入：

```sh
export PYTHONPATH="$PWD/python${PYTHONPATH:+:$PYTHONPATH}"
export KEEPSESS_BINARY="$PWD/dist/keepsess-linux-amd64"
```

Windows PowerShell：

```powershell
$env:PYTHONPATH = "$PWD\python;$env:PYTHONPATH"
$env:KEEPSESS_BINARY = "$PWD\dist\keepsess-windows-amd64.exe"
```

引擎路径优先使用 `Keepsess(binary="/path/to/keepsess")`，其次是 `KEEPSESS_BINARY`，未设置时从 PATH 查找。安装和导入 Python 包无需 Go。

## 使用

```python
import os
from keepsess import Keepsess

with Keepsess() as ks:
    ks.configure(instance_name="Python 巡检")
    conn = ks.connect(
        protocol="ssh", mode="exec", host=os.environ["SSH_HOST"], port=22,
        username=os.environ["SSH_USER"], password=os.environ["SSH_PASSWORD"],
    )
    result = ks.exec(session=conn.session, command="uname -a")
    print(result.output)
    print(result.exit_code, result.warning)
```

异步程序使用 `async with AsyncKeepsess() as ks`，并 `await ks.*()`。同步客户端支持跨线程调用；异步客户端应在同一事件循环中使用。

### 直连正在运行的 AI / `keepsess serve` 实例

当 AI 已经通过 MCP 持有远端会话（例如独占串口 Console 或多跳跳板后的交换机/防火墙），且需要低延迟循环交互（如启动时连续发送 `Ctrl+B` 进 BIOS/BootROM）或自定义编排时，Python 可以直接 attach 到该 `keepsess serve` 实例（不依赖 Web daemon）：

```python
from keepsess import Keepsess

with Keepsess.attach("<instance_id>") as ks:
    # 复用宿主进程中已有的 session，无需重新认证或抢占串口
    for _ in range(30):
        res = ks.send_text(session="s1", data="\x02",
                           read_total_timeout_ms=300, read_idle_timeout_ms=100)
        if "Boot Menu" in res.output:
            break
# 退出 with 仅断开 Python 本地连接，不会关闭宿主进程或其远端会话
```

异步程序使用 `async with AsyncKeepsess.attach("<instance_id>") as ks`。宿主进程默认监听本机随机回环端口，并将地址和随机令牌以 `0600` 权限写入 `~/.keepsess/instances/<instance_id>.json`（令牌不进入 MCP 上下文）；如需关闭本机 attach，可在 `~/.keepsess.toml` 中设置 `[attach] enabled = false`。

## 关键约定

- 默认每个客户端持有一个长期运行的 `keepsess serve` 并自行建连；如需复用本机运行中的 `keepsess serve`（如 AI 持有的独占串口或跳板会话），使用 `Keepsess.attach(instance_id)` 直连。使用上下文管理器，或显式 `close()`；关闭连接不保证远端程序退出。
- 参数名、毫秒单位、执行语义和 MCP 一致，配置保持顶层。`None` 表示省略；`False`、`0`、空字符串原样发送。connect/configure 修改默认值，操作参数只影响本次。
- 返回值支持 `conn.session`、`result.peer.server`、`config.config.read_only` 等点语法；`to_dict()` 保留服务端实际字段，未知字段存入 `extra`。
- `ToolError.result` 保留完整类型化结果；远端非零退出码本身不抛出工具异常。`exit_code=None` 不代表成功，空输出不代表没有执行。
- Python 优先用 `send_text` / `sendline_text`。普通字符串 `"\r"`、`"\x03"` 已包含实际控制字符；原始字符串 `r"\x03"` 保留字面反斜杠。只有明确需要再解码一层时使用 `*_escaped`。`line_end` 仍是工具解释的可见转义，如 `r"\r"`。
- Python 本地响应等待默认 `rpc_timeout=125` 秒，启动握手默认 `startup_timeout=15` 秒；构造时可修改，只接受有限正数。服务端单 RPC 仍为 115 秒，exec 默认等待 120 秒；配置的完成等待超时默认尝试 TERM，RPC 预算到期不发 TERM。
- 长命令可用 `collect_output=False` 启动，再通过 handle 调用 `task_wait` / read；需要自行设置总预算。`term_on_timeout=False` 只结束等待。客户端不自动重连、重启或重放输入。
- 全部 31 个工具固定可发现，无 tool_profile 开关。exec 仅在恰好保留一个会话时可省略 session；建议脚本显式传入 conn.session。会话不会因空闲断开。用 close(session=conn.session) 释放不再使用的会话。
- 文件传输和 SSH 隧道可用 get_file/put_file、tunnel_open/list/close；文件的本机路径及本地监听均相对 Go 引擎所在主机，隧道 handle 与 task handle 不混用。详见[文件传输与隧道](../docs/usage.md#文件传输与-ssh-隧道)。
- 输出默认每页 64KiB，应处理 `more`、截断和历史丢失。并发、队列、输入输出均有界；本地超时或取消不保证远端任务终止。

## 人类观察与详细用法

沿用 `~/.keepsess.toml`，Web 默认开启，Python 实例加入现有共享界面。`ks.meta.web` 或 `ks.list().web` 提供入口；使用 `instance_name` 命名。观察不消耗脚本读取游标，退出后保留归档。人工输入可能与脚本竞争；历史可能保存终端输入中的密码。

[完整指南与长任务示例](guide.md) · [SSH 示例](examples/ssh_exec.py) · [项目说明](../README.md)

开发检查（仓库根目录）：

```sh
PYTHONPATH=python python3 -m unittest discover -s python/tests -v
python3 python/tools/generate.py --check
```

工具 API 契约 2 删除 `sess_` 前缀：使用 `client.connect()` / `client.exec()` 等同名方法，旧方法不再提供。命名连接可用 `client.connect(profile="server", mode="exec")`；配置和生命周期见 [使用文档](../docs/usage.md#命名连接-profile)。SDK 在初始化时检查 `_meta.api_contract`，缺少契约声明或值与 `"2"` 不符会终止握手并回收子进程。

`client.close(session="s1")` 调用工具关闭一个会话，保留 SDK 客户端进程；`client.close()` 无参数时关闭客户端及其全部连接。异步客户端规则相同，使用 `await`。
