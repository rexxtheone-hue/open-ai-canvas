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

Wan 3.0（`wan3.0-video`、`wan3.0-video-prime`）的差别：

- `mode` 另有 `first_last_frame`（正好一张 `first_frame` 和一张 `last_frame`）。
- `duration`：2–30 整数秒。`ratio` 默认 adaptive。`resolution` 必须大写：480P / 720P / 1080P。
- 素材上限：图片 ≤ 10、视频 ≤ 5、音频 ≤ 5；参考视频、参考音频单段 1–15 秒，各累计 ≤ 15 秒。
- `wan3.0-video` 收 `parameters`（audio / prompt_extend / seed / watermark），插件只发 audio；`wan3.0-video-prime` 不收 `parameters`，固定带声音。
- 视频编辑类操作、首帧与其他素材混用、Prime 关闭声音，插件会拒绝，由渠道路由交给备用线路。

`minimax h3` 与 Seedance `jm` 线路的差别：

- 都支持 `first_last_frame`；`image_to_video` 与 `first_last_frame` 的 `ratio` 固定 adaptive。
- `minimax h3`：`resolution` 为 480P / 768P / 1080P / 2K（大写，1440p 转 2K），不发 `parameters`。
- `jm`：发 `parameters.generate_audio`；视频编辑类操作由插件拒绝，交给备用线路。
- `seedance-2.5-flash OR-s` 不收 `parameters`，关闭声音时由插件拒绝。

响应：`{"id": "...", "object": "video", "model": "...", "status": "queued", "progress": 0, "created_at": 1732780800, "error": {...}}`

## 查询任务

`GET /v1/videos/{task_id}`，返回同上结构。`status`：queued / in_progress / completed / failed / unknown。建议 5–15 秒轮询一次；unknown 时继续查询原任务，不要重新提交。

## 下载视频

`GET /v1/videos/{task_id}/content`，可能 302 到临时对象存储地址；跟随跳转时不要把 Authorization 转发给存储域名。

## 图片生成（td.image.v1）

同步接口，请求头 `Authorization: Bearer <API Key>`、`X-TD-Contract: td.image.v1`。不带参考图 `POST /v1/images/generations`；带参考图 `POST /v1/images/edits`，`image` 为公网图片网址数组。

请求体：`{"model": "seedream-5.5", "prompt": "...", "size": "2K", "aspect_ratio": "9:16", "n": 1, "response_format": "url", "image": ["https://..."]}`

| 模型 | size | aspect_ratio | 参考图上限 | response_format | 其他 |
|---|---|---|---|---|---|
| seedream-5.5 | 1K / 2K | 16:9、1:1、21:9、2:3、3:2、3:4、4:3、9:16 | 8 | url | 提示词 ≤4000 字 |
| seedream-5-pro | 1K / 2K | 同上 | 10 | url | 提示词 ≤30000 字 |
| banana-2.1 | 1K / 2K / 4K | 16:9、1:1、1:4、1:8、21:9、2:3、3:2、3:4、4:1、4:3、4:5、5:4、8:1、9:16 | 14 | b64_json | thinking_level：high / medium / minimal（默认 medium） |

响应：`{"created": 1732780800, "data": [{"url": "...", "b64_json": "...", "revised_prompt": "..."}]}`

### GPT Image 2.6（gpt-image-2.6-sunburst / gpt-image-2.6-flare）

- `size` 只收固定像素尺寸，插件按「比例 + 1k/2k/4k」换算，例如 16:9 为 1536x864 / 2048x1152 / 3840x2160，21:9 用上游的 7:3 尺寸；不发 `aspect_ratio` 和 `response_format`。
- `quality` 为 low / medium / high，默认 medium；`output_format` 固定 png。
- 参考图最多 16 张；没有透明背景参数。

## 语音合成（td.audio.v1）

异步接口：`POST /v1/audio/tasks`，请求头 `Authorization: Bearer <API Key>`、`X-TD-Contract: td.audio.v1`，返回任务 `id`；轮询 `GET /v1/tasks/{id}`，成功后从 `GET /v1/tasks/{id}/artifacts` 取音频地址。

请求体：`{"model": "seed-audio-1.0 OR", "prompt": "@Audio1 你好", "mode": "audio_generation", "format": "mp3", "speech_rate": 20, "audios": ["https://..."], "audio_labels": ["Audio1"]}`

| 模型 | 文案 | 参考素材 | 计费 |
|---|---|---|---|
| seed-audio-1.0 OR | `prompt`，≤3000 字 | `audios`：参考音频 ≤3 段（每段 1.8–60 秒，合计 ≤180 秒），或 `images`：参考图 1 张，不能混用 | 每 800 字一档 |

