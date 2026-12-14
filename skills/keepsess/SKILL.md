---
name: keepsess
description: Operate persistent SSH exec or SSH/Telnet console streams through keepsess 0.3, with encoded text, explicit byte escapes, bounded reads and session configuration.
---

# keepsess 0.3 operating skill

For a requested update, find this engine’s Git fetch URL in `initialize._meta.git_pull_url`
or run `keepsess source`. For Python scripts, use the companion `keepsess-python`
skill. From the target project run `python /path/to/checkout/python/keepsess_sdk.py install`
to install the SDK and skill. Later, `python -m keepsess source` shows the SDK’s
build repository and `python -m keepsess update` refreshes both from it.
When low-latency loops or complex orchestration are needed on an active session
(such as repeated `Ctrl+B` during device boot to enter BIOS/BootROM on an exclusive
console or jump session), a local Python script can attach directly to this running
`keepsess serve` process with `Keepsess.attach(instance_id)` (or `AsyncKeepsess.attach`)
without going through the Web daemon or re-authenticating; attached clients share
the same sessions, cursors and busy/read_only guards, and closing an attached Python
client never closes this instance or its retained sessions (avoid calling `close_all`
from an attached script unless intentionally closing all host sessions). Pass only
`instance_id` from `initialize._meta` or `list`—the private local attach token in
`~/.keepsess/instances/<instance_id>.json` never enters MCP output. Set
`[attach] enabled = false` in `~/.keepsess.toml` to disable local attach.

## Quick reference — API contract 2

Server tool names are `connect`, `exec`, `task_signal`, etc., without `sess_`.
Clients may prepend `keepsess_`; use the exact discovered tool name. Refresh
`tools/list` after upgrading. Compare this contract with `initialize._meta.api_contract`
(or `list.api_contract`); build identity alone is not an API compatibility check.

- SSH servers: `connect(..., mode="exec")`, then `exec(command="...")`.
  Switches/routers/console shells/Telnet: `mode="stream"`, then `sendline_text`/read.
- `session` accepts a stable `sN` ID OR the current session name. `handle` accepts
  `taskN` OR the current task name. `name` only assigns/renames; never use it to select.
  Both references remain usable; old names stop resolving after rename. Reserved
  `sN`/`taskN` forms cannot be assigned as names.
- Parameters are top-level. `timeout_ms=120000`,
  `max_output_bytes=65536`, `term_on_timeout=true` are exec defaults.
  `task_signal(handle, signal)` selects a task; send/read uses `session` for streams
  OR `handle` for exec tasks. Byte limits are not token limits.
- Follow `next_action`/`next_arguments` after `output_limit`/`scan_limit` to continue
  the same output. Busy means let the active operation return, not poll exec.
- Never replay commands/credentials on silence or timeout; never guess a session;
  never treat empty output as proof of execution/authentication success or failure.
- After an Agent restart, if the current instance is empty, use
  `restore(instance_id="previous ID")` with the exact ID from earlier results
  or the Web archive. Inspect returned sessions, then explicitly `reconnect`
  only as needed. Restore sends no remote input. Never guess the previous ID.
- Unknown references: inspect `list`/`task_list` and `instance_id`. Closure, expiry,
  a wrong reference and instance change are all possible; do not assume restart.
- `connect(profile="server", mode="exec")` explicitly creates a new connection from
  `~/.keepsess.toml [profiles.server]`; `list.available_profiles` shows names only.
  The mode on each call must match the configured profile. Profiles require protocol/host/port and explicit mode; they do not restore live
  state or replay input. No automatic `last`. See `help(topic="profiles")`.

Routine calls use the short initialize instructions and full tool schemas.
The following reference and `help(topic=..., parameter=...)` provide details on demand.

Start MCP stdio with `keepsess serve`. Use `keepsess version` or MCP initialize to check the
build identity; the 0.3 API replaces interact/read and old wait/input_id parameters.
Optional audit: `serve --log /private/path/audit.jsonl`. Authentication fields are redacted;
commands and send data are recorded and can contain secrets. SSH host-key verification is optional and skipped by default;
provide known_hosts or host_key explicitly when verification is required.


Parameter aliases are a fixed accepted vocabulary, never fuzzy spelling or unit conversion.
Discovery/help show one preferred field per meaning; field descriptions list aliases.
- exec/task_wait: prefer timeout_ms; accept exec_timeout_ms, execution_timeout_ms, exec_total_timeout_ms.
- connect/configure: prefer exec_timeout_ms; accept execution_timeout_ms, exec_total_timeout_ms; timeout_ms is not accepted.
- Prefer read_timeout_ms; accept read_total_timeout_ms.
- read_idle_timeout_ms accepts read_idle_ms; session_idle_timeout_ms accepts session_idle_ms.
- Prefer encode_errors/decode_errors; accept encode_error/decode_error, input_encode_errors/output_decode_errors, and input_encode_error_action/output_decode_error_action respectively. Strategy values are unchanged.
- include_pattern/exclude_pattern/end_pattern also accept include_regex/exclude_regex/end_regex.
- command/data/session accept cmd/text/session_id; exec task handle accepts task_id (never a tunnel handle).
Aliases apply only where the original field is accepted. Multiple names must agree:
numeric arithmetic is compared after evaluation, strings exactly. Conflicts fail before
any operation or output consumption. Top-level values override legacy nested config;
normalize aliases separately within each layer. Nested config accepts only configuration
aliases. Returned config keeps its existing field names. Python methods accept aliases too.

