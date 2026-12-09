"""Linux Compose backup and isolated restore drill. Only verify trusted dumps."""
import argparse
import datetime as dt
import hashlib
import json
import os
import re
from pathlib import Path
import secrets
import subprocess as sp
import tempfile
import time

HERE = Path(__file__).resolve().parent


def run(*cmd, **kwargs):
    return sp.run(cmd, check=True, **kwargs)


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def dump(path, container):
    args = ["pg_dump", "-Fc", "--no-owner", "--no-acl", "--schema=ding", "-d", "homerunding"]
    if container:
        args = ["docker", "exec", container, "sh", "-ec",
                'exec "$@" -U "${POSTGRES_USER:-postgres}"', "dump", *args]
    with path.open("xb") as f:
        run(*args, stdout=f)
        f.flush()
        os.fsync(f.fileno())


def verify(path, binary, data):
    # Never pass the production DSN, tokens or keys as command-line arguments.
    cfg = json.loads((data / "server.json").read_text(encoding="utf-8-sig"))
    cfg["Database"] = "postgres://homerunding_app@127.0.0.1/homerunding?sslmode=disable"
    profile = (data / "android.json").read_bytes()
    name = "homerunding-drill-" + secrets.token_hex(8)
    cid = run("docker", "run", "--rm", "-d", "--name", name, "--network", "none",
              "--tmpfs", "/var/lib/postgresql/data:rw,nosuid,nodev",
              "--tmpfs", "/check:rw,noexec,nosuid,nodev,mode=0700",
              "--mount", f"type=bind,src={binary.resolve(strict=True)},dst=/panel,readonly",
              "-e", "POSTGRES_HOST_AUTH_METHOD=trust", "-e", "POSTGRES_DB=homerunding",
              "postgres:17-alpine", stdout=sp.PIPE).stdout.decode().strip()
    cmd = ["docker", "exec", "-i", cid]
    try:
        for _ in range(90):
            ready = sp.run([*cmd, "pg_isready", "-h", "127.0.0.1", "-U", "postgres",
                            "-d", "homerunding"], stdout=sp.DEVNULL)
            if ready.returncode == 0:
                break
            time.sleep(1)
        else:
            raise SystemExit("Temporary PostgreSQL did not start")
        with path.open("rb") as f:
            # Avoid printing failed COPY rows, which can contain private data.
            run(*cmd, "pg_restore", "--exit-on-error", "--no-owner", "--no-acl",
                "-U", "postgres", "-d", "homerunding", stdin=f, stderr=sp.DEVNULL)
        sql = b"CREATE ROLE homerunding_app LOGIN;\n" + (HERE / "grants.sql").read_bytes()
        run(*cmd, "psql", "-Xq", "-v", "ON_ERROR_STOP=1", "-U", "postgres",
            "-d", "homerunding", input=sql)
        for filename, content in [("server.json", json.dumps(cfg).encode()), ("android.json", profile)]:
            run(*cmd, "sh", "-ec", 'umask 077 && cat > "$1"', "write", "/check/" + filename,
                input=content)
        run(*cmd, "chown", "-R", "postgres:postgres", "/check")
        run("docker", "exec", "--user", "postgres", cid, "/panel", "-config", "/check", "-verify-store")
    finally:
        run("docker", "stop", "-t", "3", cid, stdout=sp.DEVNULL)


def rotate(root, latest, keep=14):
    # Only manage our dedicated daily format. Never recurse into unknown content.
    older = []
    for folder in root.iterdir():
        if folder == latest or not re.fullmatch(r"daily-\d{8}T\d{6}Z-[0-9a-f]{6}", folder.name):
            continue
        if folder.is_symlink() or not folder.is_dir():
            continue
        files = list(folder.iterdir())
        if {p.name for p in files} != {"homerunding.dump", "homerunding.sha256"}:
            continue
        if all(not p.is_symlink() and p.is_file() for p in files):
            older.append((folder.stat().st_mtime_ns, folder))
    for _, folder in sorted(older, reverse=True)[keep-1:]:
        (folder / "homerunding.dump").unlink()
        (folder / "homerunding.sha256").unlink()
        folder.rmdir()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True, help="Linux panel executable")
    parser.add_argument("--data", type=Path, default=Path("data"))
    parser.add_argument("--output", type=Path, default=Path("backups"))
    parser.add_argument("--daily", action="store_true",
                        help="Keep 14 verified automatic backups under OUTPUT/daily")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--postgres-container", help="Run pg_dump in this PostgreSQL container")
    mode.add_argument("--verify", type=Path, help="Check an existing trusted dump and its checksum")
    args = parser.parse_args()
    os.umask(0o077)
    if args.verify:
        if args.daily:
            parser.error("--daily cannot be used with --verify")
        path = args.verify
        if digest(path) != path.with_suffix(".sha256").read_text().split()[0]:
            raise SystemExit("Checksum mismatch")
        verify(path, args.binary, args.data)
        return
    args.output.mkdir(parents=True, exist_ok=True)
    if args.output.stat().st_mode & 0o077:
        raise SystemExit("Choose a private output directory (mode 0700)")
    if args.daily:
        import fcntl
        args.output = args.output / "daily"
        args.output.mkdir(exist_ok=True)
        if args.output.is_symlink() or args.output.stat().st_mode & 0o077:
            raise SystemExit("Choose a private daily directory (mode 0700)")
        with (args.output / ".lock").open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            rotate(args.output, create(args))
    else:
        create(args)


def create(args):
    stamp = dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    prefix = "daily-" if args.daily else ""
    dest = args.output / (prefix + stamp + "-" + secrets.token_hex(3))
    with tempfile.TemporaryDirectory(dir=args.output) as staging:
        folder = Path(staging) / "verified"
        folder.mkdir()
        path = folder / "homerunding.dump"
        dump(path, args.postgres_container)
        verify(path, args.binary, args.data)
        path.with_suffix(".sha256").write_text(digest(path) + "  " + path.name + "\n")
        folder.rename(dest)
    print("Verified database backup:", dest)
    print("Keep a separate secure copy of the configuration and encryption key.")
    return dest


if __name__ == "__main__":
    main()
