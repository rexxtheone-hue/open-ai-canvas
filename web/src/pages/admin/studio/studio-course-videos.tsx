import { useState } from "react";
import { App, Button, Popconfirm, Progress } from "antd";
import { useQuery } from "@tanstack/react-query";

import { formatBytes, formatDuration } from "@/lib/image-utils";
import { COURSE_LESSONS } from "@/pages/course/course-shared";
import { listAdminCourseVideos, setAdminCourseVideo } from "@/services/api/course";
import { uploadResourceFile } from "@/services/api/resources";

const MAX_BYTES = 2 * 1024 * 1024 * 1024;

const slotLabel = (slot: string) => (slot === "intro" ? "介绍视频（没报名的人看这条）" : `第 ${slot} 堂 · ${COURSE_LESSONS[Number(slot) - 1]?.title || ""}`);

/** 课程视频：介绍视频登录后都能看，10 堂课只有报名的账号能看。视频存在平台自己的存储里，单个文件不超过 2 GB。 */
export function StudioCourseVideosPanel() {
    const { message } = App.useApp();
    const query = useQuery({ queryKey: ["admin", "course-videos"], queryFn: async () => (await listAdminCourseVideos()).videos });
    const [busy, setBusy] = useState<{ slot: string; percent: number } | null>(null);

    const save = async (slot: string, file: File | null) => {
        setBusy({ slot, percent: 0 });
        try {
            let resourceId = "";
            if (file) {
                if (file.type !== "video/mp4" && file.type !== "video/webm") throw new Error("课程视频需要是 MP4 或 WebM");
                if (file.size >= MAX_BYTES) throw new Error("单个视频不能超过 2 GB");
                const resource = await uploadResourceFile(file, "video", { fileName: file.name }, (uploaded, total) => setBusy({ slot, percent: total > 0 ? Math.floor((uploaded / total) * 100) : 0 }));
                resourceId = resource.id;
            }
            await setAdminCourseVideo(slot, resourceId);
            await query.refetch();
            message.success(file ? "视频已上线" : "视频已移除");
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "保存失败");
        } finally {
            setBusy(null);
        }
    };

    return (
        <div className="grid gap-3">
            {query.isError ? <div className="text-sm text-red-500">读取失败，请刷新页面</div> : null}
            {(query.data || []).map((video) => (
                <div key={video.slot} className="flex items-center gap-4 rounded-xl border border-foreground/10 p-3">
                    <div className="h-[72px] w-32 shrink-0 overflow-hidden rounded-lg bg-foreground/5">{video.url ? <video src={video.url} className="h-full w-full object-cover" preload="metadata" muted /> : null}</div>
                    <div className="min-w-0 flex-1">
                        <div className="truncate font-medium">{slotLabel(video.slot)}</div>
                        <div className="mt-1 text-xs text-foreground/50">
                            {busy?.slot === video.slot ? (
                                <Progress percent={busy.percent} size="small" className="max-w-xs" />
                            ) : video.resourceId ? (
                                [video.durationMs ? formatDuration(video.durationMs) : "", formatBytes(video.size || 0)].filter(Boolean).join(" · ") || "已上传"
                            ) : (
                                "还没上传"
                            )}
                        </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                        {video.url ? (
                            <Button size="small" href={video.url} target="_blank" rel="noreferrer">
                                预览
                            </Button>
                        ) : null}
                        <label className={busy ? "cursor-default opacity-50" : "cursor-pointer"}>
                            <span className="inline-flex h-7 items-center rounded-lg bg-foreground/10 px-3 text-xs">{video.resourceId ? "换一个" : "上传视频"}</span>
                            <input
                                type="file"
                                className="sr-only"
                                accept="video/mp4,video/webm"
                                disabled={Boolean(busy)}
                                onChange={(event) => {
                                    const file = event.target.files?.[0];
                                    event.target.value = "";
                                    if (file) void save(video.slot, file);
                                }}
                            />
                        </label>
                        {video.resourceId ? (
                            <Popconfirm title="移除这条视频？" okText="移除" cancelText="取消" onConfirm={() => void save(video.slot, null)}>
                                <Button size="small" danger disabled={Boolean(busy)}>
                                    移除
                                </Button>
                            </Popconfirm>
                        ) : null}
                    </div>
                </div>
            ))}
        </div>
    );
}
