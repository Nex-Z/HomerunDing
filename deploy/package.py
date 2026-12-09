"""Package only the public deployment files. Run after build.ps1."""
from pathlib import Path
import hashlib
import re
import tarfile

root = Path(__file__).resolve().parents[1]
out = root / "bin"
checks = []
for arch, machine in [("amd64", 62), ("arm64", 183)]:
    binary = out / ("homerunding-linux-" + arch)
    with binary.open("rb") as f:
        header = f.read(20)
    if header[:6] != b"\x7fELF\x02\x01" or int.from_bytes(header[18:20], "little") != machine:
        raise ValueError(f"unexpected binary architecture: {arch}")
    bundle = binary.with_suffix(".tar.gz")
    with tarfile.open(bundle, "w:gz") as archive:
        files = {"homerunding": binary, "homerunding.service": root / "deploy/homerunding.service"}
        for name in ["README.md", "web/public/home.png", "schema.sql", "deploy/homerunding.service",
                     "docs/preview/home.png", "docs/preview/box.png", "docs/preview/feed.png", "docs/preview/pet.png",
                     "deploy/compose.yaml", "deploy/backup.py",
                     "deploy/grants.sql", "tools/setup_db.py", "tools/android_profile.py"]:
            files[name] = root / name
        for name, src in files.items():
            info = archive.gettarinfo(str(src), arcname=name)
            info.uid = info.gid = 0
            info.uname = info.gname = ""
            info.mode = 0o755 if src == binary else 0o644
            with src.open("rb") as f:
                archive.addfile(info, f)
    with tarfile.open(bundle) as archive:
        assert archive.getnames() == list(files)
        assert archive.extractfile("homerunding").read() == binary.read_bytes()
        readme = archive.extractfile("README.md").read().decode("utf-8")
        for link in re.findall(r'(?:src="|\]\()([^")]+)', readme):
            if not link.startswith(("https://", "http://", "#")) and link not in files:
                raise ValueError(f"README references missing file: {link}")
    checks.append(hashlib.sha256(bundle.read_bytes()).hexdigest() + "  " + bundle.name)
(out / "SHA256SUMS").write_text("\n".join(checks) + "\n", encoding="ascii", newline="\n")
