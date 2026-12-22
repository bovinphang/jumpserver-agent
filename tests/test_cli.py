import unittest
from unittest.mock import patch

from jumpserver_agent.cli import dispatch, parser


class CliTests(unittest.TestCase):
    def test_explicit_target(self):
        with patch(
            "jumpserver_agent.ipc.call", return_value={"status": "completed"}
        ) as call:
            dispatch(
                parser().parse_args(
                    ["exec", "demo", "--query", "hostname", "--task", "t"]
                )
            )
            req = call.call_args.args[0]
            self.assertEqual(
                (req["machine"], req["query"], req["task_id"]),
                ("demo", "hostname", "t"),
            )
            self.assertNotIn("command", req)
            self.assertTrue(req["request_id"])

    def test_ambiguous(self):
        with self.assertRaises(SystemExit):
            parser().parse_args(["exec", "demo", "id", "--query", "hostname"])
