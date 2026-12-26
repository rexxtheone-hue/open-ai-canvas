# tack2ai 视频与图片

调用源点动力 tack2ai 网关 TD 公共视频协议的插件：`POST /v1/videos`（请求头 `X-TD-Contract: td.video.v1`），轮询 `GET /v1/videos/{id}`，完成后从 `GET /v1/videos/{id}/content` 下载视频（可能 302 到临时对象存储地址）。

- 渠道 Base URL 填 `https://ai.tack2ai.cn`，API Key 填控制台「API 令牌」页的令牌（`sk-` 开头）。
- 渠道模型的「上游模型 ID」必须与 `GET /v1/models` 返回的 id 完全一致（区分大小写与空格），例如 `seedance-2.5 OR-s`、`seedance-2.5 stable`。
- 模式：不带素材走 `text_to_video`；只有一张首帧图走 `image_to_video`；其余（参考图、参考视频、参考音频）走 `multi_ref`。不支持尾帧（Kling、Wan 3.0、minimax h3、Seedance jm 除外）。
- `kling-4.0`（720p/1080p，3–30 秒，最多 5 段参考视频）、`kling-4.0-flash`（720p，3–20 秒，最多 1 段参考视频）：一张首帧加一张尾帧走 `first_last_frame`；不支持参考音频。
- `kling-4.5 OR`、`kling-4.5`（480p/1080p，4–45 秒，最多 2 张图）：一张图走 `image_to_video`，一张首帧加一张尾帧走 `first_last_frame`；没有多参考模式，不支持参考视频和参考音频。
- `wan3.0-video`、`wan3.0-video-prime`（480P/720P/1080P，2–30 秒，最多 10 张参考图、5 段参考视频、5 段参考音频，参考视频和参考音频各累计不超过 15 秒）：支持首尾帧；首帧不能和其他参考素材混用；不支持风格转换等视频编辑；`wan3.0-video-prime` 不能关闭声音。参考视频秒数和输出秒数同价计费。
- `minimax h3`（480P/768P/1080P/2K，4–15 秒，最多 9 张参考图、3 段参考视频、3 段参考音频）：支持首尾帧；固定带声音。
- `seedance-2.5 jm`（480p–4k，4–30 秒）、`seedance-2.0 jm`（480p–4k）、`seedance-2.0-fast jm`、`seedance-2.0-mini jm`（480p/720p，4–15 秒）：支持首尾帧和关闭声音；不支持视频编辑；上游不另收参考视频秒数。Mini 4 秒不能带参考视频。
- `seedance-2.6-flash jm`（720p/1080p，4–30 秒，10 图 / 5 视频 / 5 音频）：支持首尾帧；没有 adaptive 比例，不发声音开关；不支持视频编辑；带参考视频时上游每秒单价更高。
- `seedance-2.6 jm`（720p/1080p/4k，4–30 秒，30 图 / 10 视频 / 10 音频）：其余同 `seedance-2.6-flash jm`。
- `PixVerse-V7 OR`、`PixVerse-V7`（480p/720p/1080p/2k，4–60 秒，30 图 / 5 视频 / 5 音频）：走通用模式，没有首尾帧；上游按「输出秒数 + 参考视频秒数」计费。
- `seedance-2.5-flash jm`（480p/720p，4–30 秒，10 图 / 5 视频 / 5 音频）：接法同 `seedance-2.5 jm`，支持首尾帧和关闭声音；不支持视频编辑；上游只按成片秒数计费，有没有参考视频同价。
- `muse-video`（720p，10–60 秒每 10 秒一档，最多 9 张参考图，无参考视频和参考音频）：走通用模式，支持首尾帧；固定带声音，不发声音开关。
- `seedance-2.5-flash OR-s`（480p/720p，5–30 秒）：不能关闭声音。
- 时长 4–30 秒；比例 16:9 / 1:1 / 21:9 / 3:4 / 4:3 / 9:16；清晰度 480p / 720p / 1080p / 4k。
- 素材必须是公网网址；参考视频、参考音频单段 2–30 秒，累计不超过 30 秒。
- 提交不是幂等的：每次提交都会新建任务并计费。

