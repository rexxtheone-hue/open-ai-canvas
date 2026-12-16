import { useEffect, useRef, useState } from "react";
import { App } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "react-router";

import { creditNumber, creditText, paysRinggit } from "@/lib/credit-display";
import { analyzeShortDramaProject, getShortDramaProject, startShortDramaCast, startShortDramaEpisodes, updateShortDramaProject, type ShortDramaEpisode, type ShortDramaProject } from "@/services/api/short-drama";
import { readScriptFile, SCRIPT_ACCEPT } from "@/lib/short-drama/script-import";
import { useUserStore } from "@/stores/use-user-store";
import { currentLocale } from "@/lib/i18n/runtime";
import { BrandLogo } from "@/components/brand/brand-logo";
import { ArrowRight, Check, ChevronDown, ChevronLeft, Clapperboard, FileText, Layers, Loader2, RefreshCw, Share2, Sparkles } from "../studio-icons";
import { SHORT_DRAMA_RATIOS, SHORT_DRAMA_STYLES, shortDramaStyle, shortDramaStyleCover } from "./short-drama-styles";
import { ShortDramaAnalysisStep } from "./short-drama-analysis";
import { ShortDramaCastStep } from "./short-drama-cast";
import { ShortDramaEpisodesStep, ShortDramaExportModal } from "./short-drama-episodes";
import { ShortDramaAgentPanel, type ShortDramaChatTarget } from "./short-drama-agent";
import "@fontsource-variable/space-grotesk/index.css";
import "./short-drama.css";

const STEPS = [
    { id: "script", label: "剧本" },
    { id: "cast", label: "角色与场景" },
    { id: "episodes", label: "剧集" },
] as const;

function credits(micro: number) {
    const value = micro / 1_000_000;
    return paysRinggit() ? creditText(value) : creditNumber(value);
}

function RatioIcon({ ratio }: { ratio: string }) {
    const [w, h] = ratio.split(":").map(Number);
    const scale = 14 / Math.max(w, h);
    return <span className="sd-ratio-icon" style={{ width: Math.max(6, w * scale), height: Math.max(6, h * scale) }} aria-hidden />;
}

function Header({ project, step, reached, onStep, onExport }: { project: ShortDramaProject; step: string; reached: number; onStep: (id: string) => void; onExport: () => void }) {
    // 加了新的一集以后：新角色还没生成，「角色与场景」不算完成；有集还没排分镜，「剧集」不算完成（跟 Higgs 一样）。
    const entities = project.state?.cast?.entities || [];
    const castOpen = entities.some((entity) => !entity.words && (entity.kind === "character" ? entity.sheet?.status !== "succeeded" : entity.image?.status !== "succeeded"));
    const episodesOpen = (project.state?.more || []).some((slot) => slot.analysis?.status === "completed" && !slot.episode?.clips?.length);
    const open = (index: number) => (index === 1 && castOpen) || (index === 2 && episodesOpen);
    const exportReady = [project.state?.episode, ...(project.state?.more || []).map((slot) => slot.episode)].some((episode) => episode?.clips?.some((clip) => clip.take?.status === "succeeded"));
    const user = useUserStore((state) => state.user);
    const style = shortDramaStyle(project.style);
    const current = STEPS.findIndex((item) => item.id === step);
    return (
        <header className="sd-header">
            <div className="sd-header-left">
                <Link to="/studio/short-drama" className="sd-back" aria-label="返回项目列表">
                    <ChevronLeft aria-hidden />
                    <span className="sd-logo">
                        <BrandLogo theme="dark" alt="" fallback={<Clapperboard aria-hidden />} />
                    </span>
                </Link>
                <div className="sd-header-title">
                    <strong>
                        {project.title}
                        <ChevronDown aria-hidden />
                    </strong>
                    <small>
                        {project.aspectRatio}
                        <i aria-hidden />
                        {style.label}
                    </small>
                </div>
            </div>
            <nav className="sd-stepper" aria-label="制作步骤">
                {STEPS.map((item, index) => (
                    <span key={item.id} className="sd-stepper-item">
                        {index > 0 ? <span className={`sd-stepper-line${index <= current ? " is-done" : ""}`} aria-hidden /> : null}
                        <button
                            type="button"
                            className={`sd-step${index === current ? " is-active" : index <= reached ? " is-done" : ""}`}
                            aria-current={index === current ? "step" : undefined}
                            disabled={index > reached || index === current}
                            onClick={() => onStep(item.id)}
                        >
                            <span className="sd-step-num">{(index < reached || (index === reached && index !== current)) && !open(index) ? <Check aria-hidden /> : index + 1}</span>
                            {item.label}
                        </button>
                    </span>
                ))}
            </nav>
            <div className="sd-header-right">
                <button type="button" className="sd-usage" title="这个项目到目前花了多少">
                    <Layers aria-hidden />
                    用量 <b>{credits(project.usageMicrocredits)}</b>
                </button>
                <button type="button" className="sd-export" disabled={!exportReady} title="生成剧集后可以导出" onClick={onExport}>
                    <Share2 aria-hidden />
                    导出
                </button>
                <span className="sd-avatar" aria-hidden>
                    {user?.avatarUrl ? <img src={user.avatarUrl} alt="" /> : (user?.displayName || user?.username || "?").slice(0, 1).toUpperCase()}
                </span>
            </div>
        </header>
    );
}

