import { http } from "@/services/api/request";
import type { StudioWork } from "@/services/api/studio";

// AI Studio 自有的角色库、对话模式和导演模式。数据只属于 Studio，与画布不互通。

/** 「角色与世界」资产库的类型：角色、物体、背景、风格。 */
export type StudioAssetKind = "character" | "object" | "background" | "style";

export type StudioCharacter = {
    id: string;
    name: string;
    kind?: StudioAssetKind;
    description: string;
    imageResourceIds: string[];
    voiceName?: string;
    updatedAt: string;
};

export type StudioCharacterInput = Pick<StudioCharacter, "name" | "description" | "imageResourceIds"> & { voiceName?: string; kind?: StudioAssetKind };

export function listStudioCharacters() {
    return http.get<{ items: StudioCharacter[] }>("/studio/characters");
}

export function saveStudioCharacter(id: string | undefined, input: StudioCharacterInput) {
    return id ? http.put<StudioCharacter>(`/studio/characters/${encodeURIComponent(id)}`, input) : http.post<StudioCharacter>("/studio/characters", input);
}

export function deleteStudioCharacter(id: string) {
    return http.delete<{ deleted: boolean }>(`/studio/characters/${encodeURIComponent(id)}`);
}

export function lookupStudioWorks(ids: string[], signal?: AbortSignal) {
    return http.post<{ works: StudioWork[] }>("/studio/works/lookup", { ids }, { signal });
}

export type StudioChatSession = { id: string; mode: "chat" | "director"; storyId?: string; title: string; createdAt: string; updatedAt: string };

export type StudioChatMessage<Action = unknown, Attachment = unknown> = {
    id: string;
    role: "user" | "assistant";
    content: string;
    actions?: Action[];
    attachments?: Attachment[];
    taskId?: string;
    createdAt: string;
    updatedAt: string;
};

export type StudioChatInput<Action = unknown, Attachment = unknown> = { role: "user" | "assistant"; content: string; actions?: Action[]; attachments?: Attachment[]; taskId?: string };

export function listStudioChats(mode: "chat" | "director" = "chat") {
    return http.get<{ items: StudioChatSession[] }>("/studio/chats", { params: { mode } });
}

export function createStudioChat(title = "") {
    return http.post<StudioChatSession>("/studio/chats", { title });
}

export function getStudioChat<Action = unknown, Attachment = unknown>(id: string, signal?: AbortSignal) {
    return http.get<{ session: StudioChatSession; messages: Array<StudioChatMessage<Action, Attachment>> }>(`/studio/chats/${encodeURIComponent(id)}`, { signal });
}

export function renameStudioChat(id: string, title: string) {
    return http.patch<StudioChatSession>(`/studio/chats/${encodeURIComponent(id)}`, { title });
}

export function deleteStudioChat(id: string) {
    return http.delete<{ deleted: boolean }>(`/studio/chats/${encodeURIComponent(id)}`);
}

export function appendStudioChatMessage<Action = unknown, Attachment = unknown>(sessionId: string, input: StudioChatInput<Action, Attachment>) {
    return http.post<StudioChatMessage<Action, Attachment>>(`/studio/chats/${encodeURIComponent(sessionId)}/messages`, input);
}

export function updateStudioChatActions<Action = unknown, Attachment = unknown>(sessionId: string, messageId: string, actions: Action[]) {
    return http.put<StudioChatMessage<Action, Attachment>>(`/studio/chats/${encodeURIComponent(sessionId)}/messages/${encodeURIComponent(messageId)}/actions`, { actions });
}

export type StudioStorySummary = {
    id: string;
    title: string;
    ratio: string;
    durationSeconds: number;
    status: string;
    renderTaskId?: string;
    createdAt: string;
    updatedAt: string;
};

export type StudioScene = { id: string; storyId: string; sort: number; title: string; description: string };

