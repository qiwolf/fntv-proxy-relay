# FNTV Proxy Relay

[当前版本 v0.9.8-relay.9](https://github.com/qiwolf/fntv-proxy-relay/releases/tag/v0.9.8-relay.9) · [发布说明](docs/RELEASE-RELAY-9.md) · [升级与回退](docs/MIGRATION.md)

为飞牛影视、Emby 和 Jellyfin 分发 STRM 视频。客户端连接代理，媒体库、登录和转码仍由原服务器负责。

**本版通过 YAML 和环境变量配置，已移除图形化管理程序、管理 API 和配置向导。** 飞牛、Emby、Jellyfin 自己的网页和登录入口继续使用。以前通过网页保存过参数的用户，请先看[旧版迁移与回退](docs/MIGRATION.md)，保留旧数据卷。

## 1. 选择播放方式

| 需要的行为 | 程序与参数 | 示例 |
| --- | --- | --- |
| 客户端直接访问源站 | 默认程序，`stream_mode: redirect` | [完整参数](config.yaml.example) |
| 客户端从飞牛代理取视频 | 默认程序，`role: proxy`、`stream_mode: relay`、`delivery_mode: proxy` | [同源中继](docs/RELAY_DEPLOYMENT.md) |
| 登录和视频分别使用同机两个端口 | 默认程序，`role: all`、`stream_mode: relay`、`delivery_mode: direct` | [单机直出](deploy/direct/all.config.yaml.example) |
| 登录走 NAS，视频走独立媒体节点 | 默认程序，主代理用 `role: proxy` 和 `delivery_mode: direct`，媒体端用 `role: media`，两边均用 `stream_mode: relay` | [分机直出](docs/DIRECT_MEDIA.md) |
| 飞牛、Emby、Jellyfin 共用媒体端口，各用自己的密钥 | 统一程序，两端分别配置 `services` | [统一部署](docs/UNIFIED.md) |

默认程序的 `stream_mode` 只控制飞牛。Emby 和 Jellyfin 分别设置 `enabled`、`target`、`listen`、`delivery_mode`，见 [Emby 示例](docs/EMBY_DIRECT.md) 和 [Jellyfin 示例](docs/JELLYFIN_DIRECT.md)。飞牛原生播放接口在 redirect 模式下保留原响应，部分请求不会返回 302。

## 2. 准备镜像

正式镜像由 GitHub Actions 构建，支持 Linux AMD64 和 ARM64。以下命令和仓库里的 Compose 示例固定使用同一个版本。分机部署时在主代理和媒体节点分别执行。

```sh
docker pull ghcr.io/qiwolf/fntv-proxy-relay:0.9.8-relay.9
```

离线部署时，在与目标主机同架构的联网机器上拉取镜像后执行 `docker save ghcr.io/qiwolf/fntv-proxy-relay:0.9.8-relay.9 | gzip > relay.tar.gz`，将文件复制到目标主机后执行 `docker load -i relay.tar.gz`。

如需自行编译，在仓库根目录运行 `docker build -t fntv-proxy-relay:local .`，并将对应 Compose 的 `image` 改为该本地标签。

## 3. 启动飞牛同源中继

适用于 Linux Docker，示例使用 host 网络。直出和统一部署请使用上表对应目录中的 Compose，避免重复占用端口。

```sh
cd deploy/fnos
cp -n config.yaml.example config.yaml
```

打开 `config.yaml`，按实际部署修改以下四项。下面的地址仅作示例。

```yaml
target: "http://127.0.0.1:8005"
public_base_url: "https://fn.example.com"
allowed_upstreams: ["192.168.1.20:5244"]
allowed_strm_roots: ["/vol00/strm"]
```

- `target` 填飞牛影视原地址。反代将客户端请求转给代理的 `28005` 端口，避免回指代理本身。
- `public_base_url` 填客户端实际访问的协议、域名和非默认端口。前置反代要同时转发 `/v/` 和 `/fntv-relay/`。
- `allowed_upstreams` 填 STRM 中的媒体服务器及实际跳转目标，非标准端口必须写明。
- `allowed_strm_roots` 填容器内可读的目录。同步修改 `compose.yaml` 的只读挂载，右侧路径与媒体服务器返回的绝对路径一致。见[挂载示例](docs/STRM_MOUNTS.md)。

```sh
docker compose config -q
docker compose up -d --force-recreate
docker compose logs --tail 60
curl -fsS http://127.0.0.1:28005/v/ -o /dev/null
```

最后一条只检查网页入口。用普通用户登录，选择一部 STRM 影片起播并拖动。确认视频请求返回 206 和匹配的 Content-Range，并核对取流地址是否符合所选模式。

## 4. 调整参数

| 入口 | 配置文件 | 如何修改 |
| --- | --- | --- |
| `/app/fntv-proxy`，默认 | `CONFIG=/app/config.yaml` | [YAML 字段及 FNTV 环境变量](docs/CONFIGURATION.md) |
| `/app/fntv-unified`，显式指定 entrypoint | `CONFIG=/app/configs/unified.yaml` | [按服务填写 YAML](docs/UNIFIED.md#配置字段) |

例如将默认代理的监听端口改为 28015，在现有服务的 `environment` 内设置以下参数。桥接网络还需调整端口映射。

```yaml
environment:
  CONFIG: /app/config.yaml
  FNTV_LISTEN: ":28015"
  FNTV_LOG_LEVEL: "info"
```

修改后在对应部署目录执行 `docker compose up -d --force-recreate`。不要把真实密钥、带凭据的 STRM、证书私钥或运行配置提交到 Git。

### 飞牛 0.9.9 播放提示 Broken File

本版兼容 VidHub 自动添加的 `/emby` 前缀，以及仅在片源中提供路径的飞牛剧集。飞牛原生播放器和 VidHub 使用不同接口。原生接口可能只返回文件信息，VidHub 通过飞牛的 Emby 兼容接口播放时可能收到空的 HTTP 400。两种情况共用下方开关。使用独立媒体出口的部署可按[兼容开关说明](docs/CONFIGURATION.md#飞牛-099-兼容开关)选择启用。该参数默认关闭。根页跳转和相对地址分别见[根页转发](docs/FNTV_ROOT_PAGE.md)与[相对媒体地址](docs/STREAM_API_RELATIVE_URLS.md)。

## 开发验证

在仓库根目录运行 `go test -race ./...`、`go vet ./...` 和 `python3 tests/parameter_modes.py`。最后一项启动本地模拟源站和真实程序，检查五种配置的取流地址和 GET、HEAD 分段响应。

项目派生自 [jimboo7339/fntv-proxy](https://github.com/jimboo7339/fntv-proxy)。来源和许可说明见 [NOTICE.md](NOTICE.md)。
