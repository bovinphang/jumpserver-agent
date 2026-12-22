import unittest
from unittest.mock import patch

from jumpserver_agent import policy


class PolicyTests(unittest.TestCase):
    @patch("jumpserver_agent.policy.confirm", return_value=False)
    def test_modes(self, confirm):
        for mode in ("readonly", "confirm", "full"):
            machine = {"policy": mode, "alias": "test", "expected_ip": "192.0.2.1"}
            for query, command in policy.QUERIES.items():
                self.assertEqual(
                    policy.authorize(machine, {"query": query}, "ops"), (command, False)
                )
            for req in (
                {"command": "hostname -f"},
                {"script": "hostname"},
                {"query": "hostname", "sudo": True},
            ):
                if mode == "full":
                    policy.authorize(machine, req, "ops")
                else:
                    with self.assertRaises(PermissionError):
                        policy.authorize(machine, req, "ops")
            with self.assertRaises(PermissionError):
                policy.authorize(machine, {"query": "hostname", "args": ["-f"]}, "ops")
        self.assertEqual(confirm.call_count, 3)

    def test_confirmation_binding(self):
        machine = {"alias": "test", "expected_ip": "192.0.2.1", "credential_version": 1}
        request = {"command": "date"}
        with patch.object(policy, "confirm", side_effect=[True, False]):
            self.assertEqual(policy.authorize(machine, request, "ops"), ("date", False))
            with self.assertRaises(PermissionError):
                policy.authorize(machine, request, "ops")
        with (
            patch.object(
                policy,
                "confirm",
                side_effect=lambda _: machine.update(credential_version=2) or True,
            ),
            self.assertRaises(PermissionError),
        ):
            policy.authorize(machine, request, "ops")