## Human Web terminal and persistent history

`serve` joins the shared per-user daemon, which serves an embedded offline xterm.js interface, default `127.0.0.1:8765`.
Occupied ports are retried; inspect `initialize._meta.web` or `list.web` for the
actual URL and recording health, or run `keepsess daemon status`. Startup notices use stderr only.
Set `[web] enabled=false` in `~/.keepsess.toml` before Agent startup to disable its
Web/history; the old Web command-line flags are removed. Never start another Agent just to obtain the URL.
The browser lists stable session IDs plus model-assigned aliases, retains closed
sessions and offers older instance archives. Viewing an archive never reconnects a session.
Browser input is read-only until explicitly unlocked and returns to read-only on
refresh/reconnection/switch. SSH stream and Telnet can be unlocked directly on the
main page or in a terminal tab; both operate the existing shared session. SSH exec
keeps its main page read-only and opens each human login shell as a separate shN session in the same page. These sessions and their output are hidden from MCP. Unlocking
never overrides session `read_only`. Within one page, stream/Telnet and exec history
share a bounded memory cache
(32 entries, estimated 512MiB). Stream/Telnet switches retain the terminal, UTF-8/ANSI
parser state and viewport, show cached content first, then fetch only newer events.
Input stays locked while catching up and on return. Refresh/eviction/daemon identity
changes require disk replay; raw history never enters localStorage. Human writes
share core write limits and receipts, and are never automatically retried.
Terminal scrollback defaults to 5000 lines, adjustable and saved in that browser;
this does not limit persistent disk history or change MCP output cursors. SSH exec opens a continuous session view by default, showing commands, output and
completion in event order. It has no 20-task pagination or per-task row quota; all
commands share the session scrollback budget. New tasks do not switch this view.
Command history is collapsed by default. Select a command to locate it in the
continuous view. Output follows while at the bottom, and scrolling up preserves position.
Each human shN has its own terminal history and starts read-only.
WebGL rendering is preferred, with DOM fallback on failure;
Ctrl+F searches currently loaded scrollback, not the full disk archive. Desktop
Chromium-based browsers are supported. Dark/light/system theme is browser-local.

User preferences live in `~/.keepsess.toml`; Agent launch arguments need only
`serve`. The first process starts a shared per-user daemon, and all other processes
join its single Web listener. SSH/Telnet connections stay in the original Agent
process. Daemon restart reconnects observation only, never replays terminal input.
Web lists all registered live instances/PIDs and archives; input is read-only on
refresh/reconnect/switch. The daemon stays alive after Agents exit.
After the first successful connect, give the current Agent instance a work label:
`configure({"instance_name":"short task label"})`, without session/settings.
Labels support 1..64 printable Unicode characters and do not change instance_id.
Humans can independently set or clear a persistent display name in the instance
selector, including archives; a human name takes precedence over the AI label.
Instances without session records are hidden; failed connections count as records.

All 31 tools are always discoverable through tools/list, with complete parameter
documentation; no discovery profile or expansion call is needed. send_escaped
decodes once and appends no line ending; include CR/LF explicitly when needed.
sendline_escaped decodes once and appends one configured line ending.
Inspect effective session settings using configure({"session":"s1"})
with no patch, or get_config. Legacy [tools] profile settings are ignored.

History defaults to `~/.keepsess/history` (an existing legacy default directory is
reused), with private instance directories/files. Commands, raw terminal input
(including passwords) and output are retained; structured connection credentials
and env fields are excluded from terminal history. Successful connections now save
separate private records under `<history.dir>/<instance>/connections/`, including
target and jump passwords in plaintext (directories 0700, files 0600), but no private
keys or key passphrases. Browser “连接管理” groups live/archived records by username, host, port and protocol,
without displaying session IDs. New successful credentials update the current value;
changed target/jump passwords retain private version history under `connections/versions/`.
Unchanged passwords do not add duplicate changes. Current and historical passwords
are fetched only by a same-origin POST after “显示密码” is checked, and cleared from
the page when hidden, switched or closed. No credential values enter preferences.
Telnet credentials can be entered manually for reference only, without sending
input or changing reconnect options; never infer login success or passwords from
terminal output. Password input left blank preserves its saved value; an explicit
checkbox clears it. Old records are not reconstructed. Never publish connection records, history, `.keepsess.toml`, `~/.keepsess/instances/` attach descriptors, or the daemon
runtime token. `[history] dir` changes location; `max_bytes` enables a capacity
guard (0 means unlimited disk capacity; the guard never automatically deletes archives). Recording failures/gaps do not block remote
connections. `[web] enabled=false` disables registration/terminal history for this Agent; private successful-connection
records are still saved, including when the Web daemon is unavailable.
Web/history changes need `keepsess daemon stop`; live Agents may restart it and
register again. Changing history.dir requires restarting existing Agents too.
`keepsess daemon status` reports the URL without exposing the IPC token.

For reverse proxies configure `[web] base_path="/keepsess/"` if the prefix is
forwarded; if stripped, retain internal `/`. Assets/API/WS resolve relative to the
browser URL, whose entry path should end in `/`. IP/localhost access needs no fixed
public URL. Preserve Host including its port; HTTPS/WSS can terminate at the proxy.
DNS names require `[web] public_url="https://host/keepsess/"`; the same setting can
declare an external Origin when a proxy rewrites Host. Forwarded headers do not
bypass Host/Origin checks. `[web] listen` explicitly sets nonlocal binding;
external authentication belongs to the proxy. No observation may replay input
after a lost receipt.

