# 宝塔与 Caddy 分站部署教程

## 简版：先让一个用户域名自动绑定并签发 SSL

按主站 `api.zzshu.me`、宝塔和 NewAPI 共用一个公网 IP 的部署操作。

**当前宝塔主机使用 HTTP-01 验证分站证书。** 先让公网 80 上分站域名的 `/.well-known/acme-challenge/` 请求到达 Caddy 的 `127.0.0.1:10080`，再启用公网 443 到 `10443` 的分站转发。首次签发和续期都需要这条 HTTP 路径。如果分站发布了 AAAA 记录，IPv6 入口也要能处理对应的请求。

| 顺序 | 在哪里操作 | 做什么 |
| --- | --- | --- |
| 1 | 平台的 DNS 面板 | 在 `zzshu.me` 添加 **A 记录**，名称填 `edge`，值填**宝塔入口服务器公网 IPv4**。Cloudflare 选「仅 DNS」。这一步先建这一条即可。 |
| 2 | 宝塔 → Docker → NewAPI 的 Compose 项目 | 保留主站配置，确认 `SUBSITE_CNAME_TARGET=edge.zzshu.me` 和 `SUBSITE_TLS_ASK_PORT=8445`。按下文第 2、3 节添加 Caddy 服务及 Caddyfile，持久化证书目录并重建 NewAPI 和 Caddy 两个服务。 |
| 3 | 宝塔 → Nginx | 按第 4 节一次配好分流。公网 **443** 把主站及其他现有网站交给宝塔，把分站域名交给 Caddy（本机 `10443`）。公网 **80** 把分站的 `/.well-known/acme-challenge/` 请求交给 Caddy（本机 `10080`）。云安全组和宝塔防火墙放行公网 TCP 80、443。备份配置、列齐现有 HTTPS 域名，`nginx -t` 通过后重载。 |
| 4 | 站长 → 我的分站 → 域名 | 输入自己的子域名，点「获取解析记录」，到自己的 DNS 面板添加页面给出的解析记录。系统会自动复查，Caddy 为用户域名签发和续期证书。在向导点「验证 DNS」可以提前发起检查。 |

例如第一次用 `trial01.zzshu.me` 验收。CNAME 名称填 `trial01`，指向 `edge.zzshu.me`。TXT 名称填 `_newapi-subsite.trial01`，值从页面原样复制。开站申请获批后，首个自定义域名的归属、DNS 指向、HTTPS 和域名转发全部验证通过，分站即自动开通。平台可定价分组同时自动授权和上架，初始售价等于各自的平台倍率。从外网打开 **https://trial01.zzshu.me**，看到有效证书和正确的分站名称即完成。

## 从这里开始

这份教程按你目前提供的信息编写。主站是 `api.zzshu.me`，NewAPI 容器叫 `new-api-tob`，计划用 `edge.zzshu.me` 接入分站。下面的域名可照用，公网 IP、Docker 服务名、端口和宝塔已有网站以服务器查到的值为准。

| 谁来做 | 在哪里操作 | 什么时候算完成 |
| --- | --- | --- |
| 平台管理员（你），一次 | DNS 面板、宝塔终端、Docker Compose、Nginx。按第 1～4 步 | 原主站仍能打开，Caddy 已启动且能联系 NewAPI 的证书授权接口 |
| 第一个站长 | 主站里的「我的分站」。按第 5 步 | 外网打开测试域名，看到正确的分站，后台显示站点已开通 |
| 后续站长 | 自己的 DNS 面板和「我的分站 → 域名」。按第 5 步的 1～3 项 | 新域名自动启用，以后每个用户域名都共用这套入口 |

**第一次部署顺着读第 1～5 步。** 第一次先用 **CNAME + TXT** 绑定一个全新的子域名，例如 `trial01.zzshu.me`。这个方式只需要平台创建一条 `edge` 记录。文中标为「可选」的专属 CNAME 和泛解析，可以等第一个分站打开后再配置。刚删除的 `test.zzshu.me` 有 30 天重新绑定保护期。