export type StudioShot = {
    id: string;
    storyId: string;
    sceneId: string;
    sort: number;
    durationSeconds: number;
    fields?: Record<string, unknown>;
    activeImageVersionId?: string;
    activeVideoVersionId?: string;
    activeVoiceVersionId?: string;
};

export type StudioShotVersion = { id: string; shotId: string; storyId: string; kind: "image" | "video" | "audio"; taskId: string; createdAt: string; work?: StudioWork };

export type StudioStoryRender = { taskId: string; status: string; resourceId?: string; durationMs?: number; error?: string; progress?: number };

export type StudioStory = StudioStorySummary & {
    brief?: Record<string, unknown>;
    memory?: Record<string, unknown>;
    settings?: Record<string, unknown>;
    sessionId?: string;
    scenes: StudioScene[];
    shots: StudioShot[];
    versions: StudioShotVersion[];
    render?: StudioStoryRender;
};

export type StudioStoryInput = {
    title: string;
    ratio: string;
    durationSeconds: number;
    brief?: Record<string, unknown>;
    memory?: Record<string, unknown>;
    settings?: Record<string, unknown>;
    status?: string;
};

export type StudioScenePlanInput = { id?: string; title: string; description: string; shots: Array<{ id?: string; durationSeconds: number; fields: Record<string, unknown> }> };

export type StudioShotPatch = {
    durationSeconds?: number;
    fields?: Record<string, unknown>;
    activeImageVersionId?: string;
    activeVideoVersionId?: string;
    activeVoiceVersionId?: string;
};

export function listStudioStories() {
    return http.get<{ items: StudioStorySummary[] }>("/studio/stories");
}

export function createStudioStory(input: StudioStoryInput) {
    return http.post<StudioStory>("/studio/stories", input);
}

export function getStudioStory(id: string, signal?: AbortSignal) {
    return http.get<StudioStory>(`/studio/stories/${encodeURIComponent(id)}`, { signal });
}

export function updateStudioStory(id: string, input: StudioStoryInput) {
    return http.put<StudioStory>(`/studio/stories/${encodeURIComponent(id)}`, input);
}

export function deleteStudioStory(id: string) {
    return http.delete<{ deleted: boolean }>(`/studio/stories/${encodeURIComponent(id)}`);
}

export function replaceStudioStoryPlan(id: string, scenes: StudioScenePlanInput[]) {
    return http.put<StudioStory>(`/studio/stories/${encodeURIComponent(id)}/plan`, { scenes });
}

export function patchStudioShot(storyId: string, shotId: string, patch: StudioShotPatch) {
    return http.patch<StudioStory>(`/studio/stories/${encodeURIComponent(storyId)}/shots/${encodeURIComponent(shotId)}`, patch);
}

export function addStudioShotVersion(storyId: string, shotId: string, kind: "image" | "video" | "audio", taskId: string) {
    return http.post<StudioStory>(`/studio/stories/${encodeURIComponent(storyId)}/shots/${encodeURIComponent(shotId)}/versions`, { kind, taskId });
}

export function setStudioStoryRender(storyId: string, taskId: string) {
    return http.put<StudioStory>(`/studio/stories/${encodeURIComponent(storyId)}/render`, { taskId });
}

export type StudioUpload = {
    id: string;
    resourceId: string;
    kind: "image" | "video" | "audio";
    name: string;
    mimeType: string;
    width?: number;
    height?: number;
    durationMs?: number;
    createdAt: string;
    /** studio：在 Studio 上传；canvas：AI Canvas「资产」里的素材（要在 Canvas 里删除）。 */
    source?: "studio" | "canvas";
};

export function listStudioUploads(kind?: "image" | "video" | "audio", signal?: AbortSignal) {
    return http.get<{ items: StudioUpload[] }>("/studio/uploads", { params: { kind }, signal });
}

export function registerStudioUpload(resourceId: string, name: string) {
    return http.post<StudioUpload>("/studio/uploads", { resourceId, name });
}

