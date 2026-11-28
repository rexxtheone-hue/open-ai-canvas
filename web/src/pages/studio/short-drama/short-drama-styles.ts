// 15 种画风，id 与 short-drama 说明书 styles.md 一致；顺序照 Higgs 的选择页。
export type ShortDramaStyle = { id: string; label: string; kind: "live" | "2d" | "3d"; fits: string; tint: string };

export function shortDramaStyleCover(id: string) {
    return `/short-drama/styles/${id}.webp`;
}

export const SHORT_DRAMA_STYLES: ShortDramaStyle[] = [
    { id: "realism_cinematic", label: "电影写实", kind: "live", fits: "任何故事，默认", tint: "#3a4250" },
    { id: "kdrama", label: "青春成长", kind: "live", fits: "校园、初恋、青春和家庭", tint: "#5a6b4a" },
    { id: "k_drama", label: "韩剧", kind: "live", fits: "都市恋爱、职场、财阀", tint: "#6a4f5c" },
    { id: "romcom", label: "浪漫喜剧", kind: "live", fits: "轻松的恋爱和喜剧", tint: "#7a5a46" },
    { id: "nineties", label: "90 年代", kind: "live", fits: "发生在 90 年代的故事", tint: "#6b5a3a" },
    { id: "dark_academia", label: "暗黑学院", kind: "live", fits: "哥特、悬疑、古堡和老学校", tint: "#3d3326" },
    { id: "anime", label: "日系动漫", kind: "2d", fits: "动作、奇幻、校园恋爱", tint: "#4a5a8a" },
    { id: "painted_25d", label: "2.5D", kind: "2d", fits: "温柔奇幻、童话、安静的剧情", tint: "#5a7a7a" },
    { id: "furry", label: "动物拟人", kind: "3d", fits: "动物角色", tint: "#7a6a4a" },
    { id: "classic_3d", label: "经典 3D", kind: "3d", fits: "喜剧、家庭和冒险", tint: "#4a6a8a" },
    { id: "painterly_3d", label: "绘画感 3D", kind: "3d", fits: "史诗奇幻、蒸汽朋克", tint: "#6a4a3a" },
    { id: "cgi", label: "CGI 仙侠", kind: "3d", fits: "仙侠、修仙、宫廷和奇幻爱情", tint: "#5a4a7a" },
    { id: "noir_3d", label: "黑色 3D", kind: "3d", fits: "犯罪、复仇、暗黑华丽", tint: "#2a2a35" },
    { id: "classic_2d", label: "经典 2D", kind: "2d", fits: "家庭、歌舞、经典冒险", tint: "#7a5a5a" },
    { id: "painterly_2d", label: "绘画感 2D", kind: "2d", fits: "民间故事、诗意或历史故事", tint: "#6a6a4a" },
];

export const SHORT_DRAMA_RATIOS = ["9:16", "21:9", "16:9", "4:3", "3:4", "1:1"] as const;

export function shortDramaStyle(id: string) {
    return SHORT_DRAMA_STYLES.find((style) => style.id === id) || SHORT_DRAMA_STYLES[0];
}
