import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from jumpserver_agent import inventory


class InventoryTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        mock = patch.object(inventory, "home", return_value=self.root)
        mock.start()
        self.addCleanup(mock.stop)
        self.path = self.root / "inventory.json"
        self.data = json.loads(
            (Path(__file__).resolve().parents[1] / "config.example.json").read_text(
                encoding="utf8"
            )
        )

    def save(self):
        self.path.write_text(json.dumps(self.data), encoding="utf8")

    def test_exact(self):
        self.assertEqual(inventory.list_machines(), [])
        a, b = self.data["machines"]
        self.assertEqual(a["host"], b["host"])
        self.save()
        self.assertNotEqual(
            inventory.load(a["alias"])["expected_ip"],
            inventory.load(b["alias"])["expected_ip"],
        )
        self.assertNotIn("user", inventory.list_machines()[0])
        with self.assertRaises(ValueError):
            inventory.load("demo")

    def test_invalid(self):
        a, b = self.data["machines"]
        for change in (
            {"alias": b["alias"]},
            {"id": b["id"]},
            {"password": "dummy"},
            {"other": True},
            {"port": True},
            {"port": 65536},
            {"expected_ip": ""},
        ):
            self.data["machines"][0] = dict(a, **change)
            self.save()
            with self.assertRaises(ValueError):
                inventory.list_machines()
