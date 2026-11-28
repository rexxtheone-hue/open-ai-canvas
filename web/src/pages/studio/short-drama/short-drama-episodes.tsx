import { useEffect, useMemo, useRef, useState } from "react";
import { App } from "antd";

import { actShortDramaEpisode, type ShortDramaClip, type ShortDramaEpisodeAction, type ShortDramaGen, type ShortDramaProject } from "@/services/api/short-drama";
import { translateKnownText } from "@/lib/i18n/runtime";
import { Check, ChevronDown, Download, Loader2, Play, RefreshCw, Sparkles, X } from "../studio-icons";

// Seedance 2.5 480p 草稿每秒积分，与后台价格一致。
const DRAFT_PER_SECOND = 60.57;

function busy(gen?: ShortDramaGen) {
    return gen?.status === "queued" || gen?.status === "running";
}

function takeURL(clip: ShortDramaClip) {
    return clip.take?.status === "succeeded" ? clip.take.results?.[0] : undefined;
}

function money(value: number) {
    return value.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
}

function clipCost(clip: ShortDramaClip) {
    return Math.round(clip.seconds) * DRAFT_PER_SECOND;
}

function formatTime(seconds: number) {
    const s = Math.max(0, Math.floor(seconds));
    return `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;
}

/** 整集播放：一段接一段地播，看起来像一整集（Higgs 的做法，不先合成）。 */
function EpisodePlayer({ title, clips, onClose }: { title: string; clips: ShortDramaClip[]; onClose: () => void }) {
    const playable = clips.filter((clip) => takeURL(clip));
    const [index, setIndex] = useState(0);
    const [time, setTime] = useState(0);
    const videoRef = useRef<HTMLVideoElement>(null);
    const total = playable.reduce((sum, clip) => sum + clip.seconds, 0);
    const before = playable.slice(0, index).reduce((sum, clip) => sum + clip.seconds, 0);
    const current = playable[index];

    useEffect(() => {
        const video = videoRef.current;
        if (!video) return;
        video.load();
        void video.play().catch(() => undefined);
    }, [index]);

    useEffect(() => {
        const close = (event: KeyboardEvent) => event.key === "Escape" && onClose();
        window.addEventListener("keydown", close);
        return () => window.removeEventListener("keydown", close);
    }, [onClose]);

    if (!current) return null;
    return (
        <div className="sd-player" role="dialog" aria-modal="true" aria-label="整集播放">
            <div className="sd-player-stage">
                <video
                    ref={videoRef}
                    className="sd-player-video"
                    src={takeURL(current)}
                    controls={false}
                    playsInline
                    onTimeUpdate={(event) => setTime(event.currentTarget.currentTime)}
                    onEnded={() => (index + 1 < playable.length ? setIndex(index + 1) : undefined)}
                    onClick={(event) => (event.currentTarget.paused ? void event.currentTarget.play() : event.currentTarget.pause())}
                />
                <div className="sd-player-bar">
                    <div className="sd-player-track">
                        {playable.map((clip, i) => (
                            <button key={clip.n} type="button" style={{ flex: clip.seconds }} aria-label={`第 ${clip.n} 段`} onClick={() => setIndex(i)}>
                                <span style={{ width: i < index ? "100%" : i === index ? `${Math.min(100, (time / clip.seconds) * 100)}%` : "0%" }} />
                            </button>
                        ))}
                    </div>
                    <div className="sd-player-controls">
                        <span className="sd-player-time">
                            {formatTime(before + time)} / {formatTime(total)}
                        </span>
                        <span className="sd-player-clip">
                            第 {current.n} 段 · {current.title}
                        </span>
                    </div>
                </div>
            </div>
            <aside className="sd-player-side">
                <header>
                    <div>
                        <strong>{title}</strong>
                        <small>{playable.length} 段</small>
                    </div>
                    <button type="button" className="sd-round-btn" aria-label="关闭" onClick={onClose}>
                        <X aria-hidden />
                    </button>
                </header>
                <div className="sd-player-list">
                    {playable.map((clip, i) => (
                        <button key={clip.n} type="button" className={i === index ? "is-active" : undefined} onClick={() => setIndex(i)}>
                            <span>{clip.n}</span>
                            {clip.title}
                        </button>
                    ))}
                </div>
                <a className="sd-btn is-dark" href={takeURL(current)} download target="_blank" rel="noreferrer">
                    <Download aria-hidden />
                    下载这一段
                </a>
            </aside>
        </div>
    );
}

function ClipPanel({ clip, act, acting }: { clip: ShortDramaClip; act: (action: ShortDramaEpisodeAction) => void; acting: boolean }) {
    const [open, setOpen] = useState(false);
    const url = takeURL(clip);
    return (
        <section className="sd-clip-panel">
            <div className="sd-clip-video">
                {url ? (
                    <video src={url} controls playsInline preload="metadata" />
                ) : busy(clip.take) ? (
                    <span className="sd-gen-pending">
                        <Loader2 className="sd-spin" aria-hidden />
                        生成中
                    </span>
                ) : (
                    <span className="sd-gen-empty">{clip.take?.status === "failed" ? translateKnownText(clip.take.error || "") || "生成失败" : "还没生成"}</span>
                )}
            </div>
            <div className="sd-clip-info">
                <h3>
                    1.{clip.n} {clip.title}
                </h3>
                <div className="sd-clip-meta">约 {Math.round(clip.seconds)} 秒</div>
                {clip.cast?.length ? (
                    <div className="sd-clip-cast">
                        <span>出场角色</span>
                        {clip.cast.map((name) => (
                            <b key={name}>{name}</b>
                        ))}
                    </div>
                ) : null}
                {clip.prompt ? (
                    <div className={`sd-prompt${open ? " is-open" : ""}`}>
                        <pre>{clip.prompt}</pre>
                        <button type="button" onClick={() => setOpen(!open)}>
                            {open ? "收起" : "展开"}
                            <ChevronDown aria-hidden />
                        </button>
                    </div>
                ) : null}
                {clip.takes?.length ? (
                    <div className="sd-history">
                        <span>历史版本</span>
                        {clip.takes.map((take, i) => (
                            <button key={take} type="button" disabled={acting || !clip.takeResources?.[i]} onClick={() => act({ action: "use", clip: clip.n, take: clip.takeResources?.[i] })} title="改用这个版本">
                                <video src={take} muted preload="metadata" />
                                <small>{i + 1}</small>
                            </button>
                        ))}
                    </div>
                ) : null}
                <div className="sd-cast-foot">
                    <button type="button" className="sd-btn is-small is-accent" disabled={acting || busy(clip.take) || !clip.params} onClick={() => act({ action: url ? "regenerate" : "generate", clip: clip.n })}>
                        {url ? <RefreshCw aria-hidden /> : <Sparkles aria-hidden />}
                        {url ? "重拍这一段" : "生成这一段"} <b>{money(clipCost(clip))}</b>
                    </button>
                    <span className="sd-chip">480p 草稿</span>
                </div>
            </div>
        </section>
    );
}

/** 第 3 步「剧集」，对应 Higgs 的 /episodes。 */
export function ShortDramaEpisodesStep({ project, onChange }: { project: ShortDramaProject; onChange: (next: ShortDramaProject) => void }) {
    const { message, modal } = App.useApp();
    const episode = project.state?.episode;
    const clips = useMemo(() => episode?.clips || [], [episode]);
    const [selected, setSelected] = useState<number | null>(null);
    const [acting, setActing] = useState(false);
    const [playing, setPlaying] = useState(false);
    const done = clips.filter((clip) => takeURL(clip)).length;
    const pending = clips.filter((clip) => !takeURL(clip) && !busy(clip.take));
    const pendingCost = pending.reduce((sum, clip) => sum + clipCost(clip), 0);
    const current = clips.find((clip) => clip.n === selected) || clips[0];

    const act = async (action: ShortDramaEpisodeAction) => {
        setActing(true);
        try {
            onChange(await actShortDramaEpisode(project.id, action));
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        } finally {
            setActing(false);
        }
    };

    const generateAll = () =>
        modal.confirm({
            title: "生成整集",
            content: `生成 ${pending.length} 段 480p 草稿，约 ${money(pendingCost)} 积分。`,
            okText: "生成",
            cancelText: "取消",
            onOk: () => act({ action: "generate" }),
        });

    if (!episode || episode.status === "planning") {
        return (
            <main className="sd-page">
                <div className="sd-page-head">
                    <h1 className="is-muted">正在排每一段的分镜…</h1>
                </div>
                <section className="sd-card sd-cast-prep">
                    <Loader2 className="sd-spin" aria-hidden />
                    <div>
                        <strong>AI 正在设计镜头、对白时间和每段的视频描述</strong>
                        <span>大约 3–6 分钟，这一步不扣积分。</span>
                    </div>
                </section>
            </main>
        );
    }
    if (episode.status === "failed") {
        return (
            <main className="sd-page">
                <div className="sd-page-head">
                    <h1>分镜没有排好</h1>
                </div>
                <section className="sd-card sd-cast-prep">
                    <div>
                        <strong>{translateKnownText(episode.error || "") || "出错了"}</strong>
                        <span>请回到上一步，再按一次「继续到剧集」。</span>
                    </div>
                </section>
            </main>
        );
    }
    return (
        <main className="sd-page sd-episodes">
            <div className="sd-page-head">
                <h1>剧集</h1>
                <div className="sd-page-actions">
                    {pending.length ? (
                        <button type="button" className="sd-btn is-accent" disabled={acting} onClick={generateAll}>
                            生成整集
                            <Sparkles aria-hidden />
                            {money(pendingCost)}
                        </button>
                    ) : null}
                    <span className="sd-chip">480p 草稿</span>
                    <span className="sd-chip">{project.aspectRatio}</span>
                </div>
            </div>
            <section className="sd-card sd-episode-card">
                <div className="sd-episode-top">
                    <div className="sd-episode-info">
                        <span className="sd-pill">
                            {done === clips.length ? <Check aria-hidden /> : null}
                            {done}/{clips.length} 段
                        </span>
                        <h2>1. {episode.title || project.title}</h2>
                        {project.state?.analysis?.overview?.teaser ? <p>{project.state.analysis.overview.teaser}</p> : null}
                        <div className="sd-cast-foot">
                            <button type="button" className="sd-btn is-small is-light" disabled={!done} onClick={() => setPlaying(true)}>
                                <Play aria-hidden />
                                播放
                            </button>
                        </div>
                    </div>
                    <div className="sd-clip-strip">
                        {clips.map((clip) => {
                            const url = takeURL(clip);
                            return (
                                <button key={clip.n} type="button" className={`sd-clip-thumb${clip.n === current?.n ? " is-active" : ""}`} onClick={() => setSelected(clip.n)}>
                                    {url ? <video src={url} muted preload="metadata" /> : busy(clip.take) ? <Loader2 className="sd-spin" aria-hidden /> : null}
                                    <span>{clip.n}</span>
                                </button>
                            );
                        })}
                    </div>
                </div>
                {current ? <ClipPanel clip={current} act={(action) => void act(action)} acting={acting} /> : null}
            </section>
            {playing ? <EpisodePlayer title={episode.title || project.title} clips={clips} onClose={() => setPlaying(false)} /> : null}
        </main>
    );
}
