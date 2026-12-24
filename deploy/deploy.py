"""Pull only approved master build artifacts. Run as the installed root service."""
import fcntl
import hashlib
import json
import os
import re
import resource
import shutil
import subprocess
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import zipfile
from pathlib import Path

REPO = "ajazulmustfa/ajazulmustfa.github.io"
API = "https://api.github.com/repos/" + REPO
WORKFLOW = "backend-deploy.yml"
STATE_DIR = Path("/var/lib/portfolio-deploy")
STATE_FILE = STATE_DIR / "state.json"
BINARY = Path("/opt/portfolio/bin/portfolio-api")
SERVICE = "portfolio-api.service"
LOCAL = "http://127.0.0.1:7860"
LEGACY_PUBLIC = "https://ajazul-api.duckdns.org"
NEW_PUBLIC = "https://api.ajazul.is-a.dev"
MAX_ARTIFACT = 64 * 1024 * 1024
MAX_BINARY = 64 * 1024 * 1024
MAX_DUMP = 256 * 1024 * 1024
CA = "/etc/pki/tls/certs/ca-bundle.crt"
BASE_ENV = {"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LANG": "C"}


class DeployError(Exception):
    pass


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def log(message):
    print(message, flush=True)


def limit_dump_size():
    resource.setrlimit(resource.RLIMIT_FSIZE, (MAX_DUMP, MAX_DUMP))


def command(args, timeout=30, env=None, limit_file=False):
    try:
        result = subprocess.run(args, env=env or BASE_ENV, check=True,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                timeout=timeout, text=True,
                                preexec_fn=limit_dump_size if limit_file else None)
        return result.stdout.strip()
    except (OSError, subprocess.SubprocessError):
        # Commands may have handled credentials: never print their output/errors.
        raise DeployError("Command failed: " + Path(args[0]).name) from None


def request(url, token=None):
    headers = {"User-Agent": "portfolio-deploy/1", "Accept": "application/vnd.github+json"}
    if token:
        headers["Authorization"] = "Bearer " + token
        headers["X-GitHub-Api-Version"] = "2022-11-28"
    return urllib.request.Request(url, headers=headers)


def github_json(path, token):
    opener = urllib.request.build_opener(NoRedirect())
    try:
        with opener.open(request(API + path, token), timeout=20) as response:
            body = response.read(2 * 1024 * 1024 + 1)
        if len(body) > 2 * 1024 * 1024:
            raise DeployError("GitHub metadata too large")
        return json.loads(body)
    except (OSError, ValueError):
        raise DeployError("GitHub metadata unavailable") from None


def run_key(run):
    return (int(run["run_number"]), int(run["run_attempt"]))


def eligible_run(run, state):
    return (
        run.get("head_branch") == "master"
        and run.get("event") in ("workflow_dispatch", "push")
        and run.get("status") == "completed"
        and run.get("conclusion") == "success"
        and run.get("head_repository", {}).get("full_name") == REPO
        and re.fullmatch(r"[0-9a-f]{40}", run.get("head_sha", "")) is not None
        and run.get("created_at", "") >= state["not_before"]
        and run_key(run) > tuple(state.get("last_attempt", [0, 0]))
    )


def select_release(token, state):
    runs = github_json("/actions/workflows/" + WORKFLOW +
                       "/runs?branch=master&status=success&per_page=20", token)["workflow_runs"]
    for run in sorted(runs, key=run_key, reverse=True):
        if not eligible_run(run, state):
            continue
        run_id = int(run["id"])
        expected = f"portfolio-backend-{run_id}-{run['run_attempt']}"
        artifacts = github_json(f"/actions/runs/{run_id}/artifacts?per_page=30", token)["artifacts"]
        matches = [a for a in artifacts if a["name"] == expected and not a["expired"]]
        if len(matches) != 1:
            continue
        artifact = matches[0]
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", artifact.get("digest") or ""):
            raise DeployError("Artifact digest missing")
        if not 0 < artifact["size_in_bytes"] <= MAX_ARTIFACT:
            raise DeployError("Artifact size outside limits")
        return run, artifact
    return None


