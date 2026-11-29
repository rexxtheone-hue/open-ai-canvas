# ElevenLabs 音乐与音效

云点播（VOD）的 AIGC 音频接口 `CreateAigcAudioTask`，ModelName 固定 `EL`（ElevenLabs）。异步：创建后用 `DescribeTaskDetail` 查询。

- 音乐：`compose_v2.5`（最新）、`compose_v2`。只吃文字提示词，长度由模型决定。
- 音效：`sound_t2s_v3`（最新）、`sound_t2s_v2`。时长 1–30 秒。

鉴权是API 密钥（SecretId + SecretKey，TC3-HMAC-SHA256，服务名 vod），不是 TokenHub 的 API Key。子账号要有 QcloudVODFullAccess。结果用 `StorageMode=Temporary`，临时链接 7 天，宿主会立即下载保存。

接口见 [docs/interface.md](docs/interface.md)。
