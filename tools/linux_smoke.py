"""Exercise the packaged amd64 build against a paired database, read-only and offline."""
import base64, http.client, json, os, re, shutil, socket, ssl, subprocess, tarfile, tempfile, time
from pathlib import Path

def port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]

with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    with tarfile.open("bin/homerunding-linux-amd64.tar.gz") as archive:
        archive.extractall(root, filter="data")
    exe = root / "homerunding"
    cfg = json.loads(Path(".local/server.json").read_text(encoding="utf-8-sig"))
    cfg["Database"] += ("&" if "?" in cfg["Database"] else "?") + "default_transaction_read_only=on"
    (root / "server.json").write_text(json.dumps(cfg))
    shutil.copy(".local/android.json", root)
    subprocess.run([exe, "-config", root, "-init-https", "127.0.0.1"], check=True, stdout=subprocess.DEVNULL)
    subprocess.run([exe,"-config",root,"-init-automation"],check=True)
    token=(root/"automation.key").read_text().strip()
    remote = root / "remote.json"
    auth = json.loads(remote.read_text())
    tls, local = port(), port()
    auth["Addresses"] = [f"127.0.0.1:{tls}"]
    remote.write_text(json.dumps(auth))
    env = dict(os.environ, HTTPS_PROXY="http://127.0.0.1:1", NO_PROXY="", no_proxy="")
    proc = subprocess.Popen([exe, "-config", root, "-listen", f"127.0.0.1:{local}"], env=env)
    try:
        ctx = ssl.create_default_context(cafile=str(root / "cert.pem"))
        def get(path, authenticated=True):
            conn = http.client.HTTPSConnection("127.0.0.1", tls, context=ctx, timeout=3)
            headers = {"X-HomerunDing": "1"}
            if authenticated:
                headers["Authorization"] = "Basic " + base64.b64encode(("admin:"+auth["Password"]).encode()).decode()
            if authenticated=="automation":
                headers["Authorization"]="Bearer "+token
            conn.request("GET",path,headers=headers)
            res=conn.getresponse()
            data=res.read()
            conn.close()
            return res.status,data
        for _ in range(60):
            if proc.poll() is not None:
                raise RuntimeError("Linux service exited during startup")
            try:
                assert get("/",False)[0]==401
                break
            except ConnectionRefusedError:
                time.sleep(.2)
        else:
            raise TimeoutError("HTTPS listener")
        code,html=get("/")
        assert code==200 and b"HomerunDing" in html
        for asset in re.findall(r'"/(assets/[^"]+)"',html.decode())+["cats.png","home.png"]:
            assert get("/"+asset)[0]==200
        code,raw=get("/api/state")
        state=json.loads(raw)
        assert code==200 and state["connected"] and state["snapshot"]["Families"]
        assert get("/api/v1/automation",False)[0]==401
        assert get("/api/state","automation")[0]==403
        code,raw=get("/api/v1/automation","automation")
        assert code==200 and json.loads(raw)["devices"] and b"PetIDs" not in raw
        print("Read-only automation projection and token isolation passed")
        print("Linux package passed TLS, authentication, embedded assets and encrypted PG session restore")
    finally:
        proc.terminate()
        proc.wait(timeout=5)
