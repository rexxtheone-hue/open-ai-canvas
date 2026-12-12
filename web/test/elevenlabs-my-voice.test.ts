import { expect, test } from "bun:test";

import { audioVoiceLabelForConfig, normalizeAudioVoiceForConfig } from "@/lib/audio-generation";
import { defaultConfig, type AiConfig } from "@/stores/use-config-store";

const config = {
    ...defaultConfig,
    model: "el::elevenlabs_tts",
    audioModel: "el::elevenlabs_tts",
    channels: [{ id: "el", name: "ElevenLabs", baseUrl: "https://x.example", apiKey: "k", apiFormat: "openai", models: ["elevenlabs_tts"], modelCosts: [{ model: "elevenlabs_tts", capability: "audio", protocol: "tencent-mps-elevenlabs-tts", billingMode: "per_second", unitPriceMicrocredits: 660000 }] }],
} as unknown as AiConfig;

test("保留到 ElevenLabs 的本人声音不会被换成默认音色", () => {
    expect(normalizeAudioVoiceForConfig(config, "my-voice:abc")).toBe("my-voice:abc");
    expect(audioVoiceLabelForConfig(config, "my-voice:abc")).toBe("我的声音");
    expect(normalizeAudioVoiceForConfig(config, "unknown")).not.toBe("unknown");
});
