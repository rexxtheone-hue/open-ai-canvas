# 接口

## 创建：TextToSpeechAsync（2019-06-12，mps，ap-singapore）

```json
{"Text": "Selamat Hari Raya, Ah Kiat.", "VoiceId": "CwhRBWXzGAHq8TQ4Fs17", "ExtParam": "{\"engine\":\"tts-l1\"}"}
```

## 查询：DescribeTextToSpeechAsyncTask

```json
{"TaskId": "..."}
```

回传 `Status`：`processing` / `success` / `fail`，成功时有 `AudioUrl`。

## 声音清单：DescribeVoices

`{"ExtParam": "{\"engine\":\"tts-l1\"}"}`，Category 为 system 的是内建声音（148 个）。
