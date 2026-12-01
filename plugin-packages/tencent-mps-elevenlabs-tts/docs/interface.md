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

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "tencent-mps-elevenlabs-tts",
  "name": "ElevenLabs 文字转语音",
  "version": "1.0.0",
  "author": "Rexx",
  "description": "媒体处理 MPS 的 ElevenLabs 文字转语音（TextToSpeechAsync，引擎 tts-l1）：148 个内建声音、多语言。TC3 鉴权，DescribeTextToSpeechAsyncTask 异步查询。",
  "documentation": "<当前插件的完整 documentation，由 README.md 与 docs/interface.md 拼接而成；为避免 JSON 递归，此处不重复展开正文。>",
  "permissions": [
    "generation.run",
    "media.read"
  ],
  "configuration": {
    "fields": [
      {
        "name": "apiKey",
        "type": "secret",
        "label": "SecretId",
        "required": true,
        "description": "API 密钥 SecretId。"
      },
      {
        "name": "secretKey",
        "type": "secret",
        "label": "SecretKey",
        "required": true,
        "description": "API 密钥 SecretKey。"
      }
    ]
  },
  "contributes": {
    "providers": [
      {
        "id": "tencent-mps-elevenlabs-tts",
        "label": "ElevenLabs 文字转语音",
        "capabilities": [
          "audio"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "https://mps.intl.tencentcloudapi.com",
        "requiresPublicMediaUrls": false,
        "auth": {
          "type": "tc3",
          "field": "apiKey",
          "secretField": "secretKey",
          "service": "mps",
          "region": "ap-singapore"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "ExtParam",
            "description": "eleven_tts"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "Text",
            "description": "要念的文字（支援多语言，包括中文、英文、马来文）。"
          },
          {
            "name": "voice",
            "type": "string",
            "required": false,
            "mapping": "VoiceId",
            "description": "ElevenLabs 声音 ID（list_voices 里 model 为 elevenlabs_tts 的）；不给用 Roger。"
          }
        ],
        "validations": [
          {
            "assert": {
              "$gt": [
                {
                  "$len": {
                    "$trim": {
                      "$coalesce": [
                        {
                          "$ref": "request.prompt"
                        },
                        ""
                      ]
                    }
                  }
                },
                0
              ]
            },
            "message": "请输入要念的文字"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/",
          "originPath": true,
          "contentType": "application/json",
          "headers": {
            "X-TC-Action": "TextToSpeechAsync",
            "X-TC-Version": "2019-06-12",
            "X-TC-Region": "ap-singapore"
          },
          "body": {
            "Text": {
              "$trim": {
                "$ref": "request.prompt"
              }
            },
            "VoiceId": {
              "$coalesce": [
                {
                  "$omitEmpty": {
                    "$trim": {
                      "$coalesce": [
                        {
                          "$ref": "request.extra.audioVoice"
                        },
                        ""
                      ]
                    }
                  }
                },
                "CwhRBWXzGAHq8TQ4Fs17"
              ]
            },
            "ExtParam": "{\"engine\":\"tts-l1\"}"
          }
        },
        "poll": {
          "method": "POST",
          "path": "/",
          "originPath": true,
          "contentType": "application/json",
          "headers": {
            "X-TC-Action": "DescribeTextToSpeechAsyncTask",
            "X-TC-Version": "2019-06-12",
            "X-TC-Region": "ap-singapore"
          },
          "body": {
            "TaskId": {
              "$ref": "taskId"
            }
          }
        },
        "response": {
          "taskId": {
            "$coalesce": [
              {
                "$ref": "response.Response.TaskId"
              },
              {
                "$ref": "taskId"
              }
            ]
          },
          "status": {
            "$switch": {
              "cases": [
                {
                  "when": {
                    "$eq": [
                      {
                        "$lower": {
                          "$trim": {
                            "$coalesce": [
                              {
                                "$ref": "response.Response.Status"
                              },
                              ""
                            ]
                          }
                        }
                      },
                      "success"
                    ]
                  },
                  "then": "succeeded"
                },
                {
                  "when": {
                    "$in": [
                      {
                        "$lower": {
                          "$trim": {
                            "$coalesce": [
                              {
                                "$ref": "response.Response.Status"
                              },
                              ""
                            ]
                          }
                        }
                      },
                      [
                        "fail",
                        "failed"
                      ]
                    ]
                  },
                  "then": "failed"
                },
                {
                  "when": {
                    "$in": [
                      {
                        "$lower": {
                          "$trim": {
                            "$coalesce": [
                              {
                                "$ref": "response.Response.Status"
                              },
                              ""
                            ]
                          }
                        }
                      },
                      [
                        "processing",
                        "running",
                        "waiting"
                      ]
                    ]
                  },
                  "then": "running"
                }
              ],
              "default": "pending"
            }
          },
          "message": {
            "$coalesce": [
              {
                "$ref": "response.Response.Error.Message"
              },
              {
                "$ref": "response.Response.Msg"
              }
            ]
          },
          "audios": {
            "$omitEmpty": {
              "$ref": "response.Response.AudioUrl"
            }
          },
          "errorPaths": [
            "Response.Error.Code"
          ],
          "messagePaths": [
            "Response.Error.Message",
            "Response.Msg"
          ],
          "resultEphemeral": true
        }
      }
    ]
  }
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
