package app

// tack2ai 的 SeedAudio 只收 1–30 秒的 MP3 / WAV 参考音频；太长或其他格式的先剪成 MP3 再送，用户不用自己处理。

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	tack2aiAudioProtocol        = "tack2ai-audio"
	seedAudioReferenceMaxMs     = 30_000
	seedAudioReferenceCutSecond = 29
)

var seedAudioReferenceCuts sync.Map

func (s *Service) prepareSeedAudioReferences(ctx context.Context, userID string, input *canvasGenerationInput) error {
	if input == nil || input.Mode != "audio" || strings.TrimSpace(input.Config.InterfaceType) != tack2aiAudioProtocol {
		return nil
	}
	// 人声分离的音频是原片，不是参考音色，不能剪。
	if options, ok := input.Metadata["specialtyOptions"].(map[string]any); ok {
		if mode := strings.TrimSpace(stringValue(options["audioMode"])); mode != "" && mode != "audio_generation" {
			return nil
		}
	}
	for index := range input.ReferenceAudios {
		reference := &input.ReferenceAudios[index]
		resourceID := arkPrivateAssetResourceID(*reference)
		if resourceID == "" {
			continue
		}
		cutID, err := s.seedAudioReference(ctx, userID, resourceID)
		if err != nil {
			return err
		}
		if cutID != resourceID {
			*reference = providerMedia{ID: cutID, Name: reference.Name, Type: "audio/mpeg", MimeType: "audio/mpeg", Role: reference.Role, SlotKey: reference.SlotKey, StorageKey: "resource:" + cutID, URL: "/api/resources/" + cutID + "/file"}
		}
	}
	return nil
}

// seedAudioReferenceReady 按 ffprobe 的格式和时长判断能不能原样送出。
func seedAudioReferenceReady(format string, durationMs int64) bool {
	return (format == "mp3" || format == "wav") && durationMs > 0 && durationMs <= seedAudioReferenceMaxMs
}

func (s *Service) seedAudioReference(ctx context.Context, userID, resourceID string) (string, error) {
	key := userID + ":" + resourceID
	if cached, ok := seedAudioReferenceCuts.Load(key); ok {
		return cached.(string), nil
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return resourceID, nil
	}
	stream, err := s.OpenResourceRange(userID, resourceID, "")
	if err != nil {
		return "", fmt.Errorf("读取参考音频失败：%w", err)
	}
	defer stream.Body.Close()
	dir, err := os.MkdirTemp("", "seed-audio-ref-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out.mp3")
	file, err := os.Create(in)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(file, stream.Body)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	workCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	format, durationMs := probeAudioFormat(workCtx, in)
	if seedAudioReferenceReady(format, durationMs) {
		seedAudioReferenceCuts.Store(key, resourceID)
		return resourceID, nil
	}
	if durationMs > 0 && durationMs < 1000 {
		return "", errors.New("参考音频太短，请用 2 到 30 秒的录音")
	}
	if err := cutSeedAudioReference(workCtx, in, out); err != nil {
		return "", err
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return "", err
	}
	_, cutMs := probeAudioFormat(workCtx, out)
	size := int64(len(data))
	day, err := s.reserveUserUploadQuota(userID, size)
	if err != nil {
		return "", err
	}
	cut, stored, err := s.storeResource(userID, "audio", fmt.Sprintf("voice-%s.mp3", resourceID), "audio/mpeg", size, 0, 0, cutMs, bytes.NewReader(data), nil, false)
	if err != nil || !stored {
		s.releaseUserUploadQuota(userID, day, size)
	} else {
		s.commitUserUploadQuota(userID, size)
	}
	if err != nil {
		return "", err
	}
	seedAudioReferenceCuts.Store(key, cut.ID)
	return cut.ID, nil
}

// cutSeedAudioReference 去掉开头的静音，取前 29 秒的声音存成 MP3；视频文件只取声音。
func cutSeedAudioReference(ctx context.Context, in, out string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", in, "-vn",
		"-af", "silenceremove=start_periods=1:start_silence=0.1:start_threshold=-50dB",
		"-t", strconv.Itoa(seedAudioReferenceCutSecond), "-ar", "44100", "-c:a", "libmp3lame", "-b:a", "192k", out)
	if _, err := cmd.CombinedOutput(); err != nil {
		return errors.New("参考音频读不出声音，请换一段 2 到 30 秒的录音")
	}
	return nil
}

func probeAudioFormat(ctx context.Context, path string) (string, int64) {
	output, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=format_name,duration", "-of", "default=noprint_wrappers=1", path).Output()
	if err != nil {
		return "", 0
	}
	format, durationMs := "", int64(0)
	for _, line := range strings.Split(string(output), "\n") {
		name, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch name {
		case "format_name":
			format = value
		case "duration":
			if seconds, err := strconv.ParseFloat(value, 64); err == nil {
				durationMs = int64(seconds * 1000)
			}
		}
	}
	return format, durationMs
}
