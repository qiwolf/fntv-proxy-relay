# 默认程序配置参数详解

适用版本 [v0.9.8-relay.9](RELEASE-RELAY-9.md) · [返回部署首页](../README.md)

适用于默认入口 `/app/fntv-proxy` 和 [完整示例](../config.yaml.example)、[飞牛同源中继示例](../deploy/fnos/config.yaml.example)。`/app/fntv-unified` 使用另一套 `services` 格式，不能直接套用本页 YAML；参见 [统一配置字段](UNIFIED.md#配置字段)。

## 先区分三个地址

- `listen`：本代理接收客户端或前置反代请求的地址。
- `target`：代理连接的原飞牛影视 / Emby / Jellyfin 本体地址。
- `media.public_base_url`：直出模式下客户端自动获取的独立媒体入口，不用于登录。

Docker host 网络中的 `127.0.0.1` 指宿主机；桥接网络中的它指代理容器自身。Emby/Jellyfin 的程序默认目标都为 `http://127.0.0.1:8096`，只是默认值，不表示同一服务可自动识别成两种协议。同机安装时须分别填实际映射端口。

## 顶层字段

| 字段 | 默认值 / 单位 | 含义及作用范围 |
| --- | --- | --- |
| `listen` | `:28005` | 飞牛代理监听；省略 IP 表示所有接口，可指定本机 IP 限制监听 |
| `target` | `http://127.0.0.1:8005` | 原飞牛影视地址；不要填代理自己的端口 |
| `root_forward_to_video` | `false` | 仅飞牛代理：根GET/HEAD内部取 `/v` 并返回200，页面在脚本启动前同步路径；不改变其他请求，修改后需重启。详见 [根页适配](FNTV_ROOT_PAGE.md) |
| `log_level` | `info` | trace/debug/info/warn/error；详细日志可能含敏感源 URL，限制访问 |
| `log_dir` | `./logs` | 进程看到的日志目录；容器持久化需另加目录挂载 |
| `cache_ttl` | `60` 分钟 | 直链缓存时间；不是票据寿命，也不是视频缓存大小 |
| `role` | `proxy` | proxy 运行主代理；media 仅媒体服务；all 两者同时。media 角色不能启用 Emby/Jellyfin 代理 |
| `delivery_mode` | `proxy` | 仅控制飞牛。proxy 按 stream_mode 运行；direct 签发独立媒体地址，需要 stream_mode: relay 及 media 配置 |
| `stream_mode` | `redirect` | 仅控制飞牛。redirect 保留原有源站直连行为；relay 同源流式回源。原生 stream API 在 redirect 下保留原响应，不保证所有接口均产生 302 |
| `public_base_url` | 空 | 飞牛同源 `/fntv-relay/…` 返回地址的外部 HTTP(S) origin；空值用相对路径。不是媒体节点地址 |
| `allowed_upstreams` | 空列表 | relay/direct 可访问的真实视频源 host[:port]；每次跳转重新检查，非标准端口须写明；不是登录后端列表 |
| `allowed_strm_roots` | 空列表 | 代理允许读取的 STRM 根目录；填卷映射右侧，与服务器返回文件路径一致，符号链接越界拒绝。纯媒体角色无需挂载 STRM |

默认程序中 direct 使用的 `media`、回源白名单及 STRM 根目录由启用的适配器共用；需要每个服务独立密钥和允许列表时使用统一模式。relay/direct 缺少必要允许列表会启动失败，不能通过扩大到任意目标来排错。

## Emby 与 Jellyfin 字段

分别放在 `emby:`、`jellyfin:` 下；两者都默认关闭，互不替代。顶层 `stream_mode: relay` **不会**把 Emby/Jellyfin 改成同源中继。

| 字段 | 默认值 / 单位 | 具体含义 |
| --- | --- | --- |
| `enabled` | `false` | true 额外启动该协议代理；不会关闭原飞牛监听 |
| `listen` | Emby `:8095`；Jellyfin `:8098` | 客户端连接的该服务代理端口，不能与其他服务冲突 |
| `target` | `http://127.0.0.1:8096` | 各自原服务器的实际地址；必须按部署修改 |
| `delivery_mode` | `redirect` | redirect 将可处理的源地址重定向给客户端；direct 使用顶层 media 签发独立媒体票据。不支持 relay 值 |
| `cache_ttl` | 省略或 <=0 继承顶层；分钟 | 该适配器直链缓存时间；0 不是禁用缓存。direct 静态播放仍按当前请求向后端核验权限 |
| `proxy_error_strategy` | `origin` | 旧 redirect 处理失败时 origin 交回原服务器处理，reject 返回错误。不是自动切到专用媒体节点，也不能放宽 direct 授权或签发检查 |
| `strm_path_map` | 空列表 | 可选 `旧字符串 => 新字符串`；对 STRM 内 URL 按顺序取第一条匹配并替换首次出现，无匹配则原样。不修改 STRM 文件，不是 Docker 文件路径映射 |

direct 只适用于可处理的 STRM / 远程静态媒体。普通文件、转码等仍可能由原服务器传输；不能把成功播放等同于直出成功。完整部署见 [Emby](EMBY_DIRECT.md)、[Jellyfin](JELLYFIN_DIRECT.md)。

## 独立媒体配置与路径

`media` 字段的默认值、密钥、票据有效期（**秒**）、证书路径和角色约束见 [直出配置表](DIRECT_MEDIA.md)。证书由用户提供，只有热加载，不含自动签发、续期或同步。不要仅修改 `delivery_mode: direct` 就认为远端服务已经部署。

挂载规则和三端例子见 [STRM 挂载详解](STRM_MOUNTS.md)。改监听、后端、角色、密钥等部署参数后应重新启动对应容器，不应把证书热加载理解为所有配置均可在线切换。

## 配置文件和环境变量

默认程序读取 `CONFIG` 指向的文件。省略时，从工作目录、`/app/configs/`、`/etc/fntv-proxy/` 查找名为 `config` 的配置。镜像工作目录为 `/app`，内含 `/app/config.yaml`。建议显式指定路径，防止读错文件。

默认程序对下列字段按环境变量、文件、内置默认值的顺序取值。空环境变量不用于清除文件值。列表、路径映射、证书和密钥文件路径建议写在 YAML 中。命令行启动时用 `CONFIG=/实际路径/config.yaml ./fntv-proxy`，不需要网页初始化。

| 环境变量 | YAML 字段 | 示例值 |
| --- | --- | --- |
| `FNTV_LISTEN` | `listen` | `:28005` |
| `FNTV_TARGET` | `target` | `http://127.0.0.1:8005` |
| `FNTV_LOG_LEVEL` | `log_level` | `info` |
| `FNTV_CACHE_TTL` | `cache_ttl` | `60` 分钟 |
| `FNTV_ROLE` | `role` | `proxy` |
| `FNTV_STREAM_MODE` | `stream_mode` | `relay` |
| `FNTV_DELIVERY_MODE` | `delivery_mode` | `direct` |
| `FNTV_PUBLIC_BASE_URL` | `public_base_url` | `https://fn.example.com` |
| `FNTV_MEDIA_PUBLIC_BASE_URL` | `media.public_base_url` | `https://media.example.com:49963` |
| `FNTV_MEDIA_TOKEN_KEY_FILE` | `media.token_key_file` | `/run/secrets/media_key` |
| `FNTV_EMBY_ENABLED` | `emby.enabled` | `true` |
| `FNTV_JELLYFIN_ENABLED` | `jellyfin.enabled` | `true` |

`stream_api_relative_base_url` 默认为空，仅在确认飞牛相对媒体路径、目标服务和鉴权方式后设置。详见[相对地址说明](STREAM_API_RELATIVE_URLS.md)。

统一程序通过 `CONFIG` 选择 YAML，默认路径为 `/app/configs/unified.yaml`。它不读取上表的字段覆盖变量。两套程序共用下方独立兼容开关。

## 飞牛 0.9.9 兼容开关

`FNTV_STRM_099` 只接受环境变量，默认关闭。本版覆盖飞牛原生播放和 VidHub 连接飞牛时的 Emby 兼容播放。若飞牛日志出现 `invalid STRM URL or destination`，且原生接口只返回可播文件信息和空的云盘信息，或 Emby 兼容接口返回下述空 400，可在签发直出票据的代理服务中加入以下设置。保留原来的 `CONFIG` 及其他环境变量。

```yaml
environment:
  FNTV_STRM_099: "1"
```

适用于默认程序的 relay + direct 组合及统一主代理中的飞牛服务。代理从已认证的成功响应读取 STRM 路径，仅处理现有只读根目录内的常规小文件，且目标必须属于 `allowed_upstreams` 并使用 `/dav/` 路径。源地址只用于签发媒体票据。普通文件、已有直链、错误响应、纯媒体节点均不需要此开关。

仅在已确认飞牛允许所有相关用户直连时启用。开关对进程内所有匹配的飞牛服务有效，不会同步飞牛的用户级直连权限。若限制直连用户，请移除此变量并重建代理。此开关不解决解码器、媒体损坏、证书或客户端网络故障。

### VidHub 连接飞牛影视

保持客户端原有飞牛服务器地址。仅在签发票据的飞牛代理上设置 `FNTV_STRM_099=1`，重新创建该容器。已为原生播放开启过此参数的部署无需另加开关。独立 Emby 和 Jellyfin 后端不使用此处理。

客户端向 `/emby/Items/{id}/PlaybackInfo` 发起带 `UserId`、`IsPlayback=true` 的播放 POST，且飞牛明确返回长度为零的 HTTP 400 时，代理用同一次请求的凭据查询当前用户和该用户可见的条目。账号必须匹配、未禁用且允许播放。仅处理唯一可确认的 STRM 片源，要求目录映射、只读根目录和 WebDAV 源站允许列表均符合配置。

剧集允许顶层缺少 Path，但唯一片源必须有有效路径。两处路径冲突时保留原响应。电影仍要求两处路径一致。

成功后返回播放票据和以 `/videos/` 开头的 DirectStreamUrl。兼容客户端自行添加的单层或双层 `/emby` 前缀，仅对代理签发的播放会话生效。客户端直接使用媒体地址时应收到 206。使用 `/emby/videos/{id}/stream.mkv` 等旧路径时，客户端须保留 `PlaySessionId` 和 `MediaSourceId`，正常结果为 302 后按 Range 取到 206。若 206 的 Content-Type 为 text/html，说明取到了网页，请检查代理路径和跳转目标。会话仅在签发进程内保存，重建容器或会话过期后应重新打开影片。请勿分享含会话参数或票据的地址。

若核验失败，原始 400 会保留。正常的 PlaybackInfo、带正文的 400、401 和 403 沿用原处理。排查时核对同一媒体库的同一文件，同片名的 MKV 与 STRM 可能来自不同库。
