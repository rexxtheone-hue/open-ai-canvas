# 接口

## 创建：DesignVoiceAsync（2019-06-12，mps，ap-singapore）

```json
{"Prompt": "a Malay man in his sixties, warm and low", "Text": "<至少 100 个字符的试听文字>", "ExtParam": "{\"engine\":\"tts-l1\"}"}
```

回传 `{"Response": {"TaskId": "...", "ErrorCode": 0, "Msg": "success"}}`。

## 查询：DescribeDesignTask

```json
{"TaskId": "..."}
```

回传 `Status`：`processing` / `success` / `fail`。成功时有 `VoiceId` 和 `AudioUrl`（试听音档）；失败时 `ErrorCode` 和 `Msg`，例如 ElevenLabs 安全规则挡下（403）。

## 删除：DeleteVoice

```json
{"VoiceId": "...", "ExtParam": "{\"engine\":\"tts-l1\"}"}
```
