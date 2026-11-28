import { http } from "@/services/api/request";

// Short Drama Studio：剧本 → 分析 → 角色与场景 → 剧集。

export type ShortDramaProjectSummary = {
    id: string;
    title: string;
    aspectRatio: string;
    style: string;
    language: string;
    scriptFileName: string;
    status: string;
    phase: string;
    usageMicrocredits: number;
    posterUrl: string;
    createdAt: string;
    updatedAt: string;
};

export type ShortDramaStep = { key: string; label: string; status: "waiting" | "running" | "done" };

export type ShortDramaAnalysis = {
    status: "running" | "completed" | "failed" | "stopped";
    steps: ShortDramaStep[];
    overview: { teaser?: string; genre?: string; tone?: string; tropes?: string[]; setting?: string; timePeriod?: string };
    note?: string;
    error?: string;
    startedAt: string;
    finishedAt?: string;
    rounds: number;
};

export type ShortDramaPlanEntity = { id?: string; name?: string; [key: string]: unknown };

export type ShortDramaPlan = {
    title?: string;
    look?: string;
    characters?: ShortDramaPlanEntity[];
    locations?: ShortDramaPlanEntity[];
    props?: ShortDramaPlanEntity[];
    scenes?: ShortDramaPlanEntity[];
    clips?: { n: number; scene?: string; seconds?: number; [key: string]: unknown }[];
    [key: string]: unknown;
};

export type ShortDramaGen = { job?: string; status?: "queued" | "running" | "succeeded" | "failed"; results?: string[]; error?: string; media?: string; picked?: string; history?: string[]; resources?: string[]; historyResources?: string[] };

export type ShortDramaCastEntity = {
    id: string;
    kind: "character" | "location" | "prop";
    name: string;
    role?: string;
    description?: string;
    drawn?: boolean;
    words?: boolean;
    face?: ShortDramaGen;
    outfit?: ShortDramaGen;
    sheet?: ShortDramaGen;
    image?: ShortDramaGen;
};

export type ShortDramaCast = { status: "preparing" | "ready" | "failed"; error?: string; startedAt: string; rounds: number; entities: ShortDramaCastEntity[] };

export type ShortDramaClip = { n: number; scene?: string; title?: string; seconds: number; prompt?: string; cast?: string[]; params?: Record<string, unknown>; take?: ShortDramaGen; takes?: string[]; takeResources?: string[] };

export type ShortDramaEpisode = { status: "planning" | "planned" | "failed"; error?: string; startedAt: string; rounds: number; title?: string; synopsis?: string; clips: ShortDramaClip[] };

export type ShortDramaState = { analysis?: ShortDramaAnalysis; cast?: ShortDramaCast; episode?: ShortDramaEpisode; plan?: ShortDramaPlan };

export type ShortDramaProject = ShortDramaProjectSummary & { scriptText: string; state?: ShortDramaState };

export type ShortDramaProjectInput = Partial<{ title: string; aspectRatio: string; style: string; scriptText: string; scriptFileName: string }>;

export function listShortDramaProjects() {
    return http.get<{ items: ShortDramaProjectSummary[] }>("/short-drama/projects");
}

export function createShortDramaProject(input: ShortDramaProjectInput) {
    return http.post<ShortDramaProject>("/short-drama/projects", input);
}

export function getShortDramaProject(id: string, signal?: AbortSignal) {
    return http.get<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}`, { signal });
}

export function updateShortDramaProject(id: string, input: ShortDramaProjectInput) {
    return http.patch<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}`, input);
}

export function deleteShortDramaProject(id: string) {
    return http.delete<{ deleted: boolean }>(`/short-drama/projects/${encodeURIComponent(id)}`);
}

export function analyzeShortDramaProject(id: string) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/analyze`);
}

export function stopShortDramaAnalysis(id: string) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/analyze/stop`);
}

export function startShortDramaCast(id: string) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/cast`);
}

export type ShortDramaCastAction = { entity?: string; action: "faces" | "pick" | "sheet" | "image" | "all"; resource?: string };

export function actShortDramaCast(id: string, action: ShortDramaCastAction) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/cast/act`, action);
}

export function startShortDramaEpisodes(id: string) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/episodes`);
}

export type ShortDramaEpisodeAction = { action: "generate" | "regenerate" | "use"; clip?: number; take?: string };

export function actShortDramaEpisode(id: string, action: ShortDramaEpisodeAction) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/episodes/act`, action);
}