def download_artifact(artifact, token, destination):
    # Do not forward the GitHub bearer token to the storage redirect.
    opener = urllib.request.build_opener(NoRedirect())
    try:
        opener.open(request(API + f"/actions/artifacts/{int(artifact['id'])}/zip", token),
                    timeout=20).close()
        raise DeployError("Expected a signed artifact redirect")
    except urllib.error.HTTPError as error:
        if error.code != 302:
            raise DeployError("GitHub artifact download refused") from None
        location = error.headers.get("Location", "")
        error.close()
    target = urllib.parse.urlsplit(location)
    if target.scheme != "https" or not target.hostname or target.username or target.password:
        raise DeployError("Invalid signed artifact redirect")
    digest = hashlib.sha256()
    size = 0
    try:
        with opener.open(request(location), timeout=60) as response, destination.open("wb") as out:
            while chunk := response.read(1024 * 1024):
                size += len(chunk)
                if size > MAX_ARTIFACT:
                    raise DeployError("Artifact too large")
                digest.update(chunk)
                out.write(chunk)
    except OSError:
        raise DeployError("Artifact transfer failed") from None
    if "sha256:" + digest.hexdigest() != artifact["digest"]:
        raise DeployError("Artifact digest mismatch")


def file_digest(path):
    with path.open("rb") as file:
        digest = hashlib.sha256()
        while chunk := file.read(1024 * 1024):
            digest.update(chunk)
    return digest.hexdigest()


def unpack_artifact(archive, folder, commit):
    try:
        with zipfile.ZipFile(archive) as bundle:
            entries = bundle.infolist()
            if len(entries) != 3 or {i.filename for i in entries} != {
                "portfolio-api", "SHA256SUMS", "COMMIT"
            }:
                raise DeployError("Unexpected artifact contents")
            if bundle.getinfo("COMMIT").file_size > 100 or bundle.getinfo("SHA256SUMS").file_size > 200:
                raise DeployError("Oversized manifest")
            if bundle.read("COMMIT").decode().strip() != commit:
                raise DeployError("Commit mismatch")
            checksum = bundle.read("SHA256SUMS").decode().strip()
            if not re.fullmatch(r"[0-9a-f]{64}  portfolio-api", checksum):
                raise DeployError("Invalid binary checksum")
            info = bundle.getinfo("portfolio-api")
            if not 0 < info.file_size <= MAX_BINARY:
                raise DeployError("Binary size outside limits")
            binary = folder / "candidate"
            with bundle.open(info) as src, binary.open("wb") as dst:
                shutil.copyfileobj(src, dst, 1024 * 1024)
            if file_digest(binary) != checksum.split()[0]:
                raise DeployError("Binary checksum mismatch")
            with binary.open("rb") as file:
                header = file.read(20)
            if len(header) != 20 or header[:6] != b"\x7fELF\x02\x01" or header[18:20] != b"\x3e\x00":
                raise DeployError("Not a Linux x86-64 ELF binary")
            return binary
    except (OSError, ValueError, zipfile.BadZipFile, RuntimeError):
        raise DeployError("Invalid release ZIP") from None


def postgres_env(url, direct=False):
    # Credentials stay in subprocess environment, never in command arguments or logs.
    try:
        parsed = urllib.parse.urlsplit(url)
        if parsed.scheme not in ("postgres", "postgresql") or not parsed.hostname:
            raise ValueError()
        if not parsed.username or not parsed.password or not parsed.path[1:]:
            raise ValueError()
        if direct and "-pooler" in parsed.hostname:
            raise DeployError("Set BACKUP_DATABASE_URL to the direct Neon connection")
        dbname = urllib.parse.unquote(parsed.path[1:])
        if dbname != "ajazul_db":
            raise DeployError("Unexpected database name")
        return dict(BASE_ENV, PGHOST=parsed.hostname, PGPORT=str(parsed.port or 5432),
                    PGUSER=urllib.parse.unquote(parsed.username),
                    PGPASSWORD=urllib.parse.unquote(parsed.password), PGDATABASE=dbname,
                    PGSSLMODE="verify-full", PGSSLROOTCERT=CA, PGCONNECT_TIMEOUT="15")
    except ValueError:
        raise DeployError("Invalid database connection configuration") from None


