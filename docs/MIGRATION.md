# 从网页管理迁移到 YAML 配置

适用版本 [v0.9.8-relay.8](RELEASE-RELAY-8.md) · [返回部署首页](../README.md)

已直接运行 `/app/fntv-proxy` 或 `/app/fntv-unified` 的实例可继续使用原 YAML。以下步骤适用于由旧版 `/app/fntv-manager` 启动的容器。新镜像不再提供管理程序，也不会自动读取旧管理卷。

## 1. 找到正在使用的配置

请在旧部署目录执行以下检查，先备份旧 Compose 文件。新版源码不再包含旧的管理示例。

在旧容器运行期间，先确认代理子进程实际使用的 `CONFIG`。下例按旧版 Compose 的服务名和数据目录编写。自定义部署请替换文件名、服务名和 `-data-dir` 对应的目录。

```sh
old=$(docker compose -f compose.manager.yaml.example ps -q relay-manager)
docker exec "$old" sh -c '
  for f in /proc/[0-9]*/environ; do
    tr "\000" "\n" < "$f" | grep "^CONFIG=.*/runtime/generation-.*/config.yaml$" || :
  done'
```

通常会看到 `CONFIG=/data/management/runtime/generation-<编号>/config.yaml`。有多个目录时以运行进程的路径为准。若没有输出，先确认旧代理已成功应用并正在运行。`config/current.json` 保存管理配置，`runtime/active/current.json` 保存运行快照，两者都不能直接用作 YAML。

## 2. 复制运行文件并改写路径

在宿主机选择仓库和镜像构建目录以外的私有目录。将下方 `generation-实际编号` 替换为上一步查到的目录名。分机部署时，在主代理和媒体端分别执行。

```sh
umask 077
dest="$HOME/relay-deploy"
mkdir -p "$dest/runtime"
docker cp "$old:/data/management/runtime/generation-实际编号/." "$dest/runtime/"
```

编辑复制出的 `runtime/config.yaml`，把指向旧 `generation-<编号>/` 的文件路径改为 `/run/relay/`。若有 `log_dir`，另改为可写目录，如 `/app/logs`。

| 原模式 | 容器入口 | 需要核对的字段 |
| --- | --- | --- |
| 302、飞牛同源中继 | `/app/fntv-proxy` | [默认参数](CONFIGURATION.md)中的监听、目标、来源和 STRM 目录 |
| 单容器直出 | `/app/fntv-proxy` | `media.token_key_file`、`media.tls_cert_file`、`media.tls_key_file` |
| 旧管理容器的分机直出 | `/app/fntv-unified` | [统一配置](UNIFIED.md)中的 `services.<服务名>.token_key_file`、顶层 `tls_cert_file` 和 `tls_key_file` |

保留原有 `fntv.key`、`emby.key` 或 `jellyfin.key`，同一服务的两端使用同一密钥。由媒体端终止 HTTPS 时，保留同目录的 `certificate.pem` 和 `private-key.pem`。由反向代理终止 HTTPS 时，沿用反代的证书配置。不要将密钥、私钥或管理卷提交到仓库。

## 3. 切换容器

在目标主机执行 `docker pull ghcr.io/qiwolf/fntv-proxy-relay:0.9.8-relay.8`。在 `$dest/compose.yaml` 中使用下面的服务定义。按上表选择入口，沿用原有业务端口、网络和只读 STRM 挂载，移除旧管理命令、管理卷挂载及管理端口映射。此例只列出飞牛主入口，直出模式还需发布实际视频端口。

```yaml
services:
  relay:
    image: ghcr.io/qiwolf/fntv-proxy-relay:0.9.8-relay.8
    entrypoint: ["/app/fntv-proxy"]
    environment:
      CONFIG: /run/relay/config.yaml
    volumes:
      - ./runtime:/run/relay:ro
    ports:
      - "28005:28005"
    restart: unless-stopped
```

先执行 `docker compose -f "$dest/compose.yaml" config -q` 检查 Compose 语法。切换时停止旧容器，完整备份原管理卷，保留旧镜像及 Compose 文件。使用独立项目名启动，避免替换旧容器。

```sh
docker stop "$old"
# 在此完成旧管理卷备份，再启动新实例
docker compose -p relay-yaml -f "$dest/compose.yaml" up -d
docker compose -p relay-yaml -f "$dest/compose.yaml" logs --tail 50
```

## 4. 验证与回退

检查日志中的服务角色、监听端口和配置加载结果。用客户端从原入口登录，播放已知可用的 STRM 影片并拖动进度条。直出模式还要确认媒体域名证书有效、分段请求返回 HTTP 206，且画面能继续播放。

若切换失败，执行 `docker compose -p relay-yaml -f "$dest/compose.yaml" stop`，再执行 `docker start "$old"`。分机部署同步恢复两端。确认播放恢复前保留旧容器和管理卷。
