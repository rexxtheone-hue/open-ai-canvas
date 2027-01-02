import { useState } from "react";
import { App, Button } from "antd";
import { useQueryClient } from "@tanstack/react-query";

import { StudioToolThumb } from "@/pages/studio/studio-tool-thumb";
import { STUDIO_QUICK_STARTS } from "@/pages/studio/studio-quickstarts";
import { STUDIO_TOOLS } from "@/pages/studio/studio-tools";
import { CAMERA_MOVES, cameraMoveCoverId } from "@/pages/studio/studio-prompt-tools";
import { Camera, Globe } from "@/pages/studio/studio-icons";
import { useStudioToolCovers } from "@/pages/studio/use-studio-tool-meta";
import { resourceIdFromStorageKey } from "@/services/api/resources";
import { setAdminStudioToolCover } from "@/services/api/studio";
import { uploadMediaFile } from "@/services/file-storage";
import { uploadImage } from "@/services/image-storage";

const SITE_SLOTS = [
    ...Array.from({ length: 6 }, (_, index) => ({ id: `site-hero-${index + 1}`, label: `首屏轮播 ${index + 1}` })),
    ...Array.from({ length: 20 }, (_, index) => ({ id: `site-gallery-${index + 1}`, label: `作品墙 ${index + 1}` })),
    { id: "site-compare-seedance", label: "模型对比 · Seedance" },
    { id: "site-compare-kling", label: "模型对比 · Kling" },
    { id: "site-compare-wan", label: "模型对比 · Wan" },
    ...[
        ["create-video", "生成视频"],
        ["replace-character", "换角色"],
        ["lip-sync", "对口型"],
        ["edit-video", "编辑视频"],
        ["extend-video", "延长视频"],
        ["motion-sync", "动作模仿"],
        ["video-upscale", "视频高清"],
    ].map(([tool, label]) => ({ id: `site-video-${tool}`, label: `视频 · ${label}` })),
    ...[
        ["create-image", "生成图片"],
        ["edit-image", "改图"],
        ["relight", "重新打光"],
        ["replace-background", "换背景"],
        ["expand-image", "扩图"],
        ["multi-view", "多角度"],
        ["face-swap", "换脸"],
        ["image-upscale", "图片高清"],
    ].map(([tool, label]) => ({ id: `site-imagetool-${tool}`, label: `图片 · ${label}` })),
    ...[
        ["product-ad", "产品广告"],
        ["ugc", "真人口播"],
        ["food", "餐饮探店"],
        ["real-estate", "房地产看房"],
        ["brand-film", "品牌短片"],
        ["short-drama", "短剧"],
    ].map(([genre, label]) => ({ id: `site-case-${genre}`, label: `应用场景 · ${label}` })),
    { id: "site-final", label: "收尾画面" },
    ...["Personal IP", "Story Animation", "UGC Video", "Short Drama", "Drama Ads", "Viral Remake"].map((label, index) => ({ id: `site-course-${index + 1}`, label: `课程页 · ${label}（竖屏 9:16）` })),
    ...[
        ["promo-reel", "Promo Reel"],
        ["story-animation", "Story Animation"],
        ["ugc-video", "UGC Video"],
        ["short-drama", "Short Drama"],
        ["drama-ads", "Drama Ads"],
        ["viral", "Viral Remake"],
    ].flatMap(([slug, label]) => Array.from({ length: 10 }, (_, index) => ({ id: `agent-${slug}-${index + 1}`, label: `${label} Studio 作品 ${index + 1}（竖屏 9:16）` }))),
];

/**
 * 工具封面：在工具列表、网格和侧栏固定区显示，建议 1:1。快速开始封面：首页和 AI 导演的行业海报卡片，建议 4:3 竖构图偏上。
 * 支持图片、GIF 和 3–6 秒的 MP4 / WebM（静音循环播放，最大 20 MB），做出像 OpenArt 那样会动的缩略图。
 */
export function StudioToolCoversPanel() {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const covers = useStudioToolCovers();
    const [busy, setBusy] = useState("");

    const save = async (toolId: string, file: File | undefined | null) => {
        setBusy(toolId);
        try {
            let resourceId = "";
            if (file) {
                const video = file.type === "video/mp4" || file.type === "video/webm";
                if (!video && !file.type.startsWith("image/")) throw new Error("封面需要是图片、GIF 或 MP4 / WebM 视频");
                if (file.size > 20 * 1024 * 1024) throw new Error("封面文件不能超过 20 MB，视频建议 3–6 秒");
                resourceId = resourceIdFromStorageKey((video ? await uploadMediaFile(file, "video") : await uploadImage(file)).storageKey);
                if (!resourceId) throw new Error("封面没有保存到云端，请稍后重试");
            }
            await setAdminStudioToolCover(toolId, resourceId);
            await queryClient.invalidateQueries({ queryKey: ["studio", "tool-covers"] });
            message.success(file ? "封面已更新" : "已恢复默认封面");
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "保存失败");
        } finally {
            setBusy("");
        }
    };

    const entries = [
        ...STUDIO_QUICK_STARTS.map((item) => ({ id: item.coverId, label: `快速开始 · ${item.label}`, tool: { ...STUDIO_TOOLS[0], id: item.coverId, label: item.label, icon: item.icon, gradient: item.gradient } })),
        ...STUDIO_TOOLS.map((tool) => ({ id: tool.id, label: tool.label, tool })),
        ...CAMERA_MOVES.map((move) => ({ id: cameraMoveCoverId(move.value), label: `运镜 · ${move.label}`, tool: { ...STUDIO_TOOLS[0], id: cameraMoveCoverId(move.value), label: move.label, icon: Camera, gradient: ["#1f2937", "#4b5563"] as [string, string] } })),
        // 官网首页的轮播、作品墙和收尾画面；没设置时首页退回工具封面和平台作品图。
        ...SITE_SLOTS.map((slot) => ({ id: slot.id, label: `官网 · ${slot.label}`, tool: { ...STUDIO_TOOLS[0], id: slot.id, label: slot.label, icon: Globe, gradient: ["#1f2937", "#4b5563"] as [string, string] } })),
    ];
    return (
        <div className="grid gap-3" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(220px, 1fr))" }}>
            {entries.map(({ id, label, tool }) => (
                <div key={id} className="flex items-center gap-3 rounded-xl border border-foreground/10 p-3">
                    <StudioToolThumb tool={tool} cover={covers[tool.id]} size={64} />
                    <div className="min-w-0 flex-1">
                        <div className="truncate font-medium">{label}</div>
                        <div className="mt-2 flex gap-2">
                            <label className="cursor-pointer">
                                <span className="inline-flex h-7 items-center rounded-lg bg-foreground/10 px-3 text-xs">{busy === tool.id ? "上传中…" : "上传封面"}</span>
                                <input type="file" className="sr-only" accept="image/png,image/jpeg,image/webp,image/gif,video/mp4,video/webm" disabled={Boolean(busy)} onChange={(event) => { void save(tool.id, event.target.files?.[0]); event.target.value = ""; }} />
                            </label>
                            {covers[tool.id] ? <Button size="small" disabled={Boolean(busy)} onClick={() => void save(tool.id, null)}>恢复默认</Button> : null}
                        </div>
                    </div>
                </div>
            ))}
        </div>
    );
}
