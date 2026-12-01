# ElevenLabs 文字转语音

媒体处理（MPS）的 `TextToSpeechAsync`，引擎 `tts-l1`（ElevenLabs multilingual）。异步：创建后用 `DescribeTextToSpeechAsyncTask` 查询。

- 提示词：要念的文字，多语言（中文、英文、马来文等都可以）。
- 声音：`extra.audioVoice`（ElevenLabs 的 148 个内建声音之一，见 list_voices），不给用 Roger。
- 计费：上游按字符（汉字、字母、空格、标点各 1 个）；本站按输出秒数。

鉴权是 API 密钥（SecretId + SecretKey，TC3-HMAC-SHA256，服务名 mps，地域 ap-singapore）。结果是临时链接，宿主会立即下载保存。
