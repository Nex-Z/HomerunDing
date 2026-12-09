<p align="center"><img src="web/public/home.png" width="190" alt="HomerunDing 家庭插画"></p>

# HomerunDing

给家里的猫和照顾它们的人用的霍曼设备面板。手机上看刚刚哪只猫去了厕所、下一餐还有多久，电脑上查体重趋势、历史记录和设备维护提醒。适合在常开的 Debian 小主机或 NAS 上运行。

Go 将 React、Tailwind CSS 页面和插画嵌入一个可执行文件。历史记录保存在自己的 PostgreSQL。运行时需要连接国内霍曼云，默认每分钟同步一次。浏览器通过 SSE 接收更新。

**非官方项目，处于实机联调阶段。** 已验证国内手机号验证码登录、两类设备读取、多宠物档案和 Bark 到达手机。密码登录及实际投喂、清理、计划修改仍待实机确认。请在设备旁核对执行结果，超时后避免重复下发。

## 能看到什么

| 页面 | 内容 |
| --- | --- |
| 家庭 | 按家庭查看设备、异常、近期动态和同步状态 |
| CS106 猫砂盆 | 如厕次数与时长、砂仓、补砂桶、集便箱、猫砂类型、体重识别误差、感应档位、主固件和维护记录 |
| Real 智能喂食器 | 手动与计划份数、下次喂食、周期计划、余粮、干燥剂、电源、电池、主固件和设备告警 |
| 宠物 | 年龄、档案、每日称重、如厕趋势和个人活动 |
| 记录 | 按日期查看设备事件、本地快照和操作记录 |
| 通知与联动 | Bark 提醒、每日摘要、可选的只读 HTTP API（通过 HTTPS 访问） |

不同型号返回的字段不同。历史接口可能只返回部分记录，面板会合并已采集的宠物事件。首次接入前的记录可能不完整。暂未验证局域网直连设备、微信登录和其他型号的控制能力。

同一餐可能产生多次出粮记录。时间线会区分成功、部分出粮和失败，请以设备的今日统计核对总量。感应档位按设备原值显示。主固件和部分设置从国内新版接口读取，该接口不可用时会省略对应字段。

### 操作前检查与日志

打开喂食、清理或补砂确认框时，面板只查询设备状态。确认提交时后端重新检查。喂食会核对卡粮、出粮口遮挡及余粮。猫砂盆会核对幼猫保护、猫咪感应、工作状态和相应余量。云端报告可能滞后，操作前请在现场确认猫咪已经离开。检查失败时可在确认框重新读取。

操作日志中的「回读一致」表示设置或计划与设备返回值一致。「已受理」表示云端接受了动作，实际执行仍需核对设备记录。「未下发」表示写入前已中止。「结果未知」时请勿直接重试。打开确认框和未通过前置检查的请求不会生成操作记录。

## 第一次部署

以下命令在 Linux 项目根目录执行。准备 Go 1.26.2 或更新版本、Node.js 24、Python 3.11+、PostgreSQL（实测 17）和客户端工具。只运行编译好的程序时无需 Go 和 Node.js。

### 1. 构建单文件程序

```sh
npm --prefix web ci
npm --prefix web run build
go test ./...
mkdir -p bin
CGO_ENABLED=0 go build -trimpath -o bin/homerunding .
```

跨架构编译可在最后一行同时指定 `GOOS=linux GOARCH=arm64` 或 `GOARCH=amd64`。Windows 可运行 `./deploy/build.ps1` 构建两种 Linux 架构，再用 `python deploy/package.py` 打包并生成 SHA256SUMS。

### 2. 初始化数据库和国内协议配置

已有实例请跳到迁移说明。首次安装使用有建库、建角色权限的 PostgreSQL 账号，通过受限的 pgpass 文件提供密码。PGHOST 应填运行面板的主机也能访问的 TCP 地址。

```sh
umask 077
python3 -m venv .venv
. .venv/bin/activate
pip install 'psycopg[binary]' androguard
export PGHOST=127.0.0.1 PGPORT=5432 PGUSER=postgres
createdb homerunding
python tools/setup_db.py
python tools/android_profile.py /path/to/homerun.apk .local/android.json
```

初始化脚本创建低权限应用角色、表和随机会话加密密钥。协议配置由你在本地从有权使用的国内 Android 安装包提取。仓库不分发 APK 或协议密钥。