def database_backup(folder):
    app_env = postgres_env(os.environ["DATABASE_URL"])
    env = postgres_env(os.environ.get("BACKUP_DATABASE_URL") or os.environ["DATABASE_URL"], direct=True)
    if (app_env["PGHOST"].replace("-pooler.", ".") != env["PGHOST"]
            or app_env["PGDATABASE"] != env["PGDATABASE"]
            or app_env["PGPORT"] != env["PGPORT"]):
        raise DeployError("Backup connection must target the same database and Neon endpoint")
    dump = folder / "database.dump"
    command(["pg_dump", "--format=custom", "--no-password", "--file", str(dump)], timeout=180, env=env, limit_file=True)
    if not dump.is_file() or dump.stat().st_size == 0:
        raise DeployError("Database backup missing")
    command(["pg_restore", "--list", str(dump)], timeout=30)
    command(["pg_restore", "--file=/dev/null", str(dump)], timeout=120)
    dump.chmod(0o600)


def require_migration():
    env = postgres_env(os.environ["DATABASE_URL"])
    query = "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version=2);"
    result = command(["psql", "-X", "-w", "-At", "-v", "ON_ERROR_STOP=1", "-c", query], env=env)
    if result != "t":
        raise DeployError("Migration 002 not present")
    invocation = command(["systemctl", "show", "--property=InvocationID", "--value", SERVICE])
    if not re.fullmatch(r"[0-9a-f]{32}", invocation):
        raise DeployError("Service invocation unavailable")
    logs = command(["journalctl", "--no-pager", "-o", "cat", "_SYSTEMD_INVOCATION_ID=" + invocation])
    if "Saved jobs database ready." not in logs:
        raise DeployError("New backend did not confirm database readiness")


def check_endpoint(base, path, expected_status, expected_json):
    try:
        opener = urllib.request.build_opener(NoRedirect(), urllib.request.ProxyHandler({}))
        try:
            response = opener.open(request(base + path), timeout=5)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            return response.code == expected_status and json.loads(response.read(4096)) == expected_json
    except (OSError, ValueError):
        return False


def public_origin():
    origin = os.environ.get("PORTFOLIO_PUBLIC_API_ORIGIN", LEGACY_PUBLIC).strip().rstrip("/")
    if origin not in (LEGACY_PUBLIC, NEW_PUBLIC):
        raise DeployError("Invalid PORTFOLIO_PUBLIC_API_ORIGIN")
    return origin


def public_api_prefix(origin):
    # Keep current deployment installations compatible until the operator
    # activates and verifies the short Nginx routes.
    prefix = os.environ.get("PORTFOLIO_PUBLIC_API_PREFIX", "/api/v1").strip()
    if prefix not in ("", "/api/v1") or (not prefix and origin != NEW_PUBLIC):
        raise DeployError("Invalid PORTFOLIO_PUBLIC_API_PREFIX")
    return prefix


def healthy(new, public=True):
    # Local legacy routes are retained for rollback to an older approved binary.
    targets = [(LOCAL, "/api/v1")]
    if public:
        origin = public_origin()
        targets.append((origin, public_api_prefix(origin)))
    for base, prefix in targets:
        if not check_endpoint(base, prefix + "/health", 200, {"status": "success"}):
            return False
        if new:
            for path in ("state", "messages", "resume"):
                if not check_endpoint(base, prefix + "/admin/career/" + path, 401,
                                      {"error": "Valid access token required"}):
                    return False
    return True


def wait_for_health(new, public=True):
    deadline = time.monotonic() + 90
    while time.monotonic() < deadline:
        try:
            if command(["systemctl", "is-active", SERVICE]) == "active" and healthy(new, public):
                return
        except DeployError:
            pass
        time.sleep(4)
    raise DeployError("Service health check failed")


