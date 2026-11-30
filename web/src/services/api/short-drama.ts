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

export type ShortDramaGen = { job?: string; status?: "queued" | "running" | "succeeded" | "failed" | "waiting"; results?: string[]; error?: string; media?: string; picked?: string; history?: string[]; resources?: string[]; historyResources?: string[]; check?: string };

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
    voice?: ShortDramaVoice;
    age?: string;
    ageOf?: string;
    depicts?: string[];
    waiting?: string;
    voiceFrom?: string;
    noVoice?: boolean;
};

export type ShortDramaVoice = {
    candidates?: { task?: string; status: "designing" | "ready" | "failed"; voiceId?: string; preview?: string; previewUrl?: string; error?: string }[];
    picked?: string;
    sampleStatus?: "making" | "ready" | "failed";
    sample?: string;
    sampleUrl?: string;
    sampleSeconds?: number;
    error?: string;
};

export type ShortDramaCast = { status: "preparing" | "ready" | "failed"; error?: string; startedAt: string; rounds: number; entities: ShortDramaCastEntity[] };

export type ShortDramaClip = { n: number; extends?: number; after?: number; scene?: string; title?: string; seconds: number; prompt?: string; cast?: string[]; params?: Record<string, unknown>; take?: ShortDramaGen; extra?: ShortDramaGen[]; cost?: number; takes?: string[]; takeResources?: string[] };

export type ShortDramaEpisodeSettings = { model: string; quality: string; count: number };

export type ShortDramaEpisode = { settings: ShortDramaEpisodeSettings; status: "planning" | "planned" | "failed"; error?: string; startedAt: string; rounds: number; title?: string; synopsis?: string; clips: ShortDramaClip[]; musicQuote?: number };

export type ShortDramaChatAction = { id: string; kind: string; target: string; field?: string; title: string; detail?: string; cost: number; status: "pending" | "approved" | "stopped" | "done" | "failed"; error?: string };

export type ShortDramaChatMessage = { id: string; role: "user" | "assistant" | "note"; text: string; entity?: string; steps?: { label: string }[]; action?: ShortDramaChatAction; seconds?: number; createdAt: string };

export type ShortDramaChat = { running: boolean; autoRun: boolean; messages: ShortDramaChatMessage[] };

export type ShortDramaFilm = { id: string; kind: "original" | "edit" | "export"; number?: number; kinds?: string[]; model?: string; resource?: string; url?: string; seconds?: number; createdAt: string };

export type ShortDramaEdit = { status: "idle" | "running" | "failed"; task?: string; error?: string; kinds?: string[]; films?: ShortDramaFilm[]; selected?: string; export?: ShortDramaFilm; notes?: string[] };

export type ShortDramaEpisodeSlot = { number: number; title: string; synopsis?: string; script: string; analysis?: ShortDramaAnalysis; plan?: ShortDramaPlan; episode?: ShortDramaEpisode; edit?: ShortDramaEdit; createdAt: string };

export type ShortDramaState = { locale?: string; notice?: string; analysis?: ShortDramaAnalysis; cast?: ShortDramaCast; episode?: ShortDramaEpisode; chat?: ShortDramaChat; edit?: ShortDramaEdit; plan?: ShortDramaPlan; more?: ShortDramaEpisodeSlot[] };

export type ShortDramaProject = ShortDramaProjectSummary & { scriptText: string; state?: ShortDramaState };

export type ShortDramaProjectInput = Partial<{ title: string; aspectRatio: string; style: string; scriptText: string; scriptFileName: string; locale: string }>;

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

export function addShortDramaEpisode(id: string, input: { title?: string; script?: string; retry?: number; continue?: boolean }) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/episodes/add`, input);
}

export function stopShortDramaAnalysis(id: string) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/analyze/stop`);
}

export function startShortDramaCast(id: string) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/cast`);
}

export type ShortDramaCastAction = { entity?: string; action: "faces" | "pick" | "sheet" | "image" | "all" | "voices" | "voice" | "voice_import"; resource?: string; voiceId?: string };

export function actShortDramaCast(id: string, action: ShortDramaCastAction) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/cast/act`, action);
}

export function startShortDramaEpisodes(id: string, episode?: number) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/episodes`, { episode: episode || 1 });
}

export type ShortDramaEpisodeAction = { episode?: number; action: "generate" | "regenerate" | "use" | "settings" | "replan"; clip?: number; take?: string; model?: string; quality?: string; count?: number };

export function actShortDramaEpisode(id: string, action: ShortDramaEpisodeAction) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/episodes/act`, action);
}

export function sendShortDramaChat(id: string, input: { text?: string; entity?: string; screen?: string; autoRun?: boolean }) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/chat`, input);
}

export function decideShortDramaChat(id: string, action: string, approve: boolean) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/chat/decide`, { action, approve });
}

export function startShortDramaEdit(id: string, input: { episode?: number; task: "edit" | "original" | "export" | "select"; kinds?: string[]; film?: string; subtitleLanguage?: string }) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/edit`, input);
}

export function stopShortDramaWork(id: string) {
    return http.post<ShortDramaProject>(`/short-drama/projects/${encodeURIComponent(id)}/stop`);
}
