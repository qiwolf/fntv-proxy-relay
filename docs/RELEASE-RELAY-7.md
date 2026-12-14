# v0.9.8-relay.7 · 参数配置与飞牛 0.9.9 直链兼容

**升级前请检查容器入口。** 本版移除了 `/app/fntv-manager`、管理 API、配置向导和管理端口。使用旧网页管理的实例请先按[迁移指南](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.7/docs/MIGRATION.md)导出运行配置、密钥和证书，保留原数据卷。直接替换旧管理容器的镜像将导致启动失败。

直接运行 `/app/fntv-proxy` 或 `/app/fntv-unified` 的部署可沿用现有 YAML 和入口。请备份现有 Compose 和配置，再将镜像改为下列固定版本。

```sh
docker pull ghcr.io/qiwolf/fntv-proxy-relay:0.9.8-relay.7
```

## 播放与配置变化

- 默认代理支持 YAML 与环境变量。统一代理按服务读取 YAML。两者均通过 `CONFIG` 指定配置路径。
- 新增可选 `FNTV_STRM_099=1`。飞牛 0.9.9 仅返回可播 STRM 文件信息时，直出代理可以读取符合目录和源站限制的 WebDAV 地址，为客户端签发播放票据。默认关闭，仅适用于允许全部相关用户直连的实例。
- 新增 `root_forward_to_video`，可让飞牛根页在代理内部转到 `/v`。默认关闭。
- STRM 兼容处理先应用目录映射，再核对实际文件位置。未匹配的映射路径不签发票据。

## 验证与回退

支持 `linux/amd64` 和 `linux/arm64`。重建后检查日志、登录、起播、拖动和视频请求的取流地址。若需回退，恢复原配置、原入口和旧镜像，使用旧管理程序的部署还需恢复原管理卷。

[部署及参数说明](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.7/README.md) · [默认参数表](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.7/docs/CONFIGURATION.md) · [统一部署](https://github.com/qiwolf/fntv-proxy-relay/blob/v0.9.8-relay.7/docs/UNIFIED.md)