**如果你的线上分站已经能通过自定义域名访问，本次只是增加一个域名，直接跳到第 5 步。** 如果你目前只添加了环境变量，还没有配置 Caddy 或宝塔入口，请从第 1 步开始。

适用于宝塔 Nginx 与 Docker 中的 NewAPI 共用一个公网 IPv4 的部署。平台配置一次入口后，站长可在「我的分站 → 域名」登记并自行验证域名。已开通分站的域名在归属、DNS 指向、HTTPS 和转发检查通过后自动启用。

三个域名各有一个用途。`api.zzshu.me` 用来登录主站和管理分站。`edge.zzshu.me` 给用户填写在 DNS 的「记录值」里。最后在浏览器中验收的是用户自己的域名，例如 `https://trial01.zzshu.me`。

```mermaid
flowchart LR
    A["公网 TCP 443"] --> B["宝塔 Nginx 按 TLS 域名分流"]
    B -->|"现有站点"| C["宝塔站点 HTTPS 18443"]
    B -->|"用户自定义域名"| D["Caddy HTTPS 10443"]
    E["公网 TCP 80 的 ACME 验证请求"] --> F["Caddy HTTP 10080"]
    D -->|"签证书前核验"| G["NewAPI 证书授权 8445"]
    D -->|"保留原始域名"| H["NewAPI 应用 3000"]
```

## 1. 核对现有端口和站点

登录宝塔，打开左侧「终端」，或用 SSH 登录 Debian。先执行下面这组只读命令，记下项目目录、配置文件路径、服务名、网络、端口和网关。

```bash
docker inspect -f '{{ index .Config.Labels "com.docker.compose.project.working_dir" }}' new-api-tob
docker inspect -f '{{ index .Config.Labels "com.docker.compose.project.config_files" }}' new-api-tob
docker inspect -f '{{ index .Config.Labels "com.docker.compose.service" }}' new-api-tob
docker inspect -f '{{.HostConfig.NetworkMode}}' new-api-tob
docker port new-api-tob
docker inspect -f '{{range .NetworkSettings.Networks}}{{println .Gateway}}{{end}}' new-api-tob
/www/server/nginx/sbin/nginx -V 2>&1
ss -lntp '( sport = :80 or sport = :443 or sport = :10080 or sport = :10443 or sport = :18443 )'
```

例如输出项目目录 `/opt/new-api`、文件 `/opt/new-api/compose.yml`、服务名 `new-api`，就在宝塔「文件」打开该目录中的 `compose.yml`，终端执行 `cd /opt/new-api`。后面命令中的 `new-api` 是查到的**服务名**；只有查询当前容器时用 `new-api-tob`。若 Compose 标签为空，先去「Docker → 容器 → new-api-tob」核对它由哪个编排或启动命令创建，找到原始配置和持久化目录再继续。若列出多份配置文件，后面的 `docker compose` 命令需按原顺序用 `-f` 指定这些文件。

在云服务器控制台查这台入口服务器的**公网 IPv4**。确认云安全组与宝塔防火墙都允许公网 TCP 80、443。其余三个高端口按本文只绑定本机。若查到 `10443`、`10080` 或 `18443` 已被占用，先记下占用服务，再选择空闲端口并同步替换后文对应的配置。