## Install only when requested

`keepsess install [FILE] --client claude|cursor|vscode|codex` installs the executable, MCP entry
and embedded skill. FILE is the target client config; omitted means the selected client's
project config. Default client auto/no file uses Claude Code .mcp.json. Standard .cursor/mcp.json,
.vscode/mcp.json and .codex/config.toml paths are recognized; --client resolves ambiguity.
Use --dry-run to inspect destinations without writes, --dir for managed binaries, and
--skill-dir for a nonstandard skill location. Custom/global config paths need the intended
skill directory explicitly when it differs from project defaults.

The installer preserves other servers, comments, existing keepsess serve arguments/env and
permission settings; changed files get private backups. It copies the executable into a
content-addressed directory, so the original download can be moved. It does not start services
or approve/trust MCP tools. Reload the client and use its own trust flow. Generic JSON clients
must support the selected skill discovery directory. Unsupported TOML layouts or conflicting
keepsess entries fail before writes. Never publish config backups that may contain secrets.
All 31 tools are discovered through MCP tools/list, not individual installation.

## Progressive built-in help

Tools/list includes complete tool and applicable parameter descriptions, including nested fields, defaults, ranges, target exclusivity, escaping and execution boundaries. Routine calls do not require loading this full skill or invoking help. For uncertain details use help(): no arguments returns a compact directory; topic="exec" returns one tool's full schema; topic="exec", parameter="env" returns one parameter. Semantic topics: connections, tasks, timeouts, ssh_jumps, naming, exec_environment, interactive, read_only, output, configuration. Configuration fields can be queried with topic="configuration", parameter="line_end".

Use query="RPC 超时" or query="跳板 telnet" for built-in keyword/full-text search (English/Chinese aliases). Default 3 results, limit 1..5, snippets about220 characters; expand the returned topic/parameter rather than requesting all help. Query max512 bytes/16 terms; query is exclusive with topic/parameter, and parameter requires topic. No match returns matched=false. Help reads static built-in documentation only, never endpoint output, credentials, files or network; it changes no session state. Full help and defaults come from the runtime definitions. Older ignored per-operation config overrides remain accepted, but are omitted from discovery/help; meaningful options stay available at the top level. Numeric settings still accept bounded arithmetic strings.

## Connect and configure

Session/task names: connect and exec accept optional name. Names are mutable aliases; results keep stable sN/taskN IDs plus name. References accept either ID or current alias. rename(session,name) and task_rename(handle,name) change aliases without reconnecting or restarting; old aliases stop resolving. Names are 1..64 ASCII alphanumeric/._-, start alphanumeric, and may not use reserved sN/taskN forms. Session names and global task names have separate namespaces; duplicates (including concurrent starts) are rejected before application input. Names expire with retained records and can be reused; prefer stable IDs for long workflows.

Every tool result carries instance_id (tunnel_list keeps its array and uses result._meta plus each item). A fresh process starts with a random Bitcoin Base58 ID. With a valid saved snapshot, restore preserves session IDs, aliases, settings including read_only, and Web history. Only the owning stdio client can restore into an empty instance. Active owners and archives without a snapshot are rejected. Closed or expired sessions, tasks, tunnels, buffers and human shells are not resumed. Old outcomes may be unknown. Never replay input.

All tool input parameters are top-level, including timeouts, encoding, line_end, output limits and read_only. Never wrap settings in config. Connect/configure set session defaults; operation-level settings only affect that call. Connection-only/read_only settings remain restricted to connect/configure. Legacy nested config is accepted only for compatibility; top-level values take precedence.

`connect` requires mode on every call. Direct connections also require protocol, host and port. For SSH, conditional
required also requires username and at least one of password/keyfile (both are allowed),
and optionally known_hosts or pinned host_key; human Web shells default to stream. Specify mode="exec" for independent SSH commands. Use mode="stream" for network
consoles AND interactive shells, including interactive Bash. Telnet only supports stream and is plaintext.
Use stream send/read for persistent terminal shells, console logins and all Telnet. Explicit
interactive exec tasks are supported on SSH mode=exec with their own handle. Selecting
SSH transport does not make an interactive session an exec session. Do not use exec as a probe
or fallback when a stream is silent. Always use the actual short session
handle returned (s1, s2, ...); do not select a session implicitly. IDs are not reused in-process.
Connect returns no terminal output and does not consume the greeting.
SSH skips host-key verification by default and does not read/write known_hosts automatically.
Provide host_key or known_hosts explicitly to enable verification; failures are errors. Legacy
insecure=true explicitly skips verification even with verification fields. Priority: insecure=true,
host_key, known_hosts, default skip. insecure=false alone does not enable verification.

```json
{"read_idle_timeout_ms":500,"read_total_timeout_ms":30000,"protocol":"telnet","mode":"stream","host":"switch.example","port":23}
```

