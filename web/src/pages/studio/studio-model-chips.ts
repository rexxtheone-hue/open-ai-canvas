import { modelCapabilityConfigFor } from "@/lib/model-capabilities";
import type { AiConfig } from "@/stores/use-config-store";
import type { StudioKind } from "@/services/api/studio";

function highest(values: string[]) {
    return (values.filter(Boolean).at(-1) || "").replace(/^(\d+)k$/i, "$1K");
}

function range(values: string[]) {
    const clean = values.filter(Boolean);
    if (!clean.length) return "";
    return clean.length === 1 ? clean[0] : `${clean[0]}-${clean[clean.length - 1]}`;
}

/** 模型列表上的能力标签：最高分辨率、时长，读模型能力配置。参考素材数量另用图标显示。 */
export function studioModelChips(config: AiConfig, model: string, kind: StudioKind) {
    const profile = modelCapabilityConfigFor(config, model);
    const chips: string[] = [];
    if (kind === "video" && profile.video) {
        const video = profile.video;
        const resolution = highest(video.resolutions.map((value) => value.toLowerCase().replace(/^(\d+)$/, "$1p")));
        if (resolution) chips.push(resolution);
        const duration = video.duration.selection === "enum" ? range((video.duration.values || []).map(String)) : video.duration.min && video.duration.max ? `${video.duration.min}-${video.duration.max}` : "";
        if (duration) chips.push(`${duration}s`);
    }
    if (kind === "image" && profile.image) {
        const image = profile.image;
        if (image.resolution.supported) {
            const resolution = highest(image.resolution.values.filter((value) => value !== "auto"));
            if (resolution) chips.push(resolution);
        }
        if (image.maxOutputs > 1) chips.push(`最多 ${image.maxOutputs} 张`);
    }
    return chips;
}
