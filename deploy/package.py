"""Package only the public deployment files. Run after build.ps1."""
from pathlib import Path
import hashlib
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
        for src in [binary, root / "deploy/homerunding.service", root / "README.md"]:
            name = "homerunding" if src == binary else src.name
            info = archive.gettarinfo(str(src), arcname=name)
            info.mode = 0o755 if src == binary else 0o644
            with src.open("rb") as f:
                archive.addfile(info, f)
    with tarfile.open(bundle) as archive:
        assert archive.getnames() == ["homerunding", "homerunding.service", "README.md"]
        assert archive.extractfile("homerunding").read() == binary.read_bytes()
    checks.append(hashlib.sha256(bundle.read_bytes()).hexdigest() + "  " + bundle.name)
(out / "SHA256SUMS").write_text("\n".join(checks) + "\n", encoding="ascii", newline="\n")