For SSH or Telnet targets, optional top-level ssh_jumps is an ordered array of up to 8 SSH hops, nearest first. Each hop takes host, username, password and/or keyfile; port defaults 22. key_passphrase, host_key, known_hosts and insecure work independently with the same verification precedence as the target. No inherited credentials or host-key policies. Order example: local -> ssh_jumps[0] -> ssh_jumps[1] -> target. Errors identify 1-based hop_index (target is hop-count+1), host/port, from_host (logical configured previous host, first is local), stage and target. direct-tcpip supports SSH exec/stream and Telnet stream; existing forwarded listener addresses can also be connected directly. The separate tunnel_* tools manage listeners on an established SSH session. Requires direct-tcpip forwarding on every jump; no remote shell ssh commands. protocol selects the final target: SSH supports exec/stream; Telnet requires stream and uses the internal Telnet codec. The old jumps parameter is rejected. One connect_timeout_ms covers the entire chain, including forwarding/authentication. Failure/cancellation closes the chain, without retries. Explicit reconnect privately reuses all hops/current configuration; close releases them. Only SSH targets expose final target peer identity; Telnet targets never report a hop as their peer; audit recursively redacts hop passwords/passphrases. SSH keepalive traverses the chain to the SSH target or, for Telnet, the final SSH jump; this does not prove Telnet login/application readiness; TCP settings/backpressure apply to the first TCP socket.

Example connect:
```json
{"protocol":"ssh","mode":"exec","host":"target.internal","port":22,"username":"target-user","keyfile":"/path/to/target_key","ssh_jumps":[{"host":"jump1.example","username":"jump-user","keyfile":"/path/to/jump1_key"},{"host":"jump2.internal","username":"jump-user","keyfile":"/path/to/jump2_key"}],"connect_timeout_ms":30000}
```

For a Telnet target, no target SSH username/password is required. Observe prompts and explicitly send Telnet login input through stream tools; never auto-replay credentials. The final jump-to-Telnet leg is plaintext. Example:
```json
{"protocol":"telnet","mode":"stream","host":"switch.internal","port":23,"ssh_jumps":[{"host":"bastion.example","username":"jump-user","keyfile":"/path/to/jump_key"}],"connect_timeout_ms":30000}
```

`configure(session, ...settings)` atomically updates only supplied fields. `get_config`
returns effective values, descriptions, units and capabilities, without credentials. All send,
exec and read tools accept top-level settings for that call only; active operations retain their
snapshot except the live read_only guard, which is rechecked before writing. read_only, connect_timeout_ms, session_idle_timeout_ms, tcp_keepalive_ms, ssh_keepalive_ms and ssh_keepalive_timeout_ms cannot be overridden
per operation. Changing connect_timeout on an established session stores it for the next
reconnect; explicitly pass those settings again for a new connect.

Defaults: read total 30000ms; read idle 500ms; exec total 120000ms; connect/write 10000ms; unused session 7200000ms;
TCP keepalive 15000ms; max input 4096 bytes; max output 65536 bytes; encoding utf-8; end_pattern
empty (disabled). Idle read/session timeout and keepalive accept 0 to disable; total read must
be 1..110000ms; timeout_ms is 1..300000ms. One RPC is capped at 115s. Numeric config accepts integers or simple arithmetic
strings such as "30*60*1000", without function calls or arbitrary evaluation.

## Explicit reconnect

reconnect({"session":"s1"}) closes the old transport and reuses its private original
connection parameters plus CURRENT session config (including read_only and connect_timeout_ms).
The handle remains s1. SSH authentication runs normally; key/known_hosts paths are reread.
It NEVER sends terminal Enter, Telnet credentials, setup commands or historical application
input. It discards all old task handles and buffers/cursors; new output starts at offset 0 and remains unread.
Persistent shell cwd/environment, device view and terminal login state are not restored.
Read and inspect the new stream before deciding what to send.

Active reads/writes/configure/reconnect or running exec return busy without disconnecting.
Failed/cancelled/timed-out reconnect retains the disconnected handle and parameters for an
EXPLICIT retry, never automatic replay. close/close_all cancel an in-progress reconnect and
release the handle/parameters; a closed/expired handle needs a new connect. Credentials
are private process memory, absent from list/get_config/reconnect results. Reconnect does not
imply device state reset; a console server may still expose the same downstream terminal.

## Connection health and peer identity

Default session idle retention is 2 hours without tool operations, not a fixed connection age.
Active tasks/readers/writers prevent reclamation. SSH uses both OS TCP keepalive and protocol
keepalive@openssh.com every 30000ms, with ssh_keepalive_timeout_ms=10000 for each reply.
ssh_keepalive_ms=0 disables it. Negative replies prove responsiveness too. Only one probe is
outstanding; deadline closes transport and marks unfinished tasks unknown. In-flight probes
keep their deadline when configured. Probes never send terminal input or refresh local idle.
They cannot prevent reboots or terminal application login timeouts; direct Telnet uses TCP only; Telnet via ssh_jumps additionally probes the last SSH jump.

On transport failure inspect disconnect_reason/error; prefer reconnect when the handle
is retained. reset_by_peer, transport_timeout, keepalive_timeout, ssh_disconnect, remote_eof
and transport_error describe evidence, not guaranteed device root causes. EOF does not prove
an idle timeout or reboot. Reclaimed/closed handles return session_idle_expired/explicit_close
with next_action=connect. Up to 128 credential-free reason records last 2h, possibly less
under capacity pressure. unknown_handle may mean a released/expired handle or service restart;
do not infer a device reset or replay earlier commands.

SSH connect/reconnect includes peer.server (bounded software banner) and peer.host_key (SHA256).
Only when changed on the same handle: peer.host_key_changed=true. Ordinary read/send/list omit
identity to save tokens. This is observational metadata, not proof of physical device identity,
Linux image version or reboot. Default host verification policy is unchanged. No automatic
uname or shell probes. A failed reconnect never presents a cached identity as a new observation.