- 不收音色 ID（没有 `voice`）；都不放参考素材时按文案描述生成声音。
- `speech_rate` 由语速倍数换算（1.2 倍 = 20），1 倍时不发送；`format` 默认 mp3。
- 错误响应为 JSON：`{"error": {"code": "...", "message": "..."}}`。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "tack2ai-video",
  "name": "tack2ai 视频、图片与语音（TD 协议）",
  "version": "1.16.0",
  "author": "Rexx",
  "description": "源点动力 tack2ai 网关的 TD 公共视频协议插件，适配 seedance-2.5 OR-s、seedance-2.5 stable 等 Seedance 2.5 模型，以及 kling-4.0、kling-4.0-flash、kling-4.5、kling-4.5 OR、wan3.0-video、wan3.0-video-prime、minimax h3 和 Seedance 2.0 / 2.0 Fast / 2.0 Mini / 2.5 的 jm 线路；另含 TD 图片协议（POST /v1/images/generations 或 /v1/images/edits + X-TD-Contract: td.image.v1，同步返回），适配 doubao-seedream-5-5、doubao-seedream-5-0-pro、nano-banana-3、seedream-5.5、seedream-5-pro、banana-2.1、midjourney-v8.2、midjourney-v9；另含 TD 语音协议（POST /v1/audio/tasks + X-TD-Contract: td.audio.v1，异步任务，轮询 /v1/tasks/{id}，从 /v1/tasks/{id}/artifacts 取音频），适配 seed-audio-1.0 OR（参考音频最多 3 段或参考图 1 张，不收音色 ID）。",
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
              "$or": [
                {
                  "$in": [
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
                    [
                      "kling-4.0",
                      "kling-4.0-flash",
                      "kling-4.5",
                      "kling-4.5 or",
                      "wan3.0-video",
                      "wan3.0-video-prime",
                      "minimax h3",
                      "seedance-2.5 jm",
                      "seedance-2.6 jm",
                      "seedance-2.6-flash jm",
                      "seedance-2.0 jm",
                      "seedance-2.0-fast jm",
                      "seedance-2.0-mini jm"
                    ]
                  ]
                },
                {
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
                            "$coalesce": [
                              {
                                "$ref": "media.role"
                              },
                              ""
                            ]
                          }
                        }
                      }
                    ]
                  }
                }
              ]
            },
            "message": "该模型不支持尾帧，请只放首帧或参考图。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "kling-4.0",
                        "kling-4.0-flash",
                        "kling-4.5",
                        "kling-4.5 or",
                        "wan3.0-video",
                        "wan3.0-video-prime",
                        "minimax h3",
                        "seedance-2.5 jm",
                        "seedance-2.6 jm",
                        "seedance-2.6-flash jm",
                        "seedance-2.0 jm",
                        "seedance-2.0-fast jm",
                        "seedance-2.0-mini jm"
                      ]
                    ]
                  }
                },
                {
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
                            "$coalesce": [
                              {
                                "$ref": "media.role"
                              },
                              ""
                            ]
                          }
                        }
                      }
                    ]
                  }
                },
                {
                  "$and": [
                    {
                      "$in": [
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
                        [
                          "kling-4.0",
                          "kling-4.0-flash",
                          "kling-4.5",
                          "kling-4.5 or",
                          "wan3.0-video",
                          "wan3.0-video-prime",
                          "minimax h3",
                          "seedance-2.5 jm",
                          "seedance-2.6 jm",
                          "seedance-2.6-flash jm",
                          "seedance-2.0 jm",
                          "seedance-2.0-fast jm",
                          "seedance-2.0-mini jm"
                        ]
                      ]
                    },
                    {
                      "$in": [
                        "first_frame",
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
                              "$coalesce": [
                                {
                                  "$ref": "media.role"
                                },
                                ""
                              ]
                            }
                          }
                        }
                      ]
                    },
                    {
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
                              "$coalesce": [
                                {
                                  "$ref": "media.role"
                                },
                                ""
                              ]
                            }
                          }
                        }
                      ]
                    },
                    {
                      "$eq": [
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
                        2
                      ]
                    },
                    {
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
                    }
                  ]
                }
              ]
            },
            "message": "用尾帧时要放一张首帧和一张尾帧，不能再加其他素材。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "kling-4.0",
                        "kling-4.0-flash",
                        "kling-4.5",
                        "kling-4.5 or"
                      ]
                    ]
                  }
                },
                {
                  "$eq": [
                    {
                      "$len": {
                        "$coalesce": [
                          {
                            "$ref": "request.audios"
                          },
                          []
                        ]
                      }
                    },
                    0
                  ]
                }
              ]
            },
            "message": "Kling 这条线路不支持参考音频。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$eq": [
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
                      "kling-4.0-flash"
                    ]
                  }
                },
                {
                  "$lte": [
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
                    1
                  ]
                }
              ]
            },
            "message": "Kling 4.0 Flash 这条线路最多 1 段参考视频。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$eq": [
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
                      "kling-4.0-flash"
                    ]
                  }
                },
                {
                  "$lte": [
                    {
                      "$coalesce": [
                        {
                          "$ref": "request.duration"
                        },
                        5
                      ]
                    },
                    20
                  ]
                }
              ]
            },
            "message": "Kling 4.0 Flash 这条线路最长 20 秒。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "kling-4.5",
                        "kling-4.5 or"
                      ]
                    ]
                  }
                },
                {
                  "$eq": [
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
                    0
                  ]
                }
              ]
            },
            "message": "Kling 4.5 这条线路不支持参考视频。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "kling-4.5",
                        "kling-4.5 or"
                      ]
                    ]
                  }
                },
                {
                  "$lte": [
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
                    1
                  ]
                },
                {
                  "$and": [
                    {
                      "$eq": [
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
                        2
                      ]
                    },
                    {
                      "$in": [
                        "first_frame",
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
                              "$coalesce": [
                                {
                                  "$ref": "media.role"
                                },
                                ""
                              ]
                            }
                          }
                        }
                      ]
                    },
                    {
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
                              "$coalesce": [
                                {
                                  "$ref": "media.role"
                                },
                                ""
                              ]
                            }
                          }
                        }
                      ]
                    }
                  ]
                }
              ]
            },
            "message": "Kling 4.5 这条线路最多 2 张图，放 2 张时必须是一张首帧加一张尾帧。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "kling-4.5",
                        "kling-4.5 or"
                      ]
                    ]
                  }
                },
                {
                  "$and": [
                    {
                      "$gte": [
                        {
                          "$coalesce": [
                            {
                              "$ref": "request.duration"
                            },
                            5
                          ]
                        },
                        4
                      ]
                    },
                    {
                      "$lte": [
                        {
                          "$coalesce": [
                            {
                              "$ref": "request.duration"
                            },
                            5
                          ]
                        },
                        45
                      ]
                    }
                  ]
                }
              ]
            },
            "message": "Kling 4.5 这条线路时长为 4–45 秒。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "wan3.0-video",
                        "wan3.0-video-prime"
                      ]
                    ]
                  }
                },
                {
                  "$not": {
                    "$in": [
                      {
                        "$coalesce": [
                          {
                            "$ref": "request.operation"
                          },
                          ""
                        ]
                      },
                      [
                        "inpaint",
                        "replace_element",
                        "style_transfer",
                        "camera_motion"
                      ]
                    ]
                  }
                }
              ]
            },
            "message": "Wan 3.0 这条线路不支持视频编辑类操作。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "wan3.0-video",
                        "wan3.0-video-prime"
                      ]
                    ]
                  }
                },
                {
                  "$not": {
                    "$in": [
                      "first_frame",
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
                            "$coalesce": [
                              {
                                "$ref": "media.role"
                              },
                              ""
                            ]
                          }
                        }
                      }
                    ]
                  }
                },
                {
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
                          "$coalesce": [
                            {
                              "$ref": "media.role"
                            },
                            ""
                          ]
                        }
                      }
                    }
                  ]
                },
                {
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
                    1
                  ]
                }
              ]
            },
            "message": "Wan 3.0 这条线路用首帧时不能再加其他参考素材。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$eq": [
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
                      "wan3.0-video-prime"
                    ]
                  }
                },
                {
                  "$eq": [
                    {
                      "$ref": "request.generateAudio"
                    },
                    true
                  ]
                }
              ]
            },
            "message": "Wan 3.0 Prime 这条线路不能关闭声音。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "seedance-2.5 jm",
                        "seedance-2.0 jm",
                        "seedance-2.0-fast jm",
                        "seedance-2.0-mini jm",
                        "seedance-2.6-flash jm",
                        "seedance-2.6 jm"
                      ]
                    ]
                  }
                },
                {
                  "$not": {
                    "$in": [
                      {
                        "$coalesce": [
                          {
                            "$ref": "request.operation"
                          },
                          ""
                        ]
                      },
                      [
                        "inpaint",
                        "replace_element",
                        "style_transfer",
                        "camera_motion"
                      ]
                    ]
                  }
                }
              ]
            },
            "message": "Seedance jm 这条线路不支持视频编辑类操作。"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$eq": [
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
                      "seedance-2.5-flash or-s"
                    ]
                  }
                },
                {
                  "$eq": [
                    {
                      "$ref": "request.generateAudio"
                    },
                    true
                  ]
                }
              ]
            },
            "message": "Seedance 2.5 Flash 这条线路不能关闭声音。"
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
            "description": "一张首帧图走 image_to_video，其余情况全部作为多参考素材（multi_ref）。 kling-4.0、kling-4.0-flash、kling-4.5、kling-4.5 OR、wan3.0-video、wan3.0-video-prime、minimax h3、Seedance jm 支持首尾帧（first_last_frame）。 kling-4.5 与 kling-4.5 OR 最多 2 张图，没有多参考模式：一张图走 image_to_video，两张必须是首帧加尾帧。"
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
            "description": "输出时长秒数，4–30；kling-4.0 为 3–30，kling-4.0-flash 为 3–20，kling-4.5 与 kling-4.5 OR 为 4–45，wan3.0-video 与 wan3.0-video-prime 为 2–30。minimax h3 与 Seedance 2.0 jm 为 4–15，seedance-2.5 jm、seedance-2.6 jm 与 seedance-2.6-flash jm 为 4–30。 PixVerse-V7 与 PixVerse-V7 OR 为 4–60。"
          },
          {
            "name": "aspectRatio",
            "type": "string",
            "required": false,
            "mapping": "ratio",
            "description": "画幅比例：16:9 / 1:1 / 21:9 / 3:4 / 4:3 / 9:16。Wan 3.0 不填时用 adaptive。minimax h3 与 Seedance jm 用首帧或首尾帧时固定 adaptive。 seedance-2.6 jm 与 seedance-2.6-flash jm 没有 adaptive，按所选比例发送。"
          },
          {
            "name": "resolution",
            "type": "string",
            "required": false,
            "mapping": "resolution",
            "description": "480p / 720p / 1080p / 4k，统一转小写发送；1440p 发 2k（PixVerse-V7）。Wan 3.0 只有 480P / 720P / 1080P，转大写发送。minimax h3 为 480P / 768P / 1080P / 2K。"
          },
          {
            "name": "generateAudio",
            "type": "boolean",
            "required": false,
            "mapping": "parameters.audio / parameters.generate_audio",
            "description": "wan3.0-video 发 parameters.audio，Seedance jm 发 parameters.generate_audio；wan3.0-video-prime 与 seedance-2.5-flash OR-s 固定带声音，关闭声音时拒绝。 seedance-2.6 jm 与 seedance-2.6-flash jm 不接受声音开关。"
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
                      "$and": [
                        {
                          "$in": [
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
                            [
                              "kling-4.0",
                              "kling-4.0-flash",
                              "kling-4.5",
                              "kling-4.5 or",
                              "wan3.0-video",
                              "wan3.0-video-prime",
                              "minimax h3",
                              "seedance-2.5 jm",
                              "seedance-2.6 jm",
                              "seedance-2.6-flash jm",
                              "seedance-2.0 jm",
                              "seedance-2.0-fast jm",
                              "seedance-2.0-mini jm"
                            ]
                          ]
                        },
                        {
                          "$in": [
                            "first_frame",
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
                                  "$coalesce": [
                                    {
                                      "$ref": "media.role"
                                    },
                                    ""
                                  ]
                                }
                              }
                            }
                          ]
                        },
                        {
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
                                  "$coalesce": [
                                    {
                                      "$ref": "media.role"
                                    },
                                    ""
                                  ]
                                }
                              }
                            }
                          ]
                        },
                        {
                          "$eq": [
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
                            2
                          ]
                        },
                        {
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
                        }
                      ]
                    },
                    "then": "first_last_frame"
                  },
                  {
                    "when": {
                      "$and": [
                        {
                          "$in": [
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
                            [
                              "kling-4.5",
                              "kling-4.5 or"
                            ]
                          ]
                        },
                        {
                          "$eq": [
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
                            1
                          ]
                        },
                        {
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
                        }
                      ]
                    },
                    "then": "image_to_video"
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
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "PixVerse-V7 OR"
                  ]
                },
                "then": null,
                "else": {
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
                                "type": {
                                  "$if": {
                                    "condition": {
                                      "$and": [
                                        {
                                          "$in": [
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
                                            [
                                              "kling-4.0",
                                              "kling-4.0-flash",
                                              "kling-4.5",
                                              "kling-4.5 or",
                                              "wan3.0-video",
                                              "wan3.0-video-prime",
                                              "minimax h3",
                                              "seedance-2.5 jm",
                                              "seedance-2.6 jm",
                                              "seedance-2.6-flash jm",
                                              "seedance-2.0 jm",
                                              "seedance-2.0-fast jm",
                                              "seedance-2.0-mini jm"
                                            ]
                                          ]
                                        },
                                        {
                                          "$in": [
                                            "first_frame",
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
                                                  "$coalesce": [
                                                    {
                                                      "$ref": "media.role"
                                                    },
                                                    ""
                                                  ]
                                                }
                                              }
                                            }
                                          ]
                                        },
                                        {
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
                                                  "$coalesce": [
                                                    {
                                                      "$ref": "media.role"
                                                    },
                                                    ""
                                                  ]
                                                }
                                              }
                                            }
                                          ]
                                        },
                                        {
                                          "$eq": [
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
                                            2
                                          ]
                                        },
                                        {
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
                                        }
                                      ]
                                    },
                                    "then": {
                                      "$ref": "media.role"
                                    },
                                    "else": "reference_image"
                                  }
                                },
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
                }
              }
            },
            "duration": {
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "PixVerse-V7 OR"
                  ]
                },
                "then": null,
                "else": {
                  "$coalesce": [
                    {
                      "$ref": "request.duration"
                    },
                    5
                  ]
                }
              }
            },
            "ratio": {
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "PixVerse-V7 OR"
                  ]
                },
                "then": null,
                "else": {
                  "$if": {
                    "condition": {
                      "$and": [
                        {
                          "$in": [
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
                            [
                              "minimax h3",
                              "seedance-2.5 jm",
                              "seedance-2.0 jm",
                              "seedance-2.0-fast jm",
                              "seedance-2.0-mini jm"
                            ]
                          ]
                        },
                        {
                          "$in": [
                            {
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
                                      "$and": [
                                        {
                                          "$in": [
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
                                            [
                                              "kling-4.0",
                                              "kling-4.0-flash",
                                              "kling-4.5",
                                              "kling-4.5 or",
                                              "wan3.0-video",
                                              "wan3.0-video-prime",
                                              "minimax h3",
                                              "seedance-2.5 jm",
                                              "seedance-2.6 jm",
                                              "seedance-2.6-flash jm",
                                              "seedance-2.0 jm",
                                              "seedance-2.0-fast jm",
                                              "seedance-2.0-mini jm"
                                            ]
                                          ]
                                        },
                                        {
                                          "$in": [
                                            "first_frame",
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
                                                  "$coalesce": [
                                                    {
                                                      "$ref": "media.role"
                                                    },
                                                    ""
                                                  ]
                                                }
                                              }
                                            }
                                          ]
                                        },
                                        {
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
                                                  "$coalesce": [
                                                    {
                                                      "$ref": "media.role"
                                                    },
                                                    ""
                                                  ]
                                                }
                                              }
                                            }
                                          ]
                                        },
                                        {
                                          "$eq": [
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
                                            2
                                          ]
                                        },
                                        {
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
                                        }
                                      ]
                                    },
                                    "then": "first_last_frame"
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
                            [
                              "image_to_video",
                              "first_last_frame"
                            ]
                          ]
                        }
                      ]
                    },
                    "then": "adaptive",
                    "else": {
                      "$coalesce": [
                        {
                          "$ref": "request.aspectRatio"
                        },
                        {
                          "$if": {
                            "condition": {
                              "$in": [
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
                                [
                                  "wan3.0-video",
                                  "wan3.0-video-prime",
                                  "seedance-2.5 jm",
                                  "seedance-2.0 jm",
                                  "seedance-2.0-fast jm",
                                  "seedance-2.0-mini jm"
                                ]
                              ]
                            },
                            "then": "adaptive",
                            "else": "16:9"
                          }
                        }
                      ]
                    }
                  }
                }
              }
            },
            "resolution": {
              "$if": {
                "condition": {
                  "$in": [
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
                    [
                      "minimax h3"
                    ]
                  ]
                },
                "then": {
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
                                  "768p"
                                ]
                              }
                            },
                            [
                              "1440p",
                              "1440",
                              "2k"
                            ]
                          ]
                        },
                        "then": "2K"
                      }
                    ],
                    "default": {
                      "$upper": {
                        "$coalesce": [
                          {
                            "$ref": "request.resolution"
                          },
                          "768p"
                        ]
                      }
                    }
                  }
                },
                "else": {
                  "$if": {
                    "condition": {
                      "$in": [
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
                        [
                          "wan3.0-video",
                          "wan3.0-video-prime"
                        ]
                      ]
                    },
                    "then": {
                      "$upper": {
                        "$coalesce": [
                          {
                            "$ref": "request.resolution"
                          },
                          "720p"
                        ]
                      }
                    },
                    "else": {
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
                          },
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
                                  "2k",
                                  "1440p",
                                  "1440"
                                ]
                              ]
                            },
                            "then": "2k"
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
                }
              }
            },
            "parameters": {
              "$if": {
                "condition": {
                  "$in": [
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
                    [
                      "seedance-2.5 jm",
                      "seedance-2.0 jm",
                      "seedance-2.0-fast jm",
                      "seedance-2.0-mini jm"
                    ]
                  ]
                },
                "then": {
                  "generate_audio": {
                    "$ref": "request.generateAudio"
                  }
                },
                "else": {
                  "$if": {
                    "condition": {
                      "$eq": [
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
                        "wan3.0-video"
                      ]
                    },
                    "then": {
                      "audio": {
                        "$ref": "request.generateAudio"
                      }
                    },
                    "else": null
                  }
                }
              }
            },
            "seconds": {
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "PixVerse-V7 OR"
                  ]
                },
                "then": {
                  "$coalesce": [
                    {
                      "$ref": "request.duration"
                    },
                    5
                  ]
                },
                "else": null
              }
            },
            "aspect_ratio": {
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "PixVerse-V7 OR"
                  ]
                },
                "then": {
                  "$coalesce": [
                    {
                      "$ref": "request.aspectRatio"
                    },
                    "16:9"
                  ]
                },
                "else": null
              }
            },
            "reference_images": {
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "PixVerse-V7 OR"
                  ]
                },
                "then": {
                  "$omitEmpty": {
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
                        "$ref": "media.value"
                      }
                    }
                  }
                },
                "else": null
              }
            },
            "reference_videos": {
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "PixVerse-V7 OR"
                  ]
                },
                "then": {
                  "$omitEmpty": {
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
                        "$ref": "media.value"
                      }
                    }
                  }
                },
                "else": null
              }
            },
            "reference_audios": {
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "PixVerse-V7 OR"
                  ]
                },
                "then": {
                  "$omitEmpty": {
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
                        "$ref": "media.value"
                      }
                    }
                  }
                },
                "else": null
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
      },
      {
        "id": "tack2ai-image",
        "label": "tack2ai 图片（TD 协议）",
        "capabilities": [
          "image"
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
        "imageParameters": [
          {
            "name": "size",
            "label": "画幅比例",
            "type": "string",
            "binding": "aspectRatio",
            "encoding": "ratio",
            "values": [
              "16:9",
              "1:1",
              "1:4",
              "1:8",
              "21:9",
              "2:3",
              "3:2",
              "3:4",
              "4:1",
              "4:3",
              "4:5",
              "5:4",
              "8:1",
              "9:16",
              "1:2",
              "1:3",
              "2:1",
              "3:1",
              "9:21",
              "auto"
            ],
            "default": "1:1",
            "pricing": true
          },
          {
            "name": "imageResolution",
            "label": "分辨率",
            "type": "string",
            "binding": "resolution",
            "values": [
              "1k",
              "2k",
              "4k",
              "8k"
            ],
            "default": "1k",
            "pricing": true
          },
          {
            "name": "count",
            "label": "生成数量",
            "type": "integer",
            "binding": "imageCount",
            "min": 1,
            "max": 1,
            "step": 1,
            "default": 1
          },
          {
            "name": "thinkingLevel",
            "label": "思考强度",
            "type": "string",
            "binding": "providerOptions.tack2ai-image.thinking_level",
            "values": [
              "minimal",
              "medium",
              "high"
            ],
            "default": "medium",
            "models": [
              "banana-2.1"
            ]
          },
          {
            "name": "quality",
            "label": "图片质量",
            "type": "string",
            "binding": "quality",
            "values": [
              "low",
              "medium",
              "high"
            ],
            "default": "medium",
            "models": [
              "gpt-image-2.6-sunburst",
              "gpt-image-2.6-flare"
            ],
            "pricing": true
          }
        ],
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "tack2ai 图片模型 ID：doubao-seedream-5-5、doubao-seedream-5-0-pro、nano-banana-3、seedream-5.5、seedream-5-pro、banana-2.1、midjourney-v8.2、midjourney-v9、gpt-image-2.6-sunburst、gpt-image-2.6-flare。"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "prompt",
            "description": "图片提示词。midjourney-v8.2 最多 1024 字，seedream-5.5 最多 4000 字，其余最多 30000 字。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": false,
            "mapping": "image",
            "description": "参考图（公网网址），有参考图时走 /v1/images/edits。seedream-5.5 最多 8 张；seedream-5-pro、doubao-seedream-5-5、doubao-seedream-5-0-pro 10 张；banana-2.1、nano-banana-3 14 张。 midjourney-v8.2 1 张，midjourney-v9 20 张。 gpt-image-2.6 16 张。"
          },
          {
            "name": "aspectRatio",
            "type": "string",
            "required": false,
            "mapping": "aspect_ratio",
            "description": "画幅比例。"
          },
          {
            "name": "resolution",
            "type": "string",
            "required": false,
            "mapping": "size",
            "description": "1k / 2k / 4k / 8k（4k 仅 banana 系列，8k 仅 nano-banana-3）；nano-banana-3 用小写，其余转大写发送。 midjourney-v8.2、midjourney-v9 没有分辨率参数，不发送。 gpt-image-2.6 到 4k，按比例换成固定像素尺寸发送。"
          },
          {
            "name": "quality",
            "type": "string",
            "required": false,
            "mapping": "quality",
            "description": "图片质量 low / medium / high，只发给 gpt-image-2.6。"
          },
          {
            "name": "providerOptions",
            "type": "object",
            "required": false,
            "mapping": "thinking_level",
            "description": "tack2ai-image.thinking_level：banana-2.1 的思考强度 minimal / medium / high。"
          }
        ],
        "validations": [
          {
            "assert": {
              "$or": [
                {
                  "$eq": [
                    {
                      "$trim": {
                        "$coalesce": [
                          {
                            "$ref": "request.aspectRatio"
                          },
                          ""
                        ]
                      }
                    },
                    ""
                  ]
                },
                {
                  "$in": [
                    {
                      "$trim": {
                        "$coalesce": [
                          {
                            "$ref": "request.aspectRatio"
                          },
                          ""
                        ]
                      }
                    },
                    {
                      "$switch": {
                        "cases": [
                          {
                            "when": {
                              "$in": [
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
                                [
                                  "gpt-image-2.6-sunburst",
                                  "gpt-image-2.6-flare"
                                ]
                              ]
                            },
                            "then": [
                              "1:1",
                              "4:3",
                              "3:4",
                              "16:9",
                              "9:16",
                              "21:9",
                              "9:21",
                              "3:2",
                              "2:3",
                              "5:4",
                              "4:5",
                              "2:1",
                              "1:2",
                              "3:1",
                              "1:3"
                            ]
                          },
                          {
                            "when": {
                              "$in": [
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
                                [
                                  "midjourney-v8.2"
                                ]
                              ]
                            },
                            "then": [
                              "16:9",
                              "1:1",
                              "21:9",
                              "2:3",
                              "3:2",
                              "3:4",
                              "4:3",
                              "9:16"
                            ]
                          },
                          {
                            "when": {
                              "$in": [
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
                                [
                                  "banana-2.1"
                                ]
                              ]
                            },
                            "then": [
                              "16:9",
                              "1:1",
                              "1:4",
                              "1:8",
                              "21:9",
                              "2:3",
                              "3:2",
                              "3:4",
                              "4:1",
                              "4:3",
                              "4:5",
                              "5:4",
                              "8:1",
                              "9:16"
                            ]
                          },
                          {
                            "when": {
                              "$in": [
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
                                [
                                  "nano-banana-3"
                                ]
                              ]
                            },
                            "then": [
                              "16:9",
                              "1:1",
                              "1:2",
                              "1:3",
                              "21:9",
                              "2:1",
                              "2:3",
                              "3:1",
                              "3:2",
                              "3:4",
                              "4:3",
                              "4:5",
                              "5:4",
                              "9:16",
                              "9:21",
                              "auto"
                            ]
                          },
                          {
                            "when": {
                              "$in": [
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
                                [
                                  "doubao-seedream-5-5"
                                ]
                              ]
                            },
                            "then": [
                              "16:9",
                              "1:1",
                              "1:2",
                              "21:9",
                              "2:1",
                              "2:3",
                              "3:2",
                              "3:4",
                              "4:3",
                              "9:16"
                            ]
                          },
                          {
                            "when": {
                              "$in": [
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
                                [
                                  "midjourney-v9"
                                ]
                              ]
                            },
                            "then": [
                              "16:9",
                              "1:1",
                              "3:4",
                              "4:3",
                              "9:16"
                            ]
                          }
                        ],
                        "default": [
                          "16:9",
                          "1:1",
                          "21:9",
                          "2:3",
                          "3:2",
                          "3:4",
                          "4:3",
                          "9:16"
                        ]
                      }
                    }
                  ]
                }
              ]
            },
            "message": "该模型不支持这个画幅比例"
          },
          {
            "assert": {
              "$in": [
                {
                  "$lower": {
                    "$trim": {
                      "$coalesce": [
                        {
                          "$omitEmpty": {
                            "$ref": "request.resolution"
                          }
                        },
                        {
                          "$omitEmpty": {
                            "$ref": "request.quality"
                          }
                        },
                        "1k"
                      ]
                    }
                  }
                },
                {
                  "$switch": {
                    "cases": [
                      {
                        "when": {
                          "$in": [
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
                            [
                              "gpt-image-2.6-sunburst",
                              "gpt-image-2.6-flare"
                            ]
                          ]
                        },
                        "then": [
                          "1k",
                          "2k",
                          "4k"
                        ]
                      },
                      {
                        "when": {
                          "$in": [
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
                            [
                              "banana-2.1"
                            ]
                          ]
                        },
                        "then": [
                          "1k",
                          "2k",
                          "4k"
                        ]
                      },
                      {
                        "when": {
                          "$in": [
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
                            [
                              "nano-banana-3"
                            ]
                          ]
                        },
                        "then": [
                          "1k",
                          "2k",
                          "4k",
                          "8k"
                        ]
                      }
                    ],
                    "default": [
                      "1k",
                      "2k"
                    ]
                  }
                }
              ]
            },
            "message": "该模型不支持这个分辨率（Seedream 1K/2K，banana-2.1、GPT Image 2.6 到 4K，nano-banana-3 到 8K）"
          },
          {
            "assert": {
              "$lte": [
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
                  "$switch": {
                    "cases": [
                      {
                        "when": {
                          "$in": [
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
                            [
                              "gpt-image-2.6-sunburst",
                              "gpt-image-2.6-flare"
                            ]
                          ]
                        },
                        "then": 16
                      },
                      {
                        "when": {
                          "$in": [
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
                            [
                              "midjourney-v8.2"
                            ]
                          ]
                        },
                        "then": 1
                      },
                      {
                        "when": {
                          "$in": [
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
                            [
                              "midjourney-v9"
                            ]
                          ]
                        },
                        "then": 20
                      },
                      {
                        "when": {
                          "$in": [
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
                            [
                              "banana-2.1",
                              "nano-banana-3"
                            ]
                          ]
                        },
                        "then": 14
                      },
                      {
                        "when": {
                          "$in": [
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
                            [
                              "seedream-5-pro",
                              "doubao-seedream-5-5",
                              "doubao-seedream-5-0-pro"
                            ]
                          ]
                        },
                        "then": 10
                      }
                    ],
                    "default": 8
                  }
                }
              ]
            },
            "message": "参考图数量超过该模型上限（midjourney-v8.2 1 张，midjourney-v9 20 张，seedream-5.5 8 张，seedream-5-pro、doubao-seedream-5-5、doubao-seedream-5-0-pro 10 张，banana-2.1、nano-banana-3 14 张，GPT Image 2.6 16 张）"
          },
          {
            "assert": {
              "$or": [
                {
                  "$ne": [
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
                    "seedream-5.5"
                  ]
                },
                {
                  "$lte": [
                    {
                      "$len": {
                        "$coalesce": [
                          {
                            "$ref": "request.prompt"
                          },
                          ""
                        ]
                      }
                    },
                    4000
                  ]
                }
              ]
            },
            "message": "seedream-5.5 提示词最多 4000 字"
          },
          {
            "assert": {
              "$or": [
                {
                  "$ne": [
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
                    "midjourney-v8.2"
                  ]
                },
                {
                  "$lte": [
                    {
                      "$len": {
                        "$coalesce": [
                          {
                            "$ref": "request.prompt"
                          },
                          ""
                        ]
                      }
                    },
                    1024
                  ]
                }
              ]
            },
            "message": "midjourney-v8.2 提示词最多 1024 字"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$in": [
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
                      [
                        "gpt-image-2.6-sunburst",
                        "gpt-image-2.6-flare"
                      ]
                    ]
                  }
                },
                {
                  "$in": [
                    {
                      "$lower": {
                        "$coalesce": [
                          {
                            "$omitEmpty": {
                              "$ref": "request.quality"
                            }
                          },
                          "medium"
                        ]
                      }
                    },
                    [
                      "low",
                      "medium",
                      "high"
                    ]
                  ]
                }
              ]
            },
            "message": "GPT Image 2.6 的图片质量只支持低、中、高"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/images/generations",
          "pathTemplate": {
            "$if": {
              "condition": {
                "$gt": [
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
                  0
                ]
              },
              "then": "/v1/images/edits",
              "else": "/v1/images/generations"
            }
          },
          "originPath": true,
          "contentType": "application/json",
          "headers": {
            "X-TD-Contract": "td.image.v1"
          },
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "prompt": {
              "$ref": "request.prompt"
            },
            "image": {
              "$omitEmpty": {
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
                    "$coalesce": [
                      {
                        "$omitEmpty": {
                          "$ref": "media.url"
                        }
                      },
                      {
                        "$ref": "media.value"
                      }
                    ]
                  }
                }
              }
            },
            "size": {
              "$if": {
                "condition": {
                  "$in": [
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
                    [
                      "gpt-image-2.6-sunburst",
                      "gpt-image-2.6-flare"
                    ]
                  ]
                },
                "then": {
                  "$switch": {
                    "cases": [
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1024x1024"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "2048x2048"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "2880x2880"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "4:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1024x768"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "4:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "2048x1536"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "4:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "3264x2448"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:4"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "768x1024"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:4"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "1536x2048"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:4"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "2448x3264"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "16:9"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1536x864"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "16:9"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "2048x1152"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "16:9"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "3840x2160"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "9:16"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "864x1536"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "9:16"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "1152x2048"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "9:16"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "2160x3840"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "21:9"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1568x672"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "21:9"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "3136x1344"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "21:9"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "3808x1632"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "9:21"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "672x1568"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "9:21"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "1344x3136"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "9:21"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "1632x3808"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:2"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1536x1024"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:2"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "2304x1536"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:2"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "3456x2304"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "2:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1024x1536"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "2:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "1536x2304"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "2:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "2304x3456"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "5:4"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1280x1024"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "5:4"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "2240x1792"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "5:4"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "3200x2560"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "4:5"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1024x1280"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "4:5"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "1792x2240"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "4:5"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "2560x3200"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "2:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1536x768"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "2:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "2560x1280"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "2:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "3840x1920"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:2"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "768x1536"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:2"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "1280x2560"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:2"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "1920x3840"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "1536x512"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "3072x1024"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "3:1"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "3840x1280"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "1k"
                              ]
                            }
                          ]
                        },
                        "then": "512x1536"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "2k"
                              ]
                            }
                          ]
                        },
                        "then": "1024x3072"
                      },
                      {
                        "when": {
                          "$and": [
                            {
                              "$eq": [
                                {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$trim": {
                                          "$coalesce": [
                                            {
                                              "$ref": "request.aspectRatio"
                                            },
                                            ""
                                          ]
                                        }
                                      }
                                    },
                                    "1:1"
                                  ]
                                },
                                "1:3"
                              ]
                            },
                            {
                              "$eq": [
                                {
                                  "$lower": {
                                    "$trim": {
                                      "$coalesce": [
                                        {
                                          "$omitEmpty": {
                                            "$ref": "request.resolution"
                                          }
                                        },
                                        "1k"
                                      ]
                                    }
                                  }
                                },
                                "4k"
                              ]
                            }
                          ]
                        },
                        "then": "1280x3840"
                      }
                    ],
                    "default": "1024x1024"
                  }
                },
                "else": {
                  "$omitEmpty": {
                    "$if": {
                      "condition": {
                        "$in": [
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
                          [
                            "midjourney-v8.2",
                            "midjourney-v9"
                          ]
                        ]
                      },
                      "then": null,
                      "else": {
                        "$if": {
                          "condition": {
                            "$eq": [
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
                              "nano-banana-3"
                            ]
                          },
                          "then": {
                            "$lower": {
                              "$trim": {
                                "$coalesce": [
                                  {
                                    "$omitEmpty": {
                                      "$ref": "request.resolution"
                                    }
                                  },
                                  {
                                    "$omitEmpty": {
                                      "$ref": "request.quality"
                                    }
                                  },
                                  "1k"
                                ]
                              }
                            }
                          },
                          "else": {
                            "$upper": {
                              "$lower": {
                                "$trim": {
                                  "$coalesce": [
                                    {
                                      "$omitEmpty": {
                                        "$ref": "request.resolution"
                                      }
                                    },
                                    {
                                      "$omitEmpty": {
                                        "$ref": "request.quality"
                                      }
                                    },
                                    "1k"
                                  ]
                                }
                              }
                            }
                          }
                        }
                      }
                    }
                  }
                }
              }
            },
            "aspect_ratio": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$in": [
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
                      [
                        "gpt-image-2.6-sunburst",
                        "gpt-image-2.6-flare"
                      ]
                    ]
                  },
                  "then": null,
                  "else": {
                    "$if": {
                      "condition": {
                        "$eq": [
                          {
                            "$trim": {
                              "$coalesce": [
                                {
                                  "$ref": "request.aspectRatio"
                                },
                                ""
                              ]
                            }
                          },
                          ""
                        ]
                      },
                      "then": null,
                      "else": {
                        "$trim": {
                          "$coalesce": [
                            {
                              "$ref": "request.aspectRatio"
                            },
                            ""
                          ]
                        }
                      }
                    }
                  }
                }
              }
            },
            "n": 1,
            "response_format": {
              "$omitEmpty": {
                "$switch": {
                  "cases": [
                    {
                      "when": {
                        "$in": [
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
                          [
                            "banana-2.1"
                          ]
                        ]
                      },
                      "then": "b64_json"
                    },
                    {
                      "when": {
                        "$in": [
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
                          [
                            "nano-banana-3",
                            "midjourney-v8.2",
                            "midjourney-v9",
                            "gpt-image-2.6-sunburst",
                            "gpt-image-2.6-flare"
                          ]
                        ]
                      },
                      "then": null
                    }
                  ],
                  "default": "url"
                }
              }
            },
            "thinking_level": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$eq": [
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
                      "banana-2.1"
                    ]
                  },
                  "then": {
                    "$ref": "request.providerOptions.tack2ai-image.thinking_level"
                  },
                  "else": null
                }
              }
            },
            "quality": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$in": [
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
                      [
                        "gpt-image-2.6-sunburst",
                        "gpt-image-2.6-flare"
                      ]
                    ]
                  },
                  "then": {
                    "$lower": {
                      "$coalesce": [
                        {
                          "$omitEmpty": {
                            "$ref": "request.quality"
                          }
                        },
                        "medium"
                      ]
                    }
                  },
                  "else": null
                }
              }
            },
            "output_format": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$in": [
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
                      [
                        "gpt-image-2.6-sunburst",
                        "gpt-image-2.6-flare"
                      ]
                    ]
                  },
                  "then": "png",
                  "else": null
                }
              }
            }
          }
        },
        "response": {
          "taskId": {
            "$coalesce": [
              {
                "$omitEmpty": {
                  "$ref": "response.id"
                }
              },
              {
                "$omitEmpty": {
                  "$ref": "response.task_id"
                }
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
                    "$or": [
                      {
                        "$gt": [
                          {
                            "$len": {
                              "$coalesce": [
                                {
                                  "$ref": "response.data"
                                },
                                []
                              ]
                            }
                          },
                          0
                        ]
                      },
                      {
                        "$gt": [
                          {
                            "$len": {
                              "$coalesce": [
                                {
                                  "$ref": "response.artifacts"
                                },
                                []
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
                    "$in": [
                      {
                        "$lower": {
                          "$trim": {
                            "$toString": {
                              "$coalesce": [
                                {
                                  "$ref": "response.status"
                                },
                                ""
                              ]
                            }
                          }
                        }
                      },
                      [
                        "",
                        "unknown"
                      ]
                    ]
                  },
                  "then": "processing"
                }
              ],
              "default": {
                "$lower": {
                  "$trim": {
                    "$toString": {
                      "$coalesce": [
                        {
                          "$ref": "response.status"
                        },
                        ""
                      ]
                    }
                  }
                }
              }
            }
          },
          "message": {
            "$coalesce": [
              {
                "$omitEmpty": {
                  "$ref": "response.fail_reason"
                }
              },
              {
                "$omitEmpty": {
                  "$ref": "response.error.message"
                }
              },
              {
                "$omitEmpty": {
                  "$ref": "response.error.code"
                }
              },
              {
                "$ref": "response.message"
              }
            ]
          },
          "images": {
            "$concatArrays": [
              {
                "$map": {
                  "from": {
                    "$coalesce": [
                      {
                        "$ref": "response.data"
                      },
                      []
                    ]
                  },
                  "as": "item",
                  "in": {
                    "url": {
                      "$omitEmpty": {
                        "$ref": "item.url"
                      }
                    },
                    "dataUrl": {
                      "$if": {
                        "condition": {
                          "$ref": "item.b64_json"
                        },
                        "then": {
                          "$concat": [
                            "data:image/png;base64,",
                            {
                              "$ref": "item.b64_json"
                            }
                          ]
                        },
                        "else": null
                      }
                    }
                  }
                }
              },
              {
                "$map": {
                  "from": {
                    "$coalesce": [
                      {
                        "$ref": "response.artifacts"
                      },
                      []
                    ]
                  },
                  "as": "item",
                  "in": {
                    "url": {
                      "$coalesce": [
                        {
                          "$omitEmpty": {
                            "$ref": "item.content_url"
                          }
                        },
                        {
                          "$ref": "item.url"
                        }
                      ]
                    }
                  }
                }
              }
            ]
          },
          "errorPaths": [
            "error.code"
          ],
          "messagePaths": [
            "error.message",
            "fail_reason",
            "message"
          ],
          "resultEphemeral": true,
          "resultJson": true
        },
        "poll": {
          "method": "GET",
          "path": "/v1/tasks/{{taskId}}",
          "originPath": true
        },
        "result": {
          "method": "GET",
          "path": "/v1/tasks/{{taskId}}/artifacts",
          "originPath": true
        }
      },
      {
        "id": "tack2ai-audio",
        "label": "tack2ai 语音（TD 协议）",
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
        "baseUrl": "https://ai.tack2ai.cn",
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "requiresPublicMediaUrls": true,
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "tack2ai 语音模型 ID：seed-audio-1.0 OR 或 seed-audio-1.5 OR（都不收音色 ID，音色靠参考音频或文案描述；1.0 还可用参考图）。"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": false,
            "mapping": "prompt",
            "description": "要合成的文案，1.0 最多 3000 字，1.5 最多 10000 字；参考音频用 @Audio1 起引用。视频配音写带时间的台词；人声分离写怎么拆；翻译配音可留空。"
          },
          {
            "name": "audios",
            "type": "media[]",
            "required": false,
            "mapping": "audios[]（audio_labels 依次为 Audio1、Audio2…）",
            "description": "参考音频（公网网址）。1.0 最多 3 段，每段 1.8–60 秒；1.5 最多 6 段，每段 1.8–30 秒。人声分离固定 1 段，最长 360 秒。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": false,
            "mapping": "images[]",
            "description": "角色参考图（公网网址），最多 1 张，按人物长相配音色；不能与参考音频同时使用；只限 1.0。"
          },
          {
            "name": "videos",
            "type": "media[]",
            "required": false,
            "mapping": "videos[]",
            "description": "原视频（公网网址），1 条，最长 360 秒；只用于 1.5 的视频配音和翻译配音。"
          }
        ],
        "validations": [
          {
            "assert": {
              "$or": [
                {
                  "$eq": [
                    {
                      "$coalesce": [
                        {
                          "$omitEmpty": {
                            "$ref": "request.extra.specialtyOptions.audioMode"
                          }
                        },
                        "audio_generation"
                      ]
                    },
                    "video_translation_dubbing"
                  ]
                },
                {
                  "$ne": [
                    {
                      "$trim": {
                        "$coalesce": [
                          {
                            "$ref": "request.prompt"
                          },
                          ""
                        ]
                      }
                    },
                    ""
                  ]
                }
              ]
            },
            "message": "配音文案不能为空"
          },
          {
            "assert": {
              "$or": [
                {
                  "$eq": [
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
                    0
                  ]
                },
                {
                  "$eq": [
                    {
                      "$coalesce": [
                        {
                          "$omitEmpty": {
                            "$ref": "request.extra.specialtyOptions.audioMode"
                          }
                        },
                        "audio_generation"
                      ]
                    },
                    "video_dubbing"
                  ]
                },
                {
                  "$eq": [
                    {
                      "$coalesce": [
                        {
                          "$omitEmpty": {
                            "$ref": "request.extra.specialtyOptions.audioMode"
                          }
                        },
                        "audio_generation"
                      ]
                    },
                    "video_translation_dubbing"
                  ]
                }
              ]
            },
            "message": "只有视频配音和翻译配音可以带视频"
          },
          {
            "assert": {
              "$lte": [
                {
                  "$len": {
                    "$coalesce": [
                      {
                        "$ref": "request.audios"
                      },
                      []
                    ]
                  }
                },
                {
                  "$if": {
                    "condition": {
                      "$eq": [
                        {
                          "$ref": "request.model"
                        },
                        "seed-audio-1.5 OR"
                      ]
                    },
                    "then": 6,
                    "else": 3
                  }
                }
              ]
            },
            "message": "SeedAudio 1.0 最多 3 段参考音频，1.5 最多 6 段"
          },
          {
            "assert": {
              "$lte": [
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
                  "$if": {
                    "condition": {
                      "$eq": [
                        {
                          "$ref": "request.model"
                        },
                        "seed-audio-1.5 OR"
                      ]
                    },
                    "then": 0,
                    "else": 1
                  }
                }
              ]
            },
            "message": "SeedAudio 1.0 最多 1 张参考图，1.5 不收参考图"
          },
          {
            "assert": {
              "$not": {
                "$and": [
                  {
                    "$gt": [
                      {
                        "$len": {
                          "$coalesce": [
                            {
                              "$ref": "request.audios"
                            },
                            []
                          ]
                        }
                      },
                      0
                    ]
                  },
                  {
                    "$gt": [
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
                      0
                    ]
                  }
                ]
              }
            },
            "message": "图片和参考音频只能二选一"
          },
          {
            "assert": {
              "$in": [
                {
                  "$coalesce": [
                    {
                      "$omitEmpty": {
                        "$ref": "request.extra.specialtyOptions.audioMode"
                      }
                    },
                    "audio_generation"
                  ]
                },
                [
                  "audio_generation",
                  "audio_separation",
                  "video_dubbing",
                  "video_translation_dubbing"
                ]
              ]
            },
            "message": "不支持的 SeedAudio 功能"
          },
          {
            "assert": {
              "$or": [
                {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "seed-audio-1.5 OR"
                  ]
                },
                {
                  "$eq": [
                    {
                      "$coalesce": [
                        {
                          "$omitEmpty": {
                            "$ref": "request.extra.specialtyOptions.audioMode"
                          }
                        },
                        "audio_generation"
                      ]
                    },
                    "audio_generation"
                  ]
                }
              ]
            },
            "message": "只有 SeedAudio 1.5 支持配音、翻译和人声分离"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$eq": [
                      {
                        "$coalesce": [
                          {
                            "$omitEmpty": {
                              "$ref": "request.extra.specialtyOptions.audioMode"
                            }
                          },
                          "audio_generation"
                        ]
                      },
                      "audio_separation"
                    ]
                  }
                },
                {
                  "$eq": [
                    {
                      "$len": {
                        "$coalesce": [
                          {
                            "$ref": "request.audios"
                          },
                          []
                        ]
                      }
                    },
                    1
                  ]
                }
              ]
            },
            "message": "人声分离需要 1 段音频"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$or": [
                      {
                        "$eq": [
                          {
                            "$coalesce": [
                              {
                                "$omitEmpty": {
                                  "$ref": "request.extra.specialtyOptions.audioMode"
                                }
                              },
                              "audio_generation"
                            ]
                          },
                          "video_dubbing"
                        ]
                      },
                      {
                        "$eq": [
                          {
                            "$coalesce": [
                              {
                                "$omitEmpty": {
                                  "$ref": "request.extra.specialtyOptions.audioMode"
                                }
                              },
                              "audio_generation"
                            ]
                          },
                          "video_translation_dubbing"
                        ]
                      }
                    ]
                  }
                },
                {
                  "$eq": [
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
                    1
                  ]
                }
              ]
            },
            "message": "需要 1 条原视频"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$eq": [
                      {
                        "$coalesce": [
                          {
                            "$omitEmpty": {
                              "$ref": "request.extra.specialtyOptions.audioMode"
                            }
                          },
                          "audio_generation"
                        ]
                      },
                      "video_translation_dubbing"
                    ]
                  }
                },
                {
                  "$eq": [
                    {
                      "$len": {
                        "$coalesce": [
                          {
                            "$ref": "request.audios"
                          },
                          []
                        ]
                      }
                    },
                    0
                  ]
                }
              ]
            },
            "message": "翻译配音不收参考音频"
          },
          {
            "assert": {
              "$or": [
                {
                  "$not": {
                    "$eq": [
                      {
                        "$coalesce": [
                          {
                            "$omitEmpty": {
                              "$ref": "request.extra.specialtyOptions.audioMode"
                            }
                          },
                          "audio_generation"
                        ]
                      },
                      "video_translation_dubbing"
                    ]
                  }
                },
                {
                  "$in": [
                    {
                      "$ref": "request.extra.specialtyOptions.targetLanguage"
                    },
                    [
                      "zh",
                      "en",
                      "ja",
                      "ko",
                      "de",
                      "fr",
                      "es-ES",
                      "es-MX",
                      "pt-PT",
                      "pt-BR",
                      "ru",
                      "ar",
                      "it",
                      "th",
                      "vi",
                      "id",
                      "ms",
                      "fil",
                      "hi",
                      "nl",
                      "pl",
                      "tr",
                      "sv",
                      "fi",
                      "da",
                      "no",
                      "cs",
                      "hu",
                      "el",
                      "ro"
                    ]
                  ]
                }
              ]
            },
            "message": "请选择目标语言"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/audio/tasks",
          "originPath": true,
          "contentType": "application/json",
          "headers": {
            "X-TD-Contract": "td.audio.v1",
            "Idempotency-Key": {
              "$ref": "request.extra.idempotencyKey"
            }
          },
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "prompt": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$and": [
                      {
                        "$eq": [
                          {
                            "$ref": "request.model"
                          },
                          "seed-audio-1.5 OR"
                        ]
                      },
                      {
                        "$eq": [
                          {
                            "$coalesce": [
                              {
                                "$omitEmpty": {
                                  "$ref": "request.extra.specialtyOptions.audioMode"
                                }
                              },
                              "audio_generation"
                            ]
                          },
                          "audio_generation"
                        ]
                      }
                    ]
                  },
                  "then": {
                    "$concat": [
                      "只要干净的人声，不要背景音乐，不要配乐，不要音效，不要环境声。按下面的内容生成语音：\n",
                      {
                        "$ref": "request.prompt"
                      }
                    ]
                  },
                  "else": {
                    "$ref": "request.prompt"
                  }
                }
              }
            },
            "mode": {
              "$coalesce": [
                {
                  "$omitEmpty": {
                    "$ref": "request.extra.specialtyOptions.audioMode"
                  }
                },
                "audio_generation"
              ]
            },
            "format": {
              "$if": {
                "condition": {
                  "$eq": [
                    {
                      "$ref": "request.model"
                    },
                    "seed-audio-1.5 OR"
                  ]
                },
                "then": "mp3",
                "else": {
                  "$coalesce": [
                    {
                      "$omitEmpty": {
                        "$trim": {
                          "$ref": "request.extra.audioFormat"
                        }
                      }
                    },
                    "mp3"
                  ]
                }
              }
            },
            "speech_rate": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$and": [
                      {
                        "$ne": [
                          {
                            "$toFloat": {
                              "$ref": "request.extra.audioSpeed"
                            }
                          },
                          0
                        ]
                      },
                      {
                        "$ne": [
                          {
                            "$toFloat": {
                              "$ref": "request.extra.audioSpeed"
                            }
                          },
                          1
                        ]
                      }
                    ]
                  },
                  "then": {
                    "$toInt": {
                      "$add": [
                        {
                          "$multiply": [
                            {
                              "$toFloat": {
                                "$ref": "request.extra.audioSpeed"
                              }
                            },
                            100
                          ]
                        },
                        -100
                      ]
                    }
                  },
                  "else": null
                }
              }
            },
            "audios": {
              "$omitEmpty": {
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
                    "$ref": "media.url"
                  }
                }
              }
            },
            "audio_labels": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$eq": [
                      {
                        "$coalesce": [
                          {
                            "$omitEmpty": {
                              "$ref": "request.extra.specialtyOptions.audioMode"
                            }
                          },
                          "audio_generation"
                        ]
                      },
                      "audio_separation"
                    ]
                  },
                  "then": null,
                  "else": {
                    "$omitEmpty": {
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
                          "$concat": [
                            "Audio",
                            {
                              "$toString": {
                                "$add": [
                                  {
                                    "$ref": "mediaIndex"
                                  },
                                  1
                                ]
                              }
                            }
                          ]
                        }
                      }
                    }
                  }
                }
              }
            },
            "images": {
              "$omitEmpty": {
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
                    "$ref": "media.url"
                  }
                }
              }
            },
            "videos": {
              "$omitEmpty": {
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
                    "$ref": "media.url"
                  }
                }
              }
            },
            "target_languages": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$eq": [
                      {
                        "$coalesce": [
                          {
                            "$omitEmpty": {
                              "$ref": "request.extra.specialtyOptions.audioMode"
                            }
                          },
                          "audio_generation"
                        ]
                      },
                      "video_translation_dubbing"
                    ]
                  },
                  "then": [
                    {
                      "$ref": "request.extra.specialtyOptions.targetLanguage"
                    }
                  ],
                  "else": null
                }
              }
            }
          }
        },
        "response": {
          "taskId": {
            "$coalesce": [
              {
                "$omitEmpty": {
                  "$ref": "response.id"
                }
              },
              {
                "$omitEmpty": {
                  "$ref": "response.task_id"
                }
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
                    "$or": [
                      {
                        "$gt": [
                          {
                            "$len": {
                              "$coalesce": [
                                {
                                  "$ref": "response.data"
                                },
                                []
                              ]
                            }
                          },
                          0
                        ]
                      },
                      {
                        "$gt": [
                          {
                            "$len": {
                              "$coalesce": [
                                {
                                  "$ref": "response.artifacts"
                                },
                                []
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
                    "$in": [
                      {
                        "$lower": {
                          "$trim": {
                            "$toString": {
                              "$coalesce": [
                                {
                                  "$ref": "response.status"
                                },
                                ""
                              ]
                            }
                          }
                        }
                      },
                      [
                        "",
                        "unknown"
                      ]
                    ]
                  },
                  "then": "processing"
                }
              ],
              "default": {
                "$lower": {
                  "$trim": {
                    "$toString": {
                      "$coalesce": [
                        {
                          "$ref": "response.status"
                        },
                        ""
                      ]
                    }
                  }
                }
              }
            }
          },
          "message": {
            "$coalesce": [
              {
                "$omitEmpty": {
                  "$ref": "response.fail_reason"
                }
              },
              {
                "$omitEmpty": {
                  "$ref": "response.error.message"
                }
              },
              {
                "$omitEmpty": {
                  "$ref": "response.error.code"
                }
              },
              {
                "$ref": "response.message"
              }
            ]
          },
          "errorPaths": [
            "error.code"
          ],
          "messagePaths": [
            "error.message",
            "fail_reason",
            "message"
          ],
          "resultEphemeral": true,
          "resultJson": true,
          "resultKind": "audio",
          "audios": {
            "$map": {
              "from": {
                "$coalesce": [
                  {
                    "$ref": "response.artifacts"
                  },
                  []
                ]
              },
              "as": "item",
              "in": {
                "url": {
                  "$coalesce": [
                    {
                      "$omitEmpty": {
                        "$ref": "item.content_url"
                      }
                    },
                    {
                      "$ref": "item.url"
                    }
                  ]
                }
              }
            }
          }
        },
        "poll": {
          "method": "GET",
          "path": "/v1/tasks/{{taskId}}",
          "originPath": true
        },
        "result": {
          "method": "GET",
          "path": "/v1/tasks/{{taskId}}/artifacts",
          "originPath": true
        }
      }
    ]
  },
  "documentation": "<当前插件的完整 documentation，由 README.md 与 docs/interface.md 拼接而成；为避免 JSON 递归，此处不重复展开正文。>"
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
