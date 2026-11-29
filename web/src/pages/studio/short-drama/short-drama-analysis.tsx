import { useEffect, useMemo, useRef, useState } from "react";
import { App } from "antd";

import { translateKnownText } from "@/lib/i18n/runtime";
import { readScriptFile, SCRIPT_ACCEPT } from "@/lib/short-drama/script-import";
import { addShortDramaEpisode, analyzeShortDramaProject, stopShortDramaAnalysis, updateShortDramaProject, type ShortDramaAnalysis, type ShortDramaPlan, type ShortDramaPlanEntity, type ShortDramaProject } from "@/services/api/short-drama";
import { SHORT_DRAMA_STYLES, shortDramaStyle, shortDramaStyleCover } from "./short-drama-styles";
import { ArrowRight, Check, ChevronDown, Loader2, Pause, Pencil, Plus, RotateCcw, Upload, UserRound } from "../studio-icons";

const ANALYSIS_ESTIMATE_SECONDS = 9 * 60;
const EPISODE_ESTIMATE_SECONDS = 6 * 60;

function entityName(entity: ShortDramaPlanEntity) {
    const value = entity.name || entity.display_name || entity.title || entity.id || "";
    return String(value);
}

function initials(name: string) {
    const words = name.replace(/[^\p{L}\p{N} ]/gu, " ").trim().split(/\s+/).filter(Boolean);
    if (words.length === 0) return "?";
    if (words.length === 1) return Array.from(words[0]).slice(0, 1).join("").toUpperCase();
    return (Array.from(words[0])[0] + Array.from(words[1])[0]).toUpperCase();
}

function useNow(active: boolean) {
    const [now, setNow] = useState(() => Date.now());
    useEffect(() => {
        if (!active) return;
        const timer = window.setInterval(() => setNow(Date.now()), 1000);
        return () => window.clearInterval(timer);
    }, [active]);
    return now;
}

function EntityGroup({ title, items, square }: { title: string; items: ShortDramaPlanEntity[]; square?: boolean }) {
    if (!items.length) return null;
    return (
        <section className="sd-block">
            <div className="sd-block-head">
                {title} <span>{items.length}</span>
            </div>
            <div className="sd-entity-row">
                {items.map((item, index) => {
                    const name = entityName(item);
                    return (
                        <span key={`${name}-${index}`} className="sd-entity">
                            <span className={`sd-entity-mark${square ? " is-square" : ""}`}>{initials(name)}</span>
                            {name}
                        </span>
                    );
                })}
            </div>
        </section>
    );
}

type Episode = { number: number; title: string; script: string; plan?: ShortDramaPlan; analysis?: ShortDramaAnalysis };

function uniqueEntities(plans: (ShortDramaPlan | undefined)[], key: "characters" | "locations" | "props") {
    const seen = new Set<string>();
    const out: ShortDramaPlanEntity[] = [];
    for (const plan of plans) {
        for (const entity of plan?.[key] || []) {
            const id = String(entity.id || entityName(entity));
            if (seen.has(id)) continue;
            seen.add(id);
            out.push(entity);
        }
    }
    return out;
}