Completion waits default to 120s and accept up to 300s; a single RPC still has a 115s budget.
If the RPC budget expires first, return the task handle WITHOUT TERM and continue via
task_wait/read. Only the configured completion-wait timeout can trigger term_on_timeout;
it is not a background runtime timer, and collect_output=false still creates no runtime timer.

## Output projection

All collecting tools support strip_ansi=false by default, include_pattern and exclude_pattern (Go RE2, max 1024 bytes). ANSI removal precedes line filters; raw history and byte offsets are preserved. end_pattern matches the original decoded text before projection; exec still ignores end_pattern. Each projected page scans at most 64KiB raw bytes and may return scan_limit; continue with the same handle/session. Lines above 16KiB use bounded fragments (line_fragments=true); complete characters/rendered escapes stay indivisible. Filters return kept lines/fragments atomically: too-small output budget reports minimum_output_bytes. Filtered bytes advance the incremental cursor; empty projected output is not proof the device sent nothing. Counters filtered_bytes/filtered_lines/stripped_bytes describe projection, separate from dropped_bytes history loss. Incomplete lines wait for a line boundary or collection return condition; incomplete ANSI remains unread. view_incomplete on an oversized unfinished control sequence requires explicit raw inspection rather than repeated identical reads. To read raw retained history, set strip_ansi=false and both patterns empty. History remains subject to normal retention/eviction limits.

## Read-only observation

read_only is a boolean session config, default false. Set it on connect or explicitly with
configure: {"read_only":true,"session":"s1"}. It cannot be overridden in
ANY operation (true and false are both rejected). When enabled, all four send tools
and exec return input_state=not_sent with error starting "read_only:"; no application
input is written and no output is consumed. Reads, get_config, list and close remain available.
Manual signals are rejected and automatic timeout TERM reports skipped_read_only. Protocol negotiation and TCP keepalive continue normally.

If an application write is in progress, a configure patch containing read_only returns busy
and applies NONE of the patch. Retry configure explicitly after the write finishes. Successful
enabling serializes with writes; even operations holding an older config recheck the live guard
before sending. Already running remote commands are not stopped; their output remains readable.
Do not disable read_only automatically to retry a rejected send. This is an accidental-input
guard, not authorization: configure can explicitly disable it. Independent connection cursors
do not guarantee the console server broadcasts output or permits concurrent connections.

## Choose exec or stream

| Task | Connection and tools |
|---|---|
| Independent non-interactive SSH command with protocol exit status | SSH mode=exec; exec |
| Interactive Bash/shell, persistent cwd/environment, login dialog, switch/console | SSH mode=stream; sendline_text/send_escaped and read tools |
| Explicit interactive process such as GDB | SSH mode=exec; interactive=true, optional pty=true; send/read with task handle |
| Any Telnet connection, including username/password input | mode=stream; send/read tools only, NEVER exec |


- For exec, session may be omitted: infer it only with exactly one retained session, counting disconnected and stream sessions too. No sessions: connect first. Multiple sessions: specify session explicitly; never select by connectivity, mode or recency. A disconnected sole session requires explicit reconnect. Explicit invalid sessions never fall back. Results retain the actual session. Task tools still require handle; task_list() still lists all tasks.
- `exec(command, session?, timeout_ms?, term_on_timeout?, ...settings?)`: **SSH mode=exec only**, with stdin EOF by default.
  SSH mode=stream and all Telnet sessions immediately return a tool error without sending
  input; there is no fallback to a shell. Use sendline_text/send_escaped for
  interactive streams, never probe the same command with exec first. Uses a fresh SSH channel on the
  persistent transport; shell cwd/variables do not persist. Combined stdout/stderr and protocol
  exit status determine completion, never text markers. If running=true, read the existing
  operation; do not resubmit. Missing exit status is an unknown outcome with warning and no
  exit_code; transport remains usable. exec_finish means channel completion, not success.
  Prefer timeout_ms on exec/task_wait; exec_total_timeout_ms remains a compatibility alias.
  Both top-level names must evaluate equally if supplied together, or fail before input.
  connect/configure prefer exec_timeout_ms; returned config keeps exec_total_timeout_ms. timeout_ms is operation-only.
  Use top-level timeout_ms and term_on_timeout for per-call completion waiting. They override session defaults and legacy nested config values without changing session config.
  **exec ignores read_total_timeout_ms, read_idle_timeout_ms and end_pattern**, from BOTH
  persistent and per-call config. It waits on independent timeout_ms (default 120000,
  range 1..300000), measured from collection after command startup; startup still has
  write_timeout_ms and the whole RPC cap remains 115s. Set top-level timeout_ms for a
  different execution wait, not a read timeout. Quiet commands and prompt-like text must not
  end the exec wait. collect_output=false returns a process-local task handle (task1, task22, ...)
  after startup, without an execution wait or background runtime timer. Async tasks may run
  concurrently with each other AND with sync calls. Only simultaneous collect_output=true exec
  calls on one session exclude each other: busy/not_sent, no queue. Every sync call releases
  its slot when it returns, even if its program has not exited.
  term_on_timeout defaults true: exec/task_wait completion timeout attempts TERM once and
  returns a handle without waiting for exit. Override false to wait without signalling.
  Read timeouts, collection cancellation, output limits and decode errors NEVER send TERM.
  Signal sent means only request write completion, not remote delivery/exit or process-tree
  termination. No automatic KILL, retry or replay. Signals have a 1s write bound within the
  115s RPC budget; stalled setup/control writes may close the shared transport to unblock I/O,
  affecting all tasks with explicitly unknown outcomes. Ordinary timeouts preserve transport.
  Sync exec_finish with all output returned omits handle (including nonzero exit status).
  Early returns, uncertain startup and remaining output return handle. All executions retain
  bounded records discoverable through task_list. There is no exec silence watchdog.

