"""Real keepsess process tests. Set KEEPSESS_TEST_BINARY and optionally
KEEPSESS_TEST_SSH_FIXTURE to the built fixture to enable protocol integration.
"""
from __future__ import annotations

import asyncio
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import threading
import time
import unittest
import urllib.request

from keepsess import AsyncKeepsess, Keepsess, ToolError

BINARY = os.environ.get('KEEPSESS_TEST_BINARY')
SSH_FIXTURE = os.environ.get('KEEPSESS_TEST_SSH_FIXTURE')


@unittest.skipUnless(BINARY, 'set KEEPSESS_TEST_BINARY for real engine tests')
class EngineTests(unittest.TestCase):
    def setUp(self):
        self.home = tempfile.TemporaryDirectory()
        self.addCleanup(self.home.cleanup)
        Path(self.home.name, '.keepsess.toml').write_text('[web]\nenabled = false\n')
        self.env = {'HOME': self.home.name, 'USERPROFILE': self.home.name}

    def client(self):
        client = Keepsess(BINARY, env=self.env)
        self.addCleanup(client.close)
        return client.start()

    def test_help_naming_and_typed_tool_errors(self):
        client = self.client()
        self.assertEqual(client.list().sessions, [])
        self.assertTrue(client.meta.instance_id)
        self.assertEqual(client.meta.api_contract, "2")
        source = subprocess.check_output([BINARY, "source"], text=True).strip()
        self.assertTrue(source)
        self.assertEqual(client.meta.git_pull_url, source)
        self.assertTrue(client.help().topics)
        result = client.configure(instance_name='Python巡检')
        self.assertEqual(result.instance_name, 'Python巡检')
        self.assertEqual(client.list().instance_name, 'Python巡检')
        with self.assertRaises(ToolError) as caught:
            client.read_available(session='s999')
        self.assertEqual(caught.exception.result.instance_id, client.meta.instance_id)
        self.assertTrue(caught.exception.result.next_action)

    def test_named_profile_creates_new_connection_after_process_exit(self):
        listener = socket.socket()
        self.addCleanup(listener.close)
        listener.bind(('127.0.0.1', 0))
        listener.listen()
        listener.settimeout(5)
        config = Path(self.home.name, '.keepsess.toml')
        config.write_text('[web]\nenabled=false\n[profiles.fixture]\n'
                          'protocol="telnet"\nmode="stream"\nhost="127.0.0.1"\n'
                          f'port={listener.getsockname()[1]}\n')
        config.chmod(0o600)
        instances = []
        for _ in range(2):
            with Keepsess(BINARY, env=self.env) as client:
                self.assertEqual(client.meta.available_profiles, ['fixture'])
                conn = client.connect(profile='fixture', mode='stream', name='console')
                peer, _ = listener.accept()
                self.addCleanup(peer.close)
                self.assertTrue(conn.connected)
                self.assertEqual(client.list().available_profiles, ['fixture'])
                instances.append(client.meta.instance_id)
        self.assertNotEqual(*instances)

    def test_restore_across_processes_offline_until_explicit_reconnect(self):
        listener = socket.socket()
        self.addCleanup(listener.close)
        listener.bind(('127.0.0.1', 0))
        listener.listen()
        listener.settimeout(3)
        with Keepsess(BINARY, env=self.env) as first:
            conn = first.connect(protocol='telnet', mode='stream', host='127.0.0.1',
                                 port=listener.getsockname()[1], name='before')
            sock, _ = listener.accept()
            self.addCleanup(sock.close)
            first.configure(instance_name='恢复测试')
            first.rename(session=conn.session, name='console')
            first.configure(session='console', read_only=True, read_idle_timeout_ms=173)
            previous = conn.instance_id
            with Keepsess(BINARY, env=self.env) as other:
                with self.assertRaises(ToolError) as conflict:
                    other.restore(instance_id=previous)
                self.assertIn('locked', conflict.exception.result.error)
                self.assertNotEqual(other.meta.instance_id, previous)
        runtime = Path(self.home.name, '.keepsess')
        with Keepsess(BINARY, env=self.env) as second:
            temp = second.meta.instance_id
            self.assertNotEqual(temp, previous)
            for action in [lambda: second.exec(command='anything'),
                           lambda: second.send_text(session='s1', data='never'),
                           lambda: second.read_available(handle='task1'),
                           lambda: second.task_status(handle='task1'),
                           lambda: second.reconnect(session='s1')]:
                with self.assertRaises(ToolError) as caught:
                    action()
                error = caught.exception.result
                self.assertEqual(error.next_action, 'restore')
                self.assertEqual(error.input_state, 'not_sent')
                self.assertEqual(error.instance_id, temp)
            result = second.restore(instance_id=previous)
            self.assertTrue(result.restored)
            self.assertEqual(result.instance_name, '恢复测试')
            self.assertEqual(result.sessions[0].session, conn.session)
            self.assertFalse(result.sessions[0].connected)
            self.assertEqual(second.meta.instance_id, previous)
            self.assertEqual(second.help().instance_id, previous)
            self.assertFalse((runtime / 'history' / temp).exists())
            self.assertFalse((runtime / 'instances' / (temp + '.json')).exists())
            with Keepsess.attach(previous, runtime_dir=runtime) as attached:
                info = attached.get_config(session='console')
                self.assertEqual(info.instance_id, previous)
                self.assertTrue(info.config.read_only)
                self.assertEqual(info.config.read_idle_timeout_ms, 173)
            listener.settimeout(0.2)
            with self.assertRaises(socket.timeout):
                listener.accept()
            with self.assertRaises(ToolError):
                second.restore(instance_id=previous)
            self.assertTrue(second.reconnect(session='console').connected)
            peer, _ = listener.accept()
            self.addCleanup(peer.close)
            peer.settimeout(0.2)
            with self.assertRaises(socket.timeout):
                peer.recv(1)
            self.assertEqual(second.close_all().instance_id, previous)
        with Keepsess(BINARY, env=self.env) as third:
            with self.assertRaises(ToolError):
                third.restore(instance_id=previous)

    def test_telnet_raw_escaped_and_read_only(self):
        listener = socket.socket()
        self.addCleanup(listener.close)
        listener.bind(('127.0.0.1', 0))
        listener.listen()
        received = bytearray()
        errors = []

        def endpoint():
            try:
                conn, _ = listener.accept()
                with conn:
                    conn.settimeout(5)
                    replies = 0
                    # Internal Telnet codec must handle split negotiation.
                    for part in (b'\xff', b'\xfb', b'\x01', b'fixture> '):
                        conn.sendall(part)
                    while True:
                        data = conn.recv(4096)
                        if not data:
                            return
                        received.extend(data)
                        commands = received.count(b'show\r') + received.count(b'plain\r')
                        if commands > replies:
                            replies = commands
                            conn.sendall(b'OK\r\nfixture> ')
            except Exception as error:
                errors.append(error)
        thread = threading.Thread(target=endpoint, daemon=True)
        thread.start()
        client = self.client()
        conn = client.connect(protocol='telnet', host='127.0.0.1',
                                   port=listener.getsockname()[1], mode='stream', line_end=r'\r')
        self.assertEqual(client.get_config(session=conn.session).config.line_end, r'\r')
        prompt = client.read_until(session=conn.session, end_pattern='fixture> ',
                                       read_idle_timeout_ms=0, read_total_timeout_ms=2000)
        self.assertIn('fixture>', prompt.output)
        result = client.send_escaped(session=conn.session, data=r'show\r',
                                         end_pattern='fixture> ', read_idle_timeout_ms=0,
                                         read_total_timeout_ms=2000)
        self.assertEqual(result.input_bytes, 5)
        self.assertEqual(result.written_bytes, 5)
        self.assertEqual(result.input_state, 'sent')
        self.assertIn('OK', result.output)
        # Ordinary Python escapes already produce the intended control bytes.
        raw = client.send_text(session=conn.session, data='plain\r',
                                   end_pattern='fixture> ', read_idle_timeout_ms=0,
                                   read_total_timeout_ms=2000)
        self.assertEqual(raw.input_bytes, 6)
        self.assertIn('OK', raw.output)
        client.send_text(session=conn.session, data='\x03', collect_output=False)
        client.send_text(session=conn.session, data=r'\x03', collect_output=False)
        client.configure(session=conn.session, read_only=True)
        with self.assertRaises(ToolError) as caught:
            client.sendline_text(session=conn.session, data='danger')
        self.assertEqual(caught.exception.result.input_state, 'not_sent')
        client.close(session=conn.session)
        thread.join(2)
        self.assertNotIn(b'danger', received)
        self.assertIn(b'plain\r', received)
        self.assertIn(b'\x03\\x03', received)
        self.assertEqual(errors, [])

    @unittest.skipUnless(SSH_FIXTURE, 'set KEEPSESS_TEST_SSH_FIXTURE')
    def test_ssh_exit_dual_stream_interactive_and_unknown(self):
        fixture = subprocess.Popen([SSH_FIXTURE], stdout=subprocess.PIPE, text=True)
        self.addCleanup(fixture.stdout.close)
        def stop():
            fixture.terminate()
            fixture.wait(timeout=3)
        self.addCleanup(stop)
        host, port = fixture.stdout.readline().strip().split(':')
        client = self.client()
        conn = client.connect(protocol='ssh', mode='exec', host=host, port=int(port),
                                   username='fixture', password='sdk-fixture')
        result = client.exec(session_id=conn.session, cmd='SDK_DUAL', execution_timeout_ms=2000)
        self.assertEqual(result.exit_code, 7)
        self.assertIn('stdout-中文', result.output)
        self.assertIn('stderr-fixture', result.output)
        self.assertIsNone(result.handle)
        task = client.exec(session=conn.session, command='SDK_SLOW', collect_output=False)
        self.assertTrue(task.handle)
        result = client.task_wait(task_id=task.handle, exec_timeout_ms=2000)
        self.assertEqual(result.exit_code, 7)
        self.assertTrue(client.task_list().tasks)
        interactive = client.exec(session=conn.session, command='SDK_INTERACTIVE',
                                       interactive=True, collect_output=False)
        client.send_text(handle=interactive.handle, data='stdin-fixture', collect_output=False)
        client.task_close_stdin(handle=interactive.handle)
        result = client.task_wait(handle=interactive.handle, timeout_ms=2000)
        self.assertEqual(result.output, 'stdin-fixture')
        unknown = client.exec(session=conn.session, command='SDK_UNKNOWN')
        self.assertIsNone(unknown.exit_code)
        self.assertTrue(unknown.warning)
        self.assertTrue(unknown.connected)

    def test_async_real_engine(self):
        async def run():
            async with AsyncKeepsess(BINARY, env=self.env) as client:
                results = await asyncio.gather(client.list(), client.help(query='timeout'))
                self.assertEqual(results[0].sessions, [])
                self.assertTrue(results[1].matched)
        asyncio.run(run())

    def test_web_sees_named_python_instance_and_archive(self):
        Path(self.home.name, '.keepsess.toml').write_text(
            '[web]\nenabled = true\nlisten = "127.0.0.1:0"\n'
            '[history]\ndir = "~/.keepsess/history"\n')
        # Stop only this test's isolated per-home daemon, after the client closes.
        def stop_daemon():
            subprocess.run([BINARY, 'daemon', 'stop'], env={**os.environ, **self.env},
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=10)
        self.addCleanup(stop_daemon)
        # Empty instances are intentionally hidden and removed on clean exit.
        # Retain a real session so this test exercises a visible archive.
        listener = socket.socket()
        self.addCleanup(listener.close)
        listener.bind(('127.0.0.1', 0))
        listener.listen()
        client = self.client()
        conn = client.connect(protocol='telnet', host='127.0.0.1',
                                   port=listener.getsockname()[1], mode='stream')
        self.assertTrue(conn.connected)
        client.configure(instance_name='Python-visible')
        self.assertTrue(client.meta.web.enabled, client.meta.web.error)
        url = client.meta.web.url + 'api/instances'
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        def find_instance():
            with opener.open(url, timeout=3) as response:
                records = json.load(response)
            return next((r for r in records if r['id'] == client.meta.instance_id), None)
        deadline = time.monotonic() + 5
        while True:
            record = find_instance()
            if record and record.get('name') == 'Python-visible':
                break
            self.assertLess(time.monotonic(), deadline)
            time.sleep(0.05)
        self.assertTrue(record['current'])
        client.close()
        deadline = time.monotonic() + 5
        while True:
            record = find_instance()
            if record and not record['current']:
                break
            self.assertLess(time.monotonic(), deadline)
            time.sleep(0.05)
        self.assertEqual(record['name'], 'Python-visible')

    def test_attach_directly_to_running_instance_without_daemon(self):
        # Simulates an AI keepsess serve process holding an exclusive Telnet console
        # while Python attaches directly (with web daemon disabled) to loop Ctrl+B
        # into Boot Menu, then disconnects without closing the host session.
        listener = socket.socket()
        self.addCleanup(listener.close)
        listener.bind(('127.0.0.1', 0))
        listener.listen()
        listener.settimeout(5)
        ctrl_b_count = 0
        release = threading.Event()
        self.addCleanup(release.set)

        def bios_console():
            nonlocal ctrl_b_count
            conn, _ = listener.accept()
            with conn:
                conn.settimeout(5)
                conn.sendall(b'Booting... Press Ctrl+B to enter Boot Menu\r\n')
                while True:
                    chunk = conn.recv(256)
                    if not chunk:
                        return
                    ctrl_b_count += chunk.count(b'\x02')
                    if ctrl_b_count >= 2:
                        conn.sendall(b'Boot Menu>\r\n')
                        release.wait(5)
                        return

        thread = threading.Thread(target=bios_console, daemon=True)
        thread.start()

        host = self.client()
        conn = host.connect(protocol='telnet', host='127.0.0.1',
                            port=listener.getsockname()[1], mode='stream', name='dut-console')
        self.assertTrue(conn.connected)
        runtime_dir = Path(self.home.name, '.keepsess')

        with Keepsess.attach(host.meta.instance_id, runtime_dir=runtime_dir) as py:
            self.assertEqual(py.meta.instance_id, host.meta.instance_id)
            sessions = py.list().sessions
            self.assertEqual(len(sessions), 1)
            self.assertEqual(sessions[0].name, 'dut-console')

            # Tight local Ctrl+B loop until Boot Menu prompt appears.
            output = ''
            for _ in range(10):
                res = py.send_text(session='dut-console', data='\x02',
                                   read_total_timeout_ms=500, read_idle_timeout_ms=100)
                output += res.output
                if 'Boot Menu>' in output:
                    break
            self.assertIn('Boot Menu>', output)
            py.configure(instance_name='BIOS-recovered')

        # Attached Python client closed; host process and its Telnet session stay alive.
        host_list = host.list()
        self.assertEqual(host_list.instance_name, 'BIOS-recovered')
        self.assertEqual(len(host_list.sessions), 1)
        self.assertTrue(host_list.sessions[0].connected)

        # Async attach also works against the same host.
        async def check_async():
            async with AsyncKeepsess.attach(host.meta.instance_id, runtime_dir=runtime_dir) as apy:
                listed = await apy.list()
                self.assertEqual(listed.instance_name, 'BIOS-recovered')
                self.assertEqual(len(listed.sessions), 1)
        asyncio.run(check_async())
        release.set()
        thread.join(timeout=5)

    def test_attach_disabled_by_config(self):
        Path(self.home.name, '.keepsess.toml').write_text('[web]\nenabled = false\n[attach]\nenabled = false\n')
        host = self.client()
        desc = Path(self.home.name, '.keepsess', 'instances', f'{host.meta.instance_id}.json')
        self.assertFalse(desc.exists())
