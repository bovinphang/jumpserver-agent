import unittest
from unittest.mock import patch

from jumpserver_agent import transport


class TransportTests(unittest.TestCase):
    @patch("jumpserver_agent.registration.refresh")
    @patch.object(
        transport.Transport, "_open", side_effect=transport.AuthenticationFailed
    )
    def test_key_never_falls_back(self, connect, refresh):
        with self.assertRaises(transport.VerificationError):
            transport.Transport({"auth_mode": "ssh_key"})
        refresh.assert_not_called()

    def test_identity(self):
        for mode in ("route", "token"):
            machine = {
                "auth_mode": mode,
                "user": "route",
                "expected_user": "ops",
                "expected_ip": "192.0.2.1",
            }
            with (
                patch.object(transport.Transport, "_open"),
                patch.object(transport.Transport, "_exchange") as exchange,
            ):
                exchange.return_value = {
                    "exit_code": 0,
                    "output": "uid=1000(ops) gid=1(x)\n",
                }
                self.assertEqual(transport.Transport(machine).identity, "ops")
                machine["expected_user"] = "other"
                with self.assertRaises(PermissionError):
                    transport.Transport(machine)
                for error in (TimeoutError, PermissionError, ConnectionError):
                    exchange.side_effect = error
                    with self.assertRaises(error):
                        transport.Transport(machine)
                self.assertEqual(exchange.call_count, 5)

    @patch(
        "jumpserver_agent.registration.refresh", return_value={"credential_version": 2}
    )
    @patch.object(transport.Transport, "_open")
    @patch.object(
        transport.Transport, "_exchange", side_effect=transport.AuthenticationFailed
    )
    def test_token_refresh(self, exchange, connect, refresh):
        machine = {"auth_mode": "token", "expected_ip": "192.0.2.1"}
        with self.assertRaises(transport.CredentialsChanged):
            transport.Transport(machine)
        refresh.assert_called_once_with(machine)
        exchange.assert_called_once()

    @patch("jumpserver_agent.transport.subprocess.Popen")
    @patch("jumpserver_agent.transport.subprocess.run")
    def test_unknown_key(self, lookup, spawn):
        lookup.return_value.returncode = 1
        with self.assertRaises(PermissionError):
            transport.Transport(
                {"host": "example.invalid", "port": 2222, "known_hosts": "unused"}
            )
        spawn.assert_not_called()
