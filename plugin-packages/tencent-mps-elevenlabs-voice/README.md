# ElevenLabs 声音设计

媒体处理（MPS）的 `DesignVoiceAsync`，引擎 `tts-l1`（ElevenLabs）。用一段文字描述设计一个新声音，回传一段试听音档。
异步：创建后用 `DescribeDesignTask` 查询。

- 提示词：声音的描述（性别、年龄、音色、口音、说话方式）。ElevenLabs 不做小孩的声音：描述或试听文字像小孩会被安全规则拒绝。
- 试听文字：`providerOptions.text`，至少 100 个字符；不给就用一段默认的英文。
- 每个设计出来的声音占一个槽位（每账号 10 个免费），宿主下载完试听后会删掉，最迟 5 分钟内清掉，要固定声音请用回传的试听音档当参考音频。

鉴权是 API 密钥（SecretId + SecretKey，TC3-HMAC-SHA256，服务名 mps，地域 ap-singapore）。结果是临时链接，宿主会立即下载保存。
