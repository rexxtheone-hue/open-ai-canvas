import { Popover } from "antd";
import type { ReactNode } from "react";

import type { StudioMedia } from "@/services/api/studio";
import { splitStudioMentions, studioMentionTarget } from "./studio-mentions";

export type MentionPreviewSource = { kind: "image" | "video" | "audio"; src: string; name?: string };

/** 鼠标移到 @图片1 等标记上时显示的素材预览：图片显示缩略图，视频显示首帧，音频显示文件名。 */
export function MentionPreview({ token, source }: { token: string; source: MentionPreviewSource }) {
    return (
        <div className="studio-mention-preview">
            {source.kind === "image" && source.src ? <img src={source.src} alt="" /> : null}
            {source.kind === "video" && source.src ? <video src={`${source.src}#t=0.1`} muted playsInline preload="metadata" /> : null}
            {source.kind === "audio" ? <span className="studio-mention-preview-audio" aria-hidden>♪</span> : null}
            <span className="studio-mention-preview-label">
                <b>{token}</b>
                {source.name ? <small>{source.name}</small> : null}
            </span>
        </div>
    );
}

/** 作品用过的参考素材按标记找出对应那一个：@图片2 是第二张图片。 */
export function workMentionSource(references: StudioMedia[] | undefined, token: string, mediaSrc: (media: StudioMedia) => string): MentionPreviewSource | null {
    const target = studioMentionTarget(token);
    if (!target || !references?.length) return null;
    const media = references.filter((item) => item.kind === target.kind)[target.index - 1];
    if (!media) return null;
    return { kind: target.kind, src: mediaSrc(media), name: media.name };
}

/** 显示提示词：标记高亮，鼠标移上去预览对应的参考素材。 */
export function StudioPromptText({ text, references, mediaSrc, className, onClick }: { text: string; references?: StudioMedia[]; mediaSrc: (media: StudioMedia) => string; className?: string; onClick?: (event: React.MouseEvent) => void }) {
    const parts: ReactNode[] = splitStudioMentions(text).map((part, index) => {
        if (!part.mention) return <span key={index}>{part.text}</span>;
        const source = workMentionSource(references, part.text, mediaSrc);
        const chip = <mark key={index} className={`studio-mention-chip${source ? " has-preview" : ""}`}>{part.text}</mark>;
        if (!source) return chip;
        return (
            <Popover key={index} rootClassName="studio-popup" arrow={false} zIndex={1200} mouseEnterDelay={0.1} placement="top" content={<MentionPreview token={part.text} source={source} />}>
                {chip}
            </Popover>
        );
    });
    return (
        <p className={className} onClick={onClick}>
            {parts}
        </p>
    );
}
