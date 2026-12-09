"""Extract just the v393 protocol settings for local use. Requires androguard."""
import hashlib, json, os, sys, zipfile
from loguru import logger
from androguard.core.dex import DEX

logger.remove()
apk, target = sys.argv[1:]
with open(apk, "rb") as f:
    if hashlib.file_digest(f, "sha256").hexdigest() != "55786a828edcbe27c7d267b2c7b17d025909ca2e40131cdc8be2a73aa91d5d7c":
        raise SystemExit("Review the protocol before using a different build")
with zipfile.ZipFile(apk) as z:
    dex = DEX(z.read("classes4.dex"))
keys = {"appId", "appkey", "md5Key", "APP_SECRET", "X_Application_Id"}
profile = {}
for c in dex.get_classes():
    if c.get_name() not in ("Lcom/homerunpet/common/Contacts;", "Lcom/homerunpet/common/MD5;"):
        continue
    for f in c.get_fields():
        if f.get_name() in keys and f.get_init_value():
            profile[f.get_name()] = f.get_init_value().get_value()
    for m in c.get_methods():
        if m.get_name() != "<clinit>":
            continue
        registers = {}
        for i in m.get_instructions():
            reg, _, value = i.get_output().partition(", ")
            if i.get_name().startswith("const-string"):
                registers[reg] = value.strip('"')
            elif i.get_name() == "sput-object":
                name = value.split("->")[-1].split()[0]
                if name in keys:
                    profile[name] = registers[reg]
if set(profile) != keys or not all(profile.values()):
    raise SystemExit("Incomplete Android profile")
with os.fdopen(os.open(target, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as f:
    json.dump(profile, f)
