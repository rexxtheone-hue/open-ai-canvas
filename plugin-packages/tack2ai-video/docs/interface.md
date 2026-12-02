# tack2ai TD 视频协议

来源：tack2ai Apifox 文档中 seedance-2.5 OR-s / seedance-2.5 stable 的「TD 协议」目录。

## 创建任务

`POST https://ai.tack2ai.cn/v1/videos`

请求头：`Authorization: Bearer <API_KEY>`、`X-TD-Contract: td.video.v1`、可选 `Idempotency-Key`。

```json
{
  "model": "seedance-2.5 OR-s",
  "prompt": "海边日落，镜头缓慢向前推进",
  "mode": "multi_ref",
  "input": {"media": [{"type": "reference_image", "url": "https://..."}, {"type": "reference_video", "url": "https://..."}, {"type": "reference_audio", "url": "https://..."}]},
  "duration": 10,
  "ratio": "9:16",
  "resolution": "720p"
}
```

- `mode`：`text_to_video`（不传素材）/ `image_to_video`（1 张图片）/ `multi_ref`（至少 1 个素材）。
- `duration`：-1（智能）或 4–30 整数秒。
- `ratio`：16:9 / 1:1 / 21:9 / 3:4 / 4:3 / 9:16（stable 另有 adaptive）。
- `resolution`：480p / 720p / 1080p / 4k。
- 素材上限：图片 ≤ 30、视频 ≤ 10、音频 ≤ 10；OR-s 总数 ≤ 30，stable 总数 ≤ 50。
- `parameters` 不接受任何字段。

响应：`{"id": "...", "object": "video", "model": "...", "status": "queued", "progress": 0, "created_at": 1732780800, "error": {...}}`

## 查询任务

`GET /v1/videos/{task_id}`，返回同上结构。`status`：queued / in_progress / completed / failed / unknown。建议 5–15 秒轮询一次；unknown 时继续查询原任务，不要重新提交。

## 下载视频

