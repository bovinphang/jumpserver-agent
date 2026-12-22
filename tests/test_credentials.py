import unittest
from unittest.mock import patch

from jumpserver_agent import inventory, registration
from tests import test_inventory


class CredentialTests(unittest.TestCase):
    def test_agent_key_no_password(self):
        from jumpserver_agent.ssh import ssh_args

        row = self.data["machines"][0].copy()
        inventory.records()
        row.update(auth_mode="ssh_key", identity_file="demo.pub")
        with (
            patch.object(registration, "_prompt") as prompt,
            patch("jumpserver_agent.credentials.write") as write,
        ):
            registration._commit(row, None)
            prompt.assert_not_called()
            write.assert_not_called()
        args = ssh_args(inventory.load(row["alias"]), "unused")
        for flag in (
            "IdentitiesOnly=yes",
            "PasswordAuthentication=no",
            "PreferredAuthentications=publickey,keyboard-interactive",
            "ForwardAgent=no",
            "StrictHostKeyChecking=yes",
        ):
            self.assertIn(flag, args)
        self.assertEqual(
            args[args.index("-i") + 1], str((self.root / "demo.pub").resolve())
        )
        row["identity_file"] = "private"
        with self.assertRaises(ValueError):
            inventory.validate(row)

    save = test_inventory.InventoryTests.save
    setUp = test_inventory.InventoryTests.setUp

    def test_token_mode_prompt(self):
        self.save()
        for answer, mode in (("", "token"), ("n", "route")):
            answers = [""] * 5 + [
                "JMS-00000000-0000-0000-0000-000000000000",
                "",
                "",
                answer,
            ]
            with (
                patch("builtins.input", side_effect=answers),
                patch.object(registration, "_commit") as commit,
            ):
                registration.register("demo-a", edit=True)
                self.assertEqual(commit.call_args.args[0]["auth_mode"], mode)

    def test_rotation(self):
        self.save()
        old = inventory.load("demo-a")
        with (
            patch.object(registration, "_prompt", return_value="dummy-secret"),
            patch("jumpserver_agent.credentials.write", side_effect=OSError),
            self.assertRaises(OSError),
        ):
            registration.refresh(old)
        self.assertEqual(old, inventory.load("demo-a"))
        with (
            patch.object(registration, "_prompt", side_effect=EOFError),
            self.assertRaises(EOFError),
        ):
            registration.refresh(old)
        with (
            patch.object(registration, "_prompt", return_value="dummy-secret"),
            patch("jumpserver_agent.credentials.write"),
            patch("jumpserver_agent.credentials.delete"),
        ):
            new = registration.refresh(old)
            self.assertGreater(new["credential_version"], old["credential_version"])
            self.assertNotIn("dummy-secret", self.path.read_text())
            with self.assertRaises(ValueError):
                registration.register("demo-a")

    def test_registration_rollback(self):
        self.save()
        with (
            patch("builtins.input", return_value=""),
            patch.object(registration, "_prompt", return_value="dummy-secret"),
            patch("jumpserver_agent.credentials.write"),
            patch("jumpserver_agent.credentials.delete") as delete,
        ):
            old = inventory.load("demo-a")
            with (
                patch.object(registration, "write_json", side_effect=OSError),
                self.assertRaises(OSError),
            ):
                registration.refresh(old)
            delete.assert_called_once()
            self.assertEqual(inventory.load("demo-a"), old)