/** Higgs 的 Knowledge graph：人、地点、道具，在同一场出现就连一条线。 */
function KnowledgeGraph({ plans }: { plans: (ShortDramaPlan | undefined)[] }) {
    const characters = uniqueEntities(plans, "characters");
    const locations = uniqueEntities(plans, "locations");
    const props = uniqueEntities(plans, "props");
    const nodes = [...characters.map((e) => ({ id: String(e.id), name: entityName(e), kind: "character" })), ...locations.map((e) => ({ id: String(e.id), name: entityName(e), kind: "location" })), ...props.map((e) => ({ id: String(e.id), name: entityName(e), kind: "prop" }))];
    const edges = new Set<string>();
    for (const plan of plans) {
        for (const scene of (plan?.scenes || []) as { location?: string; blocking?: { who?: string; holds?: string }[] }[]) {
            const people = (scene.blocking || []).map((b) => b.who).filter(Boolean) as string[];
            const link = (a?: string, b?: string) => {
                if (!a || !b || a === b) return;
                edges.add([a, b].sort().join("|"));
            };
            for (const who of people) {
                link(who, scene.location);
                for (const other of people) link(who, other);
            }
            for (const b of scene.blocking || []) link(b.who, b.holds);
        }
    }
    const width = 560;
    const height = 420;
    const place = new Map<string, { x: number; y: number }>();
    nodes.forEach((node, index) => {
        const angle = (index / Math.max(1, nodes.length)) * Math.PI * 2 - Math.PI / 2;
        const radius = node.kind === "character" ? 120 : 175;
        place.set(node.id, { x: width / 2 + Math.cos(angle) * radius, y: height / 2 + Math.sin(angle) * radius });
    });
    return (
        <div className="sd-graph">
            <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label="知识图谱">
                {[...edges].map((edge) => {
                    const [a, b] = edge.split("|");
                    const pa = place.get(a);
                    const pb = place.get(b);
                    if (!pa || !pb) return null;
                    return <line key={edge} x1={pa.x} y1={pa.y} x2={pb.x} y2={pb.y} />;
                })}
                {nodes.map((node) => {
                    const p = place.get(node.id);
                    if (!p) return null;
                    const big = node.kind === "character";
                    return (
                        <g key={node.id} transform={`translate(${p.x} ${p.y})`} className={`is-${node.kind}`}>
                            <circle r={big ? 16 : 11} />
                            {node.kind === "character" ? (
                                <g className="sd-graph-icon">
                                    <circle cx="0" cy="-3" r="3.2" />
                                    <path d="M-6 7c0-3.6 2.7-5.6 6-5.6s6 2 6 5.6" />
                                </g>
                            ) : node.kind === "location" ? (
                                <path className="sd-graph-icon" d="M-5 4l3.5-6 2.5 3.5 1.5-2 3.5 4.5z" />
                            ) : (
                                <path className="sd-graph-icon" d="M-4.5-2l4.5-2.5 4.5 2.5v5l-4.5 2.5-4.5-2.5z M-4.5-2l4.5 2.5 4.5-2.5 M0 0.5v5" />
                            )}
                            <text y={big ? 30 : 24} textAnchor="middle">
                                {big ? node.name : ""}
                            </text>
                            <title>{node.name}</title>
                        </g>
                    );
                })}
            </svg>
            <p className="sd-graph-note">
                {characters.length} 个角色 · {locations.length} 个地点 · {props.length} 个道具
            </p>
        </div>
    );
}

function sceneLabel(plan: ShortDramaPlan | undefined, scene: { location?: string; time_marker?: string }) {
    const location = (plan?.locations || []).find((l) => l.id === scene.location);
    return [location ? entityName(location) : scene.location, scene.time_marker].filter(Boolean).join("，");
}

/** 分析完以后的画风：看得到；还没生成任何角色、场景图之前可以改（之后要照新画风重写画面描述，不扣积分）。 */
function StyleBlock({ project, onChange }: { project: ShortDramaProject; onChange: (next: ShortDramaProject) => void }) {
    const { message, modal } = App.useApp();
    const [open, setOpen] = useState(false);
    const style = shortDramaStyle(project.style);
    const pictured = (project.state?.cast?.entities || []).some((entity) => entity.face || entity.outfit || entity.sheet || entity.image);
    const change = (id: string) =>
        modal.confirm({
            title: `改成「${shortDramaStyle(id).label}」？`,
            content: project.state?.cast ? "角色与场景的画面描述会照新画风重写：改好后请再按一次「继续到角色与场景」，这步不扣积分。" : "整部剧都会用这个画风。",
            okText: "改画风",
            cancelText: "取消",
            onOk: async () => {
                try {
                    onChange(await updateShortDramaProject(project.id, { style: id }));
                    setOpen(false);
                } catch (cause) {
                    message.error(cause instanceof Error ? cause.message : "改不了画风");
                }
            },
        });
    return (
        <section className="sd-block">
            <div className="sd-block-head">画风</div>
            <div className="sd-style-now">
                <span className="sd-style-now-art" style={{ background: `linear-gradient(165deg, ${style.tint}, #0b0b0c 85%)` }}>
                    <img src={shortDramaStyleCover(style.id)} alt="" loading="lazy" />
                </span>
                <div>
                    <strong>{style.label}</strong>
                    <small>{pictured ? "已经生成了角色或场景的图，画风已锁定" : "整部剧都用这个画风，后面加的集数也沿用"}</small>
                </div>
                <span className="sd-agent-spacer" />
                {pictured ? null : (
                    <button type="button" className="sd-btn is-small is-dark" aria-expanded={open} onClick={() => setOpen(!open)}>
                        {open ? "收起" : "更换画风"}
                    </button>
                )}
            </div>
            {open ? (
                <div className="sd-style-grid sd-style-grid-inline">
                    {SHORT_DRAMA_STYLES.map((item) => {
                        const active = project.style === item.id;
                        return (
                            <button key={item.id} type="button" className={`sd-style${active ? " is-active" : ""}`} aria-pressed={active} disabled={active} onClick={() => change(item.id)}>
                                <span className="sd-style-art" style={{ background: `linear-gradient(165deg, ${item.tint}, #0b0b0c 85%)` }}>
                                    <img src={shortDramaStyleCover(item.id)} alt="" loading="lazy" />
                                    {active ? (
                                        <span className="sd-style-check">
                                            <Check aria-hidden />
                                        </span>
                                    ) : null}
                                </span>
                                <strong>{item.label}</strong>
                            </button>
                        );
                    })}
                </div>
            ) : null}
        </section>
    );
}

