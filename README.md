# HomerunDing

给家里的猫和照顾它们的人用的霍曼设备面板。手机上看刚刚哪只猫去了厕所、下一餐还有多久，电脑上查体重趋势、历史记录和设备维护提醒。适合在常开的 Debian 小主机或 NAS 上运行。

Go 将 React、Tailwind CSS 页面和插画嵌入一个可执行文件。历史记录保存在自己的 PostgreSQL。运行时需要连接国内霍曼云，默认每分钟同步一次。浏览器通过 SSE 接收更新。

**非官方项目，处于实机联调阶段。** 已验证国内手机号验证码登录、两类设备读取、多宠物档案和 Bark 到达手机。密码登录及实际投喂、清理、计划修改仍待实机确认。请在设备旁核对执行结果，超时后避免重复下发。

[首次部署](#第一次部署) · [操作检查](#操作前检查与日志) · [备份与迁移](#运维与迁移) · [Bark 与家庭自动化](#通知与家庭自动化) · [开发验证](#开发与验证)

![桌面端家庭概览，显示设备状态、快捷操作与宠物档案](docs/preview/home.png)

<details>
<summary>查看手机端的猫砂盆、喂食计划和宠物成长记录</summary>

<p>
  <img src="docs/preview/box.png" width="32%" alt="猫砂盆余量和按日动态">
  <img src="docs/preview/feed.png" width="32%" alt="喂食器的周期计划和单次安排">
  <img src="docs/preview/pet.png" width="32%" alt="宠物年龄、如厕数据和体重趋势">
</p>
</details>

截图来自实际页面，使用虚构的家庭资料和演示数据。

## 能看到什么

| 页面 | 内容 |
| --- | --- |
| 家庭 | 按家庭查看设备、异常、近期动态和同步状态，有多个房间时可筛选设备 |
| CS106 猫砂盆 | 如厕次数与时长、砂仓、补砂桶、集便箱、猫砂类型、体重识别误差、感应档位、主固件和维护记录 |
| Real 智能喂食器 | 手动与计划份数、下次喂食、周期计划、余粮、干燥剂、电源、电池、主固件和设备告警 |
| 宠物 | 年龄、档案、每日称重、体重变化、如厕趋势和个人活动 |
| 记录 | 按日期查看设备事件、本地快照和操作记录 |
| 通知与联动 | Bark 提醒、每日摘要、可选的只读 HTTP API（通过 HTTPS 访问） |

登录有效且面板能读取当前家庭时，打开活动记录或趋势会先显示已有的本地副本，同时向霍曼云查询。同步期间会标出副本时间，刷新失败仍可查看已保存的内容。首次查询且没有副本时，需要等待云端返回。设备状态变化直接读取本地数据库。日历默认跟随北京时间跨日，手动选中的历史日期会保留，点「今天」恢复跟随。

后台会逐步补存近 7 天的设备和宠物动态，每轮最多查询一份历史报表，优先更新当天设备记录。日历圆点表示本地已有该日动态。没有圆点的日期仍可点开查询。当天的部分数据会在跨日后再核对，已保存的更早历史不会因超出 7 天而删除。

喂食器的「设备动态」可按成功、部分出粮、失败筛选，有无法解析的结果时还会显示「待核对」。时间精确到秒。同一餐可能多次上报，同一秒也可能出现不同结果。这里统计记录条数，请勿把各条份数相加或据此重复投喂。

多猫家庭可在猫砂盆的「设备动态」按单只关联、多只关联或未识别筛选。一次如厕可能同时出现在多只宠物的档案中，设备页按记录计一次。宠物页保留霍曼的统计口径。在宠物的「活动明细」底部展开关联设备，可直接查看并筛选当天整台设备的动态。面板会用保存的同日设备记录核对归属，能唯一匹配时标出多只关联。没有标记也不能保证识别准确。面板不按体重猜测归属，缺失或为零的体重不参与变化计算。

在设备的「活动记录 → 状态变化」中，可按日期查看 NAS 保存的读数。每天按北京时间保留首次成功同步，随后只展示发生变化的项目。展开「当时的读数」可核对该次采集到的状态和提醒。日历圆点表示当天有本地快照。旧版本未逐日留存，升级前没有快照的日期不会自动补齐。

时间表示面板首次观测到这次变化的时刻。两次轮询之间可能发生其他变化。「未记录」表示当次没有相应数据，不能据此判断设备恢复正常。只要面板仍有当前家庭快照，查询这个页面无需请求霍曼云。

不同型号返回的字段不同。历史接口可能只返回部分记录，面板会合并已采集的宠物事件。首次接入前的记录可能不完整。暂未验证局域网直连设备、微信登录和其他型号的控制能力。

**单次计划**　进入 Real 喂食器的「喂食计划」或 CS106 的「清理计划」，展开「单次计划」。可以新增、改时、启停或删除单条安排。新增后即开启，喂食支持 1 至 8 份。霍曼只接收时分，执行日期由云端决定，保存后请核对返回的日期。日期缺失时请在官方 App 确认。

开启前会核对设备状态、当前安排和周期计划。同一时刻已有开启的计划时，面板会拦截新增或启用。关闭和删除仍需核对云端原记录。提交后会重新查询列表，回读成功仅表示计划已保存。结果不明时请先检查官方 App，避免重复安排。两台实机目前都没有单次计划，非空列表及写入流程只在隔离测试中验证过。

同一餐可能产生多次出粮记录。时间线会区分成功、部分出粮和失败，请以设备的今日统计核对总量。国内 CS106 的感应设置按官方档位显示，可调整补砂、集便箱报满及宠物靠近灵敏度。关闭靠近检测需使用官方 App。无法识别时只显示可读取的原始档位。提交前核对设备空闲、猫咪感应和原档位，提交后回读，实际写入待验证。主固件和部分设置从国内新版接口读取，该接口不可用时会省略对应字段。

在宠物或猫砂盆的近 7 天图表中，选中一天即可查看当天明细。横线表示没有数据，数字 0 表示确实返回了零次。体重变化按两次有记录的平均体重计算，跨天缺测时会标出比较日期。

### 操作前检查与日志

在 CS106 的「设置 → 猫砂种类」中，可以选择霍曼提供的种类。设备支持「其他猫砂」时，也能填写最多 20 个字符的名称。保存前会核对原值，保存后回读。这项操作只更新猫砂记录，实际写入待实机验证。

CS106 可按 5 克调整体重识别误差（±0 至 ±500 克），并按家庭宠物的档案体重预览重叠范围。预览仅供参考。Real 喂食器可调整堵粮感应和机器出粮检测。关闭堵粮感应后，面板会暂停手动喂食，设备原有计划仍需在现场留意。两类设置均会回读，实际写入待验证。

在设备「维护」页点开一项，可查看上次日期、使用天数和建议周期。调整提醒只提交周期。实际清洗或擦拭后，再点「登记今天已完成」覆盖上次日期（北京时间），面板无法撤销。登记不会启动设备。两项操作都要确认，保存前检查旧值，保存后核对日期和周期。已验证五项记录的读取，写入仍待实机核对。若结果未知，请先在官方 App 核对，避免重复提交。

国内 CS106 的「清理计划」可管理最多 8 条周期计划，按设备当地时间和星期重复。新建时默认关闭。删除最后一条需明确确认清空。无法完整解析原计划时禁止覆盖。保存前检查幼猫保护、猫咪感应、设备状态和旧计划，提交后回读。当前已核对空计划读取与官方编码，实际写入仍待验证。

CS106 的「设置 → 清理间隔」支持 1 至 60 分钟。30 分钟为默认模式，60 分钟为软便模式。修改间隔保留自动清理开关，提交前检查幼猫保护和当前设置，写入后回读。仅对已核对的国内型号开放，实际写入待验证。

在两款已核对的国内设备上，进入「设置 → 夜间时段」可调整起止时间。编辑器按设备时间显示跨午夜时段，单独保存时段会保留原开关。保存前重新读取旧值，发现其他客户端修改就停止，提交后再次核对。当前仅对 UTC+08:00 和已识别的数据格式开放编辑。喂食器与猫砂盆沿用各自的国内协议换算，首次修改请对照官方 App，实际写入仍待实机验证。

打开喂食、清理或补砂确认框时，面板只查询设备状态。确认提交时后端重新检查。喂食会核对卡粮、出粮口遮挡及余粮。猫砂盆会核对幼猫保护、猫咪感应、工作状态和相应余量。云端报告可能滞后，操作前请在现场确认猫咪已经离开。检查失败时可在确认框重新读取。

投喂、清理或补砂从服务器收到确认到准备下发若超过 30 秒，本次操作会中止，请重新检查现场。已经发出的指令仍可能执行。相同请求编号不会重复下发。不同页面同时操作同一设备时，数据库只允许一次登记，随后 60 秒内提示剩余等待时间。明确未下发的记录不占用等待时间。等待结束并不代表设备已完成动作。

在设备详情打开「操作日志」，每次显示 30 条，可继续查看更早的记录。点「刷新最新日志」回到最新一页。设置和计划显示「回读一致」时，保存值已与云端回读值核对。「未下发」表示写入前已中止。打开确认框不会发送设备指令。

对喂食、清理和补砂，「云端已受理」仅表示请求被接受。「下发结果未知」时请先核对现场，避免重复操作。展开该条日志，可查看操作后 15 分钟内的同设备动态，包括跨午夜记录。记录可能延迟、缺失，也可能来自定时任务或其他用户。点击刷新可重新查询。

新版会随操作登记保存周期计划、清理间隔和夜间时段的目标值，展开「本次请求的设置」即可查看。旧日志不补写。目标值只说明当时请求了什么，是否生效还要看回执。

设置或计划的下发结果未知时，也可在霍曼 App 或设备设置中核对保存值。若后来又改过设置，当前值可能无法证明当时的结果。

现场核对后，可以把「已完成」「未完成」或「无法确认」保存到家庭的本地 PostgreSQL。允许修正，保留最近一次核对结果和时间。原始下发状态保持不变，标记不会再次操作设备。

## 第一次部署

从 [GitHub Releases](https://github.com/Nex-Z/HomerunDing/releases) 同一版本下载 **SHA256SUMS** 和适合本机的 **一个** Linux 压缩包。运行 `uname -m` 查看架构，x86_64 选 amd64，aarch64 选 arm64。预发布版仍在实机联调，请先阅读版本说明。

也可从 [GitHub Actions](https://github.com/Nex-Z/HomerunDing/actions/workflows/check.yml) 最近一次成功的 main 推送下载 `homerunding-linux` 构建产物（需登录 GitHub，产物有保留期限）。此方式需先解压外层 ZIP。

以下命令在 Linux 项目根目录执行。准备 Go 1.26.2 或更新版本、Node.js 24、Python 3.11+、PostgreSQL（实测 17）和客户端工具。只运行编译好的程序时无需 Go 和 Node.js。

### 1. 准备单文件程序

**使用下载包**时，在压缩包与 SHA256SUMS 所在目录执行以下命令。成功后直接进入第 2 步，后续命令在同一个终端执行。

```sh
(
  set -eu
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo "当前架构请从源码编译" >&2; exit 1 ;;
  esac
  awk -v file="homerunding-linux-$arch.tar.gz" '$2 == file {print $1 "  " file}' SHA256SUMS | sha256sum -c -
  mkdir homerunding-install
  tar -xzf "homerunding-linux-$arch.tar.gz" -C homerunding-install
) && cd homerunding-install && export PANEL_BIN=./homerunding
```

**从源码编译**时，在仓库根目录执行以下命令。

```sh
npm --prefix web ci
npm --prefix web run build
go test ./...
mkdir -p bin
CGO_ENABLED=0 go build -trimpath -o bin/homerunding .
export PANEL_BIN=./bin/homerunding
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
- 本机试用可运行 `"$PANEL_BIN" -config .local`，打开 http://127.0.0.1:8787/ 登录。切换到常驻部署前先停止试用进程。

首次打开面板时可粘贴带 +86、空格或短横线的手机号。短信验证码保留开头的 0。若图形验证没有加载，点击「重新加载图形验证」即可重载组件，不会再次请求短信。验证过期后需重新获取。手机密码和邮箱密码登录均使用霍曼账号密码，输入框旁可临时显示密码。面板按国内 Android 客户端规则去除密码首尾的 ASCII 空白，保留中间空格。邮箱入口仅连接国内服务区，已核对客户端协议，尚未用真实邮箱账号验证。优先使用已实测的手机号短信登录。

### 3. 在 NAS 上用 Docker Compose 常驻

示例使用 Linux 主机网络，保留客户端源地址。将示例 IP 替换为 NAS 的固定局域网 IPv4。用有 Docker 权限且能写入服务目录的普通用户执行。

```sh
export LAN_IP=192.168.1.50
D=/srv/services/homerunding
umask 077
mkdir -p "$D/data" "$D/releases/first"
install -m 755 "$PANEL_BIN" "$D/releases/first/homerunding"
install -m 600 .local/server.json .local/android.json "$D/data/"
cp deploy/compose.yaml "$D/"
mkdir -p "$D/deploy"
cp deploy/backup.py deploy/grants.sql "$D/deploy/"
cd "$D"
printf 'LAN_IP=%s\nAPP_UID=%s\nAPP_GID=%s\nRELEASE=first\n' \
  "$LAN_IP" "$(id -u)" "$(id -g)" > .env
./releases/first/homerunding -config data -init-https "$LAN_IP"
docker compose up -d --wait --wait-timeout 90
docker compose ps
```

打开 `https://<NAS-IP>:8788/`，首次访问核对终端输出的自签名证书指纹。面板用户名为 `admin`，随机密码保存在 `data/remote.json`。进入面板后再登录霍曼账号。无需 Docker 时也可参考 [systemd 单元](deploy/homerunding.service)。

**访问边界**　主机回环端口 8787 免认证，主机上的其他进程也能操作设备。不要转发该端口。HTTPS 默认需要密码。若在 remote.json 添加 `"TrustedLAN":"192.168.1.0/24"` 并重启，该网段所有客户端都能直接控制设备。访客、反向代理或不可信容器能接入时请保留密码。不要直接暴露到公网。

### 可选：在可信家庭局域网使用 HTTP

若家里不需要 HTTPS，可将 `data/remote.json` 中的以下字段设为对应值，保留其他字段和证书。示例地址请换成自己的 NAS 地址及家庭网段。

```json
{
  "Addresses": ["192.168.1.50:8788"],
  "TrustedLAN": "192.168.1.0/24",
  "LANHTTP": true
}
```

首次部署也可直接创建只含以上字段的文件，权限设为 600，跳过生成证书的步骤。保持 `.env` 的 LAN_IP 与监听地址一致。使用新版二进制和配套 Compose 模板后，运行 `docker compose up -d --force-recreate --wait --wait-timeout 90`，访问 `http://192.168.1.50:8788/`。旧 HTTPS 书签需要更新。

HTTP 模式只接受指定私有 IPv4 网段的直连请求，网段内免登录，其他来源返回 403。该网段的设备都能操作面板，传输内容可能被读取或修改，包括输入的霍曼登录凭据和通知配置。仅用于可信网络，不要开放公网端口或通过代理转发。面板到霍曼云的连接仍使用 HTTPS。带密钥的家庭自动化接口仅在 HTTPS 模式提供。

恢复 HTTPS 时关闭 LANHTTP，确保原密码和证书有效，按需移除 TrustedLAN 后重建容器。若从未生成过证书，先备份并移走手写的 remote.json，再按上面的初始化步骤生成 HTTPS 配置。

## 运维与迁移

- **排查**　检查 `docker compose ps` 和 `docker compose logs --tail 50`。Compose 日志每份约 5 MB，最多保留 3 份。直接启动时默认写入配置目录的 service.log，可用 `-stderr` 交给进程管理器。容器健康检查按本机配置检查访问地址和面板状态接口，HTTPS 模式还会校验证书。尚未登录霍曼时也可以是 healthy。云端连接请核对面板同步时间。
- **升级**　备份数据库和 data 目录。将新二进制放入新的 releases 子目录，保留执行权限。修改 .env 的 RELEASE 后执行 `docker compose up -d`。回退时切回原目录并确认数据库兼容。
- **迁移**　使用原数据库或恢复包含应用角色和权限的备份。安全复制 server.json 和 android.json，保留原加密密钥，按需修改数据库地址。换 IP 时重新生成 HTTPS 配置。先停旧实例再启新实例，避免重复采集和推送。
- **隐私**　会话与 Bark 配置加密保存，设备和宠物历史存于数据库。请分别妥善保护配置和备份。提交问题前遮盖手机号、设备编号、密钥、推送链接及家庭信息。

### 检查面板和升级旧版 Compose

在服务目录运行以下命令。检查过程不会向霍曼发送请求，也不会输出面板密码。

```sh
. ./.env
docker compose exec -T app /app -config /data -check-panel "$LAN_IP"
```

beta.5 及更早的 Compose 模板匿名访问首页。启用默认密码后，首页返回 HTTP 401 会让旧检查误报 unhealthy。升级时同时更新二进制和服务目录的 `compose.yaml`。若自行修改过模板，保留本机配置，只合并新版 `healthcheck` 段。运行 `docker compose up -d --wait --wait-timeout 90` 重建容器。回退旧版时也要恢复旧模板。无需为健康检查开启局域网免登录。

检查失败时先确认 `.env` 中的 LAN_IP、`data/remote.json` 的监听地址和证书对应同一个 IP。自签名证书有效期一年，可用 `openssl x509 -in data/cert.pem -noout -dates -fingerprint -sha256` 查看。若地址已变更或证书已过期，先备份配置再重新生成 HTTPS 文件，并在客户端重新核对指纹。

### 备份与恢复演练

在 Compose 服务目录运行。示例使用名为 postgresql 的本机 PostgreSQL 容器，请按实际名称修改。外部数据库可省略 `--postgres-container postgresql`，使用本机 pg_dump 和有备份权限的 PG 环境配置。

```sh
. ./.env
BIN="./releases/$RELEASE/homerunding"
"$BIN" -config data -verify-store
python3 deploy/backup.py --binary "$BIN" --postgres-container postgresql
```

需要 Python 3.11+、Docker 和足够容纳恢复后数据库的可用内存。脚本导出 ding schema，在无外部网络的临时 PostgreSQL 17 容器中恢复，使用应用角色检查权限、快照、会话和通知解密。验证成功后写入 `backups/<时间及随机后缀>/`，包含数据库文件和 SHA-256。不会轮询设备或发送推送。重验已有可信备份可执行 `python3 deploy/backup.py --binary "$BIN" --verify backups/目录名/homerunding.dump`。

**数据库备份含私人记录，未整体加密。** 单独安全保管 data 目录中的配置、密钥和证书。丢失 server.json 中的 Key 会导致已保存会话和通知配置无法解密。请将备份和配置分别加密并异机保存。脚本按需运行，不自动清理历史备份。

### 每日自动备份（可选）

在 Linux 上加 `--daily`，脚本会在 `backups/daily/` 单独保留最近 14 份自动备份。新备份恢复验证成功后才轮换，手动备份不参与。并发运行会拒绝第二个任务。每天都会临时启动一个隔离数据库，请预留内存。

先按上面的步骤成功运行一次手动备份，确保 backups 目录存在。用有 Docker 权限的服务账号执行 `crontab -e`，按实际路径和容器名追加下面一行。示例每天按主机时间 03:17 运行，从可信且兼容 shell 的 .env 中读取当前版本。

```cron
17 3 * * * cd /srv/services/homerunding && umask 077 && . ./.env && python3 deploy/backup.py --daily --binary "releases/$RELEASE/homerunding" --postgres-container postgresql >backups/last-run.log 2>&1
```

用 `crontab -l` 确认任务，次日检查 `backups/last-run.log` 的修改时间和验证结果。目录时间使用 UTC。关机错过的任务不会补跑。移除该行即可停止定时任务。仍需单独异机保存密钥、配置和数据库备份。

### 恢复到新主机

1. 校验备份。在新的 PostgreSQL 实例上创建空库 homerunding 和登录角色 homerunding_app，通过 psql 的 `\password homerunding_app` 设置密码。
2. 管理员运行 `pg_restore --exit-on-error --single-transaction --no-owner --no-acl -d homerunding /path/to/homerunding.dump`，再运行 `psql -v ON_ERROR_STOP=1 -d homerunding -f deploy/grants.sql`。不要向运行中的家庭库导入。
3. 恢复原配置，更新 server.json 的 Database 连接地址和密码，保留 Key 与 DeviceID。密码含特殊字符时按 URL 编码。若 IP 变化，备份并移走原 remote.json、cert.pem 和 key.pem，重新执行初始化 HTTPS 命令并更新 .env。
4. 运行 `-verify-store` 核对数量与解密结果。该命令不会检查云端令牌是否过期。停旧实例后启动新服务，检查同步时间。恢复旧备份后先核对最近的设备操作和通知，避免重复下发。

## 通知与家庭自动化

在设置中填写 Bark Key 或推送地址并选择规则。首次同步建立基准，之后按变化推送。开启通知会把相关名称和动态发送到所选 Bark 服务。

**出粮口持续遮挡** 默认关闭。Real 喂食器在线并上报遮挡时，设备卡片会立即标出。开启此规则后，连续上报满 10 分钟才推送一次。离线、读数未知或同步间隔超过 5 分钟会中断未完成的计时。已提醒后，只有明确恢复正常才解除。可同时开启恢复提醒。遮挡也可能是食盆积粮，请结合现场判断。

**霍曼同步中断** 默认关闭。面板仍在运行且 PostgreSQL 可用时，连续多次云端同步失败、首末失败相隔至少 10 分钟，按一次中断提醒。推送未获确认时，每隔至少 15 分钟重试。若直到同步恢复仍未送达，改发中断时长，最多重试 24 小时。若再次中断，旧的恢复提醒停止重试。若中断提醒已送达，只有开启恢复提醒才会再推送。重新登录、关闭规则或更换推送地址会清除旧计时。NAS 停机、数据库不可用或单台设备离线不由此规则监测。

**霍曼登录失效** 默认关闭。打开自动通知和这项提醒后，霍曼明确要求重新登录时，面板会通过 Bark 提醒你。主动退出、临时断网不会触发。发送失败后至少间隔 15 分钟重试，最多持续 24 小时，重新登录后停止。登录页会保留失效时间，历史记录仍在。请重新登录以恢复同步和其他提醒。

**清洗与擦拭提醒** 默认关闭。可提前 1 至 7 天，按北京时间选择提醒小时。面板在该小时内同步时检查，从提前提醒日到到期日，每个部件每轮维护只提醒一次。登记当天、已逾期和数据不完整的项目会跳过。重启后继续去重。设备本身的异常通知独立生效。

**部分出粮或出粮失败** 默认关闭，可与每日份数变化分别启用。保存开启后，只处理此后发生、最近 24 小时内采集到的计划出粮异常。每轮按设备合并，显示最新一条和新增记录数。面板会跨重启去重，Bark 未确认接收时下轮重试。网络中断或推送后数据库提交失败可能导致重复。提醒依赖设备历史轮询，可能延迟或遗漏。系统不会自动补喂。

只读接口默认关闭。进入 Compose 服务目录执行以下命令，密钥保存在 data/automation.key。

```sh
docker compose exec app /app -config /data -init-automation
docker compose restart app
```

通过 HTTPS 请求 `GET /api/v1/automation`，请求头为 `Authorization: Bearer <密钥>`。即使家庭网段免登录也需要此密钥。客户端应校验证书。

- 顶层 `status` 可为 `ok`（同步有效）、`starting`（等待首次数据）、`disconnected`（未登录）、`sync_error`（同步失败）、`stale`（超过两轮同步间隔加一分钟）、`invalid_time`（时间缺失或超前）。`updated_at` 为快照时间。只有 ok 时顶层 `available` 为 true。
- 每台设备也有 `available`，同时满足同步有效和设备明确在线时才为 true。失效时仍可能返回上次读数。外部系统应先检查 HTTP 请求成功、设备 available 为 true、所需字段非 null，再使用读数。轮询超时也应标记不可用。不要把未知值当作零或故障解除。
- `devices` 按稳定摘要标识索引，提供名称、类型、在线状态、告警和警告。猫砂盆提供如厕次数与余量状态，喂食器提供份数、缺粮和卡粮状态。
- 猫砂盆另有幼猫保护 `kitten_protection`、自动清理开关 `auto_clean`。这两个值仅反映配置，不能据此判断设备是否适合立即清理。
- Real 喂食器的 `outlet_blocked` 表示出粮口遮挡，与机械卡粮 `jammed` 分开。另有外接电源 `power_connected`、电池在位 `battery_present` 和干燥剂剩余天数 `desiccant_days`。例如要做更换提醒，可在设备可用且剩余天数从正数变为 0 时通知。
- 每台设备的 `maintenance` 按部件索引，包含 `hopper`（粮桶）、`outlet_lens`（出粮口镜片）、`litter_drum`（砂仓）、`waste_bin`（集便箱）和 `sensor_lens`（监测镜片）。每项提供已用天数 `elapsed_days`、周期 `interval_days`、剩余天数 `remaining_days`（负数表示逾期）和是否到期 `due`。缺项或 null 表示未知。建议仅在数据可用且 due 从 false 变成 true 时通知。
- 轮换时将密钥文件移至安全位置，重新生成并重启。请勿向采集器提供面板管理员密码。

## 开发与验证

先构建前端，再运行 `go test ./...` 和 `go vet ./...`。已配对家庭可用 Playwright 和 Chrome 执行 `node tools/check-ui.cjs`，通过 PANEL_URL 指定地址。该检查依赖两类设备和称重记录，拦截设备写请求。截图仅供本地排查。运行 `node tools/check-login.cjs` 可在隔离页面检查手机号、图形验证交互和密码输入，不发送短信或请求真实账号。另可运行 `node tools/check-once.cjs`，在编译后的页面中隔离检查单次计划的暂停、删除和写入失败，以及历史记录断网恢复、跨日和多猫关联，不连接真实设备。

感谢 [homeassistant-homerunpet-basic](https://github.com/Splat1035/homeassistant-homerunpet-basic) 提供协议研究参考。霍曼及相关商标归各自权利人所有。
