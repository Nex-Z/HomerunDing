"""One-time provisioning. Pass the administrative DSN via PG environment variables."""
import json, os, secrets, uuid
from pathlib import Path
import psycopg
from psycopg import sql

target = Path(".local/server.json")
if target.exists():
    raise SystemExit("Keep the existing config and session key")
password = secrets.token_urlsafe(32)
with psycopg.connect(dbname="homerunding") as db:
    db.execute(sql.SQL("CREATE ROLE homerunding_app LOGIN PASSWORD {}").format(sql.Literal(password)))
    db.execute(Path("schema.sql").read_text(encoding="utf-8-sig"))
    db.execute("GRANT CONNECT ON DATABASE homerunding TO homerunding_app")
    db.execute("GRANT USAGE ON SCHEMA ding TO homerunding_app")
    db.execute("GRANT SELECT, UPDATE ON ding.state, ding.notifications TO homerunding_app")
    db.execute("GRANT SELECT, INSERT ON ding.history TO homerunding_app")
    db.execute("GRANT SELECT, INSERT, UPDATE ON ding.reports, ding.commands TO homerunding_app")
    db.execute("GRANT USAGE ON ALL SEQUENCES IN SCHEMA ding TO homerunding_app")
    dsn = f"postgres://homerunding_app:{password}@{db.info.host}:{db.info.port}/homerunding"
    target.parent.mkdir(exist_ok=True)
    with os.fdopen(os.open(target, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as f:
        json.dump(dict(Database=dsn, Key=secrets.token_hex(32), DeviceID=str(uuid.uuid4())), f)
