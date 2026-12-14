# 更新日志

## v2.0.0-beta.7

Docker 统一使用 `/data`，保留旧版挂载及数据，自动迁移到 `current` 子目录；飞牛新安装采用统一目录命名，兼容此前测试版数据。增加原挂载迁移及重启验证。

## v2.0.0-beta.6

新增旧版数据自动迁移及历史站点备份离线导入，完善飞牛安装、配置、升级和卸载，统一产品图标，增加备份恢复及旧版迁移验收。升级前务必备份；飞牛实机及外部服务验证仍待完成。

## v2.0.0-beta.5

统一 pnpm 构建、修复高危文档依赖、接入双架构开发者签名的飞牛原生 FPK。应用名称 PicHost图床，注册包名 `pichost`，默认端口 6892。Beta/RC 各保留最新版本。v1 必须备份后全新安装；实机及外部服务验证仍待完成。

## v2.0.0-beta.2（开发中）

Go + SQLite 重构，Nuxt SPA 内嵌；独立数据格式。单用户单 Token、存储健康、配额、回收站、加密整站备份、离线恢复、审计维护；Linux/Docker 双架构及飞牛测试包；图库查询与缩略图性能优化。当前统一 server/ 后端目录，删除 v1 遗留代码及文档。

发布仍受完整验收约束。详细记录见 [验收文档](https://github.com/O96u/PicHost/blob/v2/packaging/ACCEPTANCE.md)。

历史版本见 [v1 更新日志](https://github.com/O96u/PicHost/blob/v1/CHANGELOG.md)。