Exec startup defaults login=true: bash --login -c with noninteractive stdin EOF, no implicit PTY. Missing Bash fails without fallback or replay. Profiles may emit output/run initialization and do not necessarily load .bashrc. Optional env (max 128 string values, shell identifier keys) and cwd run AFTER profiles, before command; failed export/cd prevents the command. Values/paths are shell-quoted; env is audit-redacted. Task settings never persist to the session. login=false sends the original command only if cwd/env omitted; otherwise bash -c applies overrides without login initialization. Wire command including wrapping is subject to max_input_bytes. Do not disable login solely due to silence or retry a possibly started command.

Every task_wait starts a fresh completion-wait budget. Collection returns wait_elapsed_ms; task records expose started_at/task_elapsed_ms (frozen on completion). total_timeout includes timeout_source rpc_budget/exec_wait/caller_deadline; read timeouts can report read_total. Only exec_wait timeout may attempt TERM. After rpc_budget, continue status/read/wait on the same handle, never resubmit; instance change errors call for list inspection.

Task operations (31 tools total):
- task_list(session?): list retained tasks; no output consumption.
- task_status(handle): immediate state, exit information, more, latest signal; no consumption.
- task_wait(handle, timeout_ms?, term_on_timeout?, ...settings?): completion wait plus incremental collection; uses timeout_ms
  and term_on_timeout, ignoring read timeouts/patterns. Never launches input or takes the sync exec slot.
- task_signal(handle, signal): bounded SSH signal, e.g. TERM/INT/KILL (without SIG prefix).
  read_only blocks manual and automatic signals. request_state is sent/not_sent/unknown,
  skipped_read_only or skipped_finished. Inspect state again to establish completion.
- task_close_stdin(handle): send SSH stdin EOF on an interactive task; no output consumed; read_only guarded.
- task_release(handle): delete a completed idle record and its output. Live, unknown and
  actively accessed tasks return busy. Close the connection to discard all associated handles;
  this does not guarantee remote program exit.

Each task owns a separate output buffer and cursor. All four read tools accept exactly one of
session (stream) or handle (exec); never guess a task from a connection ID. Read config remains
independent of completion wait config. One reader per task; status/signals may run during waits.
State is starting/running/finished/unknown. finished means channel completion; missing exit
status remains an unknown outcome with warning. exit_signal is reported separately from exit_code.
Limits: 8 unfinished tasks/16 retained records per connection; 64 unfinished/128 retained
records globally; 1MiB history per task. Completed records expire after 30min and can be evicted
sooner at capacity, oldest first, excluding active operations. Unknown/live tasks are not evicted
for capacity. Missing/expired handles fail explicitly; never replay because a handle expired.

- Stream/interactive-task send tools: send_text, send_escaped, sendline_text, sendline_escaped (all prefixed ).
  They send and collect unread output by default, using bounded deadlines. Set
  collect_output=false to return only a send receipt, e.g. when another call is already reading.
  The observed stream is NOT attributed to the latest input. No input IDs or automatic replay.

`send_text` encodes literal Unicode text with encoding; it does not parse escapes or append bytes.

When writing Python automation with the keepsess SDK, prefer `send_text` and
`sendline_text`; do not mechanically translate MCP escaped sends into Python
escaped sends. Ordinary Python string literals already interpret escapes:

```python
ks.send_text(session=sid, data="\x03", collect_output=False)  # actual Ctrl-C
ks.send_text(session=sid, data="show version\r")              # one actual CR
ks.sendline_text(session=sid, data="show version")           # configured ending
ks.send_text(session=sid, data=r"\x03")                      # literal backslash+x03
```

The SDK serializes these strings without another escape-decoding pass. Preserve
literal backslashes in paths/commands with raw strings or normal Python quoting;
do not run `unicode_escape` or apply `*_escaped` to ordinary runtime text. Use
`*_escaped` only when the input intentionally contains visible escapes requiring
one tool-side decode, e.g. `data=r"\x03"`, or exact byte escapes outside the text
encoding. In particular, Python `"\xff"` is Unicode U+00FF and text-encodes according
to `encoding`; it is not necessarily raw byte FF. This preference applies to send
`data`: `line_end` remains tool-decoded visible escape text (`line_end=r"\r"`),
and regex patterns retain their own syntax (usually Python raw strings). Never
add a second line ending to `sendline` data.

`send_escaped` decodes ONE visible escape layer after JSON decoding: \0 \r \n \t \xNN produce
bytes, ordinary Unicode and \uNNNN/\UNNNNNNNN use encoding. \\ produces a literal backslash;
Go three-digit octal escapes are also accepted. Unknown/incomplete escapes reject before writing.
HTML entities remain literal. Unencodable input rejects the entire operation, never partial text.

