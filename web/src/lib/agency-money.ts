export const MICROCREDITS_PER_RINGGIT = 100_000_000;

export const toRinggit = (microcredits: number) => microcredits / MICROCREDITS_PER_RINGGIT;
export const fromRinggit = (value: number) => Math.round(value * MICROCREDITS_PER_RINGGIT);

/** 金额写成 RM1,234.50；不足一仙的保留到四位。 */
export function ringgitText(microcredits: number, maximumFractionDigits = 4) {
    const value = toRinggit(microcredits);
    return `${value < 0 ? "-" : ""}RM${Math.abs(value).toLocaleString("en-MY", { minimumFractionDigits: 2, maximumFractionDigits })}`;
}

const OPERATION_LABELS: Record<string, string> = { reference_to_video: "全能参考", extend: "视频续写", video_edit: "视频编辑", lip_sync: "对口型", motion_transfer: "动作同步", video_upscale: "视频高清", dubbing: "视频配音翻译", video_sfx: "视频配音效", video_matting: "视频抠像", text_to_image: "文生图", image_to_image: "图生图", text_to_video: "文生视频", image_to_video: "图生视频" };
const known = (value?: string) => (value && value !== "*" ? value : "");

/** 一个计费规格的写法，例如「720P · 有参考视频」。 */
export function agencySpecLabel(selector: Record<string, string> | null | undefined, showPlain = false) {
    const item = selector || {};
    const size = known(item.vquality) || known(item.resolution) || known(item.imageResolution);
    const parts = [
        OPERATION_LABELS[known(item.operation)] || known(item.operation),
        size === "2160p" ? "4K" : size.toUpperCase(),
        known(item.quality),
        item.videoInput === "true" ? "有参考视频" : item.videoInput === "false" && showPlain ? "没有参考视频" : "",
        item.videoGenerateAudio === "false" ? "无声" : "",
    ];
    return parts.filter(Boolean).join(" · ") || "全部规格";
}

/** 最近十二个月，最新在前，格式 2026-12。 */
export function recentMonths(count = 12, now = new Date()) {
    return Array.from({ length: count }, (_, index) => {
        const date = new Date(now.getFullYear(), now.getMonth() - index, 1);
        return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}`;
    });
}
