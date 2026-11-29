# 接口字段

- Base URL：`https://vod.intl.tencentcloudapi.com`
- 创建：`POST /`，`X-TC-Action: CreateAigcAudioTask`，`X-TC-Version: 2018-07-17`
- 查询：`POST /`，`X-TC-Action: DescribeTaskDetail`，body `{"TaskId": "<id>"}`

| 统一字段 | 上游 | 说明 |
| --- | --- | --- |
| `model` | `ModelVersion` | compose_v2.5 / compose_v2 / sound_t2s_v3 / sound_t2s_v2 |
| `prompt` | `Prompt` | 音乐的风格、乐器、场景；或音效描述 |
| `duration` | `OutputConfig.Duration` | 只对音效（sound_t2s_*）生效，1–30 秒 |
| `providerOptions.tencent-vod-elevenlabs.subAppId` | `SubAppId` | 云点播子应用 ID，不填用主应用 |

响应：创建回 `Response.TaskId`；查询看 `Response.AigcAudioTask.Status`（WAITING / PROCESSING / FINISH），FINISH 且 `ErrCode` 为 0 才算成功，音频在 `Response.AigcAudioTask.Output.AudioInfos[].FileUrl`。错误在 `Response.Error.Code / Message`。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "tencent-vod-elevenlabs",
  "name": "ElevenLabs 音乐与音效",
  "version": "1.0.1",
  "author": "Rexx",
  "description": "云点播 AIGC 音频（ElevenLabs）：compose_v2.5 / compose_v2 音乐，sound_t2s_v3 / v2 音效；TC3 鉴权，异步查询 DescribeTaskDetail。",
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
        "id": "tencent-vod-elevenlabs",
        "label": "ElevenLabs 音乐与音效",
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
        "baseUrl": "https://vod.intl.tencentcloudapi.com",
        "requiresPublicMediaUrls": false,
        "auth": {
          "type": "tc3",
          "field": "apiKey",
          "secretField": "secretKey",
          "service": "vod"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "ModelVersion",
            "description": "compose_v2.5 / compose_v2 / sound_t2s_v3 / sound_t2s_v2"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "Prompt",
            "description": "音乐或音效的文字描述。"
          },
          {
            "name": "duration",
            "type": "integer",
            "required": false,
            "mapping": "OutputConfig.Duration",
            "description": "音效时长（1-30 秒），音乐不用。"
          },
          {
            "name": "providerOptions",
            "type": "object",
            "required": false,
            "mapping": "SubAppId",
            "description": "subAppId：云点播子应用 ID。"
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
            "message": "请填写音乐或音效的描述。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/",
          "originPath": true,
          "contentType": "application/json",
          "headers": {
            "X-TC-Action": "CreateAigcAudioTask",
            "X-TC-Version": "2018-07-17"
          },
          "body": {
            "SubAppId": {
              "$if": {
                "condition": {
                  "$gt": [
                    {
                      "$toInt": {
                        "$coalesce": [
                          {
                            "$ref": "request.providerOptions.tencent-vod-elevenlabs.subAppId"
                          },
                          0
                        ]
                      }
                    },
                    0
                  ]
                },
                "then": {
                  "$toInt": {
                    "$coalesce": [
                      {
                        "$ref": "request.providerOptions.tencent-vod-elevenlabs.subAppId"
                      },
                      0
                    ]
                  }
                },
                "else": null
              }
            },
            "ModelName": "EL",
            "ModelVersion": {
              "$trim": {
                "$ref": "request.model"
              }
            },
            "Prompt": {
              "$trim": {
                "$ref": "request.prompt"
              }
            },
            "OutputConfig": {
              "StorageMode": "Temporary",
              "Duration": {
                "$if": {
                  "condition": {
                    "$in": [
                      {
                        "$first": {
                          "$split": [
                            {
                              "$lower": {
                                "$trim": {
                                  "$coalesce": [
                                    {
                                      "$ref": "request.model"
                                    },
                                    ""
                                  ]
                                }
                              }
                            },
                            "_t2s"
                          ]
                        }
                      },
                      [
                        "sound"
                      ]
                    ]
                  },
                  "then": {
                    "$omitEmpty": {
                      "$ref": "request.duration"
                    }
                  },
                  "else": null
                }
              }
            }
          }
        },
        "poll": {
          "method": "POST",
          "path": "/",
          "originPath": true,
          "contentType": "application/json",
          "headers": {
            "X-TC-Action": "DescribeTaskDetail",
            "X-TC-Version": "2018-07-17"
          },
          "body": {
            "TaskId": {
              "$ref": "taskId"
            },
            "SubAppId": {
              "$if": {
                "condition": {
                  "$gt": [
                    {
                      "$toInt": {
                        "$coalesce": [
                          {
                            "$ref": "request.providerOptions.tencent-vod-elevenlabs.subAppId"
                          },
                          0
                        ]
                      }
                    },
                    0
                  ]
                },
                "then": {
                  "$toInt": {
                    "$coalesce": [
                      {
                        "$ref": "request.providerOptions.tencent-vod-elevenlabs.subAppId"
                      },
                      0
                    ]
                  }
                },
                "else": null
              }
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
                    "$and": [
                      {
                        "$eq": [
                          {
                            "$upper": {
                              "$coalesce": [
                                {
                                  "$ref": "response.Response.AigcAudioTask.Status"
                                },
                                {
                                  "$ref": "response.Response.Status"
                                },
                                ""
                              ]
                            }
                          },
                          "FINISH"
                        ]
                      },
                      {
                        "$eq": [
                          {
                            "$toInt": {
                              "$coalesce": [
                                {
                                  "$ref": "response.Response.AigcAudioTask.ErrCode"
                                },
                                0
                              ]
                            }
                          },
                          0
                        ]
                      }
                    ]
                  },
                  "then": "succeeded"
                },
                {
                  "when": {
                    "$eq": [
                      {
                        "$upper": {
                          "$coalesce": [
                            {
                              "$ref": "response.Response.AigcAudioTask.Status"
                            },
                            {
                              "$ref": "response.Response.Status"
                            },
                            ""
                          ]
                        }
                      },
                      "FINISH"
                    ]
                  },
                  "then": "failed"
                },
                {
                  "when": {
                    "$in": [
                      {
                        "$upper": {
                          "$coalesce": [
                            {
                              "$ref": "response.Response.AigcAudioTask.Status"
                            },
                            {
                              "$ref": "response.Response.Status"
                            },
                            ""
                          ]
                        }
                      },
                      [
                        "FAIL",
                        "FAILED",
                        "ABORTED"
                      ]
                    ]
                  },
                  "then": "failed"
                },
                {
                  "when": {
                    "$eq": [
                      {
                        "$upper": {
                          "$coalesce": [
                            {
                              "$ref": "response.Response.AigcAudioTask.Status"
                            },
                            {
                              "$ref": "response.Response.Status"
                            },
                            ""
                          ]
                        }
                      },
                      "PROCESSING"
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
                "$ref": "response.Response.AigcAudioTask.Message"
              },
              {
                "$ref": "response.Response.AigcAudioTask.ErrCodeExt"
              }
            ]
          },
          "audios": {
            "$omitEmpty": {
              "$map": {
                "from": {
                  "$coalesce": [
                    {
                      "$ref": "response.Response.AigcAudioTask.Output.AudioInfos"
                    },
                    []
                  ]
                },
                "as": "item",
                "in": {
                  "$ref": "item.FileUrl"
                }
              }
            }
          },
          "errorPaths": [
            "Response.Error.Code"
          ],
          "messagePaths": [
            "Response.Error.Message"
          ],
          "resultEphemeral": true
        }
      }
    ]
  }
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