| Logical data value for send_escaped | JSON arguments (serialization example) | Wire bytes |
|---|---|---|
| `\r` (one visible backslash) | `{"session":"s1","data":"\\r"}` | CR (0D) |
| `\x03` | `{"session":"s1","data":"\\x03"}` | Ctrl-C (03) |
| `\0` | `{"session":"s1","data":"\\0"}` | NUL (00) |
| `\\r` (two visible backslashes) | `{"session":"s1","data":"\\\\r"}` | literal backslash + r |

The model's native tool-call format is not necessarily JSON. DeepSeek V4.1's public DSML
reference uses raw parameter text for string="true": its data body should contain visible
\x03, not the extra backslash needed in the JSON serialization example. Objects/arrays marked
string="false" still use JSON. The serving layer/agent performs serialization; do not manually
copy JSON's doubled backslashes into an as-is string parameter. Valid JSON encode/decode pairs
preserve the logical value. keepsess then decodes ONE escape layer for escaped sends only;
text sends do not decode it. DSML is XML-like, not a promise to decode HTML entities: &#13;
remains five literal characters. Never repeatedly pre-decode strings or assume an agent's
additional transformations without inspecting that agent.
Raw and escaped sendline append configured line_end exactly once, even if input already has an
ending. Empty data is allowed. line_end is visible escape text decoded at configuration time
as UTF-8 plus byte escapes: SSH defaults \r, Telnet \r\n. Use send_text/send_escaped without a line ending for pager space, Tab,
or controls that must not append an Enter. Never silently change raw bytes to repair CRLF.

```json
{"end_pattern":"(?m)^<[^>\r\n]+>\\s*$","session":"s1","data":"display version"}
```

Use the above with sendline_text. Supply an observed prompt regex, not a guessed vendor
mode. Adjust to [~host], [*host], or nested views when observed; a pattern match does not prove
command success. Use a pager's observed pattern and send_text data=" " for the next page.
Do not automatically commit/save/discard configurations or answer confirmation questions.

## Interactive exec stdin and PTY

exec defaults interactive=false and pty=false: stdin EOF preserves ordinary command behavior.
For GDB or another interactive process, opt in BEFORE startup:

```json
{"session":"s1","command":"gdb ./app","interactive":true,"pty":true,"collect_output":false}
```

Read the returned handle's prompt, then use any of the four send tools with handle INSTEAD OF
session. Example sendline_text({"line_end":"\\n","handle":"task1","data":"bt"}).
interactive does not change collection or timeout defaults. Prefer collect_output=false for
startup; synchronous collection may also receive concurrent collect_output=false input.
Task input has its own busy writer guard; output has a separate reader guard. Raw/escaped
encoding, line_end, max_input_bytes, backpressure and collection semantics match stream sends.
Never send task input to its parent session: that session is an exec connection, not the stdin.
A task started without stdin cannot enable it later. Inspect interactive/pty/stdin_open in status.

pty=true requires interactive=true and requests vt100 before exec. PTY changes terminal line
discipline, echo, newline and stdout/stderr behavior; servers may merge stderr into terminal
output. Configure line_end explicitly for the program. No PTY is allocated by default.
Without PTY Ctrl-C/Ctrl-D are bytes, not guaranteed signals or EOF; use task_signal for signals.

task_close_stdin({"handle":"task1"}) sends SSH stdin EOF without consuming output or
closing the connection. Repeated closure sends no second request. It does not guarantee exit;
continue read/task_wait. Sending \x04 is not equivalent to closing stdin. Current session
read_only blocks both task sends and EOF. Bounded stalled/cancelled writes close shared transport
and report unknown outcomes for affected tasks; never retry automatically. Ordinary input errors
leave the transport usable but mark stdin unavailable. close_stdin accepts handle only.

## Send receipts and silent login are not authentication results

Keep input_state="sent"; for stream sends it means LOCAL write completion, not device acceptance. Renaming it
to accepted would suggest an acknowledgement the stream protocol cannot provide.

| Receipt | What it proves | What it does NOT prove |
|---|---|---|
| sent (stream) | Local writer completed the full application input | Peer delivery, device application processing, successful authentication, or shell readiness |
| sent (exec startup) | SSH exec channel start request succeeded | Command completion, exit success, or a terminal login result |
| sent (task input / EOF) | Local stdin write / EOF request write completed; EOF has no application-byte count | Program consumption, command success or exit |
| not_sent | This attempt wrote no new application input | The outcome of any earlier attempt |
| unknown | Write/setup failed, timed out or was cancelled; partial delivery/execution is possible | That zero bytes reached the peer |

input_bytes counts intended application bytes after encoding/escapes, including line_end;
written_bytes counts bytes accepted by the local writer, excluding SSH/Telnet framing. In
unknown state it is only a confirmed lower bound; 0/omission is not proof of zero delivery.
TCP queue drain, keepalive, connected=true or even a TCP acknowledgement cannot establish
that the terminal application accepted the password. A stream offers no per-input delivery
or authentication acknowledgement, and output is not attributed to the latest input.

After sending a username/password, output="" or absent output with start==end means this read
consumed no raw output bytes. It does not distinguish a correct password with a silent shell,
a password still pending, a device waiting for a different protocol step, or a failed delivery.
Two empty reads provide no authentication verdict. Echo may be disabled (especially passwords).
Check reason/error/more too: an incomplete encoded character may remain unread.

Do NOT label login successful/failed, automatically resend the username/password, change
CR/LF, or send an extra Enter because output is empty. An Enter is NEW input that can submit
an empty password or replay a command. Prefer one bounded read with no input, an observed
prompt/failure regex, and idle timeout disabled when a quiet device needs more time:

