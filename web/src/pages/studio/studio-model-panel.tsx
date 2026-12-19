import { useMemo, useState } from "react";
import { AudioLines, ChevronRight, Film, ImagePlus, Search, X } from "./studio-icons";
import { modelCapabilityConfigFor } from "@/lib/model-capabilities";
import { isDoubaoAudioConfig } from "@/lib/audio-generation";

import { ModelIcon } from "@/components/model-picker";
import { compatibleModelInGroup, groupModelsByDisplayName, modelCompatibilityError, seedAudioReferenceLimits, type ModelRequirements } from "@/lib/model-selection";
import { modelDisplayName, modelOptionName, resolveModelChannel, selectableModelsByCapability, type AiConfig } from "@/stores/use-config-store";
import type { StudioKind } from "@/services/api/studio";
import { studioModelChips } from "./studio-model-chips";

function studioModelCost(config: AiConfig, model: string) {
    return resolveModelChannel(config, model).modelCosts?.find((item) => item.model === modelOptionName(model));
}

/** Studio 里模型的主名称：后台填的「渠道展示名」更具体（如 Wan 3.0 Prime），没填时用显示名称。 */
export function studioModelTitle(config: AiConfig, model: string) {
    if (!model) return "";
    return studioModelCost(config, model)?.channelLabel?.trim() || modelDisplayName(config, model) || model;
}

/** 自建渠道的同名模型用渠道名称区分；系统渠道不显示。 */
function studioModelChannelName(config: AiConfig, model: string) {
    const channel = resolveModelChannel(config, model);
    return channel.scope === "system" ? "" : channel.name || "";
}

function studioModelDescription(config: AiConfig, model: string) {
    return studioModelCost(config, model)?.description?.trim() || "";
}

/** 模型最多能放几张参考图、几段参考视频和音频，用和素材槽一样的图标显示。 */
function studioModelReferences(config: AiConfig, model: string, kind: StudioKind) {
    const profile = modelCapabilityConfigFor(config, model);
    const doubaoAudio = kind === "audio" && isDoubaoAudioConfig({ ...config, model, audioModel: model });
    const references = kind === "video" ? profile.video?.references : kind === "image" ? profile.image?.references : doubaoAudio ? seedAudioReferenceLimits(model) : undefined;
    if (!references) return [];
    const items = [
        { key: "image", label: "参考图片", count: references.maxImages, Icon: ImagePlus },
        { key: "video", label: "参考视频", count: "maxVideos" in references ? Number(references.maxVideos) : 0, Icon: Film },
        { key: "audio", label: "参考音频", count: "maxAudios" in references ? Number(references.maxAudios) : 0, Icon: AudioLines },
    ];
    return items.filter((item) => typeof item.count === "number" && item.count > 0);
}

/** 面板里的模型卡片：图标 + 「模型」+ 名称，点开右侧模型面板。 */
export function StudioModelCard({ config, model, open, onToggle }: { config: AiConfig; model: string; open: boolean; onToggle: () => void }) {
    return (
        <button type="button" className="studio-model-card" aria-expanded={open} aria-label="选择模型" onClick={onToggle}>
            <span className="studio-model-icon"><ModelIcon config={config} model={model} /></span>
            <span className="studio-model-card-text"><small>模型</small><b>{model ? studioModelTitle(config, model) : "后台还没有可用的模型"}{studioModelChannelName(config, model) ? <em className="studio-model-channel"> · {studioModelChannelName(config, model)}</em> : null}</b></span>
            <ChevronRight aria-hidden />
        </button>
    );
}

/**
 * 模型面板：覆盖作品库区域，每行显示能力标签和价格。
 * 同名模型的多条线路合成一行，选择时按当前素材挑兼容的线路；不兼容的整行置灰并说明原因。
 */
export function StudioModelPanel({
    config,
    kind,
    value,
    requirements,
    filter,
    onChange,
    onClose,
}: {
    config: AiConfig;
    kind: StudioKind;
    value: string;
    requirements: ModelRequirements;
    filter?: (model: string) => boolean;
    onChange: (model: string) => void;
    onClose: () => void;
}) {
    const [query, setQuery] = useState("");
    const groups = useMemo(() => {
        const models = selectableModelsByCapability(config, kind).filter((model) => !filter || filter(model));
        return groupModelsByDisplayName(config, models);
    }, [config, filter, kind]);
    const keyword = query.trim().toLowerCase();
    const visible = keyword ? groups.filter((group) => group.models.some((model) => `${group.label} ${studioModelTitle(config, model)} ${studioModelDescription(config, model)}`.toLowerCase().includes(keyword))) : groups;

    return (
        <aside className="studio-model-panel" aria-label="选择模型">
            <div className="studio-switcher-head">
                <strong>模型</strong>
                <label className="studio-search is-compact">
                    <Search aria-hidden />
                    <input value={query} placeholder="搜索模型" aria-label="搜索模型" onChange={(event) => setQuery(event.target.value)} />
                </label>
                <button type="button" className="studio-icon-button" aria-label="关闭" onClick={onClose}><X aria-hidden /></button>
            </div>
            <div className="studio-model-scroll">
                {visible.length ? null : <p className="studio-hint">{groups.length ? "没有找到相关模型" : "后台还没有支持这个工具的模型"}</p>}
                {visible.map((group) => {
                    const target = compatibleModelInGroup(config, group.models, requirements, value) || group.models[0];
                    const reason = modelCompatibilityError(config, target, requirements);
                    const selected = group.models.includes(value);
                    const chips = studioModelChips(config, target, kind);
                    const references = studioModelReferences(config, target, kind);
                    return (
                        <button
                            key={group.key}
                            type="button"
                            className="studio-model-row"
                            aria-pressed={selected}
                            disabled={Boolean(reason) && !selected}
                            title={reason || undefined}
                            onClick={() => {
                                onChange(target);
                                onClose();
                            }}
                        >
                            <span className="studio-model-icon"><ModelIcon config={config} model={target} /></span>
                            <span className="studio-model-row-main">
                                <b>{studioModelTitle(config, target) || group.label}{studioModelChannelName(config, target) ? <em className="studio-model-channel"> · {studioModelChannelName(config, target)}</em> : null}{(studioModelCost(config, target)?.tags || []).map((tag, index) => <span key={`${tag.text}-${index}`} className="studio-model-tag" data-color={tag.color}>{tag.text}</span>)}</b>
                                {references.length ? (
                                    <small className="studio-model-references" aria-label={references.map((item) => `${item.label}最多 ${item.count}`).join("，")}>
                                        {references.map(({ key, label, count, Icon }) => (
                                            <span key={key} title={`${label}最多 ${count}`}><Icon aria-hidden />×{count}</span>
                                        ))}
                                    </small>
                                ) : null}
                                {reason ? <small className="is-warn">{reason}</small> : null}
                            </span>
                            <span className="studio-model-chips">
                                {chips.map((chip) => <i key={chip}>{chip}</i>)}
                            </span>
                        </button>
                    );
                })}
            </div>
        </aside>
    );
}