function AddEpisodeForm({ next, busy, onCancel, onSubmit }: { next: number; busy: boolean; onCancel: () => void; onSubmit: (title: string, script: string) => void }) {
    const { message } = App.useApp();
    const [title, setTitle] = useState("");
    const [script, setScript] = useState("");
    const [writing, setWriting] = useState(false);
    const fileRef = useRef<HTMLInputElement>(null);
    const pick = async (file?: File) => {
        if (!file) return;
        try {
            setScript(await readScriptFile(file));
            setWriting(true);
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "读不了这个文件");
        }
    };
    return (
        <div className="sd-add-episode">
            <section className="sd-block">
                <div className="sd-block-head">新的一集</div>
                <input className="sd-add-title" value={title} placeholder="输入集名" aria-label="集名" onChange={(event) => setTitle(event.target.value)} />
            </section>
            <section className="sd-block sd-add-script">
                <div className="sd-block-head">剧本</div>
                {writing || script ? (
                    <textarea autoFocus value={script} placeholder="在这里写剧本" aria-label={`第 ${next} 集剧本`} onChange={(event) => setScript(event.target.value)} />
                ) : (
                    <div
                        className="sd-add-drop"
                        onDragOver={(event) => event.preventDefault()}
                        onDrop={(event) => {
                            event.preventDefault();
                            void pick(event.dataTransfer.files[0]);
                        }}
                    >
                        <span className="sd-add-drop-mark">
                            <UserRound aria-hidden />
                        </span>
                        <strong>在这里写剧本，或把文件拖进来</strong>
                        <div className="sd-add-drop-actions">
                            <button type="button" className="sd-btn is-light is-small" onClick={() => fileRef.current?.click()}>
                                <Upload aria-hidden />
                                上传文件
                            </button>
                            <button type="button" className="sd-btn is-dark is-small" onClick={() => setWriting(true)}>
                                <Pencil aria-hidden />
                                开始写
                            </button>
                        </div>
                        <input ref={fileRef} type="file" hidden accept={SCRIPT_ACCEPT} onChange={(event) => void pick(event.target.files?.[0])} />
                    </div>
                )}
                <div className="sd-add-foot">
                    <span>{script.trim() ? `${script.trim().length} 字` : "还没有剧本"}</span>
                    <button type="button" className="sd-btn is-dark" onClick={onCancel}>
                        取消
                    </button>
                    <button type="button" className="sd-btn is-accent" disabled={busy || !script.trim()} onClick={() => onSubmit(title.trim(), script)}>
                        分析这一集
                    </button>
                </div>
            </section>
        </div>
    );
}