```json
{"read_total_timeout_ms":10000,"read_idle_timeout_ms":0,"end_pattern":"(?im)^(<switch>|Password:|Login incorrect)[[:blank:]]*\\r?$","session":"s1"}
```

Use this with read_until; the regex is illustrative and must match the actual device's
observed text. Match only proves that text appeared; console replay/old unread output can
also match, so a prompt is not protocol-level confirmation of this password attempt. If the
bounded read is still empty, report: "local write completed; remote delivery/authentication/
shell readiness unknown" and inspect the endpoint/console service or ask for evidence before
another login input. Do not endlessly poll or reconnect-and-replay credentials as a guess.

Timeout or cancellation during a write closes transport; cancellation during collection only
stops the read. One writer and one reader may run concurrently; same-direction contention is
busy and does not queue input. Never replay sent/unknown input merely because output is empty.

## Read and manage output

Empty collected output includes comment explaining no new output, a timeout, completion,
partial encoded bytes, an insufficient output budget, a historical gap or an error/closure.
This is an observation, not proof the device sent nothing, the command did not execute, or
login succeeded. No such comment is generated for collect_output=false receipts. Inspect
reason/state/exit information and never resend input or append Enter solely on empty output.

- read_available: immediate unread data, no waiting.
- read_until: unread plus future data, until the first end condition.
- read_tail(lines=20): last retained lines; bounded and does not move incremental cursor.
- read_history(offset?): retained history, not all future output; no cursor change. Page with
  offset=end. Neither historical read waits for more bytes.

End reasons: exec_finish (exec only), match, total_timeout, idle_timeout, aborted, cancelled,
output_limit, closed. Immediate reads need no reason when current data is exhausted. Total
clock starts at read invocation; idle starts then and resets on endpoint bytes. These read
conditions apply to read tools and stream-send collection, not exec. Its total_timeout
is instead governed by timeout_ms and may attempt TERM as described above. Ordinary read timeouts leave
connections open. end_pattern matches DECODED unread output, including bytes received before
this send; it does not match reason/error fields. Match consumes only through the match, leaving
later output unread. Never infer input/output pairing or successful execution from it.

Read output is valid UTF-8, without implicit ANSI stripping or EOL normalization. Supported
encodings: utf-8, gbk, shift-jis. Incomplete multibyte characters remain unread until completed;
closed streams/history finalize them under output_decode_error_action. Invalid bytes default
to visible \xNN; to_hex renders <NN>; error reports aborted and leaves the offending byte unread.
A decode error does not itself close transport. Override policy to inspect retained data.

max_output_bytes defaults to 65536 (64KiB), and is 1..524288 (512KiB) UTF-8 display bytes, including escaped invalid-byte text. more=true
means unread bytes remain; use incremental read or read_history offset=end. start/end are RAW byte
offsets, independent of encoding. dropped_bytes reports overwritten history (retention 1MiB).
If minimum_output_bytes is returned, increase output budget to fit the next whole character.

backpressure_bytes=0 disables the optional OS queue threshold. Linux supports SIOCOUTQ queued
bytes (including unacknowledged bytes, entire encrypted transport for SSH); Windows explicitly
rejects a nonzero threshold. Check get_config capabilities. Both platforms still have bounded
writes and SSH flow control. TCP acceptance/queue drain is not remote command completion.

Use list to inspect state. close discards one session and all buffers; close_all
discards every session. Neither returns terminal output; subsequent reads fail. Read first if
output matters. Unused sessions reclaim automatically after session_idle_timeout_ms; remote
closure may happen earlier. Running tasks prevent idle session reclamation; quiet exec tasks have no silence watchdog. If
connected=false, explicitly use reconnect on a retained handle, or connect if the handle
was closed/expired. Inspect remote state before retrying side effects.

## File transfer and forwarding

Use get_file(session,src,dst?) / put_file(session,src,dst) on existing SSH exec/stream connections (including jumps) for binary files, backend auto/sftp/scp/exec. Auto probes backend availability only; a started transfer is never retried. Transfers do not use PTY or the Bash login wrapper. Local means the keepsess host. Download dst must include a filename. Missing local parent directories are created recursively (0700 on Unix) and may remain after failure. Omit dst for an absolute temporary path. Uploads require an existing remote parent directory and stage beside the destination; failed/unknown operations may leave temporary_path. Never replay automatically. overwrite defaults false; no recursion/resume; 110s budget.

Use tunnel_open(session,type,bind_host?,bind_port?,target_host?,target_port?) for local/remote/dynamic/remote_dynamic TCP forwarding. Bind defaults loopback and port 0. Local/dynamic targets connect from final SSH server; remote/remote_dynamic from keepsess host. Dynamic is SOCKS5 CONNECT only. Returned listen_address is usable by Python on the listening host. tunnel_list(session) inspects; tunnel_close(session,handle) releases listener/connections. Disconnect/reconnect closes tunnels without restoring them. read_only blocks uploads/new tunnels, not downloads or existing tunnel traffic. Limits are 16 listeners/session, 64 globally and 64 accepted sockets/listener. Tunnel handles are separate from exec task handles. See help for full parameters.

Use `keepsess daemon upgrade` after installing a new binary to restart observation
with that binary; it does not download updates or restart Agents/remote connections.
Daemon v2 uses Protobuf with capability negotiation; old v1 Agents need a separately
arranged restart. Lost input receipts remain unknown and are never replayed.
