# v0.9.8-relay.9 · VidHub 电影与剧集取流修复

修复 VidHub 自动拼接服务器路径后，电影取流命中 HTML 首页的问题。新地址以 `/videos/` 开头，同时保留单层、双层 `/emby` 路径。代理仍核对播放会话、条目和片源。

飞牛剧集有时仅在唯一片源中返回 STRM 路径。现在允许这种情况，路径冲突、多片源或权限检查失败时继续保留原响应。飞牛原生播放和正常的 PlaybackInfo 响应保持原有处理。

## 升级和验证

1. 拉取 `ghcr.io/qiwolf/fntv-proxy-relay:0.9.8-relay.9`，更新飞牛代理的 Compose 镜像并检查是否存在旧二进制覆盖挂载。沿用已有的 `FNTV_STRM_099=1`，默认仍关闭。
2. 执行 `docker compose config -q` 和 `docker compose up -d`，退出旧播放页，重新打开电影和剧集。
3. 检查播放与拖动进度。使用会话地址时应先收到 302，再由媒体出口返回 206 和真实视频数据。若收到 HTML 页面，即使状态为 206 也表示取流失败。

回退时恢复原镜像和配置并重建代理，重新打开播放页获取新会话。

[参数说明](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.9/docs/CONFIGURATION.md) · [升级指南](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.9/docs/MIGRATION.md)
