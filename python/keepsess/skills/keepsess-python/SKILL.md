---
name: keepsess-python
description: 使用 keepsess Python SDK 编写和维护 SSH/Telnet 自动化脚本，或为项目安装、更新 SDK 和配套 skill。
---

# keepsess Python 脚本

从目标项目目录使用脚本实际运行的 Python 解释器。首次安装运行 `python /path/to/checkout/python/keepsess_sdk.py install`。已有 SDK 时可用 `python -m keepsess install` 给当前项目安装本 skill。默认写入 `.agents/skills/keepsess-python/SKILL.md`，自定义位置使用 `--skill-dir DIR`。

需要更新时，先用 `python -m keepsess source` 查看该 SDK 构建记录的 Git 拉取地址，再运行 `python -m keepsess update` 安装其默认分支上的 SDK 并刷新本项目的 skill。自定义目录时传入相同的 `--skill-dir`。仅有 Go 引擎时，`keepsess source` 或 MCP 初始化结果的 `_meta.git_pull_url` 提供引擎源码仓库；克隆后可从其中的 `python/` 安装。

脚本使用 Python 3.10+ 和独立的 keepsess 0.3.x 引擎（工具契约 2）。可通过 `Keepsess(binary=...)`、`KEEPSESS_BINARY` 或 PATH 选择引擎。默认每个客户端拥有独立的服务进程和句柄；用上下文管理器管理连接，异步程序使用 `async with AsyncKeepsess()` 并等待各方法。

```python
from keepsess import Keepsess

with Keepsess() as ks:
    # server 是用户已在 ~/.keepsess.toml 配置的 SSH exec profile。
    conn = ks.connect(profile="server", mode="exec")
    result = ks.exec(session=conn.session, command="pwd")
    print(result.output, result.exit_code, result.warning)
```

- 单条 SSH 命令使用 `mode="exec"`。保留返回的任务 handle，按需用 `task_wait` 和 read 方法收齐后续页。长任务设置总等待预算；每次等待可用 `term_on_timeout=False` 保持远端任务运行。检查退出码、信号和 warning，未知结果时避免重放命令。
- Telnet 及持久 SSH 控制台使用 `mode="stream"`。用 `sendline_text` 自动追加一次行尾，`send_text` 精确发送 Python 字符串，包括实际的控制字符。仅在需要再解码一层可见转义时使用 `*_escaped`。空输出时按 session 有界续读，避免重复提交输入。
- 参数和方法可用 `help(Keepsess.exec)` 或 `ks.help(topic="exec", parameter="timeout_ms")` 查询。工具错误的结构化回执在 `ToolError.result`，包含已知发送状态和可用句柄。
- 进程重启后，在空客户端用 `ks.restore(instance_id=previous_id)` 恢复已退出实例。ID 来自之前的工具结果或 Web 归档。检查返回的离线会话，按需显式 `ks.reconnect(session="s1")`。不要重放命令或凭据。
- 需要复用 AI 已建立的独占串口或跳板会话（如低延迟循环发 `Ctrl+B` 进 BIOS/BootROM）时，用 `with Keepsess.attach(instance_id) as ks:`（或 `AsyncKeepsess.attach(instance_id)`）直连本机运行的 `keepsess serve` 实例。它读取 `~/.keepsess/instances/<instance_id>.json`（含私有令牌，禁止发布）完成鉴权；与宿主共享同一会话、游标和 `busy` 保护。退出 `with` 或无参 `close()` 仅断开本地连接，不关闭宿主会话（注意不要在 attach 模式下误调 `close_all()`）。