`GET /v1/videos/{task_id}/content`，可能 302 到临时对象存储地址；跟随跳转时不要把 Authorization 转发给存储域名。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "tack2ai-video",
  "name": "tack2ai 视频（TD 协议）",
  "version": "1.0.1",
  "author": "Rexx",
  "description": "源点动力 tack2ai 网关的 TD 公共视频协议插件（POST /v1/videos + X-TD-Contract: td.video.v1，异步轮询，结果从 /v1/videos/{id}/content 下载），适配 seedance-2.5 OR-s、seedance-2.5 stable 等 Seedance 2.5 模型。",
  "permissions": [
    "generation.run",
    "media.read"
  ],
  "configuration": {
    "fields": [
      {
        "name": "apiKey",
        "type": "secret",
        "label": "API Key",
        "required": true,
        "description": "tack2ai 控制台「API 令牌」页创建的令牌（sk- 开头）。"
      }
    ]
  },
  "contributes": {
    "providers": [
      {
        "id": "tack2ai-video",
        "label": "tack2ai 视频（TD 协议）",
        "capabilities": [
          "video"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "https://ai.tack2ai.cn",
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "requiresPublicMediaUrls": true,
        "validations": [
          {
            "assert": {
              "$not": {
                "$in": [
                  "last_frame",
                  {
                    "$map": {
                      "from": {
                        "$coalesce": [
                          {
                            "$ref": "request.images"
                          },
                          []
                        ]
                      },
                      "as": "media",
                      "in": {
                        "$ref": "media.role"
                      }
                    }
                  }
                ]
              }
            },
            "message": "该模型不支持尾帧，请只放首帧或参考图。"
          }
        ],
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "tack2ai 模型 ID，须与 /v1/models 完全一致（区分大小写与空格），例如 seedance-2.5 OR-s。"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "prompt",
            "description": "视频提示词，1–30000 字符。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": false,
            "mapping": "input.media[type=reference_image]",
            "description": "一张首帧图走 image_to_video，其余情况全部作为多参考素材（multi_ref）。"
          },
          {
            "name": "videos",
            "type": "media[]",
            "required": false,
            "mapping": "input.media[type=reference_video]",
            "description": "参考视频，单段 2–30 秒，累计不超过 30 秒。"
          },
          {
            "name": "audios",
            "type": "media[]",
            "required": false,
            "mapping": "input.media[type=reference_audio]",
            "description": "参考音频，单段 2–30 秒，累计不超过 30 秒。"
          },
          {
            "name": "duration",
            "type": "integer",
            "required": false,
            "mapping": "duration",
            "description": "输出时长秒数，4–30。"
          },
          {
            "name": "aspectRatio",
            "type": "string",
            "required": false,
            "mapping": "ratio",
            "description": "画幅比例：16:9 / 1:1 / 21:9 / 3:4 / 4:3 / 9:16。"
          },
          {
            "name": "resolution",
            "type": "string",
            "required": false,
            "mapping": "resolution",
            "description": "480p / 720p / 1080p / 4k，统一转小写发送。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/videos",
          "contentType": "application/json",
          "headers": {
            "X-TD-Contract": "td.video.v1"
          },
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "prompt": {
              "$ref": "request.prompt"
            },
            "mode": {
              "$switch": {
                "cases": [
                  {
                    "when": {
                      "$eq": [
                        {
                          "$add": [
                            {
                              "$len": {
                                "$coalesce": [
                                  {
                                    "$ref": "request.images"
                                  },
                                  []
                                ]
                              }
                            },
                            {
                              "$len": {
                                "$coalesce": [
                                  {
                                    "$ref": "request.videos"
                                  },
                                  []
                                ]
                              }
                            },
                            {
                              "$len": {
                                "$coalesce": [
                                  {
                                    "$ref": "request.audios"
                                  },
                                  []
                                ]
                              }
                            }
                          ]
                        },
                        0
                      ]
                    },
                    "then": "text_to_video"
                  },
                  {
                    "when": {
                      "$eq": [
                        {
                          "$add": [
                            {
                              "$len": {
                                "$coalesce": [
                                  {
                                    "$ref": "request.videos"
                                  },
                                  []
                                ]
                              }
                            },
                            {
                              "$len": {
                                "$coalesce": [
                                  {
                                    "$ref": "request.audios"
                                  },
                                  []
                                ]
                              }
                            }
                          ]
                        },
                        0
                      ]
                    },
                    "then": {
                      "$if": {
                        "condition": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$len": {
                                    "$ref": "request.images"
                                  }
                                },
                                1
                              ]
                            },
                            {
                              "$in": [
                                {
                                  "$coalesce": [
                                    {
                                      "$first": {
                                        "$map": {
                                          "from": {
                                            "$ref": "request.images"
                                          },
                                          "as": "media",
                                          "in": {
                                            "$ref": "media.role"
                                          }
                                        }
                                      }
                                    },
                                    ""
                                  ]
                                },
                                [
                                  "",
                                  "first_frame"
                                ]
                              ]
                            }
                          ]
                        },
                        "then": "image_to_video",
                        "else": "multi_ref"
                      }
                    }
                  }
                ],
                "default": "multi_ref"
              }
            },
            "input": {
              "$omitEmpty": {
                "media": {
                  "$omitEmpty": {
                    "$concatArrays": [
                      {
                        "$map": {
                          "from": {
                            "$sortByOrder": {
                              "$coalesce": [
                                {
                                  "$ref": "request.images"
                                },
                                []
                              ]
                            }
                          },
                          "as": "media",
                          "in": {
                            "type": "reference_image",
                            "url": {
                              "$ref": "media.value"
                            }
                          }
                        }
                      },
                      {
                        "$map": {
                          "from": {
                            "$coalesce": [
                              {
                                "$ref": "request.videos"
                              },
                              []
                            ]
                          },
                          "as": "media",
                          "in": {
                            "type": "reference_video",
                            "url": {
                              "$ref": "media.value"
                            }
                          }
                        }
                      },
                      {
                        "$map": {
                          "from": {
                            "$coalesce": [
                              {
                                "$ref": "request.audios"
                              },
                              []
                            ]
                          },
                          "as": "media",
                          "in": {
                            "type": "reference_audio",
                            "url": {
                              "$ref": "media.value"
                            }
                          }
                        }
                      }
                    ]
                  }
                }
              }
            },
            "duration": {
              "$coalesce": [
                {
                  "$ref": "request.duration"
                },
                5
              ]
            },
            "ratio": {
              "$coalesce": [
                {
                  "$ref": "request.aspectRatio"
                },
                "16:9"
              ]
            },
            "resolution": {
              "$switch": {
                "cases": [
                  {
                    "when": {
                      "$in": [
                        {
                          "$lower": {
                            "$coalesce": [
                              {
                                "$ref": "request.resolution"
                              },
                              "720p"
                            ]
                          }
                        },
                        [
                          "4k",
                          "2160p",
                          "2160"
                        ]
                      ]
                    },
                    "then": "4k"
                  }
                ],
                "default": {
                  "$lower": {
                    "$coalesce": [
                      {
                        "$ref": "request.resolution"
                      },
                      "720p"
                    ]
                  }
                }
              }
            }
          }
        },
        "poll": {
          "method": "GET",
          "path": "/v1/videos/{{taskId}}"
        },
        "result": {
          "method": "GET",
          "path": "/v1/videos/{{taskId}}/content",
          "headers": {
            "Accept": "video/mp4"
          }
        },
        "response": {
          "taskId": {
            "$coalesce": [
              {
                "$ref": "response.id"
              },
              {
                "$ref": "response.task_id"
              },
              {
                "$ref": "taskId"
              }
            ]
          },
          "status": {
            "$coalesce": [
              {
                "$ref": "response.status"
              },
              "pending"
            ]
          },
          "message": {
            "$coalesce": [
              {
                "$ref": "response.error.message"
              },
              {
                "$ref": "response.error.code"
              },
              {
                "$ref": "response.message"
              }
            ]
          },
          "videos": {
            "$coalesce": [
              {
                "$ref": "response.url"
              },
              {
                "$ref": "response.video_url"
              }
            ]
          },
          "errorPaths": [
            "error.code"
          ],
          "messagePaths": [
            "error.message"
          ],
          "resultEphemeral": true
        }
      }
    ]
  },
  "documentation": "<当前插件的完整 documentation，由 README.md 与 docs/interface.md 拼接而成；为避免 JSON 递归，此处不重复展开正文。>"
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
