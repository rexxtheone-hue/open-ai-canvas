import { useEffect, useState } from "react";
import { App } from "antd";

import { translateKnownText } from "@/lib/i18n/runtime";
import { analyzeShortDramaProject, stopShortDramaAnalysis, type ShortDramaPlanEntity, type ShortDramaProject } from "@/services/api/short-drama";
import { ArrowRight, Check, Loader2, Pause, RotateCcw } from "../studio-icons";

const ANALYSIS_ESTIMATE_SECONDS = 9 * 60;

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

/** 第 1 步的分析画面：对应 Higgs 的 /analysis。 */
export function ShortDramaAnalysisStep({ project, onChange, onContinue }: { project: ShortDramaProject; onChange: (next: ShortDramaProject) => void; onContinue: () => void }) {
    const { message } = App.useApp();
    const analysis = project.state?.analysis;
    const plan = project.state?.plan;
    const running = project.status === "analyzing";
    const failed = project.status === "analysis_failed";
    const now = useNow(running);
    const [busy, setBusy] = useState(false);
    const steps = analysis?.steps || [];
    const done = steps.filter((step) => step.status === "done").length;
    const percent = project.status === "analyzed" ? 100 : steps.length ? Math.min(97, Math.round(((done + (running ? 0.5 : 0)) / steps.length) * 100)) : 0;
    const started = analysis?.startedAt ? new Date(analysis.startedAt).getTime() : now;
    const elapsed = Math.max(0, Math.round(((analysis?.finishedAt ? new Date(analysis.finishedAt).getTime() : now) - started) / 1000));
    const left = Math.max(1, Math.ceil((ANALYSIS_ESTIMATE_SECONDS - elapsed) / 60));
    const clips = plan?.clips || [];
    const episodeSeconds = clips.reduce((sum, clip) => sum + (Number(clip.seconds) || 0), 0);
    const overview = analysis?.overview || {};
    const tags = [overview.genre, ...(overview.tropes || [])].filter(Boolean) as string[];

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

    return (
        <main className="sd-page sd-analysis">
            <div className="sd-page-head">
                <div className="sd-head-title">
                    <h1 className={running ? "is-muted" : undefined}>{running ? "正在分析剧本…" : failed ? "分析没有完成" : "分析完成"}</h1>
                    {plan ? (
                        <>
                            <span className="sd-chip">1 集</span>
                            {clips.length ? <span className="sd-chip">{clips.length} 段</span> : null}
                            {episodeSeconds ? <span className="sd-chip">约 {Math.round(episodeSeconds)} 秒</span> : null}
                        </>
                    ) : null}
                </div>
                <div className="sd-page-actions">
                    {running ? (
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
                        <button type="button" className="sd-btn is-light" onClick={onContinue}>
                            继续到角色与场景
                            <ArrowRight aria-hidden />
                        </button>
                    )}
                </div>
            </div>

            <section className="sd-card sd-progress-card">
                <div className="sd-progress-top">
                    <strong>{percent}%</strong>
                    <span>{running ? `约剩 ${left} 分钟` : failed ? translateKnownText(analysis?.error || "") || "已暂停" : "完成"}</span>
                </div>
                <div className="sd-progress-track">
                    <span className={`sd-progress-fill${running ? " is-running" : ""}${failed ? " is-failed" : ""}`} style={{ width: `${percent}%` }} />
                </div>
            </section>

            <div className="sd-analysis-grid">
                <div className="sd-card sd-analysis-main">
                    <div className="sd-subtabs">
                        <span className="sd-subtab is-active">
                            {project.status === "analyzed" ? <Check aria-hidden /> : <Loader2 className={running ? "sd-spin" : undefined} aria-hidden />}
                            <span>全部剧集</span>
                        </span>
                    </div>
                    <section className="sd-block">
                        <div className="sd-block-head">剧集设定</div>
                        {overview.teaser ? <p className="sd-teaser">{overview.teaser}</p> : <p className="sd-teaser is-waiting">{running ? "正在读剧本…" : "没有剧集设定"}</p>}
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
                    <section className="sd-block">
                        <div className="sd-block-head">剧本</div>
                        <pre className="sd-script-preview">{project.scriptText}</pre>
                    </section>
                    {plan ? (
                        <>
                            <section className="sd-block">
                                <div className="sd-block-head">
                                    剧集 <span>1</span>
                                </div>
                                <div className="sd-entity-row">
                                    <span className="sd-entity">
                                        <span className="sd-entity-mark is-square">01</span>
                                        {plan.title || project.title}
                                    </span>
                                </div>
                            </section>
                            <EntityGroup title="角色" items={plan.characters || []} />
                            <EntityGroup title="道具" items={plan.props || []} square />
                            <EntityGroup title="地点" items={plan.locations || []} square />
                        </>
                    ) : null}
                </div>
                <aside className="sd-card sd-checklist">
                    {steps.map((step) => (
                        <div key={step.key} className={`sd-check is-${step.status}`}>
                            <span className="sd-check-dot">{step.status === "done" ? <Check aria-hidden /> : step.status === "running" && running ? <Loader2 className="sd-spin" aria-hidden /> : null}</span>
                            {step.label}
                        </div>
                    ))}
                    {analysis?.note && running ? <p className="sd-check-note">{analysis.note}</p> : null}
                </aside>
            </div>
        </main>
    );
}