function ScriptStep({ project, onChange }: { project: ShortDramaProject; onChange: (next: ShortDramaProject) => void }) {
    const { message } = App.useApp();
    const [text, setText] = useState(project.scriptText);
    const [saving, setSaving] = useState<"idle" | "saving" | "saved">("idle");
    const fileRef = useRef<HTMLInputElement>(null);
    const timer = useRef<number | undefined>(undefined);
    const locked = project.status !== "draft";

    const save = async (input: Parameters<typeof updateShortDramaProject>[1]) => {
        setSaving("saving");
        try {
            onChange(await updateShortDramaProject(project.id, input));
            setSaving("saved");
        } catch (cause) {
            setSaving("idle");
            message.error(cause instanceof Error ? cause.message : "保存失败");
        }
    };

    useEffect(() => () => window.clearTimeout(timer.current), []);

    const [starting, setStarting] = useState(false);
    const analyze = async () => {
        window.clearTimeout(timer.current);
        setStarting(true);
        try {
            if (text !== project.scriptText) await updateShortDramaProject(project.id, { scriptText: text });
            onChange(await analyzeShortDramaProject(project.id));
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "开始分析失败");
        } finally {
            setStarting(false);
        }
    };

    const edit = (value: string) => {
        setText(value);
        window.clearTimeout(timer.current);
        timer.current = window.setTimeout(() => void save({ scriptText: value }), 800);
    };

    const replace = async (file: File | undefined) => {
        if (!file) return;
        try {
            const scriptText = await readScriptFile(file);
            setText(scriptText);
            await save({ scriptText, scriptFileName: file.name });
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "读取剧本失败");
        }
    };

    return (
        <main className="sd-page sd-script">
            <div className="sd-page-head">
                <h1>{project.title}</h1>
                <div className="sd-page-actions">
                    <button type="button" className="sd-btn is-accent-soft" disabled title="下一阶段上线">
                        全自动生成
                        <Sparkles aria-hidden />
                    </button>
                    <button type="button" className="sd-btn is-accent" disabled={starting || !text.trim()} onClick={() => void analyze()}>
                        分析剧本
                        {starting ? <Loader2 className="sd-spin" aria-hidden /> : <ArrowRight aria-hidden />}
                    </button>
                </div>
            </div>
            <div className="sd-script-grid">
                <section className="sd-card sd-editor-card">
                    <div className="sd-file-row">
                        <span className="sd-file-icon">
                            <FileText aria-hidden />
                        </span>
                        <div className="sd-file-meta">
                            <strong>{project.scriptFileName || "剧本"}</strong>
                            <small>{saving === "saving" ? "保存中…" : "自动保存"}</small>
                        </div>
                        {locked ? null : (
                            <button type="button" className="sd-round-btn" aria-label="换一个剧本文件" title="换一个剧本文件" onClick={() => fileRef.current?.click()}>
                                <RefreshCw aria-hidden />
                            </button>
                        )}
                        <input
                            ref={fileRef}
                            type="file"
                            accept={SCRIPT_ACCEPT}
                            hidden
                            onChange={(event) => {
                                const file = event.target.files?.[0];
                                event.target.value = "";
                                void replace(file);
                            }}
                        />
                    </div>
                    <textarea className="sd-screenplay" value={text} readOnly={locked} spellCheck={false} aria-label="剧本" onChange={(event) => edit(event.target.value)} />
                </section>
                <div className="sd-side-col">
                    <section className="sd-card">
                        <h2>选择画面比例</h2>
                        <div className="sd-ratio-grid">
                            {SHORT_DRAMA_RATIOS.map((ratio) => (
                                <button key={ratio} type="button" className={`sd-ratio${project.aspectRatio === ratio ? " is-active" : ""}`} disabled={locked} aria-pressed={project.aspectRatio === ratio} onClick={() => void save({ aspectRatio: ratio })}>
                                    <RatioIcon ratio={ratio} />
                                    {ratio}
                                </button>
                            ))}
                        </div>
                    </section>
                    <section className="sd-card">
                        <h2>选择画风</h2>
                        <div className="sd-style-grid">
                            {SHORT_DRAMA_STYLES.map((style) => {
                                const active = project.style === style.id;
                                return (
                                    <button key={style.id} type="button" className={`sd-style${active ? " is-active" : ""}`} disabled={locked} aria-pressed={active} onClick={() => void save({ style: style.id })}>
                                        <span className="sd-style-art" style={{ background: `linear-gradient(165deg, ${style.tint}, #0b0b0c 85%)` }}>
                                            <img src={shortDramaStyleCover(style.id)} alt="" loading="lazy" />
                                            {active ? (
                                                <span className="sd-style-check">
                                                    <Check aria-hidden />
                                                </span>
                                            ) : null}
                                        </span>
                                        <strong>{style.label}</strong>
                                    </button>
                                );
                            })}
                        </div>
                    </section>
                </div>
            </div>
        </main>
    );
}