def sync_path(path):
    fd = os.open(path, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def save_state(state):
    temporary = STATE_FILE.with_suffix(".tmp")
    with temporary.open("w") as file:
        json.dump(state, file)
        file.flush()
        os.fsync(file.fileno())
    temporary.chmod(0o600)
    os.replace(temporary, STATE_FILE)
    sync_path(STATE_DIR)


def switch_binary(source):
    # Atomic rename keeps the preceding executable available if the copy fails.
    temporary = BINARY.with_suffix(".next")
    with source.open("rb") as src, temporary.open("wb") as dst:
        shutil.copyfileobj(src, dst)
        dst.flush()
        os.fsync(dst.fileno())
    temporary.chmod(0o755)
    os.replace(temporary, BINARY)
    sync_path(BINARY.parent)


def rollback(state):
    prior = STATE_DIR / state["pending"] / "previous-api"
    if not prior.is_file():
        raise DeployError("Rollback binary missing; manual recovery required")
    switch_binary(prior)
    command(["systemctl", "restart", SERVICE], timeout=60)
    wait_for_health(False, public=False)
    state.pop("pending")
    save_state(state)
    log("Previous binary restored. Database backup and migration tables retained.")


def apply_release(run, binary, state):
    if shutil.disk_usage(STATE_DIR).free < 512 * 1024 * 1024:
        raise DeployError("Insufficient free disk; clear space manually")
    folder = STATE_DIR / f"backup-{run['id']}-{run['run_attempt']}"
    if not healthy(False):
        raise DeployError("Current backend is not healthy; manual investigation required")
    state["last_attempt"] = list(run_key(run))
    save_state(state)
    folder.mkdir(mode=0o700)
    shutil.copy2(BINARY, folder / "previous-api")
    database_backup(folder)
    sync_path(folder / "previous-api")
    sync_path(folder / "database.dump")
    sync_path(folder)
    state["pending"] = folder.name
    save_state(state)
    try:
        switch_binary(binary)
        command(["systemctl", "restart", SERVICE], timeout=60)
        wait_for_health(True)
        require_migration()
    except (DeployError, OSError):
        log("New backend failed checks; restoring previous binary.")
        rollback(state)
        raise DeployError("Release failed; binary rolled back") from None
    state.pop("pending")
    state["deployed_sha"] = run["head_sha"]
    save_state(state)
    log("Deployment verified: " + run["head_sha"])


def preflight():
    if os.uname().machine != "x86_64":
        raise DeployError("Workflow builds x86-64 only")
    if command(["systemctl", "show", "--property=User", "--value", SERVICE]) != "ec2-user":
        raise DeployError("Refusing to deploy to a service not running as ec2-user")
    if "path=" + str(BINARY) + " " not in command(["systemctl", "show", "--property=ExecStart", "--value", SERVICE]):
        raise DeployError("Service ExecStart does not match the installed deployment path")
    for path in (STATE_DIR, BINARY.parent.parent, BINARY.parent, BINARY):
        if path.is_symlink() or path.stat().st_uid != 0 or path.stat().st_mode & 0o022:
            raise DeployError("Deployment directory or binary must be root-owned and not group/world writable")


def deploy_once():
    if not STATE_FILE.is_file():
        raise DeployError("Initialize the deployment state as described in DEPLOY.md")
    if STATE_FILE.is_symlink() or STATE_FILE.stat().st_uid != 0 or STATE_FILE.stat().st_mode & 0o077:
        raise DeployError("Deployment state must be a root-only regular file")
    state = json.loads(STATE_FILE.read_text())
    if state.get("pending"):
        rollback(state)
        return
    token = os.environ.get("GITHUB_READ_TOKEN")
    if not token:
        raise DeployError("Read-only GitHub token not configured")
    result = select_release(token, state)
    if not result:
        return
    run, artifact = result
    with tempfile.TemporaryDirectory(dir=STATE_DIR) as work:
        folder = Path(work)
        archive = folder / "artifact.zip"
        download_artifact(artifact, token, archive)
        binary = unpack_artifact(archive, folder, run["head_sha"])
        apply_release(run, binary, state)


def main():
    preflight()
    with (STATE_DIR / "deploy.lock").open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise DeployError("Another deployment is already running") from None
        deploy_once()


if __name__ == "__main__":
    try:
        main()
    except DeployError as error:
        log(str(error))
        raise SystemExit(1) from None
    except Exception:
        log("Deployment stopped unexpectedly; inspect local configuration.")
        raise SystemExit(1) from None
