import hashlib
import json
import os
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import patch

import deploy

SHA = "a" * 40
RUN = {"run_number": 5, "run_attempt": 1, "id": 123, "head_branch": "master",
       "event": "workflow_dispatch", "status": "completed", "conclusion": "success",
       "head_repository": {"full_name": deploy.REPO}, "head_sha": SHA,
       "created_at": "2026-12-21T01:00:00Z"}
STATE = {"not_before": "2026-12-21T00:00:00Z", "last_attempt": [4, 1]}
ARTIFACT = {"id": 19, "name": "portfolio-backend-123-1", "expired": False,
            "digest": "sha256:" + "b" * 64, "size_in_bytes": 200}


class DeployTests(unittest.TestCase):
    def test_only_new_successful_master_releases(self):
        self.assertTrue(deploy.eligible_run(RUN, STATE))
        for change in ({"event": "pull_request"}, {"head_branch": "feature"},
                       {"conclusion": "failure"}, {"head_repository": {"full_name": "other/repo"}},
                       {"created_at": "2026-12-20T00:00:00Z"}, {"run_number": 4},
                       {"head_sha": "not-a-sha"}):
            self.assertFalse(deploy.eligible_run(dict(RUN, **change), STATE))
        self.assertTrue(deploy.eligible_run(dict(RUN, run_number=4, run_attempt=2), STATE))

    def test_exact_artifact_name_and_digest_required(self):
        with patch.object(deploy, "github_json", side_effect=[
            {"workflow_runs": [RUN]}, {"artifacts": [ARTIFACT]}
        ]):
            self.assertEqual(deploy.select_release("test-only", STATE), (RUN, ARTIFACT))
        with patch.object(deploy, "github_json", side_effect=[
            {"workflow_runs": [RUN]}, {"artifacts": [dict(ARTIFACT, name="wrong")]}
        ]):
            self.assertIsNone(deploy.select_release("test-only", STATE))
        with patch.object(deploy, "github_json", side_effect=[
            {"workflow_runs": [RUN]}, {"artifacts": [dict(ARTIFACT, digest=None)]}
        ]):
            with self.assertRaisesRegex(deploy.DeployError, "digest"):
                deploy.select_release("test-only", STATE)

    def fixture_zip(self, root, binary, **changes):
        path = root / "artifact.zip"
        entries = {"portfolio-api": binary, "COMMIT": SHA + "\n",
                   "SHA256SUMS": hashlib.sha256(binary).hexdigest() + "  portfolio-api\n"}
        entries.update(changes)
        with zipfile.ZipFile(path, "w") as bundle:
            for name, content in entries.items():
                bundle.writestr(name, content)
        return path

    def test_zip_checks_commit_checksum_and_safe_paths(self):
        binary = b"\x7fELF\x02\x01" + bytes(12) + b"\x3e\x00" + b"fixture"
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            path = self.fixture_zip(root, binary)
            self.assertEqual(deploy.unpack_artifact(path, root, SHA).read_bytes(), binary)
            for changes in ({"COMMIT": "wrong"}, {"SHA256SUMS": "0" * 64 + "  portfolio-api"},
                            {"../unsafe": "bad"}, {"portfolio-api": b"tampered"}):
                path = self.fixture_zip(root, binary, **changes)
                with self.assertRaises(deploy.DeployError):
                    deploy.unpack_artifact(path, root, SHA)

    def test_database_credentials_are_environment_only(self):
        url = "postgresql://user:p%40ss@ep-example.neon.tech/ajazul_db?sslmode=disable"
        env = deploy.postgres_env(url, direct=True)
        self.assertEqual(env["PGPASSWORD"], "p@ss")
        self.assertEqual(env["PGSSLMODE"], "verify-full")
        self.assertNotIn("GITHUB_READ_TOKEN", env)
        with self.assertRaises(deploy.DeployError):
            deploy.postgres_env(url.replace("ep-example.", "ep-example-pooler."), direct=True)
        with self.assertRaises(deploy.DeployError):
            deploy.postgres_env(url.replace("ajazul_db", "wrong"))

    def fake_backup(self, folder):
        (folder / "database.dump").write_bytes(b"fixture dump")

    def test_success_and_rollback_keep_backup(self):
        for fail in (False, True):
            with tempfile.TemporaryDirectory() as folder:
                root = Path(folder)
                prior = root / "portfolio-api"
                prior.write_bytes(b"old binary")
                candidate = root / "candidate"
                candidate.write_bytes(b"new binary")
                state = dict(STATE)
                with (patch.object(deploy, "STATE_DIR", root),
                      patch.object(deploy, "STATE_FILE", root / "state.json"),
                      patch.object(deploy, "BINARY", prior),
                      patch.object(deploy, "database_backup", side_effect=self.fake_backup),
                      patch.object(deploy, "command", return_value="active"),
                      patch.object(deploy, "healthy", return_value=True),
                      patch.object(deploy, "wait_for_health"),
                      patch.object(deploy, "require_migration",
                                   side_effect=deploy.DeployError("failed") if fail else None)):
                    if fail:
                        with self.assertRaisesRegex(deploy.DeployError, "rolled back"):
                            deploy.apply_release(RUN, candidate, state)
                    else:
                        deploy.apply_release(RUN, candidate, state)
                    self.assertEqual(prior.read_bytes(), b"old binary" if fail else b"new binary")
                    self.assertEqual((root / "backup-123-1" / "previous-api").read_bytes(), b"old binary")
                    self.assertNotIn("pending", json.loads((root / "state.json").read_text()))
                    self.assertEqual(state["last_attempt"], [5, 1])

    def test_backup_failure_leaves_running_binary(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            prior = root / "portfolio-api"
            prior.write_bytes(b"old")
            candidate = root / "candidate"
            candidate.write_bytes(b"new")
            with (patch.object(deploy, "STATE_DIR", root),
                  patch.object(deploy, "STATE_FILE", root / "state.json"),
                  patch.object(deploy, "BINARY", prior),
                  patch.object(deploy, "healthy", return_value=True),
                  patch.object(deploy, "database_backup", side_effect=deploy.DeployError("backup failed")),
                  patch.object(deploy, "command") as cmd):
                with self.assertRaisesRegex(deploy.DeployError, "backup failed"):
                    deploy.apply_release(RUN, candidate, dict(STATE))
                self.assertEqual(prior.read_bytes(), b"old")
                cmd.assert_not_called()

    def test_interrupted_release_is_restored(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            live = root / "portfolio-api"
            live.write_bytes(b"interrupted new binary")
            backup = root / "backup-123-1"
            backup.mkdir()
            (backup / "previous-api").write_bytes(b"old binary")
            state = dict(STATE, pending=backup.name, last_attempt=[5, 1])
            with (patch.object(deploy, "STATE_DIR", root),
                  patch.object(deploy, "STATE_FILE", root / "state.json"),
                  patch.object(deploy, "BINARY", live),
                  patch.object(deploy, "command"),
                  patch.object(deploy, "wait_for_health")):
                deploy.rollback(state)
            self.assertEqual(live.read_bytes(), b"old binary")
            self.assertNotIn("pending", state)
            self.assertEqual(state["last_attempt"], [5, 1])

    def test_public_health_origin_can_switch_without_changing_default(self):
        for origin, expected in (
            (None, deploy.LEGACY_PUBLIC),
            (deploy.LEGACY_PUBLIC, deploy.LEGACY_PUBLIC),
            (deploy.NEW_PUBLIC + "/", deploy.NEW_PUBLIC),
        ):
            with patch.dict(os.environ, {}, clear=True):
                if origin is not None:
                    os.environ["PORTFOLIO_PUBLIC_API_ORIGIN"] = origin
                with patch.object(deploy, "check_endpoint", return_value=True) as check:
                    self.assertTrue(deploy.healthy(True))
                    self.assertEqual([call.args[0] for call in check.call_args_list],
                                     [deploy.LOCAL] * 4 + [expected] * 4)

    def test_invalid_public_origin_does_not_block_local_rollback(self):
        for origin in ("", "http://api.ajazul.is-a.dev", deploy.NEW_PUBLIC + "/api/v1",
                       "https://unrelated.example", deploy.NEW_PUBLIC + "?x=1"):
            with patch.dict(os.environ, {"PORTFOLIO_PUBLIC_API_ORIGIN": origin}):
                with patch.object(deploy, "check_endpoint", return_value=True) as check:
                    with self.assertRaisesRegex(deploy.DeployError, "Invalid PORTFOLIO_PUBLIC_API_ORIGIN"):
                        deploy.healthy(True)
                    check.assert_not_called()
                    self.assertTrue(deploy.healthy(False, public=False))
                    self.assertEqual(check.call_args.args[0], deploy.LOCAL)

    def test_short_public_health_opt_in_keeps_rollback_compatible(self):
        with patch.dict(os.environ, {"PORTFOLIO_PUBLIC_API_ORIGIN": deploy.NEW_PUBLIC,
                                     "PORTFOLIO_PUBLIC_API_PREFIX": ""}, clear=True):
            with patch.object(deploy, "check_endpoint", return_value=True) as check:
                self.assertTrue(deploy.healthy(True))
                paths = [call.args[1] for call in check.call_args_list]
                self.assertEqual(paths, [
                    "/api/v1/health", "/api/v1/admin/career/state",
                    "/api/v1/admin/career/messages", "/api/v1/admin/career/resume",
                    "/health", "/admin/career/state", "/admin/career/messages",
                    "/admin/career/resume",
                ])
                check.reset_mock()
                self.assertTrue(deploy.healthy(False, public=False))
                self.assertEqual(check.call_args.args[1], "/api/v1/health")

    def test_invalid_short_public_prefix_is_rejected(self):
        for origin, prefix in ((deploy.LEGACY_PUBLIC, ""), (deploy.NEW_PUBLIC, "/bad")):
            with patch.dict(os.environ, {"PORTFOLIO_PUBLIC_API_ORIGIN": origin,
                                         "PORTFOLIO_PUBLIC_API_PREFIX": prefix}, clear=True):
                with patch.object(deploy, "check_endpoint", return_value=True) as check:
                    with self.assertRaisesRegex(deploy.DeployError, "Invalid PORTFOLIO_PUBLIC_API_PREFIX"):
                        deploy.healthy(True)
                    check.assert_not_called()

    def test_no_token_on_storage_redirect(self):
        self.assertIsNone(deploy.request("https://storage.example/zip").get_header("Authorization"))
        self.assertEqual(deploy.request("https://api.github.com", "dummy").get_header("Authorization"),
                         "Bearer dummy")


if __name__ == "__main__":
    unittest.main()
