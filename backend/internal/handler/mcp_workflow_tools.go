package handler

// 工作流工具（/drama-ads 等）：名称和参数格式与工作流手册里写的一致，手册可以原样照做。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/service"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// onetake、video-montage 是我们自己用的工作流，只给管理员；顾客做口播用 promo-reel。
var mcpAdminOnlyWorkflows = map[string]bool{"onetake": true, "video-montage": true}

func mcpWorkflowAllowed(ctx context.Context, name string) bool {
	if !mcpAdminOnlyWorkflows[strings.TrimSpace(name)] {
		return true
	}
	user, err := mcpUser(ctx)
	return err == nil && user.Role == model.UserRoleAdmin
}

func mcpBaseURL(ctx context.Context) string {
	base, _ := ctx.Value(mcpBaseKey{}).(string)
	return base
}

const refSchema = `{"type":"object","properties":{"ref":{"type":"string","minLength":1,"maxLength":1200,"description":"` + "`sandbox:<path>`" + ` for a whole UTF-8 file under /home/user in the sandbox, or ` + "`sandbox:<path>#<JSON Pointer>`" + ` for one value of a JSON file, e.g. ` + "`sandbox:~/film/plan.json#/clips/3/prompt`" + `."}},"required":["ref"],"additionalProperties":false}`

const mediasSchema = `{"description":"Reference media inputs.","type":"array","items":{"type":"object","properties":{"value":{"type":"string","description":"media_id from media_upload/media_import_url or job_id from a prior generation. Do not pass https:// URLs here."},"role":{"type":"string","description":"image_references, video_references or audio_references (start_image / end_image for frames). Avoid video_references that show realistic people, including videos generated here: Seedance rejects them as a real person. For the same character pass its image as image_references; to continue a previous clip pass that clip's last frame as start_image."}},"required":["value","role"]}}`

func batchSchema(kind string) string {
	extra := ""
	if kind == "video" {
		extra = `,"duration":{"type":"integer","description":"Duration in seconds."},"resolution":{"type":"string"},"mode":{"type":"string","description":"omni_reference (references), video_extension (continue @Video1), or omit for text to video."},"generate_audio":{"type":"boolean"}`
	} else if kind == "audio" {
		extra = `,"voice_type":{"type":"string","enum":["preset","element"],"description":"seed_audio takes only the user's own voices ('element'); elevenlabs_tts takes 'preset' voices, and 'element' voices that list_voices marks elevenlabs:true."},"voice_id":{"type":"string","description":"The voice_id from list_voices."},"format":{"type":"string","enum":["mp3","wav","ogg_opus","pcm"]},"speech_rate":{"type":"number","minimum":-50,"maximum":100,"description":"0 is normal speed."}`
	} else {
		extra = `,"resolution":{"type":"string"},"quality":{"type":"string"}`
	}
	params := `{"type":"object","properties":{"model":{"type":"string","description":"Model id (seedance_2_5, seedream_5_5, seedream_v5_pro, gpt_image_2_6, gpt_image_2_6_flare, nano_banana_3, elevenlabs_tts, seed_audio) or an OmniMuse model id from list_models."},"prompt":{"description":"Text, or {\"ref\": \"sandbox:<path>\"} for a checked prompt file in the sandbox.","anyOf":[{"type":"string"},` + refSchema + `]},"count":{"type":"number","const":1},"aspect_ratio":{"type":"string"},"drama_ads_id":{"description":"The drama_ads_id get_drama_ads_config returned; repeat it on every item of the drama."},"medias":` + mediasSchema + extra + `},"required":["model"],"additionalProperties":{}}`
	return `{"type":"object","properties":{"requests":{"anyOf":[{"minItems":1,"maxItems":12,"type":"array","items":{"type":"object","properties":{"index":{"type":"integer","minimum":0,"description":"Caller-provided stable index, such as the scene number."},"params":{"anyOf":[` + params + `,` + refSchema + `]}},"required":["index","params"],"additionalProperties":false},"description":"Ordered generation requests. Response jobs keep the provided indices."},` + refSchema + `],"description":"Ordered requests, or {\"ref\": \"sandbox:<path>#/requests\"} naming a sandbox JSON file that holds them."}},"required":["requests"]}`
}

func audioParamsSchema() string {
	return `{"type":"object","properties":{"model":{"type":"string","description":"Audio model id: elevenlabs_tts (speech, the default, with a preset voice_id), seed_audio (speech in the voice of a recording), mirelo_text_to_audio (one sound effect, set duration) or elevenlabs_music (ElevenLabs Music, the music model to use for every music bed, instrumental or with vocals; write the length in the prompt, e.g. \"Length: 80 seconds.\"; charged per second)."},"duration":{"type":"integer","minimum":1,"description":"Seconds, for mirelo_text_to_audio."},"prompt":{"description":"The words to speak or the sound or music to make, or {\"ref\": \"sandbox:<path>\"}.","anyOf":[{"type":"string","minLength":1},` + refSchema + `]},"count":{"type":"number","const":1},"voice_type":{"type":"string","enum":["preset","element"]},"voice_id":{"type":"string"},"format":{"type":"string","enum":["mp3","wav","ogg_opus","pcm"]},"speech_rate":{"type":"number","minimum":-50,"maximum":100},"medias":` + mediasSchema + `},"required":["model","prompt"],"additionalProperties":{}}`
}

const jobsSchema = `{"minItems":1,"maxItems":%d,"type":"array","items":{"type":"object","properties":{"index":{"type":"integer","minimum":0,"description":"Stable index returned by the batch generation tool."},"job_id":{"type":"string"},"label":{"type":"string","maxLength":40,"description":"Optional short name shown under this result in show_generation_by_ids, such as A · Polished."}},"required":["index","job_id"],"additionalProperties":false}}`