## 图片（provider `tack2ai-image`）

- 接口：不带参考图走 `POST /v1/images/generations`，带参考图走 `POST /v1/images/edits`（`image` 为公网网址数组），请求头 `X-TD-Contract: td.image.v1`。
- `seedream-5.5`：1K/2K，8 种比例，最多 8 张参考图，提示词 ≤4000 字，返回 url。
- `seedream-5-pro`：1K/2K，8 种比例，最多 10 张参考图，返回 url。
- `banana-2.1`：1K/2K/4K，14 种比例，最多 14 张参考图，返回 b64_json，可选 `thinking_level` minimal/medium/high。
- `doubao-seedream-5-5`（官方）：1K/2K，10 种比例（另含 1:2、2:1），最多 10 张参考图，提示词 ≤30000 字，返回 url。
- `doubao-seedream-5-0-pro`（官方）：1K/2K，8 种比例，最多 10 张参考图，返回 url。
- `nano-banana-3`：1k/2k/4k/8k（小写发送），16 种比例（含 auto），最多 14 张参考图，参考图只收 HTTPS 网址；可能返回异步任务，按 Seedream 同样的 /v1/tasks 轮询。
- `gpt-image-2.6-sunburst`、`gpt-image-2.6-flare`：1k/2k/4k，15 种比例（换算成上游的固定像素尺寸），质量 low/medium/high，最多 16 张参考图；按尺寸计费，不分质量；不支持透明背景。
- `midjourney-v8.2`：8 种比例（16:9 / 1:1 / 21:9 / 2:3 / 3:2 / 3:4 / 4:3 / 9:16），没有分辨率参数，每次请求 n=1，参考图最多 1 张，提示词 ≤1024 字。
- `midjourney-v9`：5 种比例（16:9 / 1:1 / 3:4 / 4:3 / 9:16），没有分辨率参数，每次请求 n=1，参考图最多 20 张。

完整接口见 [docs/interface.md](docs/interface.md)。

## 语音（provider `tack2ai-audio`）

- 接口：`POST /v1/audio/tasks`，请求头 `X-TD-Contract: td.audio.v1`，返回异步任务；轮询 `GET /v1/tasks/{id}`，成功后从 `GET /v1/tasks/{id}/artifacts` 取音频。
- `seed-audio-1.0 OR`：文案只填顶层 `prompt`（不发 `input`），最多 3000 字，`mode` 固定 `audio_generation`；按字数计费（每 800 字一档）。
- 不收音色 ID。音色来自参考素材：顶层 `audios` 放最多 3 段参考音频网址（每段 1.8–60 秒，合计 ≤180 秒，`audio_labels` 依次为 Audio1–Audio3，文案里用 @Audio1–@Audio3 引用），或顶层 `images` 放 1 张角色参考图（按长相配音色），两者不能混用；都不放时按文案描述生成。
- `format` 默认 mp3（可选 mp3 / ogg_opus / pcm / wav），`speech_rate` 只在不是 1 倍时发送。
- `seed-audio-1.5 OR`：功能由 `specialtyOptions.audioMode` 决定，默认 `audio_generation`（最多 10000 字、6 段参考音频，不收参考图）。 文字配音会自己垫音乐，插件自动在文案前加一句「只要干净的人声，不要背景音乐…」。
  - `audio_separation`：1 段音频，`prompt` 写怎么拆，返回多个音轨。
  - `video_dubbing`：1 条视频，`prompt` 写带时间的台词，例如 `[0.0s:4.0s] 旁白：欢迎`。
  - `video_translation_dubbing`：1 条视频，`specialtyOptions.targetLanguage` 选一种目标语言（每个任务只发一种，按分钟和语言数计费）。
  - 后三种的视频、音频最长 360 秒，不满一分钟按一分钟计费；只输出 mp3。
