import { useEffect, useMemo, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import { App } from "antd";

import {
    actShortDramaEpisode,
    startShortDramaEdit,
    startShortDramaEpisodes,
    stopShortDramaWork,
    type ShortDramaCastEntity,
    type ShortDramaClip,
    type ShortDramaEpisodeAction,
    type ShortDramaFilm,
    type ShortDramaGen,
    type ShortDramaPlan,
    type ShortDramaProject,
} from "@/services/api/short-drama";
import { creditNumber, creditText, paysRinggit } from "@/lib/credit-display";
import { translateKnownText } from "@/lib/i18n/runtime";
import { useUserStore } from "@/stores/use-user-store";
import { Captions, Check, Music, Scissors, TextSize, ChevronDown, ChevronRight, Copy, Download, Loader2, Maximize2, Play, RefreshCw, Crop, Sparkles, Video, Volume2, WandSparkles, X } from "../studio-icons";
import type { ShortDramaChatTarget } from "./short-drama-agent";

/** admin 可选的片段模型（一般用户看不到，固定 Seedance 2.5）。 */
const VIDEO_MODELS = [
    { id: "seedance_2_5", label: "Seedance 2.5" },
    { id: "seedance_2_5_flash", label: "Seedance 2.5 Flash" },
    { id: "MODEL_000064", label: "Seedance 2.0" },
    { id: "MODEL_000065", label: "Seedance 2.0 Fast" },
    { id: "MODEL_000066", label: "Seedance 2.0 Mini" },
    { id: "wan_3_0", label: "Wan 3.0" },
    { id: "wan3_0_prime", label: "Wan 3.0 Prime" },
];

export const VIDEO_QUALITIES = [
    { id: "480p", label: "480p" },
    { id: "720p", label: "720p" },
];

const EDIT_KINDS = [
    { id: "montage", label: "自动剪接", icon: Scissors },
    { id: "screen_text", label: "片名和人名卡", icon: TextSize },
    { id: "subtitles", label: "加字幕", icon: Captions },
    { id: "music", label: "加配乐", icon: Music },
];

function busy(gen?: ShortDramaGen) {
    return gen?.status === "queued" || gen?.status === "running";
}

function takeURL(clip: ShortDramaClip) {
    return clip.take?.status === "succeeded" ? clip.take.results?.[0] : undefined;
}

/** 图标旁的价格：积分只写数字，马币带 RM。 */
function money(value: number) {
    return paysRinggit() ? creditText(value) : creditNumber(value);
}

/** 剪辑版本的名字：有配乐时同一号会有两个版本（无配乐 / 配乐）。 */
function filmName(film: ShortDramaFilm) {
    if (film.id.endsWith("-clean")) return `剪辑 ${film.number} · 无配乐`;
    if (film.kinds?.includes("music")) return `剪辑 ${film.number} · 配乐`;
    return `剪辑 ${film.number}`;
}

function formatTime(seconds: number) {
    const s = Math.max(0, Math.floor(seconds));
    return `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;
}

/** 只取第一段：旧资料里 AI 的工作说明接在空一行之后，不给用户看。 */
function firstParagraph(text?: string) {
    return text?.split(/\n\s*\n/)[0];
}

function entityPicture(entity: ShortDramaCastEntity) {
    if (entity.kind === "character") return entity.sheet?.results?.[0] || entity.face?.picked;
    return entity.image?.results?.[0];
}

/** 剧集卡上的角色头像：点开列出这一集的角色、场景和道具（照 Higgs 的 Cast in this episode）。 */
function EpisodeCastMenu({ people }: { people: ShortDramaCastEntity[] }) {
    const [open, setOpen] = useState(false);
    const ref = useRef<HTMLDivElement>(null);
    useEffect(() => {
        if (!open) return;
        const close = (event: MouseEvent) => ref.current && !ref.current.contains(event.target as Node) && setOpen(false);
        const escape = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
        document.addEventListener("mousedown", close);
        window.addEventListener("keydown", escape);
        return () => {
            document.removeEventListener("mousedown", close);
            window.removeEventListener("keydown", escape);
        };
    }, [open]);
    if (!people.length) return null;
    const thumb = (entity: ShortDramaCastEntity) => (entity.kind === "character" ? entity.face?.picked || entityPicture(entity) : entityPicture(entity));
    return (
        <div className="sd-ep-cast" ref={ref}>
            <button type="button" className="sd-ep-faces" aria-expanded={open} aria-label="这一集的角色" onClick={() => setOpen(!open)}>
                {people.slice(0, 3).map((entity) => (thumb(entity) ? <img key={entity.id} src={thumb(entity)} alt="" /> : null))}
                {people.length > 3 ? <span>+{people.length - 3}</span> : null}
            </button>
            {open ? (
                <div className="sd-ep-cast-pop" role="menu">
                    <small>这一集的角色</small>
                    {people.map((entity) => (
                        <div key={`${entity.kind}:${entity.id}`} className="sd-ep-cast-row">
                            {thumb(entity) ? <img src={thumb(entity)} alt="" /> : <i />}
                            <div>
                                <strong>{entity.name}</strong>
                                <small>1/1 造型</small>
                            </div>
                        </div>
                    ))}
                </div>
            ) : null}
        </div>
    );
}

/** 胶囊下拉：选项列表弹在按钮下方。 */
function Dropdown({ label, value, options, onChange, className }: { label: ReactNode; value: string; options: { id: string; label: string; hint?: string }[]; onChange: (id: string) => void; className?: string }) {
    const [open, setOpen] = useState(false);
    const ref = useRef<HTMLDivElement>(null);
    useEffect(() => {
        if (!open) return;
        const close = (event: MouseEvent) => !ref.current?.contains(event.target as Node) && setOpen(false);
        window.addEventListener("mousedown", close);
        return () => window.removeEventListener("mousedown", close);
    }, [open]);
    return (
        <div className={`sd-dd ${className || ""}`} ref={ref}>
            <button type="button" className="sd-dd-trigger" aria-haspopup="listbox" aria-expanded={open} onClick={() => setOpen(!open)}>
                {label}
                <ChevronDown aria-hidden />
            </button>
            {open ? (
                <div className="sd-dd-menu" role="listbox">
                    {options.map((option) => (
                        <button
                            key={option.id}
                            type="button"
                            role="option"
                            aria-selected={option.id === value}
                            className={option.id === value ? "is-active" : undefined}
                            onClick={() => {
                                setOpen(false);
                                onChange(option.id);
                            }}
                        >
                            <span>
                                {option.label}
                                {option.hint ? <small>{option.hint}</small> : null}
                            </span>
                            {option.id === value ? <Check aria-hidden /> : null}
                        </button>
                    ))}
                </div>
            ) : null}
        </div>
    );
}

const SUBTITLE_LANGUAGES = [
    { id: "zh", label: "中文" },
    { id: "en", label: "English" },
    { id: "ms", label: "Bahasa Melayu" },
];

/** 整集播放器（一段接一段地播，像一整集），右栏有片段、角色与场景、Auto-edit 和下载。 */
function EpisodePlayer({
    project,
    number,
    seriesTitle,
    episodeCount,
    clips,
    films,
    selectedFilm,
    onSelectFilm,
    onAutoEdit,
    onDownload,
    editing,
    openMenu,
    onClose,
}: {
    project: ShortDramaProject;
    number: number;
    seriesTitle: string;
    episodeCount: number;
    clips: ShortDramaClip[];
    films: ShortDramaFilm[];
    selectedFilm: string;
    onSelectFilm: (id: string) => void;
    onAutoEdit: (kinds: string[], subtitleLanguage: string) => void;
    onDownload: () => void;
    editing: boolean;
    openMenu?: boolean;
    onClose: () => void;
}) {
    const playable = clips.filter((clip) => takeURL(clip));
    const film = films.find((item) => item.id === selectedFilm && item.kind === "edit");
    const [index, setIndex] = useState(0);
    const [time, setTime] = useState(0);
    const [paused, setPaused] = useState(false);
    const [menu, setMenu] = useState(Boolean(openMenu));
    const musicQuote = project.state?.episode?.musicQuote || 0;
    const [kinds, setKinds] = useState<string[]>(["montage", "screen_text", "subtitles", "music"]);
    const [showAll, setShowAll] = useState(false);
    const [subtitleLanguage, setSubtitleLanguage] = useState<string>("en");
    const videoRef = useRef<HTMLVideoElement>(null);
    const pendingSeek = useRef<number | null>(null);
    const total = film?.seconds || playable.reduce((sum, clip) => sum + clip.seconds, 0);
    const before = film ? 0 : playable.slice(0, index).reduce((sum, clip) => sum + clip.seconds, 0);
    const current = playable[index];
    const src = film?.url || (current ? takeURL(current) : undefined);
    const entities = (project.state?.cast?.entities || []).filter((entity) => !entity.words);

    useEffect(() => {
        const video = videoRef.current;
        if (!video) return;
        video.load();
        void video.play().catch(() => undefined);
    }, [src]);

    useEffect(() => {
        const close = (event: KeyboardEvent) => event.key === "Escape" && onClose();
        window.addEventListener("keydown", close);
        return () => window.removeEventListener("keydown", close);
    }, [onClose]);

    const seek = (event: ReactPointerEvent<HTMLDivElement>) => {
        const rect = event.currentTarget.getBoundingClientRect();
        const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / Math.max(1, rect.width)));
        const video = videoRef.current;
        if (!video) return;
        if (film) {
            video.currentTime = ratio * (Number.isFinite(video.duration) && video.duration > 0 ? video.duration : total);
            setTime(video.currentTime);
            return;
        }
        let target = ratio * total;
        let i = 0;
        while (i < playable.length - 1 && target >= playable[i].seconds) {
            target -= playable[i].seconds;
            i++;
        }
        if (i === index) {
            video.currentTime = target;
            setTime(target);
        } else {
            pendingSeek.current = target;
            setIndex(i);
        }
    };

    if (!src) return null;
    return (
        <div className="sd-player" role="dialog" aria-modal="true" aria-label="整集播放">
            <div className="sd-player-stage">
                <video
                    ref={videoRef}
                    className="sd-player-video"
                    src={src}
                    playsInline
                    onPlay={() => setPaused(false)}
                    onPause={() => setPaused(true)}
                    onTimeUpdate={(event) => setTime(event.currentTarget.currentTime)}
                    onLoadedMetadata={(event) => {
                        if (pendingSeek.current !== null) {
                            event.currentTarget.currentTime = pendingSeek.current;
                            pendingSeek.current = null;
                        }
                    }}
                    onEnded={() => (!film && index + 1 < playable.length ? setIndex(index + 1) : setPaused(true))}
                    onClick={(event) => (event.currentTarget.paused ? void event.currentTarget.play() : event.currentTarget.pause())}
                />
                <div className="sd-player-bar">
                    <div
                        className="sd-player-track"
                        role="slider"
                        aria-label="进度"
                        aria-valuemin={0}
                        aria-valuemax={Math.round(total)}
                        aria-valuenow={Math.round(before + time)}
                        tabIndex={0}
                        onPointerDown={(event) => {
                            event.currentTarget.setPointerCapture(event.pointerId);
                            seek(event);
                        }}
                        onPointerMove={(event) => event.buttons === 1 && seek(event)}
                    >
                        {film ? (
                            <span style={{ flex: 1 }}>
                                <i style={{ width: `${Math.min(100, (time / Math.max(1, total)) * 100)}%` }} />
                            </span>
                        ) : (
                            playable.map((clip, i) => (
                                <span key={clip.n} style={{ flex: clip.seconds }}>
                                    <i style={{ width: i < index ? "100%" : i === index ? `${Math.min(100, (time / clip.seconds) * 100)}%` : "0%" }} />
                                </span>
                            ))
                        )}
                    </div>
                    <div className="sd-player-controls">
                        <button type="button" className="sd-player-round" aria-label={paused ? "播放" : "暂停"} onClick={() => (videoRef.current?.paused ? void videoRef.current.play() : videoRef.current?.pause())}>
                            {paused ? <Play aria-hidden /> : <span className="sd-pause-glyph" aria-hidden />}
                        </button>
                        <button type="button" className="sd-player-round" aria-label="声音" onClick={() => videoRef.current && (videoRef.current.muted = !videoRef.current.muted)}>
                            <Volume2 aria-hidden />
                        </button>
                        <span className="sd-player-pill">
                            {formatTime(before + time)} <i>/ {formatTime(total)}</i>
                        </span>
                        {film ? (
                            <span className="sd-player-pill">{filmName(film)}</span>
                        ) : current ? (
                            <button type="button" className="sd-player-pill" onClick={() => setIndex((index + 1) % playable.length)}>
                                <i>第 {current.n} 段</i> {current.title}
                                <ChevronRight aria-hidden />
                            </button>
                        ) : null}
                        <span className="sd-agent-spacer" />
                        <button type="button" className="sd-player-round" aria-label="全屏" onClick={() => void videoRef.current?.requestFullscreen?.()}>
                            <Maximize2 aria-hidden />
                        </button>
                    </div>
                </div>
            </div>
            <aside className="sd-player-side">
                <header>
                    <div>
                        <strong>{seriesTitle}</strong>
                        <small>{episodeCount} 集</small>
                    </div>
                    <button type="button" className="sd-round-btn" aria-label="关闭" onClick={onClose}>
                        <X aria-hidden />
                    </button>
                </header>
                <div className="sd-player-scroll">
                    <div className="sd-player-ep">
                        <small>第 {number} 集</small>
                        <strong>{number > 1 ? project.title : project.state?.episode?.title || project.title}</strong>
                    </div>
                    {films.length ? (
                        <section>
                            <h4>历史版本</h4>
                            <div className="sd-player-list">
                                {[...films]
                                    .filter((item) => item.kind === "edit")
                                    .reverse()
                                    .map((item) => (
                                        <button key={item.id} type="button" className={selectedFilm === item.id ? "is-active" : undefined} onClick={() => onSelectFilm(item.id)}>
                                            <Crop aria-hidden />
                                            {filmName(item)}
                                            {selectedFilm === item.id ? <Check aria-hidden /> : null}
                                        </button>
                                    ))}
                                <button type="button" className={selectedFilm !== "" && films.some((item) => item.id === selectedFilm && item.kind === "edit") ? undefined : "is-active"} onClick={() => onSelectFilm("original")}>
                                    <Video aria-hidden />
                                    原片
                                </button>
                            </div>
                        </section>
                    ) : (
                        <section>
                            <h4>片段</h4>
                            <div className="sd-player-list">
                                {playable.map((clip, i) => (
                                    <button key={clip.n} type="button" className={i === index ? "is-active" : undefined} onClick={() => setIndex(i)}>
                                        <video src={takeURL(clip)} muted preload="metadata" />
                                        <span>{clip.n}</span>
                                        {clip.take?.check ? (
                                            <b className="sd-clip-flag" title={clip.take.check}>
                                                !
                                            </b>
                                        ) : null}
                                        {clip.title}
                                    </button>
                                ))}
                            </div>
                        </section>
                    )}
                    <section>
                        <h4>角色与场景</h4>
                        <div className="sd-player-list">
                            {(showAll ? entities : entities.slice(0, 5)).map((entity) => (
                                <div key={entity.id} className="sd-player-entity">
                                    {entityPicture(entity) ? <img src={entityPicture(entity)} alt="" /> : <span />}
                                    <div>
                                        <strong>{entity.name}</strong>
                                        <small>{entity.description}</small>
                                    </div>
                                </div>
                            ))}
                            {entities.length > 5 ? (
                                <button type="button" className="sd-player-more" onClick={() => setShowAll(!showAll)}>
                                    {showAll ? "收起" : "显示更多"}
                                    <ChevronDown aria-hidden />
                                </button>
                            ) : null}
                        </div>
                    </section>
                </div>
                <footer>
                    {menu ? (
                        <div className="sd-edit-menu">
                            {EDIT_KINDS.map((kind) => {
                                const on = kinds.includes(kind.id);
                                return (
                                    <button key={kind.id} type="button" role="menuitemcheckbox" aria-checked={on} className={on ? "is-on" : ""} onClick={() => setKinds(on ? kinds.filter((item) => item !== kind.id) : [...kinds, kind.id])}>
                                        <i>
                                            <kind.icon aria-hidden />
                                        </i>
                                        <span>{kind.label}</span>
                                        <em className="sd-edit-price">{kind.id === "music" ? (musicQuote > 0 ? `约 ${money(musicQuote)}` : "价格待定") : "免费"}</em>
                                        <Check className="sd-edit-check" aria-hidden />
                                    </button>
                                );
                            })}
                            {kinds.includes("subtitles") ? (
                                <div className="sd-sub-lang" role="radiogroup" aria-label="字幕语言">
                                    <span>字幕语言</span>
                                    {SUBTITLE_LANGUAGES.map((item) => (
                                        <button key={item.id} type="button" role="radio" aria-checked={subtitleLanguage === item.id} className={subtitleLanguage === item.id ? "is-on" : undefined} onClick={() => setSubtitleLanguage(item.id)}>
                                            {item.label}
                                        </button>
                                    ))}
                                </div>
                            ) : null}
                        </div>
                    ) : null}
                    <button
                        type="button"
                        className="sd-btn is-accent is-block sd-edit-run"
                        disabled={editing || (menu && kinds.length === 0)}
                        onClick={() => {
                            if (!menu) {
                                setMenu(true);
                                return;
                            }
                            setMenu(false);
                            onAutoEdit(kinds, subtitleLanguage);
                        }}
                    >
                        {editing ? <Loader2 className="sd-spin" aria-hidden /> : <Sparkles aria-hidden />}
                        {editing ? "剪辑中…" : menu ? "开始自动剪辑" : "自动剪辑"}
                        {!editing && menu && kinds.includes("music") && musicQuote > 0 ? <span className="sd-btn-dim">{money(musicQuote)}</span> : null}
                    </button>
                    <button type="button" className="sd-btn is-dark is-block" disabled={editing} onClick={onDownload}>
                        <Download aria-hidden />
                        下载第 {number} 集
                    </button>
                </footer>
            </aside>
        </div>
    );
}

/** 导出窗口：原片、剪辑版、片段、角色与场景，打包下载。 */
export function ShortDramaExportModal({ project: fullProject, onClose, onChange }: { project: ShortDramaProject; onClose: () => void; onChange: (next: ShortDramaProject) => void }) {
    const { message } = App.useApp();
    const [tab, setTab] = useState<"all" | "videos" | "assets">("all");
    const exportable = [1, ...(fullProject.state?.more || []).map((slot) => slot.number)].filter((number) => (episodeProject(fullProject, number).state?.episode?.clips || []).some((clip) => takeURL(clip)));
    const [episodeNumber, setEpisodeNumber] = useState(exportable[0] || 1);
    const project = episodeProject(fullProject, episodeNumber);
    const clips = project.state?.episode?.clips || [];
    const films = project.state?.edit?.films || [];
    const exportFile = project.state?.edit?.export;
    const running = project.state?.edit?.status === "running" && project.state.edit.task === "export";
    const entities = (project.state?.cast?.entities || []).filter((entity) => !entity.words);
    const ready = entities.filter((entity) => entityPicture(entity)).length;
    const seconds = clips.reduce((sum, clip) => sum + (takeURL(clip) ? clip.seconds : 0), 0);
    const edit = [...films].reverse().find((film) => film.kind === "edit");
    useEffect(() => {
        const close = (event: KeyboardEvent) => event.key === "Escape" && onClose();
        window.addEventListener("keydown", close);
        return () => window.removeEventListener("keydown", close);
    }, [onClose]);
    const rows = [
        { id: "episodes", group: "videos", title: "剧集", detail: `${clips.some((clip) => takeURL(clip)) ? 1 : 0} 个影片 · ${formatTime(seconds)}`, image: clips.find((clip) => takeURL(clip)) ? undefined : undefined },
        ...(edit ? [{ id: "edited", group: "videos", title: "剪辑版", detail: `1 个影片 · ${formatTime(edit.seconds || 0)}`, image: undefined }] : []),
        { id: "clips", group: "videos", title: "片段", detail: `${clips.filter((clip) => takeURL(clip)).length} 个影片`, image: undefined },
        { id: "cast", group: "assets", title: "角色与场景", detail: `${ready}/${entities.length} 完成`, image: entities[0] ? entityPicture(entities[0]) : undefined },
    ].filter((row) => tab === "all" || row.group === tab);
    const zip = async () => {
        if (exportFile?.url) {
            window.open(exportFile.url, "_blank", "noopener");
            return;
        }
        try {
            onChange(await startShortDramaEdit(project.id, { task: "export", episode: episodeNumber }));
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        }
    };
    return (
        <div className="sd-modal-mask" role="dialog" aria-modal="true" aria-label="导出" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
            <div className="sd-export-modal">
                <header>
                    <strong>导出</strong>
                    <button type="button" className="sd-round-btn" aria-label="关闭" onClick={onClose}>
                        <X aria-hidden />
                    </button>
                </header>
                {exportable.length > 1 ? (
                    <div className="sd-export-tabs">
                        {exportable.map((number) => (
                            <button key={number} type="button" className={episodeNumber === number ? "is-active" : undefined} onClick={() => setEpisodeNumber(number)}>
                                第 {number} 集
                            </button>
                        ))}
                    </div>
                ) : null}
                <div className="sd-export-tabs">
                    {(
                        [
                            ["all", "全部"],
                            ["videos", "影片"],
                            ["assets", "素材"],
                        ] as const
                    ).map(([id, label]) => (
                        <button key={id} type="button" className={tab === id ? "is-active" : undefined} onClick={() => setTab(id)}>
                            {label}
                        </button>
                    ))}
                </div>
                <div className="sd-export-list">
                    {rows.map((row) => (
                        <div key={row.id} className="sd-export-row">
                            <span className="sd-export-thumb">{row.image ? <img src={row.image} alt="" /> : <Video aria-hidden />}</span>
                            <div>
                                <strong>{row.title}</strong>
                                <small>{row.detail}</small>
                            </div>
                        </div>
                    ))}
                </div>
                <button type="button" className="sd-btn is-accent is-block" disabled={running} onClick={() => void zip()}>
                    {running ? <Loader2 className="sd-spin" aria-hidden /> : <Download aria-hidden />}
                    {running ? "正在打包…" : exportFile?.url ? "下载 ZIP" : "打包 ZIP"}
                </button>
            </div>
        </div>
    );
}

function ClipPanel({
    project,
    episode,
    clip,
    settings,
    act,
    acting,
    onEditInChat,
}: {
    project: ShortDramaProject;
    episode: number;
    clip: ShortDramaClip;
    settings: { model: string; quality: string; count: number };
    act: (action: ShortDramaEpisodeAction) => void;
    acting: boolean;
    onEditInChat: (target: ShortDramaChatTarget) => void;
}) {
    const { message } = App.useApp();
    const isAdmin = useUserStore((state) => state.user?.role === "admin");
    const [open, setOpen] = useState(false);
    const [more, setMore] = useState(false);
    const url = takeURL(clip);
    const entities = project.state?.cast?.entities || [];
    const castNames = new Set(clip.cast || []);
    const cast = entities.filter((entity) => !entity.words && (castNames.has(entity.name) || (entity.kind !== "character" && (clip.prompt || "").includes(`(${entity.kind} ${entity.name.toLowerCase()})`))));
    const cost = (clip.cost || 0) * settings.count;
    return (
        <section className="sd-clip-panel">
            <div className="sd-clip-video">
                {url ? (
                    <video key={url} src={url} controls playsInline preload="metadata" />
                ) : busy(clip.take) ? (
                    <span className="sd-clip-empty">
                        <span className="sd-clip-empty-icon">
                            <Loader2 className="sd-spin" aria-hidden />
                        </span>
                        生成中
                    </span>
                ) : (
                    <span className="sd-clip-empty">
                        <span className="sd-clip-empty-icon">
                            <Video aria-hidden />
                        </span>
                        {clip.take?.status === "failed"
                            ? translateKnownText(clip.take.error || "") || "生成失败"
                            : clip.take?.status === "waiting"
                              ? clip.extends
                                  ? `延续第 ${clip.extends} 段，等它生成完就会自动送出`
                                  : `接在第 ${clip.after} 段后面，等它生成完就会用它的最后一格自动送出`
                              : "还没生成"}
                    </span>
                )}
            </div>
            <div className="sd-clip-info">
                <p className="sd-clip-title">
                    {episode}.{clip.n} {clip.title}
                </p>
                {clip.take?.check ? <p className="sd-ep-notice">这一段不能用：{clip.take.check}。合成整集时会被拿掉，建议重新生成。</p> : null}
                {cast.length ? (
                    <>
                        <h4>出场角色与场景</h4>
                        <div className="sd-clip-cast">
                            {cast.map((entity) => (
                                <button key={entity.id} type="button" className="sd-cast-chip" onClick={() => onEditInChat({ entity: entity.id, name: entity.name, image: entityPicture(entity) })} title="在聊天里修改">
                                    <span className="sd-cast-chip-img">{entityPicture(entity) ? <img src={entityPicture(entity)} alt="" /> : null}</span>
                                    <span className="sd-cast-chip-text">
                                        <b>{entity.name}</b>
                                        <small>基本造型</small>
                                    </span>
                                </button>
                            ))}
                        </div>
                    </>
                ) : null}
                <h4>Prompt</h4>
                <div className={`sd-prompt${open ? " is-open" : ""}`}>
                    <p>{clip.prompt}</p>
                    <button type="button" onClick={() => setOpen(!open)}>
                        {open ? "收起" : "更多"}
                        <ChevronDown aria-hidden />
                    </button>
                </div>
                {url || clip.takes?.length || (clip.extra || []).some(busy) ? (
                    <>
                        <h4>历史版本</h4>
                        <div className="sd-history">
                            {[...(clip.takes || []).map((take, i) => ({ take, resource: clip.takeResources?.[i], current: false })), ...(url ? [{ take: url, resource: clip.take?.resources?.[0], current: true }] : [])].map((version, i) => (
                                <div key={version.take} className="sd-history-item">
                                    <button
                                        type="button"
                                        className={version.current ? "is-current" : undefined}
                                        disabled={acting || version.current || !version.resource}
                                        title={version.current ? "目前用的版本" : "改用这个版本"}
                                        onClick={() => act({ action: "use", clip: clip.n, take: version.resource })}
                                    >
                                        <video src={version.take} muted preload="metadata" />
                                        <b>{i + 1}</b>
                                        <small>{settings.quality}</small>
                                    </button>
                                    <button
                                        type="button"
                                        className="sd-history-edit"
                                        aria-label="在聊天里修改"
                                        data-tip={translateKnownText("在聊天里修改") || "在聊天里修改"}
                                        onClick={() => onEditInChat({ entity: `clip:${episode}.${clip.n}`, name: `${episode}.${clip.n} ${clip.title || ""}`.trim() })}
                                    >
                                        <WandSparkles aria-hidden />
                                    </button>
                                </div>
                            ))}
                            {(clip.extra || []).filter(busy).map((gen, i) => (
                                <span key={`${gen.job}-${i}`} className="sd-history-pending">
                                    <Loader2 className="sd-spin" aria-hidden />
                                </span>
                            ))}
                        </div>
                    </>
                ) : null}
                <div className="sd-clip-bar">
                    <button type="button" className="sd-bar-main" disabled={acting || busy(clip.take) || !clip.params} onClick={() => act({ action: url ? "regenerate" : "generate", clip: clip.n })}>
                        {url ? <RefreshCw aria-hidden /> : <Sparkles aria-hidden />}
                        {url ? "重新生成" : "生成"}
                        <b>
                            <Sparkles aria-hidden />
                            {money(cost)}
                        </b>
                    </button>
                    <span className="sd-bar-seg">{project.aspectRatio}</span>
                    {isAdmin ? (
                        <Dropdown className="sd-bar-seg" label={VIDEO_MODELS.find((item) => item.id === settings.model)?.label || settings.model} value={settings.model} options={VIDEO_MODELS} onChange={(model) => act({ action: "settings", model })} />
                    ) : null}
                    <Dropdown
                        className="sd-bar-seg is-lit"
                        label={VIDEO_QUALITIES.find((item) => item.id === settings.quality)?.label || settings.quality}
                        value={settings.quality}
                        options={VIDEO_QUALITIES}
                        onChange={(quality) => act({ action: "settings", quality })}
                    />
                    <fieldset className="sd-bar-seg sd-bar-count" aria-label="一次生成几个版本">
                        <button type="button" aria-label="少一个" disabled={settings.count <= 1} onClick={() => act({ action: "settings", count: settings.count - 1 })}>
                            −
                        </button>
                        <span>{settings.count}</span>
                        <button type="button" aria-label="多一个" disabled={settings.count >= 4} onClick={() => act({ action: "settings", count: settings.count + 1 })}>
                            +
                        </button>
                    </fieldset>
                    <div className="sd-dd sd-bar-more">
                        <button type="button" className="sd-bar-seg is-round" aria-label="更多" onClick={() => setMore(!more)}>
                            ⋯
                        </button>
                        {more ? (
                            <div className="sd-dd-menu is-actions is-up" onMouseLeave={() => setMore(false)}>
                                {url ? (
                                    <a href={url} download target="_blank" rel="noreferrer">
                                        <Download aria-hidden />
                                        下载这一段
                                    </a>
                                ) : null}
                                <button
                                    type="button"
                                    onClick={() => {
                                        void navigator.clipboard?.writeText(clip.prompt || "").then(() => message.success("已复制 prompt"));
                                        setMore(false);
                                    }}
                                >
                                    <Copy aria-hidden />
                                    复制 prompt
                                </button>
                            </div>
                        ) : null}
                    </div>
                </div>
            </div>
        </section>
    );
}

/** 第 3 步「剧集」，对应 Higgs 的 /episodes。 */
function EpisodeView({
    project: fullProject,
    number,
    embedded,
    onChange,
    onEditInChat,
}: {
    project: ShortDramaProject;
    number: number;
    embedded?: boolean;
    onChange: (next: ShortDramaProject) => void;
    onEditInChat: (target: ShortDramaChatTarget) => void;
}) {
    const { message, modal } = App.useApp();
    const project = episodeProject(fullProject, number);
    const slot = number > 1 ? fullProject.state?.more?.find((item) => item.number === number) : undefined;
    const episode = project.state?.episode;
    const edit = project.state?.edit;
    const clips = useMemo(() => episode?.clips || [], [episode]);
    const settings = episode?.settings || { model: "seedance_2_5", quality: "480p", count: 1 };
    const [selected, setSelected] = useState<number | null>(null);
    const [acting, setActing] = useState(false);
    const [playing, setPlaying] = useState<"" | "play" | "edit">("");
    const [moreText, setMoreText] = useState(false);
    const done = clips.filter((clip) => takeURL(clip)).length;
    const pending = clips.filter((clip) => !takeURL(clip) && !busy(clip.take));
    const pendingCost = pending.reduce((sum, clip) => sum + (clip.cost || 0) * settings.count, 0);
    const current = clips.find((clip) => clip.n === selected) || clips[0];
    const films = edit?.films || [];
    const editing = edit?.status === "running";
    const allDone = clips.length > 0 && done === clips.length;
    const inEpisode = episodeEntityIds(project.state?.plan);
    const people = (project.state?.cast?.entities || []).filter((entity) => !entity.words && (!inEpisode.size || inEpisode.has(`${entity.kind}:${entity.id}`)));
    // 简介只显示第一段：旧资料里 AI 的工作说明接在空一行之后，不给用户看。
    const synopsis = firstParagraph(number > 1 ? slot?.synopsis : project.state?.analysis?.overview?.teaser);
    const stale = clips.some((clip) => !clip.params && !clip.extends && !takeURL(clip));

    const replan = () =>
        modal.confirm({
            title: "重新排分镜",
            content: "用现有的角色和场景重新排每一段的分镜和视频描述，不收费，大约 3–6 分钟。已经生成的片段会清掉。",
            okText: "重新排",
            cancelText: "取消",
            onOk: () => act({ action: "replan" }),
        });

    const act = async (action: ShortDramaEpisodeAction) => {
        setActing(true);
        try {
            onChange(await actShortDramaEpisode(project.id, { ...action, episode: number }));
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        } finally {
            setActing(false);
        }
    };

    const runEdit = async (input: Parameters<typeof startShortDramaEdit>[1]) => {
        try {
            onChange(await startShortDramaEdit(project.id, { ...input, episode: number }));
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        }
    };

    const download = () => {
        const film = films.find((item) => item.id === (edit?.selected || "original")) || films.find((item) => item.kind === "original");
        if (film?.url) {
            window.open(film.url, "_blank", "noopener");
            return;
        }
        void runEdit({ task: "original" });
        message.info("正在合成整集，好了会出现下载按钮");
    };

    const generateAll = () =>
        modal.confirm({
            title: "生成整集",
            content: `生成 ${pending.length} 段（${settings.quality}${settings.count > 1 ? `，每段 ${settings.count} 个版本` : ""}），约 ${creditText(pendingCost)}。`,
            okText: "生成",
            cancelText: "取消",
            onOk: () => act({ action: "generate" }),
        });

    if (embedded && (!episode || episode.status === "planning" || episode.status === "failed")) {
        return (
            <article className="sd-episode-card is-waiting">
                <div className="sd-episode-info">
                    <span className="sd-ep-status">
                        {episode?.status === "failed" ? <span className="sd-ring" /> : <Loader2 className="sd-spin" aria-hidden />}
                        {episode?.status === "failed" ? translateKnownText(episode.error || "") || "分镜没有排好" : "正在排分镜…"}
                    </span>
                    <h3>
                        {number}. {project.title}
                    </h3>
                    {episode?.status === "failed" ? (
                        <div className="sd-ep-actions">
                            <button type="button" className="sd-btn is-small is-accent" disabled={acting} onClick={() => void act({ action: "replan" })}>
                                <RefreshCw aria-hidden />
                                重新排分镜
                            </button>
                        </div>
                    ) : (
                        <p className="sd-ep-desc">AI 正在设计镜头、对白时间和每段的视频描述，大约 3–6 分钟，这一步不收费。</p>
                    )}
                </div>
            </article>
        );
    }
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
                        <span>大约 3–6 分钟，这一步不收费。</span>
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
                        <span>修好之后可以直接重新排分镜。</span>
                    </div>
                    <button type="button" className="sd-btn is-small is-accent" disabled={acting} onClick={() => void act({ action: "replan" })}>
                        <RefreshCw aria-hidden />
                        重新排分镜
                    </button>
                </section>
            </main>
        );
    }
    const editFilms = films.filter((film) => film.kind === "edit");
    const editView = editFilms.find((film) => film.id === edit?.selected && film.url);
    const card = (
        <article className="sd-episode-card">
            <div className="sd-episode-top">
                <div className="sd-episode-info">
                    {editFilms.length ? (
                        <div className="sd-ep-switch">
                            <button type="button" className={edit?.selected?.startsWith("edit") ? undefined : "is-active"} onClick={() => void runEdit({ task: "select", film: "original" })}>
                                <Video aria-hidden />
                                {clips.length} 段
                            </button>
                            {(() => {
                                const shown = editFilms.find((film) => film.id === edit?.selected) || editFilms[editFilms.length - 1];
                                const others = editFilms.length - 1;
                                return (
                                    <>
                                        <button type="button" className={edit?.selected === shown.id ? "is-active" : undefined} onClick={() => void runEdit({ task: "select", film: shown.id })}>
                                            <Crop aria-hidden />
                                            {filmName(shown)}
                                        </button>
                                        {others > 0 ? (
                                            <button type="button" title="其他剪辑版本" onClick={() => setPlaying("play")}>
                                                +{others}
                                            </button>
                                        ) : null}
                                    </>
                                );
                            })()}
                        </div>
                    ) : (
                        <span className="sd-ep-status">
                            {editing ? <Loader2 className="sd-spin" aria-hidden /> : allDone ? <span className="sd-ring is-done" /> : <span className="sd-ring" />}
                            {editing ? "剪辑中" : allDone ? "可以剪辑了" : `${done} / ${clips.length} 段`}
                        </span>
                    )}
                    <h3>
                        {number}. {number > 1 ? project.title : episode.title || project.title}
                    </h3>
                    {synopsis ? (
                        <p className={`sd-ep-desc${moreText ? " is-open" : ""}`}>
                            {synopsis}
                            <button type="button" onClick={() => setMoreText(!moreText)}>
                                {moreText ? "收起" : "更多"}
                            </button>
                        </p>
                    ) : null}
                    <EpisodeCastMenu people={people} />
                    <div className="sd-ep-actions">
                        <button type="button" className="sd-btn is-small is-light" disabled={!done} onClick={() => setPlaying("play")}>
                            <Play aria-hidden />
                            播放
                        </button>
                        {allDone && !editView ? (
                            <button type="button" className="sd-btn is-small is-dark" disabled={editing} onClick={() => setPlaying("edit")}>
                                自动剪辑
                                <Sparkles aria-hidden />
                            </button>
                        ) : pending.length && !editView ? (
                            <button type="button" className="sd-btn is-small is-accent" disabled={acting || !pendingCost} onClick={generateAll}>
                                全部生成
                                <Sparkles aria-hidden />
                                {money(pendingCost)}
                            </button>
                        ) : null}
                        {allDone ? (
                            <button type="button" className="sd-btn is-small is-dark" disabled={editing} onClick={download}>
                                <Download aria-hidden />
                                下载
                            </button>
                        ) : null}
                        {embedded ? (
                            <>
                                {editing ? (
                                    <button type="button" className="sd-btn is-small is-dark" onClick={() => void stopShortDramaWork(project.id).then(onChange)}>
                                        <Loader2 className="sd-spin" aria-hidden />
                                        剪辑中 · 停止
                                    </button>
                                ) : null}
                                {stale && !editView ? (
                                    <button type="button" className="sd-btn is-small is-accent" disabled={acting} onClick={replan}>
                                        <RefreshCw aria-hidden />
                                        重新排分镜
                                    </button>
                                ) : null}
                                {editView ? null : (
                                    <Dropdown
                                        className="sd-btn-dd is-small"
                                        label={VIDEO_QUALITIES.find((item) => item.id === settings.quality)?.label || settings.quality}
                                        value={settings.quality}
                                        options={VIDEO_QUALITIES}
                                        onChange={(quality) => void act({ action: "settings", quality })}
                                    />
                                )}
                            </>
                        ) : null}
                    </div>
                </div>
                {editView ? (
                    <div className="sd-clip-strip">
                        <button type="button" className="sd-clip-thumb is-active" aria-label="播放剪辑版" onClick={() => setPlaying("play")}>
                            <video src={editView.url} muted preload="metadata" />
                            <em>{filmName(editView)}</em>
                        </button>
                    </div>
                ) : (
                    <div className="sd-clip-strip">
                        {clips.map((clip) => {
                            const url = takeURL(clip);
                            return (
                                <button key={clip.n} type="button" className={`sd-clip-thumb${clip.n === current?.n ? " is-active" : ""}`} onClick={() => setSelected(clip.n)}>
                                    {url ? <video src={url} muted preload="metadata" /> : busy(clip.take) ? <Loader2 className="sd-spin" aria-hidden /> : null}
                                    <span>{clip.n}</span>
                                    {url ? <em>{settings.quality}</em> : null}
                                </button>
                            );
                        })}
                    </div>
                )}
            </div>
            {current && !editView ? <ClipPanel project={project} episode={number} clip={current} settings={settings} act={(action) => void act(action)} acting={acting} onEditInChat={onEditInChat} /> : null}
            {edit?.status === "failed" ? <p className="sd-ep-error">{translateKnownText(edit.error || "") || "剪辑失败"}</p> : null}
            {edit?.notes?.length ? <p className="sd-ep-notice">{edit.notes.map((note) => translateKnownText(note) || note).join(" ")}</p> : null}
            {embedded && stale ? <p className="sd-ep-notice">这一集的生成资料不完整，片段生成不了。按「重新排分镜」，会沿用现有的角色和场景重排，不收费。</p> : null}
        </article>
    );
    const player = playing ? (
        <EpisodePlayer
            project={project}
            number={number}
            seriesTitle={fullProject.title}
            episodeCount={1 + (fullProject.state?.more?.length || 0)}
            clips={clips}
            films={films}
            selectedFilm={edit?.selected || ""}
            onSelectFilm={(film) => void runEdit({ task: "select", film })}
            onAutoEdit={(kinds, subtitleLanguage) => void runEdit({ task: "edit", kinds, subtitleLanguage })}
            onDownload={download}
            editing={editing}
            openMenu={playing === "edit"}
            onClose={() => setPlaying("")}
        />
    ) : null;
    if (embedded) {
        return (
            <>
                {card}
                {player}
            </>
        );
    }
    return (
        <main className="sd-page sd-episodes">
            <div className="sd-page-head">
                <h1>剧集</h1>
                <div className="sd-page-actions">
                    {editing ? (
                        <button type="button" className="sd-btn is-dark" onClick={() => void stopShortDramaWork(project.id).then(onChange)}>
                            <Loader2 className="sd-spin" aria-hidden />
                            剪辑中 · 停止
                        </button>
                    ) : null}
                    {stale ? (
                        <button type="button" className="sd-btn is-accent" disabled={acting} onClick={replan}>
                            <RefreshCw aria-hidden />
                            重新排分镜
                        </button>
                    ) : pending.length ? (
                        <button type="button" className="sd-btn is-accent" disabled={acting || !pendingCost} onClick={generateAll}>
                            生成整集
                            <Sparkles aria-hidden />
                            {money(pendingCost)}
                        </button>
                    ) : null}
                    <Dropdown
                        className="sd-btn-dd"
                        label={VIDEO_QUALITIES.find((item) => item.id === settings.quality)?.label || settings.quality}
                        value={settings.quality}
                        options={VIDEO_QUALITIES}
                        onChange={(quality) => void act({ action: "settings", quality })}
                    />
                    <span className="sd-btn-dd is-static">{project.aspectRatio}</span>
                </div>
            </div>
            {stale ? <p className="sd-ep-notice">这一集的生成资料不完整，片段生成不了。按「重新排分镜」，会沿用现有的角色和场景重排，不收费。</p> : null}
            {card}
            {player}
        </main>
    );
}

/** 第 n 集看到的项目：plan / episode / edit 换成那一集的，标题用集名。 */
export function episodeProject(project: ShortDramaProject, number: number): ShortDramaProject {
    if (number <= 1) return project;
    const slot = project.state?.more?.find((item) => item.number === number);
    return { ...project, title: slot?.title || project.title, state: { ...project.state, plan: slot?.plan, episode: slot?.episode, edit: slot?.edit } };
}

function episodeEntityIds(plan?: ShortDramaPlan) {
    const ids = new Set<string>();
    for (const [kind, list] of [
        ["character", plan?.characters],
        ["location", plan?.locations],
        ["prop", plan?.props],
    ] as const) {
        for (const entity of list || []) ids.add(`${kind}:${String(entity.id)}`);
    }
    return ids;
}

/** 第 3 步：一集就是原来的样子；多集时照 Higgs 分成「已排好」和「等着排分镜」两区，每集一张卡。 */
export function ShortDramaEpisodesStep({ project, onChange, onEditInChat }: { project: ShortDramaProject; onChange: (next: ShortDramaProject) => void; onEditInChat: (target: ShortDramaChatTarget) => void }) {
    const { message } = App.useApp();
    const [planning, setPlanning] = useState(false);
    const slots = (project.state?.more || []).filter((slot) => slot.analysis?.status === "completed");
    if (!slots.length) return <EpisodeView project={project} number={1} onChange={onChange} onEditInChat={onEditInChat} />;
    const entities = project.state?.cast?.entities || [];
    const numbers = [1, ...slots.map((slot) => slot.number)];
    const missingLooks = (number: number) => {
        const ids = episodeEntityIds(episodeProject(project, number).state?.plan);
        return entities.filter((entity) => !entity.words && ids.has(`${entity.kind}:${entity.id}`) && (entity.kind === "character" ? entity.sheet?.status !== "succeeded" : entity.image?.status !== "succeeded"));
    };
    const started = (number: number) => Boolean(episodeProject(project, number).state?.episode);
    const waiting = numbers.filter((number) => !started(number));
    const planned = numbers.filter(started);
    const plan = async (list: number[]) => {
        setPlanning(true);
        try {
            let next = project;
            for (const number of list) next = await startShortDramaEpisodes(project.id, number);
            onChange(next);
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        } finally {
            setPlanning(false);
        }
    };
    const ready = waiting.filter((number) => missingLooks(number).length === 0);
    return (
        <main className="sd-page sd-episodes">
            <div className="sd-page-head">
                <h1>剧集</h1>
                <div className="sd-page-actions">
                    <button type="button" className="sd-btn is-accent" disabled={planning || !ready.length} onClick={() => void plan(ready)}>
                        全部排分镜
                    </button>
                    <span className="sd-btn-dd is-static">{project.aspectRatio}</span>
                </div>
            </div>
            {planned.length ? (
                <section className="sd-ep-section">
                    <h2>已排好</h2>
                    {planned.map((number) => (
                        <EpisodeView key={number} project={project} number={number} embedded onChange={onChange} onEditInChat={onEditInChat} />
                    ))}
                </section>
            ) : null}
            {waiting.length ? (
                <section className="sd-ep-section">
                    <h2>等着排分镜</h2>
                    <p className="sd-ep-section-note">生成之前，每一集要先分成几段，并定好每一段出现的角色。</p>
                    {waiting.map((number) => {
                        const view = episodeProject(project, number);
                        const slot = project.state?.more?.find((item) => item.number === number);
                        const missing = missingLooks(number);
                        return (
                            <article key={number} className="sd-episode-card is-waiting">
                                <div className="sd-episode-top">
                                    <div className="sd-episode-info">
                                        <div className="sd-ep-chips">
                                            <span className="sd-ep-status">
                                                <span className="sd-ring" />
                                                还没排分镜
                                            </span>
                                            {missing.length ? <span className="sd-ep-missing">缺 {missing.length} 个造型</span> : null}
                                        </div>
                                        <h3>
                                            {number}. {view.title}
                                        </h3>
                                        {slot?.synopsis ? <p className="sd-ep-desc">{firstParagraph(slot.synopsis)}</p> : null}
                                        <div className="sd-ep-actions">
                                            <button type="button" className="sd-btn is-small is-dark" disabled={planning || missing.length > 0} title={missing.length ? "先到「角色与场景」把缺的造型生成好" : undefined} onClick={() => void plan([number])}>
                                                排分镜
                                            </button>
                                        </div>
                                    </div>
                                    {missing.length ? (
                                        <div className="sd-ep-missing-row">
                                            {missing.map((entity) => (
                                                <div key={entity.id} className="sd-ep-missing-tile">
                                                    <Video aria-hidden />
                                                    <span>{entity.name}</span>
                                                </div>
                                            ))}
                                        </div>
                                    ) : null}
                                </div>
                            </article>
                        );
                    })}
                </section>
            ) : null}
        </main>
    );
}