export function deleteStudioUpload(id: string) {
    return http.delete<{ deleted: boolean }>(`/studio/uploads/${encodeURIComponent(id)}`);
}

export type StudioVoiceSource = "record" | "upload";

export type StudioVoice = {
    id: string;
    name: string;
    source: StudioVoiceSource;
    resourceId: string;
    description: string;
    mimeType: string;
    durationMs?: number;
    lastUsedAt?: string | null;
    createdAt: string;
    /** 已付费保留到 ElevenLabs，可以给 ElevenLabs 文字转语音用。 */
    elevenLabs?: boolean;
};

export function listStudioVoices(signal?: AbortSignal) {
    return http.get<{ items: StudioVoice[]; elevenLabsKeepMicrocredits?: number }>("/studio/voices", { signal });
}

export function createStudioVoice(input: { name: string; source: StudioVoiceSource; resourceId: string; description?: string }) {
    return http.post<StudioVoice>("/studio/voices", input);
}

/** 一次性收费，把声音保留到 ElevenLabs；失败会自动退回积分。 */
export function keepStudioVoiceOnElevenLabs(id: string) {
    return http.post<StudioVoice>(`/studio/voices/${encodeURIComponent(id)}/elevenlabs`, {}, { timeout: 120_000 });
}

export function renameStudioVoice(id: string, name: string) {
    return http.patch<{ updated: boolean }>(`/studio/voices/${encodeURIComponent(id)}`, { name });
}

export function markStudioVoiceUsed(id: string) {
    return http.post<{ updated: boolean }>(`/studio/voices/${encodeURIComponent(id)}/use`, {});
}

export function deleteStudioVoice(id: string) {
    return http.delete<{ deleted: boolean }>(`/studio/voices/${encodeURIComponent(id)}`);
}

export type StudioFeedbackCategory = "bug" | "idea" | "billing" | "other";
export type StudioSiteContentKey = "support" | "terms" | "privacy";
export type StudioSiteContent = Record<StudioSiteContentKey, string>;

export type StudioFeedback = {
    id: string;
    userId: string;
    username: string;
    category: StudioFeedbackCategory;
    content: string;
    contact: string;
    page: string;
    status: "open" | "done";
    createdAt: string;
};

export function submitStudioFeedback(input: { category: StudioFeedbackCategory; content: string; contact?: string; page?: string }) {
    return http.post<{ id: string }>("/studio/feedback", input);
}

export function getStudioSiteContent(signal?: AbortSignal) {
    return http.get<StudioSiteContent>("/studio/site-content", { signal });
}

export function listAdminStudioFeedback(status?: "open" | "done", signal?: AbortSignal) {
    return http.get<{ items: StudioFeedback[] }>("/admin/studio/feedback", { params: { status }, signal });
}

export function setAdminStudioFeedbackStatus(id: string, status: "open" | "done") {
    return http.patch<{ updated: boolean }>(`/admin/studio/feedback/${encodeURIComponent(id)}`, { status });
}

export function saveAdminStudioSiteContent(key: StudioSiteContentKey, content: string) {
    return http.put<{ saved: boolean }>(`/admin/studio/site-content/${key}`, { content });
}

export type StudioAssistantLog = {
    id: string;
    userId: string;
    username: string;
    conversationId: string;
    page: string;
    locale: string;
    question: string;
    answer: string;
    tools: string;
    ticket: boolean;
    error: string;
    model: string;
    durationMs: number;
    createdAt: string;
};

export type StudioAssistantLogStats = { questions: number; users: number; failed: number; tickets: number };

export type StudioAssistantLogQuery = { q?: string; conversationId?: string; kind?: "all" | "failed" | "ticket"; days?: number; page?: number; pageSize?: number };

export function listAdminStudioAssistantLogs(params: StudioAssistantLogQuery, signal?: AbortSignal) {
    return http.get<{ items: StudioAssistantLog[]; total: number; stats: StudioAssistantLogStats }>("/admin/studio/assistant-logs", { params, signal });
}