func rawSchema(text string) json.RawMessage {
	return json.RawMessage(text)
}

func toolJSON(value any, summary string) *mcp.CallToolResult {
	result := mcpText(value, summary)
	result.StructuredContent = value
	return result
}

func toolError(err error) (*mcp.CallToolResult, error) {
	result := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}, IsError: true}
	return result, nil
}

func registerWorkflowTools(server *mcp.Server, svc *service.Service) {
	server.AddTool(&mcp.Tool{Name: "sandbox_exec", Title: "Run in sandbox",
		Description: "Execute a shell command in a remote OmniMuse cloud Linux sandbox — NOT your local machine or the client's own shell. Preinstalled: ffmpeg/ffprobe, ImageMagick, sox, python3 with Pillow, numpy, faster-whisper (small and medium models) and Demucs, curl, jq, zip, git. The sandbox is isolated per user. Workspace files in /home/user persist while the sandbox is paused between calls. A result with sandbox_created:true indicates a new sandbox, so files from earlier calls are not present; re-download missing inputs. It has internet access: bring files in with curl from confirmed uploads or generation result URLs. For an output created here, call media_upload BEFORE starting the producing command, then append `curl -f -X PUT -H 'Content-Type: <content_type>' --upload-file <file> '<upload_url>'` to that SAME command; call media_confirm only after HTTP 200. Commands run in /home/user and time out after timeout_seconds (default 60, max 120); for longer work set background:true and poll the returned log/status files with later sandbox_exec calls. Background commands have a 15-minute execution limit. Do not detach commands yourself with nohup, setsid or shell &. Set restart:true to discard the sandbox and start clean. For actual visual inspection, pass image_paths (up to 4 PNG/JPEG paths, <=512 KiB total) with a foreground command: images are returned natively to the model. The command limit is 128000 characters. Workflow bundle scripts are installed in every sandbox under $HF_WORKFLOWS, laid out as $HF_WORKFLOWS/<workflow>/scripts/... — run them straight from there, and never paste script contents into the command.",
		InputSchema: rawSchema(`{"type":"object","properties":{"command":{"type":"string","minLength":1,"maxLength":128000,"description":"Shell command to run (bash). Runs in the persistent per-user sandbox."},"timeout_seconds":{"type":"integer","minimum":1,"maximum":120,"description":"Seconds before the command is killed (default 60, max 120). Ignored with background:true."},"background":{"type":"boolean","description":"Run the command detached and return immediately with a pid, log_path, and status_path. Poll with a later sandbox_exec call; stop with kill <pid>."},"restart":{"type":"boolean","description":"Discard the current sandbox (all files and processes) and start a fresh one before running the command."},"image_paths":{"minItems":1,"maxItems":4,"type":"array","items":{"type":"string","minLength":1,"maxLength":1024},"description":"PNG/JPEG files to return as native images after a successful foreground command. All image files together must be <=512 KiB. Relative paths start at /home/user."}},"required":["command"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				Command        string   `json:"command"`
				TimeoutSeconds int      `json:"timeout_seconds"`
				Background     bool     `json:"background"`
				Restart        bool     `json:"restart"`
				ImagePaths     []string `json:"image_paths"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			res, err := svc.SandboxExec(ctx, user, service.SandboxExecInput{Command: in.Command, TimeoutSeconds: in.TimeoutSeconds, Background: in.Background, Restart: in.Restart, ImagePaths: in.ImagePaths})
			if err != nil {
				return toolError(err)
			}
			result := toolJSON(res, "")
			for _, image := range res.Images {
				result.Content = append(result.Content, &mcp.ImageContent{Data: image.Data, MIMEType: image.MIMEType})
			}
			return result, nil
		})

	server.AddTool(&mcp.Tool{Name: "media_upload", Title: "Upload media",
		Description: "Upload media for use in generation. Returns presigned URLs: PUT the bytes to each upload_url (for files in the sandbox, append the returned curl to the command that makes the file), then call media_confirm. The media type is inferred from the filename extension (image, video or audio). Supports batch uploads via files[].",
		InputSchema: rawSchema(`{"type":"object","properties":{"filename":{"type":"string","description":"Single filename for upload"},"content_type":{"type":"string","description":"MIME type for single file upload, e.g. 'image/png' or 'video/mp4'. Inferred from filename when omitted."},"files":{"minItems":1,"maxItems":20,"type":"array","items":{"type":"object","properties":{"filename":{"type":"string"},"content_type":{"type":"string"}},"required":["filename"]},"description":"1–20 files for parallel presigned URL generation"}}}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				Filename    string `json:"filename"`
				ContentType string `json:"content_type"`
				Files       []struct {
					Filename    string `json:"filename"`
					ContentType string `json:"content_type"`
				} `json:"files"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			if in.Filename != "" {
				in.Files = append(in.Files, struct {
					Filename    string `json:"filename"`
					ContentType string `json:"content_type"`
				}{in.Filename, in.ContentType})
			}
			if len(in.Files) == 0 {
				return toolError(errors.New("filename or files is required"))
			}
			tickets := []*service.MediaUploadTicket{}
			for _, file := range in.Files {
				ticket, err := svc.CreateMediaUpload(user, mcpBaseURL(ctx), file.Filename, file.ContentType)
				if err != nil {
					return toolError(err)
				}
				tickets = append(tickets, ticket)
			}
			if len(tickets) == 1 {
				return toolJSON(tickets[0], "PUT the file to upload_url with exactly this Content-Type, then call media_confirm with media_id."), nil
			}
			return toolJSON(map[string]any{"uploads": tickets}, "PUT each file to its upload_url, then call media_confirm with media_ids."), nil
		})

	server.AddTool(&mcp.Tool{Name: "media_confirm", Title: "Confirm upload",
		Description: "Confirm file uploads after using media_upload's upload_url. Call this only after every curl PUT returned HTTP 200. Supports confirming multiple uploads at once via media_ids.",
		InputSchema: rawSchema(`{"type":"object","properties":{"type":{"type":"string","enum":["image","video","audio"],"description":"Media type being confirmed."},"media_id":{"type":"string","description":"Single media ID to confirm"},"media_ids":{"minItems":1,"maxItems":20,"type":"array","items":{"type":"string"},"description":"1–20 media IDs to confirm"}},"required":["type"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				MediaID  string   `json:"media_id"`
				MediaIDs []string `json:"media_ids"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			if in.MediaID != "" {
				in.MediaIDs = append(in.MediaIDs, in.MediaID)
			}
			if len(in.MediaIDs) == 0 {
				return toolError(errors.New("media_id or media_ids is required"))
			}
			results := svc.ConfirmMediaUploads(user, in.MediaIDs)
			if len(results) == 1 {
				return toolJSON(results[0], ""), nil
			}
			return toolJSON(map[string]any{"results": results}, ""), nil
		})

	server.AddTool(&mcp.Tool{Name: "media_import_url", Title: "Import media URL",
		Description: "Import an HTTPS image, video, or audio URL into OmniMuse storage and return a confirmed media_id. Use this before generating when you have a web media URL; generation medias should receive the returned media_id, not the original URL.",
		InputSchema: rawSchema(`{"type":"object","properties":{"url":{"type":"string","description":"HTTPS URL of the media file to import."},"type":{"type":"string","enum":["auto","image","video","audio"]}},"required":["url"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				URL string `json:"url"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			res, err := svc.ImportMediaURL(user, in.URL)
			if err != nil {
				return toolError(err)
			}
			return toolJSON(res, ""), nil
		})

	for _, kind := range []string{"image", "video", "audio"} {
		kind := kind
		server.AddTool(&mcp.Tool{Name: "generate_" + kind + "_batch", Title: "Generate " + kind + " batch",
			Description: fmt.Sprintf("Submit 1-12 independent %s generations in parallel (charged in credits). Each requests[] item creates one job and keeps its caller-provided index in the response. Poll returned job IDs with jobs_wait in groups of at most 12. A partial failure does not make the whole batch safe to retry: keep returned job IDs and resend only rejected items. When the requests are already in a sandbox JSON file, pass `requests: {\"ref\": \"sandbox:<path>#/requests\"}` instead of copying them. A prompt given as {\"ref\": \"sandbox:<file>\"} is read whole from the sandbox, and the reply lists it in references_read with the sha256 of the text sent.", kind),
			InputSchema: rawSchema(batchSchema(kind))},
			func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				user, err := mcpUser(ctx)
				if err != nil {
					return nil, err
				}
				var in struct {
					Requests json.RawMessage `json:"requests"`
				}
				if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
					return toolError(err)
				}
				items, err := svc.ResolveWorkflowRequests(ctx, user, in.Requests)
				if err != nil {
					return toolError(err)
				}
				var applied []string
				if kind == "video" {
					if items, applied, err = svc.ApplyShortDramaRun(ctx, user, in.Requests, items); err != nil {
						return toolError(err)
					}
				}
				jobs := svc.SubmitWorkflowBatch(ctx, user, kind, items)
				accepted := 0
				for _, job := range jobs {
					if job.JobID != "" {
						accepted++
					}
				}
				out := map[string]any{"jobs": jobs}
				if len(applied) > 0 {
					out["applied"] = applied
				}
				return toolJSON(out, fmt.Sprintf("%d of %d submitted. Wait with jobs_wait.", accepted, len(jobs))), nil
			})
	}

	server.AddTool(&mcp.Tool{Name: "short_drama_setup", Title: "Short drama setup",
		Description: "For a /short-drama run only (free, makes no credits charge). action \"voices\": design one ElevenLabs voice for each character of ~/short-drama/<slug>/plan.json who speaks in two or more clips (adults and teens; children under 13 and one-clip speakers keep their voice card), cut it to a reference clip of about 7 s and save it in the run's omnimuse.json; pass character (a plan character id) and an optional note (how the voice should change, in English) to make that one again. It waits up to about 100 s: when pending is true, call it again with action \"status\" (or \"voices\") until no voice is designing. Every listen_url is for the user to hear. action \"video_model\": the clips' video model, \"seedance_2_5\" (default) or \"Seedance 2.5 - B\" (admin accounts only). When generate_video_batch is sent a request file of that folder by ref, the server itself attaches each speaker's ready voice as an audio reference (naming it \"in the voice of audio K\" before the voice card in the prompt) and uses the chosen model; its reply lists what it did under applied. action \"voice_upload\": a character's voice from the user's own recording: pass character and media_id (a confirmed media_upload id of the recording, audio or video); it is cut to a reference clip of about 7 s and used instead of a designed voice. Never attach the voices or change the model in the request files yourself.",
		InputSchema: rawSchema(`{"type":"object","properties":{"folder":{"type":"string","description":"The run folder, ~/short-drama/<slug>."},"action":{"type":"string","enum":["voices","voice_upload","video_model","status"]},"character":{"type":"string","description":"For voices: one plan character id to design again. For voice_upload: the character the recording is for."},"media_id":{"type":"string","description":"For voice_upload: the confirmed media_upload id of the user's recording."},"note":{"type":"string","maxLength":300,"description":"For voices with character: what to change, e.g. \"deeper and slower, Malaysian Hokkien accent\"."},"video_model":{"type":"string","enum":["seedance_2_5","Seedance 2.5 - B"]}},"required":["folder","action"],"additionalProperties":false}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				Folder     string `json:"folder"`
				Action     string `json:"action"`
				Character  string `json:"character"`
				Note       string `json:"note"`
				VideoModel string `json:"video_model"`
				MediaID    string `json:"media_id"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			res, err := svc.ShortDramaSetup(ctx, user, service.ShortDramaSetupInput{Folder: in.Folder, Action: in.Action, Character: in.Character, Note: in.Note, VideoModel: in.VideoModel, MediaID: in.MediaID})
			if err != nil {
				return toolError(err)
			}
			hint := "Done."
			if res.Pending {
				hint = "Some voices are still being designed: call again with action status in a minute."
			}
			return toolJSON(res, hint), nil
		})

	server.AddTool(&mcp.Tool{Name: "generate_audio", Title: "Generate audio",
		Description: "Generate one speech/voice request (charged in credits). DEFAULT speech model: elevenlabs_tts, whenever the user gives no voice recording: pass a voice_id (voice_type 'preset') from list_voices whose model is elevenlabs_tts, 148 voices, every one can speak many languages including Malay and Chinese; the user's own voices marked elevenlabs:true (kept on ElevenLabs from the Studio voice library) also go there, with voice_type 'element'. Use seed_audio ONLY to read a script in the voice of a recording: the user's own voice not marked elevenlabs:true (voice_type 'element' + voice_id), up to 3 audio_references (write @Audio1 in the prompt; about 2-30 s each is best, longer ones are cut to 29 s), or a voice that fits one image_references face photo (never both). seed_audio has no preset voices and is speech-only. A presenter who speaks on camera needs NO generate_audio call for a recording: put the recording, or the own voice's sample_media_id from list_voices, straight into the video's audio_references. Never ask the user which model to use. To make a NEW voice from a description use model elevenlabs_voice_design with the prompt describing the voice (sex, age, timbre, accent, manner; never a child: ElevenLabs refuses child voices): it returns a short preview clip to use as a reference audio. For one sound effect use model mirelo_text_to_audio with a prompt and an integer duration in seconds; for a music bed use elevenlabs_music with force_instrumental true and the length written in the prompt (\"Length: 50 seconds.\"; charged per second), never lyria_3_pro. For 2-12 independent lines use generate_audio_batch. Returns a job_id: wait with jobs_wait. On a transport timeout the submission outcome may be unknown: do not automatically resubmit. A prompt already in a sandbox file can be passed as params.prompt: {\"ref\": \"sandbox:<path>\"}.",
		InputSchema: rawSchema(`{"type":"object","properties":{"params":{"anyOf":[` + audioParamsSchema() + `,` + refSchema + `]}},"required":["params"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				Params map[string]any `json:"params"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			jobs := svc.SubmitWorkflowBatch(ctx, user, "audio", []service.WorkflowBatchItem{{Index: 0, Params: in.Params}})
			job := jobs[0]
			if job.JobID == "" {
				return toolError(errors.New(firstNonEmptyString(job.Error, "submission failed")))
			}
			return toolJSON(job, "Submitted. Wait with jobs_wait using index 0 and this job_id."), nil
		})

	server.AddTool(&mcp.Tool{Name: "remove_background", Title: "Remove background",
		Description: "Cut the subject out of a video (charged per second of the source video). params.media_id is a finished video job_id or a media_upload/media_import_url media id; params.media_type must be \"video\" (image background removal is not available: crop, mask or stage the image instead). The result is a WebM VP9 video with an alpha channel, same length and frame count as the source. To get a white-on-black matte run in the sandbox: ffmpeg -c:v libvpx-vp9 -i in.webm -vf alphaextract,format=gray -c:v libx264 -pix_fmt yuv420p matte.mp4. Optional params.run_id. Returns a job_id: wait with jobs_wait.",
		InputSchema: rawSchema(`{"type":"object","properties":{"params":{"type":"object","properties":{"media_id":{"type":"string"},"media_type":{"type":"string","enum":["video","image"]},"run_id":{"type":"string"}},"required":["media_id"]}},"required":["params"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				Params struct {
					MediaID   string `json:"media_id"`
					MediaType string `json:"media_type"`
					RunID     string `json:"run_id"`
				} `json:"params"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			if in.Params.MediaType == "image" {
				return toolError(errors.New("image background removal is not available here: crop, mask or stage the supplied image without isolating it"))
			}
			// The generation path requires a prompt; VEED ignores it.
			params := map[string]any{"model": "video_matting", "mode": "video_matting", "prompt": "Remove the background and keep the person.", "medias": []any{map[string]any{"role": "video", "value": in.Params.MediaID}}}
			if in.Params.RunID != "" {
				params["run_id"] = in.Params.RunID
			}
			jobs := svc.SubmitWorkflowBatch(ctx, user, "video", []service.WorkflowBatchItem{{Index: 0, Params: params}})
			job := jobs[0]
			if job.JobID == "" {
				return toolError(errors.New(firstNonEmptyString(job.Error, "submission failed")))
			}
			return toolJSON(job, "Submitted. Wait with jobs_wait using index 0 and this job_id."), nil
		})

	server.AddTool(&mcp.Tool{Name: "list_voices", Title: "List voices", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "List available voices for speech. Returns the user's own voices (voice_type 'element', cloned from their sample) plus the built-in elevenlabs_tts preset voices (voice_type 'preset', 148, multilingual, with a preview_url). Own voices (element) marked elevenlabs:true go to elevenlabs_tts, the others to seed_audio; their sample_media_id is the original recording, to put straight into a video's audio_references; preset voices only to model elevenlabs_tts (seed_audio has no preset voices). Pass that exact voice_id and voice_type pair to generate_audio / generate_audio_batch with that model. Paginate with the returned next_cursor.",
		InputSchema: rawSchema(`{"type":"object","properties":{"size":{"type":"integer","minimum":1,"maximum":100,"description":"Max voices to return, default 20."},"cursor":{"type":"string","description":"next_cursor from a previous list_voices result."}}}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				Size   int    `json:"size"`
				Cursor string `json:"cursor"`
			}
			_ = json.Unmarshal(req.Params.Arguments, &in)
			voices, err := svc.WorkflowVoices(user.ID)
			if err != nil {
				return toolError(err)
			}
			size := in.Size
			if size <= 0 || size > 100 {
				size = 20
			}
			start, _ := strconv.Atoi(in.Cursor)
			if start < 0 || start > len(voices) {
				start = 0
			}
			end := min(start+size, len(voices))
			out := map[string]any{"voices": voices[start:end], "has_more": end < len(voices)}
			if end < len(voices) {
				out["next_cursor"] = strconv.Itoa(end)
			}
			return toolJSON(out, ""), nil
		})

	server.AddTool(&mcp.Tool{Name: "list_presenters", Title: "List saved presenters", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "List the people saved in the user's character library for talking videos, newest first: each with its photos and, when one was saved, its voice. Call it before asking the user to upload a photo or a voice recording. media_id and sample_media_id go straight into generation references, no new upload; url and sample_url are temporary download links for the sandbox. A preview of each first photo is returned (up to 8).",
		InputSchema: rawSchema(`{"type":"object","properties":{}}`)},
		func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			presenters, err := svc.Presenters(user)
			if err != nil {
				return toolError(err)
			}
			summary := fmt.Sprintf("%d saved presenters.", len(presenters))
			if len(presenters) == 0 {
				summary = "No saved presenters yet."
			}
			result := toolJSON(map[string]any{"presenters": presenters}, summary)
			previews := 0
			for _, presenter := range presenters {
				if len(presenter.Images) == 0 || previews >= 8 {
					continue
				}
				if data, mimeType, err := svc.OpenAPIImagePreview(user.ID, presenter.Images[0].MediaID); err == nil && len(data) > 0 {
					result.Content = append(result.Content, &mcp.TextContent{Text: "Photo of " + presenter.Name + " (" + presenter.ID + "):"}, &mcp.ImageContent{Data: data, MIMEType: mimeType})
					previews++
				}
			}
			return result, nil
		})

	server.AddTool(&mcp.Tool{Name: "save_presenter", Title: "Save presenter",
		Description: "Save a person (photos and/or voice recording) to the user's own library so they never have to upload them again. Free. A face and a voice are personal: call it only after the user said yes to saving them in this chat, and never for someone in a video they only want to imitate. Without presenter_id it creates a new presenter; with presenter_id it updates that one, and everything left out stays as it was. The user can delete presenters and voices in OmniMuse Studio.",
		InputSchema: rawSchema(`{"type":"object","properties":{"presenter_id":{"type":"string","description":"From list_presenters, to update a saved presenter."},"name":{"type":"string","maxLength":40,"description":"The name the user chose. Required for a new presenter."},"image_media_ids":{"type":"array","minItems":1,"maxItems":8,"items":{"type":"string"},"description":"Confirmed media_ids of clear photos of the person. On an update they replace the saved photos."},"voice_media_id":{"type":"string","description":"Confirmed media_id of the person's voice recording: one clear voice, 5 to 15 seconds."},"voice_id":{"type":"string","description":"Instead of voice_media_id: one of the user's own voices (voice_type element) from list_voices."}}}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in service.SavePresenterInput
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			presenter, err := svc.SavePresenter(user, in)
			if err != nil {
				return toolError(err)
			}
			return toolJSON(presenter, "Saved. Next time list_presenters returns this person; no upload needed."), nil
		})

	server.AddTool(&mcp.Tool{Name: "jobs_wait", Title: "Wait for jobs",
		Description: "Long-poll 1-12 generation jobs together. Waits up to timeout_seconds (default 15, max 15) for every job to reach a terminal state, then returns indexed statuses and result URLs. A failed job carries error: the reason in words to tell the user. When all_terminal is false, wait poll_after_seconds before calling again.",
		InputSchema: rawSchema(`{"type":"object","properties":{"jobs":` + fmt.Sprintf(jobsSchema, 12) + `,"timeout_seconds":{"type":"integer","minimum":0,"maximum":15,"default":15,"description":"Long-poll budget. Use 0 for an immediate snapshot."}},"required":["jobs"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				Jobs           []service.WorkflowJob `json:"jobs"`
				TimeoutSeconds *int                  `json:"timeout_seconds"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			if len(in.Jobs) == 0 || len(in.Jobs) > 12 {
				return toolError(errors.New("jobs must hold 1-12 items"))
			}
			wait := 15
			if in.TimeoutSeconds != nil && *in.TimeoutSeconds >= 0 && *in.TimeoutSeconds < 15 {
				wait = *in.TimeoutSeconds
			}
			deadline := time.Now().Add(time.Duration(wait) * time.Second)
			for {
				statuses := svc.WorkflowJobStatuses(ctx, user, in.Jobs)
				all := true
				for _, status := range statuses {
					all = all && status.Terminal
				}
				if all || time.Now().After(deadline) || ctx.Err() != nil {
					out := map[string]any{"jobs": statuses, "all_terminal": all}
					if !all {
						out["poll_after_seconds"] = 20
					}
					return toolJSON(out, ""), nil
				}
				select {
				case <-ctx.Done():
				case <-time.After(3 * time.Second):
				}
			}
		})

	server.AddTool(&mcp.Tool{Name: "get_drama_ads_config", Title: "Price a drama ad",
		Description: "Starts a /drama-ads run and prices it: call it first for every drama, and again right before any credit amount is shown, every time. It answers the run's drama_ads_id, which goes in params of every generation. purpose film takes the film's style, resolutions and its items by role ({ role, count, seconds }), never a model: the tool picks the models the pipeline uses. stage and remake take the generation requests about to be sent ({ kind, model, params as the generate tool takes them, count }); with resolutions every video request is priced once per resolution. Generate each item with the model the answer's items name. Submits no generation and costs nothing; show its totals, never a number from memory or arithmetic.",
		InputSchema: rawSchema(`{"type":"object","properties":{"purpose":{"type":"string","enum":["film","stage","remake"],"description":"film: the whole film's totals; stage: one stage's batch; remake: a paid remake."},"requests":{"minItems":1,"maxItems":60,"type":"array","items":{"type":"object","properties":{"role":{"type":"string","enum":["sheet","master","plate","clip","extension","score"],"description":"purpose film only: what the item is; the tool picks its model."},"kind":{"type":"string","enum":["image","video","audio"],"description":"stage and remake: the generation's kind."},"model":{"type":"string","description":"stage and remake: the model."},"params":{"type":"object","additionalProperties":{},"description":"stage and remake: the params the matching generate tool takes, without model."},"count":{"type":"integer","minimum":1,"maximum":60,"description":"How many jobs of this item."},"seconds":{"type":"number","exclusiveMinimum":0,"description":"purpose film: the length of a clip, an extension or the score."}},"required":["count"]}},"resolutions":{"minItems":1,"maxItems":3,"type":"array","items":{"type":"string","enum":["480p","720p","1080p"]},"description":"Price every video request at each of these resolutions."},"style":{"type":"string","enum":["live-action","phone","feature-3d","hyperreal-3d","doll-3d","crochet","claymation","paper-diorama","pixel-art","paper-collage","ink-cartoon"],"description":"purpose film: the film's style id."},"narration":{"type":"boolean"},"song":{"type":"boolean"},"drama_ads_id":{"description":"The drama's drama_ads_id from an earlier call. Without it this call starts the drama."},"preset_id":{"type":"string","maxLength":200}},"required":["purpose","requests"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in service.DramaQuoteInput
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			quote, err := svc.QuoteDrama(ctx, user, in)
			if err != nil {
				return toolError(err)
			}
			return toolJSON(quote, ""), nil
		})

	server.AddTool(&mcp.Tool{Name: "get_workflow_instructions", Title: "Load a workflow", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Load 'drama-ads' when the user selected /drama-ads (micro drama ad), 'ugc-video' for /ugc-video, 'short-drama' for /short-drama (a short drama episode from a script or an idea), 'promo-reel' for /promo-reel (a finished talking-presenter reel, from an idea to the edited video), 'story-animation' for /story-animation (a faceless what-if short drawn in code), and 'viral' for /viral (one video remade shot for shot from a reference video the user gives). Call with NO argument to list available workflows. Call with a workflow name to load that workflow's full SKILL.md plus the list of files readable via get_workflow_bundle_file.",
		InputSchema: rawSchema(`{"type":"object","properties":{"workflow":{"type":"string","minLength":1,"description":"Workflow name. Omit to list all available workflows."}}}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var in struct {
				Workflow string `json:"workflow"`
			}
			_ = json.Unmarshal(req.Params.Arguments, &in)
			if strings.TrimSpace(in.Workflow) == "" {
				all, err := svc.ListWorkflows()
				if err != nil {
					return toolError(err)
				}
				list := all[:0]
				for _, wf := range all {
					if mcpWorkflowAllowed(ctx, wf.Name) {
						list = append(list, wf)
					}
				}
				return toolJSON(map[string]any{"workflows": list}, ""), nil
			}
			if !mcpWorkflowAllowed(ctx, in.Workflow) {
				return toolError(fmt.Errorf("没有这个工作流：%s", strings.TrimSpace(in.Workflow)))
			}
			res, err := svc.WorkflowInstructions(strings.TrimSpace(in.Workflow))
			if err != nil {
				return toolError(err)
			}
			// 不回 StructuredContent：有的客户端（Claude Code）有它就不读正文，等于没拿到说明书。
			paths := make([]string, 0, len(res.AvailablePaths))
			for _, path := range res.AvailablePaths {
				if !strings.HasSuffix(path, ".mp3") {
					paths = append(paths, path)
				}
			}
			text := "Workflow: " + res.Workflow + ".\nLoad detailed files with get_workflow_bundle_file.\n\n---\n" + res.Content + "\n\n---\nFiles in this workflow:\n" + strings.Join(paths, "\n")
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
		})

	server.AddTool(&mcp.Tool{Name: "get_workflow_bundle_file", Title: "Read a workflow file", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Read a text file or directory from a workflow's resource folder. Use this after get_workflow_instructions when the SKILL.md requires a template, reference, or script file.",
		InputSchema: rawSchema(`{"type":"object","properties":{"workflow":{"type":"string","minLength":1},"path":{"type":"string","minLength":1,"description":"Path INSIDE that workflow folder, e.g. 'references/clips.md'. Use paths listed by get_workflow_instructions."},"include_contents":{"type":"boolean","description":"For directory paths, include the content of every file under that directory."}},"required":["workflow","path"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var in struct {
				Workflow        string `json:"workflow"`
				Path            string `json:"path"`
				IncludeContents bool   `json:"include_contents"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			if !mcpWorkflowAllowed(ctx, in.Workflow) {
				return toolError(fmt.Errorf("没有这个工作流：%s", strings.TrimSpace(in.Workflow)))
			}
			res, err := svc.WorkflowBundleFile(in.Workflow, in.Path, in.IncludeContents)
			if err != nil {
				return toolError(err)
			}
			if res.Kind == "file" {
				result := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("Bundle file %s/%s (%d bytes):\n\n%s", res.Workflow, res.Path, res.Size, res.Content)}}}
				return result, nil
			}
			return toolJSON(res, ""), nil
		})

	stageOrGallery := func(name, title, description string, max int) {
		server.AddTool(&mcp.Tool{Name: name, Title: title, Meta: mcpWidgetToolMeta("Loading…", "Shown"), Description: description,
			InputSchema: rawSchema(`{"type":"object","properties":{"stage":{"type":"string","maxLength":60,"description":"The stage's name, as the approval question names it."},"jobs":` + fmt.Sprintf(jobsSchema, max) + `,"pick":{"type":"boolean","description":"With labels: put a button under each result that sends its label back to the chat as the user's choice."},"drama_ads_id":{"description":"The drama_ads_id get_drama_ads_config returned for this film."}},"required":["jobs"]}`)},
			func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				user, err := mcpUser(ctx)
				if err != nil {
					return nil, err
				}
				var in struct {
					Stage string                `json:"stage"`
					Jobs  []service.WorkflowJob `json:"jobs"`
					Pick  bool                  `json:"pick"`
				}
				var named struct {
					Jobs []struct {
						Label string `json:"label"`
					} `json:"jobs"`
				}
				if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
					return toolError(err)
				}
				_ = json.Unmarshal(req.Params.Arguments, &named)
				if len(in.Jobs) == 0 || len(in.Jobs) > max {
					return toolError(fmt.Errorf("jobs must hold 1-%d items", max))
				}
				generations := []*service.OpenAPIGeneration{}
				labels := []string{}
				compare := false
				for i, job := range in.Jobs {
					id, err := svc.ResolveWorkflowJobID(user, job.JobID)
					if err != nil {
						continue
					}
					if g, err := svc.OpenAPIGeneration(ctx, user, id); err == nil {
						label := ""
						if i < len(named.Jobs) {
							label = strings.TrimSpace(named.Jobs[i].Label)
						}
						compare = compare || label != ""
						generations = append(generations, g)
						labels = append(labels, label)
					}
				}
				statuses := svc.WorkflowJobStatuses(ctx, user, in.Jobs)
				summary := fmt.Sprintf("%s: %d jobs shown to the user.", firstNonEmptyString(in.Stage, "Generations"), len(statuses))
				result := withPreviews(svc, user, toolJSON(map[string]any{"stage": in.Stage, "jobs": statuses}, summary), generations...)
				// 卡片只认 generations，少了它会一直停在 Loading；正文保持原样。
				cards, _ := mcpWidgetData(generations...)["generations"].([]map[string]any)
				for i := range cards {
					if i < len(labels) && labels[i] != "" {
						cards[i]["label"] = labels[i]
					}
				}
				structured := map[string]any{"stage": in.Stage, "jobs": statuses, "generations": cards}
				// 带名字的一组并排显示，方便比较；pick 时每项下面有按钮，点了把名字发回对话。
				if compare {
					structured["compare"] = true
					structured["pick"] = in.Pick
				}
				result.StructuredContent = structured
				return result, nil
			})
	}
	stageOrGallery("ads_studio_story_stage", "Drama stage", "Show one stage of a /drama-ads film as one grid: pass the stage name and the indexed jobs the batch tools returned; call it once right after each send, as the last call before the approval question; never show_generation_by_ids for a stage.", 24)
	stageOrGallery("show_generation_by_ids", "Show generations", "Render exactly 1-60 requested generation jobs in one gallery, ordered by index. Use once every jobs_wait group is terminal. Pass the complete indexed set collected from the batch tools. To let the user compare candidates, give each job a label: the results then sit side by side under their labels, and with pick true each gets a button that sends its label back as the user's choice.", 60)

	server.AddTool(&mcp.Tool{Name: "show_result", Title: "Show final video", Meta: mcpWidgetToolMeta("Loading…", "Shown"),
		Description: "Display a final completed video with preview and download. Call after verifying the final export. Include a nonempty action string, optionally meta as any JSON object, and media_id (a confirmed owned video). Never pass a job ID, local path or unfinished render.",
		InputSchema: rawSchema(`{"type":"object","properties":{"media_id":{"type":"string","description":"Confirmed owned video media_id."},"action":{"type":"string","minLength":1,"description":"Required action label, such as microdrama_film or short_drama."},"preset":{"type":"string","maxLength":200,"description":"The command that made it, such as /short-drama."},"meta":{"type":"object","additionalProperties":{}}},"required":["action","media_id"],"additionalProperties":false}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				MediaID string `json:"media_id"`
				Action  string `json:"action"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			results := svc.ConfirmMediaUploads(user, []string{in.MediaID})
			if len(results) == 0 || results[0].Status != "confirmed" {
				return toolError(errors.New("media_id is not a confirmed upload"))
			}
			result := toolJSON(map[string]any{"action": in.Action, "media_id": in.MediaID, "type": results[0].Type, "url": results[0].URL}, "The film is shown to the user. Its link: "+results[0].URL)
			// 结果卡片只认 generations，少了它会一直停在 Loading；正文保持原样。
			card := map[string]any{"status": "succeeded", "outputs": []map[string]any{{"type": firstNonEmptyString(results[0].Type, "video"), "url": results[0].URL}}}
			if base, _ := ctx.Value(mcpBaseKey{}).(string); strings.HasPrefix(base, "https://") {
				card["webUrl"] = strings.TrimRight(base, "/") + "/studio"
			}
			result.StructuredContent = map[string]any{"action": in.Action, "media_id": in.MediaID, "type": results[0].Type, "url": results[0].URL, "generations": []map[string]any{card}}
			return result, nil
		})

	for _, kind := range []string{"image", "video", "audio"} {
		kind := kind
		description := fmt.Sprintf("Estimate the credit cost of one %s generation request. Takes the same `params` object as generate_%s_batch items: `params.model` is required. Submits no job; a `get_cost` flag and a `run_id` in params are accepted and change nothing. `params` may also be {\"ref\": \"sandbox:<path>#<pointer>\"} naming one request's params in a sandbox JSON file. Returns credits (credits_each × count); a model this site cannot price yet returns unavailable.", kind, kind)
		if kind == "audio" {
			description += " Speech priced per second is estimated from the text in params.prompt (or params.duration when given); the final charge follows the actual audio length."
		}
		server.AddTool(&mcp.Tool{Name: "estimate_" + kind + "_cost", Title: "Estimate " + kind + " cost", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
			Description: description,
			InputSchema: rawSchema(`{"type":"object","properties":{"params":{"type":"object","additionalProperties":{},"description":"The request's params, as the generate tool takes them."}},"required":["params"]}`)},
			func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				user, err := mcpUser(ctx)
				if err != nil {
					return nil, err
				}
				var in struct {
					Params map[string]any `json:"params"`
				}
				if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
					return toolError(err)
				}
				quote, err := svc.EstimateWorkflowCost(ctx, user, kind, in.Params)
				if err != nil {
					return toolError(err)
				}
				return toolJSON(quote, quoteCostText(quote)), nil
			})
	}

	server.AddTool(&mcp.Tool{Name: "register_result", Title: "Save final film",
		Description: "Save one verified final video to the user's OmniMuse history: kind short_drama for the final film of a /short-drama episode, kind onetake for the final reel of /promo-reel or /onetake, kind story_animation for the final video of /story-animation. Pass the confirmed final video media_id and, when the run has one, run_id. It links the existing video without copying files, generating or charging credits. Call it once per final video, after media_confirm. Never pass URLs, local paths, job IDs, drafts or takes. On timeout repeat the same inputs.",
		InputSchema: rawSchema(`{"type":"object","properties":{"kind":{"type":"string","enum":["short_drama","onetake","story_animation"]},"media_id":{"type":"string","minLength":1,"description":"Confirmed final video media_id."},"run_id":{"type":"string","maxLength":200},"folder_id":{"type":"string","maxLength":200}},"required":["kind","media_id"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				Kind    string `json:"kind"`
				MediaID string `json:"media_id"`
				RunID   string `json:"run_id"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			results := svc.ConfirmMediaUploads(user, []string{in.MediaID})
			if len(results) == 0 || results[0].Status != "confirmed" {
				return toolError(errors.New("media_id is not a confirmed upload"))
			}
			if results[0].Type != "" && results[0].Type != "video" {
				return toolError(errors.New("media_id is not a video"))
			}
			return toolJSON(map[string]any{"ok": true, "kind": in.Kind, "media_id": in.MediaID, "run_id": in.RunID, "url": results[0].URL}, "Saved to the user's OmniMuse library."), nil
		})

	server.AddTool(&mcp.Tool{Name: "ads_studio_story_presets", Title: "Drama cards", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "The micro drama catalog: its styles and story cards (id, title, preview). Use once when the user named a card by its title and its id is not already in this conversation.",
		InputSchema: rawSchema(`{"type":"object","properties":{}}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			catalog, err := svc.DramaCardCatalog()
			if err != nil {
				return toolError(err)
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(catalog)}}}, nil
		})

	server.AddTool(&mcp.Tool{Name: "ads_studio_story_recipe", Title: "Drama card recipe",
		Description: "The recipe the director follows for one micro drama card of ads_studio_story_presets: its film prompt, screenplay when it has one, style, settings and its product, person and place. Call it once when the user picked a card for /drama-ads, then direct the film with the drama-ads workflow. A singing ad card is not a micro drama: its instructions name the command to follow in place of the workflow. It starts no generation and costs nothing.",
		InputSchema: rawSchema(`{"type":"object","properties":{"preset_id":{"type":"string","minLength":1,"description":"The card's id."},"product_id":{"type":"string","description":"Optional product id (not used on OmniMuse: give the product as a photo or in words)."}},"required":["preset_id"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			var in struct {
				PresetID string `json:"preset_id"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			recipe, err := svc.DramaCardRecipe(user, in.PresetID)
			if err != nil {
				return toolError(err)
			}
			return toolJSON(recipe, ""), nil
		})

	server.AddTool(&mcp.Tool{Name: "ads_studio_list_avatars", Title: "Saved people", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "The people saved in the user's OmniMuse character library, each with an id, a name and a preview_url to import with media_import_url as that character's face photo.",
		InputSchema: rawSchema(`{"type":"object","properties":{"size":{"type":"integer"},"user_cursor":{"type":"string"},"preset_cursor":{"type":"string"}}}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			avatars, err := svc.DramaAvatars(ctx, user)
			if err != nil {
				return toolError(err)
			}
			return toolJSON(map[string]any{"avatars": avatars, "has_more": false}, ""), nil
		})

	server.AddTool(&mcp.Tool{Name: "models_explore", Title: "Model details", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Read one model's options: action get with model (for example seedance_2_5) returns its modes, resolutions, durations and reference roles.",
		InputSchema: rawSchema(`{"type":"object","properties":{"action":{"type":"string","enum":["get"]},"model":{"type":"string"}},"required":["model"]}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var in struct {
				Model string `json:"model"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return toolError(err)
			}
			info, err := svc.WorkflowModelInfo(ctx, in.Model)
			if err != nil {
				return toolError(err)
			}
			return toolJSON(info, ""), nil
		})

	server.AddTool(&mcp.Tool{Name: "balance", Title: "Balance", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Get the user's available credits.", InputSchema: rawSchema(`{"type":"object","properties":{}}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, err := mcpUser(ctx)
			if err != nil {
				return nil, err
			}
			account, err := svc.OpenAPIAccount(ctx, user)
			if err != nil {
				return toolError(err)
			}
			return toolJSON(account, ""), nil
		})
}