- 下面的 Compose 配置适用于 NewAPI 使用 Docker 网桥网络的情况。若输出为 `host`，按第 3 步末尾的主机网络配置调整。若容器没有公开 HTTP 端口，按实际 Compose 或启动日志核对应用在容器内的 HTTP 端口。
- 核对宝塔 Nginx 支持 `--with-stream` 或已加载动态 stream 模块，并具备 `--with-stream_ssl_preread_module` 和 `--with-http_realip_module`。未占用时可以使用本文的三个高端口。
- 在宝塔「网站」盘点同一公网 IP 上所有 HTTPS 站点和域名别名，备份全局 Nginx 配置、涉及的站点配置和 Compose 文件。保留主站及其他站点已有的证书、证书申请配置和反代规则。
- 如果同一服务器通过公网 IPv6 提供站点服务，把对应 IPv6 的 `443` 监听也纳入迁移。只有 IPv6 已接入分站入口时，才给平台入口发布 AAAA。 [Nginx SNI 分流模块](https://nginx.org/en/docs/stream/ngx_stream_ssl_preread_module.html)

## 2. 配置 DNS 和 Docker Compose

公开 DNS 会显示入口域名最终解析到的 IP。需要隐藏源站 IP 时，让入口域名和专属入口通配记录指向独立的公网边缘，由边缘转发分站流量。以下同机示例适用于可以公开入口服务器地址的部署。

在 `zzshu.me` 的 DNS 面板确认以下记录。如果使用 Cloudflare，选择「仅 DNS」（灰云）。

| 类型 | 名称 | 值 |
| --- | --- | --- |
| A | `edge` | 第 1 步查到的入口服务器公网 IPv4 |
| A（可选，启用专属 CNAME 时添加） | `*.edge` | 与 `edge` 相同的公网 IPv4 |

实际操作示例：打开「Cloudflare → zzshu.me → DNS → 记录 → 添加记录」，类型选 A，名称填 `edge`，IPv4 填服务器公网地址，代理状态选「仅 DNS」，保存。阿里云或腾讯云在域名解析页面填写相同的名称和值。终端运行 `getent ahostsv4 edge.zzshu.me`，看到刚填写的公网 IP 后继续。

在现有 NewAPI 服务的 `environment` 列表里保留主站配置，并加上证书授权端口。若已有其他主站域名或可信登录来源，合并到对应值里。

```yaml
- SESSION_COOKIE_SECURE=true
- SESSION_COOKIE_TRUSTED_URL=https://api.zzshu.me
- SUBSITE_MAIN_HOSTS=api.zzshu.me
- SUBSITE_CNAME_TARGET=edge.zzshu.me
- SUBSITE_TLS_ASK_PORT=8445
```

如果这座分站要给用户充值、使用钱包或调用模型，在同一处设 `SUBSITE_COMMERCE_ENABLED=true`。如果某个配置项已经有一行，修改已有那一行。Compose 原文件若使用 `变量名: 值` 的映射格式，就将这些值写成例如 `SESSION_COOKIE_SECURE: "true"`，整段保持同一种写法。

`SUBSITE_MAIN_HOSTS` 填实际提供主站功能的域名。用户的自定义分站域名由 NewAPI 根据登记记录识别。证书授权接口只监听 NewAPI 所在网络中的 `127.0.0.1:8445`。

更新后如需让子域名免 TXT 验证，先确认 `edge` 与 `*.edge` 的直接 A/AAAA 记录一致，再加上 `SUBSITE_CNAME_CLAIM_ENABLED=true` 并重建容器。通配记录请使用直接 A/AAAA。站长页面会为每个域名给出不同的 CNAME 目标。主站和受信任的代理设置沿用前述配置。

保留 NewAPI 的现有端口映射，并在它的 `ports` 列表追加以下两行。宿主机的宝塔通过回环地址接入 Caddy。

```yaml
- "127.0.0.1:10080:10080"
- "127.0.0.1:10443:10443"
```

### 已在宝塔单独新建 `subsite-caddy` 编排

在「宝塔 → Docker → 编排 → subsite-caddy」的编排内容框粘贴以下**完整文件**。第一行 `services:` 顶格。这里按实际容器名 `new-api-tob` 共享网络，Caddy 可以通过回环地址访问 NewAPI 的证书授权接口。

```yaml
services:
  subsite-caddy:
    image: caddy:2.11.2-alpine
    restart: unless-stopped
    network_mode: "container:new-api-tob"
    volumes:
      - ./Caddyfile.subsite:/etc/caddy/Caddyfile:ro
      - ./caddy-data:/data
      - ./caddy-config:/config
```

在 `/www/server/panel/data/compose/subsite-caddy/` 创建普通文件 `Caddyfile.subsite` 并粘贴第 3 节的配置，再点部署。网桥模式下，前面的两条回环端口映射填在 **NewAPI 原编排** 中。若修改了 NewAPI 的端口或环境变量，先在原编排重建 NewAPI，等 `new-api-tob` 运行后再部署 Caddy。以后重建 NewAPI 后也要重新创建 Caddy，以接入新容器的网络。

### Caddy 与 NewAPI 放在同一份编排时

在 NewAPI 原文件已有的 `services:` 下面追加以下**服务片段**，与 NewAPI 服务名对齐。将 `service:new-api` 换成第 1 步查到的服务名。两个容器共用网络，端口映射写在 NewAPI 服务下。持久化的 `/data` 保存证书和私钥，`/config` 保存 Caddy 配置状态。 [Docker Compose 网络模式](https://docs.docker.com/reference/compose-file/services/#network_mode) · [NewAPI 授权监听](main.go#L259)

```yaml
  subsite-caddy:
    image: caddy:2.11.2-alpine
    restart: unless-stopped
    network_mode: "service:new-api"
    volumes:
      - ./Caddyfile.subsite:/etc/caddy/Caddyfile:ro
      - ./caddy-data:/data
      - ./caddy-config:/config
```

## 3. 创建 Caddyfile

对于本次 `new-api-tob` 使用宿主机网络、HTTP 端口为 `58081` 的部署，直接将仓库里的 [Caddyfile.subsite](Caddyfile.subsite) 上传到独立编排目录即可，然后执行本节的校验和启动命令。下面的网桥示例使用 HTTP-01，其 `disable_tlsalpn_challenge` 专用于通过 80 签证的部署。

打开「宝塔 → 文件 → Caddy 所在的编排目录 → 新建文件」，文件名填 `Caddyfile.subsite`。把下面**整个配置块**粘进去。将 `3000` 替换成 NewAPI 的容器内 HTTP 端口（`docker port` 输出箭头左边的端口），将 `172.18.0.1/32` 换成实际承接宿主机连接的 Docker 网桥网关，保存。宝塔在公网 443 的转发里发送 PROXY protocol，Caddy 从这条受信连接还原客户端 IP。应用的 `TRUSTED_PROXIES` 如果已显式配置，将 `127.0.0.1` 合并进现有可信地址，保留主站实际使用的代理地址。

```caddyfile
{
	http_port 10080
	https_port 10443
	auto_https disable_redirects

	on_demand_tls {
		ask http://127.0.0.1:8445/internal/subsites/tls-ask
	}

	servers :10443 {
		protocols h1 h2
		strict_sni_host on
		listener_wrappers {
			proxy_protocol {
				allow 127.0.0.1/32 172.18.0.1/32
				fallback_policy reject
			}
			tls
		}
	}
}

http://:10080 {
	respond 404
}

https://:10443 {
	tls {
		on_demand
		issuer acme {
			disable_tlsalpn_challenge
		}
	}

	@internal path /internal /internal/*
	respond @internal 404
	reverse_proxy 127.0.0.1:3000 {
		header_up -Forwarded
		header_up -X-Forwarded-Host
		header_up -X-Real-IP
	}
}
```

Caddy 自动处理 HTTP-01 证书挑战。只有其余请求才进入 `10080` 的通用 404 响应。HTTPS 监听使用请求原始 Host 反代，NewAPI 用它匹配分站。 [Caddy 自动 HTTPS](https://caddyserver.com/docs/automatic-https#http-challenge) · [Caddy 代理协议](https://caddyserver.com/docs/caddyfile/options#proxy-protocol) · [项目 Caddy 模板](Caddyfile.subsite.example)

如果第 1 步查到 NewAPI 使用主机网络，把 Caddy 的 `network_mode` 设为 `host`，跳过第 2 步的两条新增端口映射。在两个 Caddy 站点块内各加一行 `bind 127.0.0.1`，把全局监听选项改为 `servers 127.0.0.1:10443`，同时把 `proxy_protocol` 的 `allow` 设置为 `127.0.0.1/32`。

独立编排在宝塔终端执行以下命令，当前目录就是报错中 `docker-compose.yaml` 所在的目录。确认 `new-api-tob` 已经运行。

```bash
cd /www/server/panel/data/compose/subsite-caddy
docker compose config --quiet &&
docker compose run --rm --no-deps --entrypoint caddy subsite-caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile &&
docker compose up -d --force-recreate subsite-caddy
```

使用同一份编排时，在 NewAPI 的 Compose 目录执行下面这组命令。命令里的 `new-api` 替换成第 1 步查到的服务名。之后若升级时重建 NewAPI，同步重建共享其网络的 Caddy。

```bash
docker compose config --quiet
docker compose run --rm --no-deps --entrypoint caddy subsite-caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
docker compose up -d --no-deps --force-recreate new-api subsite-caddy
docker compose ps
docker compose logs --tail=60 new-api subsite-caddy
```

**本步验收**：`docker compose ps` 中 NewAPI 和 Caddy 均为运行中，已有主站仍可访问。单纯点击「重启容器」不会加载新写入 Compose 的环境变量，需要执行上面的重建命令。在 Compose 目录再执行下面一行，Caddy 收到 **403 Forbidden** 正是预期结果：它已连上授权接口，而平台入口域名本身不能申领分站证书。若是 `Connection refused`，先排查两个容器的共享网络和 NewAPI 的 `8445` 监听。

```bash
docker compose exec -T subsite-caddy wget -S -O /dev/null 'http://127.0.0.1:8445/internal/subsites/tls-ask?domain=edge.zzshu.me'
```

## 4. 在宝塔配置 443 分流

### 本机已准备好 18443 的十个网站

当 `test1.zzshu.me` 直连 Caddy 的 HTTPS 校验返回 `204`，并且原站点的 `443` 和内部 `18443` 都已验证时，将 [subsite-443.py](subsite-443.py) 和新版 [subsite-stream.zzshu.conf](subsite-stream.zzshu.conf) 上传到宝塔的 `/root/`。先前上传到宝塔 `tcp/` 目录的旧规则继续使用 `.pending` 后缀。

在宝塔终端运行：

```bash
python3 /root/subsite-443.py prepare && python3 /root/subsite-443.py enable
```

`prepare` 会重载 Nginx，在回环端口 `19443` 预演主站、已有网站及分站的分流。`enable` 在预演通过后保存服务器当前配置、调整现有站点和公网监听，并通过 `443` 重新核对响应。正式切换未通过脚本内的配置或站点检查时，脚本按操作记录执行恢复。

在其他网络打开 `https://test1.zzshu.me/.well-known/newapi-subsite`，应得到 HTTP `204`。回到「我的分站 → 域名」点击「验证 HTTPS」。需要恢复到本次操作之前的配置时，在宝塔运行：

```bash
python3 /root/subsite-443.py rollback
```

### 手动配置

以下 HTTPS 站点和全局分流配置一起变更，通过检测后统一重载。可在 SSH 终端或文件管理器编辑已备份的配置文件，避免宝塔逐项保存时提前重载。务必在分流表列齐原有站点的所有域名。

**这一段会影响同一 IP 上所有 HTTPS 网站。** 在宝塔「终端」运行以下命令，把配置备份到 `/root` 并列出当前有效监听和域名。记下备份文件名。在改动前，用浏览器打开主站和同 IP 上的其他站点，留作切换后对照。如果你的实际配置还包含这两个目录以外的文件，修改前也备份对应文件。

```bash
tar -C / -czf "/root/subsite-nginx-before-$(date +%Y%m%d-%H%M%S).tgz" www/server/nginx/conf www/server/panel/vhost/nginx
/www/server/nginx/sbin/nginx -T 2>&1 | grep -E 'configuration file|^[[:space:]]*(listen|server_name)[[:space:]]'
```

1. 现有站点的最终内网监听为 `listen 127.0.0.1:18443 ssl;`。正式切换时，将这些站点原来的公网 `listen 443 ssl;` 一起交给 stream。宝塔继续使用原始 TCP 对端地址判断是否属于 Cloudflare 可信网段，沿用主配置的 `real_ip_header CF-Connecting-IP`。若站点仍用 `$server_port != 443` 判断是否跳转 HTTPS，改为检查 `$scheme = http` 并保留已有例外。如果某反代业务使用 `$server_port` 生成外部链接或 `X-Forwarded-Port`，也要按用户实际访问的协议核对。

2. 使用[此服务器的分流配置](subsite-stream.zzshu.conf)。宝塔 Nginx 1.26 在 stream 中按 TLS 域名选择处理方式。主站、已有网站及无域名的连接通过 `pass` 直接交给宝塔 HTTPS。用户的新域名转发到 Caddy 的 `127.0.0.1:10443`，该分支使用 PROXY protocol。今后宝塔新增独立 HTTPS 网站时，也要把网站域名和别名加入第一个 `server_name`。该配置针对本机的公网 IPv4 HTTPS 监听，有公网 IPv6 HTTPS 的部署还需迁移对应的 IPv6 监听。 [Nginx stream pass 模块](https://nginx.org/en/docs/stream/ngx_stream_pass_module.html) · [Nginx 真实 IP 模块](https://nginx.org/en/docs/http/ngx_http_realip_module.html)

3. 根据上面 `nginx -T` 的输出找到**接收陌生域名**的公网 TCP 80 默认站点，打开对应文件，在该站点的 `server { }` 中增加以下路径。如果原来的默认站点也承载主站和主站的证书验证，单独建立一个处理陌生域名的 80 默认 `server`，将原站的 `default_server` 身份移给它，并保留原站的 `server_name` 与证书验证路径。每个监听地址只能有一个默认站点。如果已有泛域名站点会匹配测试子域名，也需要核对该子域名的验证请求能到达下面这条路径。该入口不能有先于 `location` 执行的全站 HTTPS 跳转。

   ```nginx
   location ^~ /.well-known/acme-challenge/ {
       proxy_pass http://127.0.0.1:10080;
       proxy_set_header Host $host;
   }
   ```

   如果需要单独建立默认站点，宝塔常用目录是 `/www/server/panel/vhost/nginx/`。确认该目录由 Nginx 的 `http` 块加载后，可新建 `subsite-http-default.conf`，粘贴下面的完整配置。它与上面的单个 `location` 是同一步的两种写法，只用与你当前配置对应的一种。已有 IPv6 服务时，在这个新 `server` 里同步加入 `listen [::]:80 default_server;` 并核对旧默认监听。

   ```nginx
   server {
       listen 80 default_server;
       server_name _;
       location ^~ /.well-known/acme-challenge/ {
           proxy_pass http://127.0.0.1:10080;
           proxy_set_header Host $host;
       }
       location / {
           return 404;
       }
   }
   ```

4. 检查并应用新配置，随后从外网打开主站及同 IP 上的其他站点。

   ```bash
   /www/server/nginx/sbin/nginx -t
   /www/server/nginx/sbin/nginx -s reload
   curl -sS -o /dev/null -w '%{http_code}\n' https://api.zzshu.me/
   ```

   **本步验收**：`nginx -t` 显示 `syntax is ok` 和 `test is successful` 后才重载。用浏览器逐个打开原有网站，确认域名、证书、登录页和修改前一致。如果其中某个域名突然显示证书错误，先检查该域名是否列在原站点分支的 `server_name` 中。若需恢复原入口，把本次修改的配置文件从第 4 步的备份恢复，移走本次新建且会被 Nginx 自动加载的配置文件，再执行 `nginx -t` 和 `nginx -s reload`（使用上面的完整路径）。如果重载报告监听冲突，先恢复到通过校验的原配置，之后在维护窗口处理端口切换。

## 5. 用一个分站验收

如果已经能在「我的分站」看到站点名和「待确认」，从第 1 项开始。如果还没有站点，先在主站登录站长账号、进入「我的分站」提交申请。平台若开启人工审核，用管理员账号在「分站管理」通过该申请。

1. **站长登记。** 登录主站 `https://api.zzshu.me`，打开「我的分站 → 域名」。在「自定义域名」填 `trial01.zzshu.me`，选择管理这个域名的 DNS 服务商，点「获取解析记录」。如果是其他站长，他们在这里填写自己拥有的域名。
2. **站长添加两条 DNS 记录。** 到管理 `zzshu.me` 的 DNS 面板填写下表。示例中的「名称」按会自动补全 `zzshu.me` 后缀的面板填写。两条都保存后即可关闭页面，也可回到向导点「验证 DNS」查看进度。

   | 类型 | 名称或主机记录 | 值 |
   | --- | --- | --- |
   | CNAME | `trial01` | `edge.zzshu.me`。Cloudflare 选「仅 DNS」 |
   | TXT | `_newapi-subsite.trial01` | 从本次向导复制完整的 `newapi-…` 值 |

   若你之前已开启专属 CNAME，而且向导显示 `newapi-….edge.zzshu.me`，按向导填写这一条专属 CNAME，依赖第 2 节的泛解析。根域名无法添加可公开查询的 CNAME 时，改绑 `www` 或其他子域名。

3. **等待 HTTPS 和域名转发验证。** 后台检测到 DNS 就绪后会连接分站，并触发 Caddy 按需签发证书。四项验证全部通过时，域名和分站自动生效。DNS 传播或签发时间超过半小时，后台仍会定期复查。
4. **检查最终结果。** 在手机移动网络或服务器以外的浏览器打开 `https://trial01.zzshu.me`。证书应当有效，页面显示这座分站的名称。在自己的终端也可以执行下面三行。如果没有 `dig`，前两行可在 DNS 服务商的公共查询工具中查看。第三行返回 `204`，表示 NewAPI 已收到该域名的验证请求。最后以浏览器能打开分站为准。

   ```bash
   dig +short TXT _newapi-subsite.trial01.zzshu.me
   dig +short CNAME trial01.zzshu.me
   curl -sS -o /dev/null -w '%{http_code}\n' https://trial01.zzshu.me/.well-known/newapi-subsite
   ```

| 页面状态或现象 | 优先核对 |
| --- | --- |
| 域名归属待确认 | TXT 记录名和值，或专属 CNAME 目标是否与页面一致 |
| DNS 指向待确认 | 公共 DNS 是否保留 CNAME，并且记录值与向导一致 |
| HTTPS 待确认 | 公网 TCP 80 的 ACME 路径、443 分流、Caddy 日志及 8445 授权接口 |
| HTTPS 通过，域名转发失败 | Caddy 是否保留原 Host、是否反代到 NewAPI，以及服务端能否访问入口公网 443 |
| 根域添加 CNAME 时，DNS 服务商提示冲突 | 点击向导建议的子域名，登记后按该子域名的记录配置 |
| 自定义域名已生效，分站仍显示待确认 | 部署支持首次自动开通的版本后，后台会在域名复查通过时补开。暂停或关闭的分站由管理员处理 |
| 主站打开失败或显示分站证书 | 检查宝塔分支的 `server_name` 是否包含该域名，以及 `18443` 是否作为普通 TLS 监听并载入原证书 |
| 应用日志里显示代理 IP | 核对连接 Caddy 的实际网桥地址、两端 PROXY protocol 设置和 NewAPI 的可信代理配置 |