function projectBusy(project?: ShortDramaProject) {
    if (!project) return false;
    if (project.status === "analyzing") return true;
    const state = project.state;
    if (state?.chat?.running || state?.edit?.status === "running") return true;
    const running = (gen?: { status?: string }) => gen?.status === "queued" || gen?.status === "running" || gen?.status === "waiting";
    const episodeBusy = (episode?: ShortDramaEpisode) => Boolean(episode && (episode.status === "planning" || (episode.clips || []).some((clip) => running(clip.take) || (clip.extra || []).some(running))));
    for (const slot of state?.more || []) {
        if (slot.analysis?.status === "running" || slot.edit?.status === "running" || episodeBusy(slot.episode)) return true;
    }
    const cast = state?.cast;
    if (!cast) return false;
    if (cast.status === "preparing") return true;
    if (episodeBusy(state?.episode)) return true;
    if (cast.entities.some((entity) => entity.voice?.sampleStatus === "making" || entity.voice?.candidates?.some((candidate) => candidate.status === "designing"))) return true;
    return cast.entities.some((entity) => [entity.face, entity.outfit, entity.sheet, entity.image].some(running));
}

/** Short Drama Studio 项目页：整页布局，顶部三步导航，右边 Agent 栏，对应 Higgs 的 /short-drama/:id。 */
export default function ShortDramaProjectPage() {
    const { message } = App.useApp();
    const { projectId = "" } = useParams();
    const queryClient = useQueryClient();
    const [agentOpen, setAgentOpen] = useState(true);
    const [chatTarget, setChatTarget] = useState<ShortDramaChatTarget | null>(null);
    const [exporting, setExporting] = useState(false);
    const [view, setView] = useState<string | null>(null);
    const query = useQuery({
        queryKey: ["short-drama", "project", projectId],
        queryFn: ({ signal }) => getShortDramaProject(projectId, signal),
        refetchInterval: (current) => (projectBusy(current.state.data) ? 3000 : false),
    });
    const project = query.data;
    const projectLocale = project ? project.state?.locale || "" : null;

    useEffect(() => {
        if (projectLocale === null || projectLocale === currentLocale) return;
        void updateShortDramaProject(projectId, { locale: currentLocale }).catch(() => undefined);
    }, [projectId, projectLocale]);

    useEffect(() => {
        document.documentElement.classList.add("studio-active");
        return () => document.documentElement.classList.remove("studio-active");
    }, []);

    if (!project) {
        return (
            <div className="sd-root sd-loading">
                {query.isError ? (
                    <p>
                        找不到这个项目。<Link to="/studio/short-drama">回到项目列表</Link>
                    </p>
                ) : (
                    <Loader2 className="sd-spin" aria-label="加载中" />
                )}
            </div>
        );
    }
    const phase = project.phase === "cast" || project.phase === "episodes" ? project.phase : "script";
    const reached = STEPS.findIndex((item) => item.id === phase);
    const step = view && STEPS.findIndex((item) => item.id === view) <= reached ? view : phase;
    const setProject = (next: ShortDramaProject) => queryClient.setQueryData(["short-drama", "project", projectId], next);
    const run = async (call: () => Promise<ShortDramaProject>) => {
        try {
            setProject(await call());
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        }
    };
    const editInChat = (target: ShortDramaChatTarget) => {
        setChatTarget(target);
        setAgentOpen(true);
    };
    const withAgent = project.status !== "draft";
    return (
        <div className={`sd-root${withAgent ? " has-agent" : ""}`}>
            <Header project={project} step={step} reached={reached} onStep={(id) => setView(id === phase ? null : id)} onExport={() => setExporting(true)} />
            <div className="sd-body">
                <div className="sd-main">
                    {project.status === "draft" ? (
                        <ScriptStep project={project} onChange={setProject} />
                    ) : step === "episodes" ? (
                        <ShortDramaEpisodesStep project={project} onChange={setProject} onEditInChat={editInChat} />
                    ) : step === "cast" ? (
                        <ShortDramaCastStep project={project} onChange={setProject} onEditInChat={editInChat} onContinue={() => (phase === "episodes" ? setView(null) : void run(() => startShortDramaEpisodes(project.id)))} />
                    ) : (
                        <ShortDramaAnalysisStep project={project} onChange={setProject} onContinue={() => (phase === "script" ? void run(() => startShortDramaCast(project.id)) : setView("cast"))} />
                    )}
                </div>
                {withAgent && agentOpen ? (
                    <ShortDramaAgentPanel project={project} screen={step} onChange={setProject} target={chatTarget} onClearTarget={() => setChatTarget(null)} onCollapse={() => setAgentOpen(false)} />
                ) : null}
                {withAgent && !agentOpen ? (
                    <button type="button" className="sd-agent-fab" onClick={() => setAgentOpen(true)}>
                        <span className="sd-agent-dot">
                            <BrandLogo theme="dark" alt="" fallback={<Clapperboard aria-hidden />} />
                        </span>
                        Agent
                    </button>
                ) : null}
            </div>
            {exporting ? <ShortDramaExportModal project={project} onChange={setProject} onClose={() => setExporting(false)} /> : null}
        </div>
    );
}
