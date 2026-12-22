"""本地验证，不连接堡垒机。运行：python -m unittest discover -s 本目录。"""

import json
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from jumpserver_agent import ssh as tool


class SSHTests(unittest.TestCase):
    def test_strict_host_key_and_no_ssh_config_override(self):
        args = tool.ssh_args(
            {
                "host": "example.internal",
                "port": 2222,
                "user": "person#asset",
                "known_hosts": "trusted",
            },
            "askpass.exe",
        )
        self.assertIn("StrictHostKeyChecking=yes", args)
        self.assertIn("PreferredAuthentications=keyboard-interactive,password", args)
        self.assertIn("-F", args)
        self.assertNotIn("StrictHostKeyChecking=no", args)
        self.assertEqual(args[-1], "person#asset@example.internal")

    def test_payload_does_not_interpolate_shell_input(self):
        command = 'echo "$(touch /tmp/never)"; exit 7\r\n'
        payload = tool.command_payload(command, "TOKEN", False)
        self.assertNotIn("touch", payload)
        self.assertIn("base64 -d | bash", payload)
        self.assertIn("TOKEN:%s", payload)
        self.assertIn("sudo -n bash", tool.command_payload("id", "TOKEN", True))
        self.assertLess(max(map(len, payload.splitlines())), 2300)

    def test_known_hosts_path_with_spaces_is_quoted(self):
        args = tool.ssh_args(
            {
                "host": "fake",
                "user": "test",
                "port": 22,
                "known_hosts": "C:/example folder/known_hosts",
            },
            "unused",
        )
        self.assertIn('UserKnownHostsFile="C:/example folder/known_hosts"', args)

    def test_parser_handles_fragmented_marker_and_no_trailing_newline(self):
        parser = tool.ResultParser("TOKEN")
        self.assertIsNone(parser.feed(b"hello\nworld\nTO"))
        self.assertEqual(parser.feed(b"KEN:7\r\n"), 7)
        self.assertEqual(parser.output, b"hello\nworld\n")

    def test_parser_keeps_marker_like_output(self):
        parser = tool.ResultParser("TOKEN")
        self.assertIsNone(parser.feed(b"prefix TOKEN:0\nTOKEN:no\n"))
        self.assertEqual(parser.feed(b"TOKEN:0\n"), 0)
        self.assertEqual(parser.output, b"prefix TOKEN:0\nTOKEN:no\n")

    def test_interactive_prompt_outside_result(self):
        parser = tool.ResultParser("TOKEN")
        self.assertIsNone(parser.feed(b"\x1b[32mops@demo$ \r\nTOKEN:BE"))
        self.assertEqual(parser.feed(b"GIN\r\ndemo-a\r\n\r\nTOKEN:0\r\n"), 0)
        self.assertEqual(parser.output.strip(), b"demo-a")
        payload = tool.command_payload("hostname", "TOKEN")
        self.assertTrue(
            any(
                "TOKEN:BEGIN" in line and "TOKEN:%s" in line
                for line in payload.splitlines()
            )
        )

    def test_output_is_bounded_but_exit_status_still_parsed(self):
        parser = tool.ResultParser("TOKEN", limit=8)
        self.assertEqual(parser.feed(b"x" * 100 + b"\nTOKEN:2\n"), 2)
        self.assertEqual(len(parser.output), 8)
        self.assertTrue(parser.truncated)

    def test_target_guard_is_exact_ip(self):
        payload = tool.identity_payload("192.0.2.93", "READY")
        self.assertIn("192.0.2.93", payload)
        self.assertIn("hostname -I", payload)
        self.assertIn("exit 97", payload)
        with self.assertRaises(ValueError):
            tool.identity_payload("198.51.100.4; id", "READY")

    def test_atomic_json_utf8(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "result.json"
            tool.write_json(path, {"output": "中文"})
            self.assertEqual(json.loads(path.read_text("utf-8")), {"output": "中文"})
            self.assertEqual(list(Path(tmp).glob("*.tmp")), [])

    def bash(self):
        path = shutil.which("bash")
        if not path:
            self.skipTest("本机没有 Bash；需在带 Bash 的环境验证远程脚本协议")
        return path

    def test_real_bash_payload_returns_failure_and_chinese_output(self):
        payload = tool.command_payload("printf '中文\\n'; exit 7", "TOKEN")
        result = subprocess.run(
            [self.bash(), "--noprofile", "--norc"],
            check=False,
            input=payload.encode("utf-8"),
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            timeout=10,
        )
        parser = tool.ResultParser("TOKEN")
        self.assertEqual(parser.feed(result.stdout), 7)
        self.assertIn("中文", parser.output.decode("utf-8"))

    def test_real_bash_rejects_wrong_target(self):
        for expected, code in [("192.0.2.9", 97), ("192.0.2.93", 0)]:
            payload = "hostname() { printf '192.0.2.93 '; }\n" + tool.identity_payload(
                expected, "READY"
            )
            result = subprocess.run(
                [self.bash(), "--noprofile", "--norc"],
                check=False,
                input=payload.encode("utf-8"),
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                timeout=10,
            )
            self.assertEqual(result.returncode, code)
            if code == 0:
                self.assertIn(b"READY:0", result.stdout)
            else:
                self.assertNotIn(b"READY:0", result.stdout)
