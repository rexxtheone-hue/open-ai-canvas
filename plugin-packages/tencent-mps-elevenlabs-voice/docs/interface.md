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

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "tencent-mps-elevenlabs-voice",
  "name": "ElevenLabs 声音设计",
  "version": "1.0.0",
  "author": "Rexx",
  "description": "媒体处理 MPS 的 ElevenLabs 声音设计（DesignVoiceAsync，引擎 tts-l1）：用文字描述设计新声音，回传试听音档。TC3 鉴权，DescribeDesignTask 异步查询。",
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
        "id": "tencent-mps-elevenlabs-voice",
        "label": "ElevenLabs 声音设计",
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
            "description": "voice_design"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "Prompt",
            "description": "声音的描述：性别、年龄、音色、口音、说话方式。例如：a Malay man in his sixties, warm and low, gentle and slow."
          },
          {
            "name": "providerOptions",
            "type": "object",
            "required": false,
            "mapping": "Text",
            "description": "text：试听要念的文字（至少 100 个字符）；不给就用一段默认的英文。"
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
            "message": "请描述要设计的声音"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/",
          "originPath": true,
          "contentType": "application/json",
          "headers": {
            "X-TC-Action": "DesignVoiceAsync",
            "X-TC-Version": "2019-06-12",
            "X-TC-Region": "ap-singapore"
          },
          "body": {
            "Prompt": {
              "$trim": {
                "$ref": "request.prompt"
              }
            },
            "Text": {
              "$coalesce": [
                {
                  "$omitEmpty": {
                    "$trim": {
                      "$coalesce": [
                        {
                          "$ref": "request.providerOptions.tencent-mps-elevenlabs-voice.text"
                        },
                        ""
                      ]
                    }
                  }
                },
                "It rained a little this morning, so the air feels cool and fresh. I stopped by the shop at the end of the road for breakfast and had a quick chat with the neighbour next door. She said the house is lively again because the children are all home. I was happy to hear it. Let's have dinner together tonight, all right?"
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
            "X-TC-Action": "DescribeDesignTask",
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