- 可从[霍曼官网](https://www.homerunsmart.com/)或[应用宝](https://a.app.qq.com/o/simple.jsp?pkgname=com.homerun.petsmart)核对应用来源。
- 提取器目前仅接受 `com.homerun.petsmart` 3.6.14（393），SHA-256 为 `55786a828edcbe27c7d267b2c7b17d025909ca2e40131cdc8be2a73aa91d5d7c`。商店版本可能已变化。其他版本需重新核对协议。
- 本机试用可运行 `./bin/homerunding -config .local`，打开 http://127.0.0.1:8787/ 登录。切换到常驻部署前先停止试用进程。

### 3. 在 NAS 上用 Docker Compose 常驻

示例使用 Linux 主机网络，保留客户端源地址。将示例 IP 替换为 NAS 的固定局域网 IPv4。用有 Docker 权限且能写入服务目录的普通用户执行。

```sh
export LAN_IP=192.168.1.50
D=/srv/services/homerunding
umask 077
mkdir -p "$D/data" "$D/releases/first"
install -m 755 bin/homerunding "$D/releases/first/homerunding"
install -m 600 .local/server.json .local/android.json "$D/data/"
cp deploy/compose.yaml "$D/"
cd "$D"
printf 'LAN_IP=%s\nAPP_UID=%s\nAPP_GID=%s\nRELEASE=first\n' \
  "$LAN_IP" "$(id -u)" "$(id -g)" > .env
./releases/first/homerunding -config data -init-https "$LAN_IP"
docker compose up -d
docker compose ps
```

打开 `https://<NAS-IP>:8788/`，首次访问核对终端输出的自签名证书指纹。面板用户名为 `admin`，随机密码保存在 `data/remote.json`。进入面板后再登录霍曼账号。无需 Docker 时也可参考 [systemd 单元](deploy/homerunding.service)。

**访问边界**　主机回环端口 8787 免认证，主机上的其他进程也能操作设备。不要转发该端口。HTTPS 默认需要密码。若在 remote.json 添加 `"TrustedLAN":"192.168.1.0/24"` 并重启，该网段所有客户端都能直接控制设备。访客、反向代理或不可信容器能接入时请保留密码。不要直接暴露到公网。

## 运维与迁移

- **排查**　检查 `docker compose ps`、`docker compose logs --tail 50` 和 `data/service.log`。容器健康检查只验证 HTTPS 页面，云端连接请核对面板同步时间。定期检查日志与数据库占用。
- **升级**　备份数据库和 data 目录。将新二进制放入新的 releases 子目录，保留执行权限。修改 .env 的 RELEASE 后执行 `docker compose up -d`。回退时切回原目录并确认数据库兼容。
- **迁移**　使用原数据库或恢复包含应用角色和权限的备份。安全复制 server.json 和 android.json，保留原加密密钥，按需修改数据库地址。换 IP 时重新生成 HTTPS 配置。先停旧实例再启新实例，避免重复采集和推送。
- **隐私**　会话与 Bark 配置加密保存，设备和宠物历史存于数据库。请分别妥善保护配置和备份。提交问题前遮盖手机号、设备编号、密钥、推送链接及家庭信息。

## 通知与家庭自动化

在设置中填写 Bark Key 或推送地址并选择规则。首次同步建立基准，之后按变化推送。开启通知会把相关名称和动态发送到所选 Bark 服务。

**部分出粮或出粮失败** 默认关闭，可与每日份数变化分别启用。保存开启后，只处理此后发生、最近 24 小时内采集到的计划出粮异常。每轮按设备合并，显示最新一条和新增记录数。面板会跨重启去重，Bark 未确认接收时下轮重试。网络中断或推送后数据库提交失败可能导致重复。提醒依赖设备历史轮询，可能延迟或遗漏。系统不会自动补喂。

只读接口默认关闭。进入 Compose 服务目录执行以下命令，密钥保存在 data/automation.key。

```sh
docker compose exec app /app -config /data -init-automation
docker compose restart app
```

通过 HTTPS 请求 `GET /api/v1/automation`，请求头为 `Authorization: Bearer <密钥>`。即使家庭网段免登录也需要此密钥。客户端应校验证书。

- `available` 为 false 时暂停依赖这些数据的自动化。单项未知值可能为 null。
- `devices` 按稳定摘要标识索引，提供名称、类型、在线状态、告警和警告。猫砂盆提供如厕次数与余量状态，喂食器提供份数、缺粮和卡粮状态。
- 轮换时将密钥文件移至安全位置，重新生成并重启。请勿向采集器提供面板管理员密码。

## 开发与验证

先构建前端，再运行 `go test ./...` 和 `go vet ./...`。已配对家庭可用 Playwright 和 Chrome 执行 `node tools/check-ui.cjs`，通过 PANEL_URL 指定地址。该检查依赖两类设备和称重记录，拦截设备写请求。截图仅供本地排查。

感谢 [homeassistant-homerunpet-basic](https://github.com/Splat1035/homeassistant-homerunpet-basic) 提供协议研究参考。霍曼及相关商标归各自权利人所有。