/** 第 1 步的分析画面：对应 Higgs 的 /analysis（全部剧集 / 知识图谱 / 第 N 集 / 新增一集）。 */
export function ShortDramaAnalysisStep({ project, onChange, onContinue }: { project: ShortDramaProject; onChange: (next: ShortDramaProject) => void; onContinue: () => void }) {
    const { message } = App.useApp();
    const analysis = project.state?.analysis;
    const plan = project.state?.plan;
    const slots = project.state?.more || [];
    const episodes: Episode[] = useMemo(
        () => [{ number: 1, title: String(plan?.title || project.title), script: project.scriptText, plan, analysis }, ...slots.map((slot) => ({ number: slot.number, title: slot.title, script: slot.script, plan: slot.plan, analysis: slot.analysis }))],
        [plan, project.title, project.scriptText, analysis, slots],
    );
    const slotRunning = slots.find((slot) => slot.analysis?.status === "running");
    const running = project.status === "analyzing" || Boolean(slotRunning);
    const failed = project.status === "analysis_failed";
    const now = useNow(running);
    const [busy, setBusy] = useState(false);
    const [tab, setTab] = useState<"all" | "graph" | "add" | number>("all");
    const [open, setOpen] = useState<Record<number, boolean>>({});

    const live = slotRunning?.analysis || analysis;
    const steps = live?.steps || [];
    const done = steps.filter((step) => step.status === "done").length;
    const percent = !running && project.status === "analyzed" ? 100 : steps.length ? Math.min(97, Math.round(((done + (running ? 0.5 : 0)) / steps.length) * 100)) : 0;
    const started = live?.startedAt ? new Date(live.startedAt).getTime() : now;
    const elapsed = Math.max(0, Math.round(((live?.finishedAt ? new Date(live.finishedAt).getTime() : now) - started) / 1000));
    const left = Math.max(1, Math.ceil(((slotRunning ? EPISODE_ESTIMATE_SECONDS : ANALYSIS_ESTIMATE_SECONDS) - elapsed) / 60));
    const clipCount = episodes.reduce((sum, episode) => sum + (episode.plan?.clips?.length || 0), 0);
    const overview = analysis?.overview || {};
    const tags = [overview.genre, ...(overview.tropes || [])].filter(Boolean) as string[];
    const plans = episodes.map((episode) => episode.plan);
    const failedSlot = slots.find((slot) => slot.analysis?.status === "failed" || slot.analysis?.status === "stopped");

    const act = async (run: () => Promise<ShortDramaProject>) => {
        setBusy(true);
        try {
            onChange(await run());
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        } finally {
            setBusy(false);
        }
    };

    const shown = typeof tab === "number" ? episodes.find((episode) => episode.number === tab) : undefined;
    const tabMark = (state?: ShortDramaAnalysis, top?: boolean) => {
        const status = top ? (project.status === "analyzed" ? "completed" : running && !slotRunning ? "running" : state?.status) : state?.status;
        if (status === "completed") return <Check aria-hidden />;
        if (status === "running") return <Loader2 className="sd-spin" aria-hidden />;
        return null;
    };

    return (
        <main className="sd-page sd-analysis">
            <div className="sd-page-head">
                <div className="sd-head-title">
                    <h1 className={running ? "is-muted" : undefined}>{running ? "正在分析剧本…" : failed ? "分析没有完成" : "分析完成"}</h1>
                    {plan ? (
                        <>
                            <span className="sd-chip">{episodes.length === 1 ? "1 集" : `${episodes.length} 集`}</span>
                            {clipCount ? <span className="sd-chip">{clipCount} 段</span> : null}
                        </>
                    ) : null}
                </div>
                <div className="sd-page-actions">
                    {project.status === "analyzing" ? (
                        <button type="button" className="sd-btn is-dark" disabled={busy} onClick={() => void act(() => stopShortDramaAnalysis(project.id))}>
                            暂停分析
                            <Pause aria-hidden />
                        </button>
                    ) : failed ? (
                        <button type="button" className="sd-btn is-accent" disabled={busy} onClick={() => void act(() => analyzeShortDramaProject(project.id))}>
                            重新分析
                            <RotateCcw aria-hidden />
                        </button>
                    ) : (
                        <button type="button" className="sd-btn is-light" disabled={Boolean(slotRunning)} onClick={onContinue}>
                            继续到角色与场景
                            <ArrowRight aria-hidden />
                        </button>
                    )}
                </div>
            </div>

            <section className="sd-card sd-progress-card">
                <div className="sd-progress-top">
                    <strong>{percent}%</strong>
                    <span>{running ? `约剩 ${left} 分钟` : failed ? translateKnownText(analysis?.error || "") || "已暂停" : failedSlot ? `第 ${failedSlot.number} 集：${translateKnownText(failedSlot.analysis?.error || "") || "没有完成"}` : "完成"}</span>
                </div>
                <div className="sd-progress-track">
                    <span className={`sd-progress-fill${running ? " is-running" : ""}${failed ? " is-failed" : ""}`} style={{ width: `${percent}%` }} />
                </div>
            </section>

            <div className="sd-analysis-grid">
                <div className="sd-card sd-analysis-main">
                    <div className="sd-subtabs" role="tablist" aria-label="剧集">
                        <button type="button" role="tab" aria-selected={tab === "all"} className={`sd-subtab${tab === "all" ? " is-active" : ""}`} onClick={() => setTab("all")}>
                            {tabMark(analysis, true)}
                            <span>全部剧集</span>
                        </button>
                        {plan ? (
                            <button type="button" role="tab" aria-selected={tab === "graph"} className={`sd-subtab${tab === "graph" ? " is-active" : ""}`} onClick={() => setTab("graph")}>
                                {tabMark(analysis, true)}
                                <span>知识图谱</span>
                            </button>
                        ) : null}
                        {plan
                            ? episodes.map((episode) => (
                                  <button key={episode.number} type="button" role="tab" aria-selected={tab === episode.number} className={`sd-subtab${tab === episode.number ? " is-active" : ""}`} onClick={() => setTab(episode.number)}>
                                      {tabMark(episode.analysis, episode.number === 1)}
                                      <span>第 {episode.number} 集</span>
                                  </button>
                              ))
                            : null}
                        {project.status === "analyzed" ? (
                            <button type="button" role="tab" aria-selected={tab === "add"} className={`sd-subtab is-add${tab === "add" ? " is-active" : ""}`} disabled={Boolean(slotRunning)} onClick={() => setTab("add")}>
                                <Plus aria-hidden />
                                <span>新增一集</span>
                            </button>
                        ) : null}
                    </div>

                    {tab === "all" ? (
                        <>
                            <section className="sd-block">
                                <div className="sd-block-head">剧集设定</div>
                                {overview.teaser ? <p className="sd-teaser">{overview.teaser}</p> : <p className="sd-teaser is-waiting">{running ? "正在读剧本…" : "正在补上剧集设定…"}</p>}
                                {tags.length ? (
                                    <div className="sd-tag-row">
                                        {tags.map((tag) => (
                                            <span key={tag} className="sd-tag">
                                                {tag}
                                            </span>
                                        ))}
                                    </div>
                                ) : null}
                            </section>
                            {project.status === "analyzed" ? <StyleBlock project={project} onChange={onChange} /> : null}
                            <section className="sd-block">
                                <div className="sd-block-head">剧本</div>
                                <pre className="sd-script-preview">{project.scriptText}</pre>
                            </section>
                            {plan ? (
                                <>
                                    <section className="sd-block">
                                        <div className="sd-block-head">
                                            剧集 <span>{episodes.length}</span>
                                        </div>
                                        <div className="sd-entity-row">
                                            {episodes.map((episode) => (
                                                <button key={episode.number} type="button" className="sd-entity is-button" onClick={() => setTab(episode.number)}>
                                                    <span className="sd-entity-mark is-square">{String(episode.number).padStart(2, "0")}</span>
                                                    {episode.title}
                                                </button>
                                            ))}
                                        </div>
                                    </section>
                                    <EntityGroup title="角色" items={uniqueEntities(plans, "characters")} />
                                    <EntityGroup title="道具" items={uniqueEntities(plans, "props")} square />
                                    <EntityGroup title="地点" items={uniqueEntities(plans, "locations")} square />
                                </>
                            ) : null}
                        </>
                    ) : null}

                    {tab === "graph" ? <KnowledgeGraph plans={plans} /> : null}

                    {shown ? (
                        <>
                            <section className="sd-block">
                                <div className="sd-block-head">第 {shown.number} 集</div>
                                <p className="sd-episode-name">{shown.title}</p>
                            </section>
                            <section className="sd-block">
                                <div className="sd-block-head">剧本</div>
                                <pre className="sd-script-preview">{shown.script}</pre>
                            </section>
                            {shown.plan?.scenes?.length ? (
                                <section className="sd-block">
                                    <div className="sd-block-head">
                                        分场 <span>{shown.plan.scenes.length}</span>
                                    </div>
                                    <div className="sd-entity-row">
                                        {(shown.plan.scenes as { id?: string; location?: string; time_marker?: string }[]).map((scene, index) => (
                                            <span key={scene.id || index} className="sd-entity">
                                                <span className="sd-entity-mark is-square">
                                                    {shown.number}.{index + 1}
                                                </span>
                                                {sceneLabel(shown.plan, scene)}
                                            </span>
                                        ))}
                                    </div>
                                </section>
                            ) : shown.analysis?.status === "running" ? (
                                <p className="sd-teaser is-waiting">正在分析这一集…</p>
                            ) : null}
                            {shown.analysis?.status === "failed" || shown.analysis?.status === "stopped" ? (
                                <div className="sd-ep-notice">
                                    <span>{translateKnownText(shown.analysis.error || "") || "这一集没有分析完"}</span>
                                    <button type="button" className="sd-btn is-accent is-small" disabled={busy} onClick={() => void act(() => addShortDramaEpisode(project.id, { retry: shown.number }))}>
                                        重新分析
                                    </button>
                                </div>
                            ) : null}
                            <EntityGroup title="角色" items={shown.plan?.characters || []} />
                            <EntityGroup title="道具" items={shown.plan?.props || []} square />
                            <EntityGroup title="地点" items={shown.plan?.locations || []} square />
                        </>
                    ) : null}

                    {tab === "add" ? (
                        <AddEpisodeForm
                            next={episodes.length + 1}
                            busy={busy}
                            onCancel={() => setTab("all")}
                            onSubmit={(title, script) =>
                                void act(async () => {
                                    const next = await addShortDramaEpisode(project.id, { title, script });
                                    setTab(episodes.length + 1);
                                    return next;
                                })
                            }
                        />
                    ) : null}
                </div>
                <aside className="sd-card sd-checklist">
                    {(() => {
                        const top = analysis?.steps || [];
                        const lead = top.filter((step) => step.key === "read" || step.key === "split");
                        const rest = top.filter((step) => step.key !== "read" && step.key !== "split");
                        const stepRow = (step: { key: string; label: string; status: string }, active: boolean, child?: boolean) => (
                            <div key={step.key} className={`sd-check is-${step.status}${child ? " is-child" : ""}`}>
                                <span className="sd-check-dot">{step.status === "done" ? <Check aria-hidden /> : step.status === "running" && active ? <Loader2 className="sd-spin" aria-hidden /> : null}</span>
                                {step.label}
                            </div>
                        );
                        const group = (episode: Episode) => {
                            const list = episode.number === 1 ? rest : episode.analysis?.steps || [];
                            const status = episode.number === 1 ? (project.status === "analyzed" ? "done" : project.status === "analyzing" ? "running" : "waiting") : episode.analysis?.status === "completed" ? "done" : episode.analysis?.status === "running" ? "running" : "waiting";
                            const isOpen = open[episode.number] ?? true;
                            return (
                                <div key={`group-${episode.number}`} className="sd-check-group">
                                    <button type="button" className={`sd-check is-${status} is-group`} aria-expanded={isOpen} onClick={() => setOpen({ ...open, [episode.number]: !isOpen })}>
                                        <span className="sd-check-dot">{status === "done" ? <Check aria-hidden /> : status === "running" ? <Loader2 className="sd-spin" aria-hidden /> : null}</span>
                                        第 {episode.number} 集
                                        <ChevronDown className={`sd-check-caret${isOpen ? " is-open" : ""}`} aria-hidden />
                                    </button>
                                    {isOpen ? list.map((step) => stepRow(step, episode.number === 1 ? project.status === "analyzing" : episode.analysis?.status === "running", true)) : null}
                                </div>
                            );
                        };
                        return (
                            <>
                                {lead.map((step) => stepRow(step, project.status === "analyzing"))}
                                {episodes.map(group)}
                            </>
                        );
                    })()}
                    {live?.note && running ? <p className="sd-check-note">{live.note}</p> : null}
                </aside>
            </div>
        </main>
    );
}
