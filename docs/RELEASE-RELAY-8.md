# v0.9.8-relay.8 · VidHub 连接飞牛影视的 STRM 播放兼容

修复飞牛影视 0.9.9 的 Emby 兼容接口返回空 HTTP 400 时，VidHub 无法取得 STRM 播放地址的问题。保留飞牛原生播放、正常的 PlaybackInfo 响应及既有取流路径。

## 升级

```sh
docker pull ghcr.io/qiwolf/fntv-proxy-relay:0.9.8-relay.8
```

将飞牛主代理的 Compose 镜像改为上述版本，检查是否仍有旧程序覆盖挂载。直出部署在确认相关用户均允许直连后，可在代理服务的环境变量中设置 `FNTV_STRM_099: "1"`。此开关默认关闭，已启用的实例无需新增参数。执行 `docker compose config -q` 和 `docker compose up -d --force-recreate`。分机部署无需为此修复更换媒体端密钥。

## 行为和验收

- 只对符合条件的空 400 执行补充核验。复用当前用户凭据，检查用户身份、播放权限、条目、片源及路径。核验不通过时保留原错误。
- 支持直接使用票据地址，也支持播放器按原路径请求视频分段。旧路径使用随机播放会话关联条目和片源，避免写入按片源 ID 共享的旧缓存。
- 用同一 STRM 条目验证起播和拖动。正常结果为媒体端响应 206，旧取流路径先返回 302。另用普通视频验证原有播放方式。

[配置与排查](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.8/docs/CONFIGURATION.md) · [从旧版网页管理迁移](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.8/docs/MIGRATION.md) · [部署首页](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.8/README.md)
