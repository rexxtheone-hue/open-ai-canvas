import { useEffect, useRef, useState } from "react";
import { App } from "antd";

import { creditNumber, creditText, paysRinggit } from "@/lib/credit-display";
import { actShortDramaCast, startShortDramaCast, type ShortDramaCastAction, type ShortDramaCastEntity, type ShortDramaGen, type ShortDramaPlan, type ShortDramaProject } from "@/services/api/short-drama";
import { translateKnownText } from "@/lib/i18n/runtime";
import { ArrowRight, Check, ChevronDown, Download, Film, Filter, Loader2, Maximize2, PenLine, Plus, RefreshCw, RotateCcw, Search, Sparkles, X } from "../studio-icons";
import type { ShortDramaChatTarget } from "./short-drama-agent";

// 单价（积分），与后台模型价格一致：Midjourney 一次 4 张脸、Nano Banana 2K 服装、Seedream 5.5 2K 设定图/场景/道具。
const PRICE = { faces: 79, ageFace: 40, outfit: 40, picture: 19.72 };

type Tab = "all" | "character" | "location" | "prop";

type EpisodeRef = { number: number; title: string; ids: Set<string> };

function planIds(plan?: ShortDramaPlan) {
    const ids = new Set<string>();
    for (const [kind, list] of [["character", plan?.characters], ["location", plan?.locations], ["prop", plan?.props]] as const) {
        for (const entity of list || []) ids.add(`${kind}:${String(entity.id)}`);
    }
    return ids;
}

/** 每一集出现的角色、地点、道具（Higgs 选角页的「All episodes ▾」）。 */
function projectEpisodes(project: ShortDramaProject): EpisodeRef[] {
    const state = project.state;
    const out: EpisodeRef[] = [{ number: 1, title: String(state?.plan?.title || project.title), ids: planIds(state?.plan) }];
    for (const slot of state?.more || []) {
        if (slot.plan) out.push({ number: slot.number, title: slot.title, ids: planIds(slot.plan) });
    }
    return out;
}

function episodesLabel(entity: ShortDramaCastEntity, episodes: EpisodeRef[]) {
    const key = `${entity.kind}:${entity.id}`;
    const inside = episodes.filter((episode) => episode.ids.has(key)).map((episode) => episode.number);
    if (episodes.length > 1 && inside.length === episodes.length) return "全部剧集";
    if (!inside.length) return "";
    return `第 ${inside.join("、")} 集`;
}

function busy(gen?: ShortDramaGen) {
    return gen?.status === "queued" || gen?.status === "running";
}

function done(gen?: ShortDramaGen) {
    return gen?.status === "succeeded" && Boolean(gen.results?.length);
}

function entityReady(entity: ShortDramaCastEntity) {
    if (entity.words) return true;
    if (entity.kind === "character") return done(entity.sheet);
    return done(entity.image);
}

/** 图标旁的价格：积分只写数字，马币带 RM。 */
function money(value: number) {
    return paysRinggit() ? creditText(value) : creditNumber(value);
}

function remainingCost(entities: ShortDramaCastEntity[]) {
    let total = 0;
    for (const entity of entities) {
        if (entity.words) continue;
        if (entity.kind !== "character") {
            if (!done(entity.image) && !busy(entity.image)) total += PRICE.picture;
            continue;
        }
        if (entity.drawn) {
            if (!done(entity.sheet) && !busy(entity.sheet)) total += PRICE.picture;
            continue;
        }
        if (!entity.face) total += entity.ageOf ? PRICE.ageFace : PRICE.faces;
    }
    return total;
}

function pictureOf(entity: ShortDramaCastEntity) {
    if (entity.kind === "character") return entity.face?.picked || entity.sheet?.results?.[0];
    return entity.image?.results?.[0];
}

function statusOf(entity: ShortDramaCastEntity): { label: string; tone: "ok" | "warn" | "busy" | "idle" } {
    if (entity.words) return { label: "只用文字描述", tone: "idle" };
    if (entityReady(entity)) return { label: "完成", tone: "ok" };
    if (entity.waiting) return { label: `等 ${entity.waiting} 的脸`, tone: "idle" };
    if (entity.kind === "character" && !entity.drawn && done(entity.face) && !entity.face?.picked) return { label: "挑一张脸", tone: "warn" };
    if ([entity.face, entity.outfit, entity.sheet, entity.image].some(busy)) return { label: "生成中", tone: "busy" };
    if (entity.kind === "character" && !entity.drawn) return { label: "还没有脸", tone: "idle" };
    return { label: "还没有图", tone: "idle" };
}

function ageYears(age?: string) {
    const lower = (age || "").toLowerCase();
    const number = lower.match(/\d+/);
    if (number) return Number(number[0]);
    const tens = ["twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"].findIndex((word) => lower.startsWith(word));
    return tens >= 0 ? (tens + 2) * 10 + 4 : 0;
}

function ageLabel(age?: string) {
    const lower = (age || "").toLowerCase();
    const number = lower.match(/\d+/);
    if (number) return `${number[0]} 岁`;
    const tens = ["twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"].findIndex((word) => lower.startsWith(word));
    return tens >= 0 ? `${(tens + 2) * 10} 多岁` : "";
}

/** 同一个人的不同年龄放在一组：最先出场的那张卡（没有 ageOf 的）在前，其余按年龄由大到小。 */
function ageFamilies(items: ShortDramaCastEntity[], all: ShortDramaCastEntity[]) {
    const rootOf = (entity: ShortDramaCastEntity) => {
        let current = entity;
        for (let steps = 0; current.ageOf && steps < 10; steps++) {
            const prev = all.find((other) => other.kind === "character" && other.id === current.ageOf);
            if (!prev) break;
            current = prev;
        }
        return current.id;
    };
    const families = new Map<string, ShortDramaCastEntity[]>();
    for (const entity of items) {
        const root = rootOf(entity);
        families.set(root, [...(families.get(root) || []), entity]);
    }
    return [...families.entries()].map(([root, members]) => members.sort((a, b) => (a.id === root ? -1 : b.id === root ? 1 : ageYears(b.age) - ageYears(a.age))));
}

function roleLabel(role?: string) {
    const map: Record<string, string> = { underdog: "被看轻的主角", protector: "守护者", pure_heart: "纯真的主角", oppressor: "压迫者", impostor: "伪装者", witness: "旁观者", ally: "盟友", functional: "功能角色" };
    return role ? map[role] || role : "";
}

function TileButtons({ url, onExpand }: { url?: string; onExpand: () => void }) {
    if (!url) return null;
    return (
        <span className="sd-tile-tools">
            <a href={url} download target="_blank" rel="noreferrer" aria-label="下载" title="下载">
                <Download aria-hidden />
            </a>
            <button type="button" aria-label="放大" title="放大" onClick={onExpand}>
                <Maximize2 aria-hidden />
            </button>
        </span>
    );
}

function Lightbox({ url, onClose }: { url: string; onClose: () => void }) {
    return (
        <div className="sd-modal-mask" role="dialog" aria-modal="true" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
            <div className="sd-lightbox">
                <img src={url} alt="" />
                <button type="button" className="sd-round-btn" aria-label="关闭" onClick={onClose}>
                    <X aria-hidden />
                </button>
            </div>
        </div>
    );
}

/** 角色声音：照声音卡设计一个声音，选定后做成参考音频；整部剧共用，后面几集不用再做。同一个人成年后的各个年龄共用一个声音。 */
function VoicePanel({ entity, owner, act, acting }: { entity: ShortDramaCastEntity; owner?: ShortDramaCastEntity; act: (action: ShortDramaCastAction) => void; acting: boolean }) {
    const voice = entity.voice;
    const candidates = voice?.candidates || [];
    const designing = candidates.some((candidate) => candidate.status === "designing");
    if (owner) return null;
    return (
        <div className="sd-voice">
            <div className="sd-voice-head">
                <strong>声音</strong>
                {voice?.sampleStatus === "ready" ? <span className="sd-status is-ok">已锁定，每一集都用这个声音</span> : <span className="sd-voice-note">生成片段时会附上这个声音，让同一个角色每段听起来都一样</span>}
                <span className="sd-agent-spacer" />
                <button type="button" className="sd-btn is-small is-dark" disabled={acting || designing} onClick={() => act({ entity: entity.id, action: "voices" })}>
                    {designing ? <Loader2 className="sd-spin" aria-hidden /> : <Sparkles aria-hidden />}
                    {candidates.length ? "重新设计" : "设计声音"}
                </button>
            </div>
            {voice?.sampleStatus === "ready" && voice.sampleUrl ? (
                <div className="sd-voice-sample">
                    <span>参考声音</span>
                    <audio controls preload="none" src={voice.sampleUrl} />
                </div>
            ) : voice?.sampleStatus === "making" ? (
                <p className="sd-voice-note">
                    <Loader2 className="sd-spin" aria-hidden /> 正在用这个声音念一段台词，做成参考声音…
                </p>
            ) : null}
            {voice?.error ? <p className="sd-ep-notice">{translateKnownText(voice.error)}</p> : null}
            {candidates.length && (voice?.sampleStatus !== "ready" || designing) ? (
                <ul className="sd-voice-list">
                    {(candidates.filter((candidate) => voice?.picked && candidate.voiceId === voice.picked).length ? candidates.filter((candidate) => candidate.voiceId === voice?.picked) : candidates.slice(-1)).map((candidate, index) => (
                        <li key={`${candidate.voiceId || candidate.task || index}`} className={voice?.picked && voice.picked === candidate.voiceId ? "is-picked" : undefined}>
                            {candidate.status === "ready" && candidate.previewUrl ? (
                                <audio controls preload="none" src={candidate.previewUrl} />
                            ) : candidate.status === "designing" ? (
                                <span className="sd-voice-note">
                                    <Loader2 className="sd-spin" aria-hidden /> 设计中…
                                </span>
                            ) : candidate.status === "ready" ? (
                                <span className="sd-voice-note">已设计好</span>
                            ) : (
                                <span className="sd-voice-note">{translateKnownText(candidate.error || "") || "设计失败"}</span>
                            )}
                            {candidate.status === "ready" && candidate.voiceId ? (
                                voice?.picked === candidate.voiceId ? (
                                    <span className="sd-status is-ok">
                                        <Check aria-hidden />
                                        已选
                                    </span>
                                ) : (
                                    <button type="button" className="sd-btn is-small is-light" disabled={acting} onClick={() => act({ entity: entity.id, action: "voice", voiceId: candidate.voiceId })}>
                                        选这个
                                    </button>
                                )
                            ) : null}
                        </li>
                    ))}
                </ul>
            ) : null}
        </div>
    );
}

function EntityCard({ entity, episodes, voiceOwner, act, acting, onEditInChat }: { entity: ShortDramaCastEntity; episodes: string; voiceOwner?: ShortDramaCastEntity; act: (action: ShortDramaCastAction) => void; acting: boolean; onEditInChat: (target: ShortDramaChatTarget) => void }) {
    const [more, setMore] = useState(false);
    const [history, setHistory] = useState(false);
    const [zoom, setZoom] = useState<string | null>(null);
    const [picking, setPicking] = useState(false);
    const status = statusOf(entity);
    const face = entity.face;
    const isCharacter = entity.kind === "character";
    const candidates = face?.results || [];
    const showPicker = isCharacter && !entity.drawn && (busy(face) || (done(face) && (!face?.picked || picking)));
    const sheetBusy = busy(entity.outfit) || busy(entity.sheet);
    const main = isCharacter ? entity.sheet : entity.image;
    const mainURL = main?.results?.[0];
    const historyURLs = [...(main?.history || []), ...(isCharacter ? face?.history || [] : [])];
    const subtitle = [roleLabel(entity.role) || (entity.kind === "location" ? "地点" : entity.kind === "prop" ? "道具" : ""), entity.description].filter(Boolean).join(" · ");
    return (
        <li className="sd-entity-card">
            <div className="sd-entity-head">
                <h3>{entity.name}</h3>
                <p className={`sd-status is-${status.tone}`}>
                    {status.tone === "busy" ? <Loader2 className="sd-spin" aria-hidden /> : status.tone === "ok" ? <Check aria-hidden /> : <span className="sd-ring" />}
                    <span>{status.label}</span>
                </p>
            </div>
            {subtitle ? (
                <p className={`sd-entity-desc${more ? " is-open" : ""}`}>
                    {subtitle}
                    {subtitle.length > 110 ? (
                        <button type="button" onClick={() => setMore(!more)}>
                            {more ? "收起" : "更多"}
                        </button>
                    ) : null}
                </p>
            ) : null}
            {entity.words ? null : showPicker ? (
                <div className="sd-entity-media">
                    {busy(face)
                        ? [0, 1, 2, 3].map((index) => (
                              <span key={index} className="sd-face-slot">
                                  <Loader2 className="sd-spin" aria-hidden />
                              </span>
                          ))
                        : candidates.map((url, index) => (
                              <button
                                  key={url}
                                  type="button"
                                  className={`sd-face-option${face?.picked === url ? " is-picked" : ""}`}
                                  disabled={acting || !face?.resources?.[index]}
                                  onClick={() => {
                                      setPicking(false);
                                      act({ entity: entity.id, action: "pick", resource: face?.resources?.[index] });
                                  }}
                              >
                                  <img src={url} alt="" />
                                  <span>选这张</span>
                              </button>
                          ))}
                </div>
            ) : (
                <div className="sd-entity-media">
                    {isCharacter && !entity.drawn ? (
                        <figure className="sd-tile is-face">
                            {face?.picked ? (
                                <img src={face.picked} alt="" />
                            ) : (
                                <span className="sd-tile-empty">
                                    <span className="sd-tile-person" />
                                </span>
                            )}
                            <TileButtons url={face?.picked} onExpand={() => face?.picked && setZoom(face.picked)} />
                            {face?.picked ? (
                                <button type="button" className="sd-tile-pill" onClick={() => setPicking(true)}>
                                    换一张
                                </button>
                            ) : null}
                            <figcaption>脸</figcaption>
                        </figure>
                    ) : null}
                    {isCharacter && !entity.drawn && !face?.picked ? (
                        <div className="sd-tile-copy">
                            <strong>还没有脸</strong>
                            <span>一次生成 4 张，挑一张。</span>
                        </div>
                    ) : (
                        <figure className="sd-tile is-sheet">
                            {mainURL && done(main) ? (
                                <img src={mainURL} alt="" />
                            ) : sheetBusy || busy(main) ? (
                                <span className="sd-tile-empty">
                                    <Loader2 className="sd-spin" aria-hidden />
                                    <small>{busy(entity.outfit) ? "正在做服装" : "生成中"}</small>
                                </span>
                            ) : (
                                <span className="sd-tile-empty">
                                    <small>{main?.status === "failed" ? translateKnownText(main.error || "") || "生成失败" : "还没有图"}</small>
                                </span>
                            )}
                            <TileButtons url={done(main) ? mainURL : undefined} onExpand={() => mainURL && setZoom(mainURL)} />
                            {done(main) ? (
                                <button type="button" className="sd-tile-pill" disabled={acting} onClick={() => act({ entity: entity.id, action: isCharacter ? "sheet" : "image" })}>
                                    <RefreshCw aria-hidden />
                                    重新生成
                                </button>
                            ) : null}
                            <figcaption>
                                {isCharacter ? <i>设定图</i> : null}
                                <b>{entity.name}</b>
                                {episodes ? <em>{episodes}</em> : null}
                            </figcaption>
                        </figure>
                    )}
                    <button type="button" className="sd-tile is-add" onClick={() => onEditInChat({ entity: entity.id, name: entity.name, image: pictureOf(entity) })} title="新增造型（在聊天里说明）">
                        <span className="sd-tile-plus">
                            <Plus aria-hidden />
                        </span>
                        <small>新增造型</small>
                    </button>
                </div>
            )}
            {history && historyURLs.length ? (
                <div className="sd-entity-history">
                    {historyURLs.map((url) => (
                        <button key={url} type="button" onClick={() => setZoom(url)}>
                            <img src={url} alt="" />
                        </button>
                    ))}
                </div>
            ) : null}
            {isCharacter && !entity.words && !entity.noVoice ? <VoicePanel entity={entity} owner={voiceOwner} act={act} acting={acting} /> : null}
            <div className="sd-entity-foot">
                {entity.words ? (
                    <span className="sd-foot-note">剧本里只出现一下，拍片时用文字描述</span>
                ) : isCharacter && !entity.drawn ? (
                    <>
                        <button type="button" className="sd-foot-main" disabled={acting || busy(face) || Boolean(entity.waiting)} onClick={() => act({ entity: entity.id, action: "faces" })}>
                            {face ? <RotateCcw aria-hidden /> : <Sparkles aria-hidden />}
                            {entity.ageOf ? (face ? "重新生成这个年龄的脸" : "生成这个年龄的脸") : face ? "重新生成 4 张脸" : "生成 4 张脸"}
                            <b>
                                <Sparkles aria-hidden />
                                {money(entity.ageOf ? PRICE.ageFace : PRICE.faces)}
                            </b>
                        </button>
                        {face?.picked ? (
                            <button type="button" className="sd-foot-main" disabled={acting || sheetBusy} onClick={() => act({ entity: entity.id, action: "sheet" })}>
                                <RotateCcw aria-hidden />
                                全部重做
                                <b>
                                    <Sparkles aria-hidden />
                                    {money(PRICE.picture)}
                                </b>
                            </button>
                        ) : null}
                    </>
                ) : (
                    <button type="button" className="sd-foot-main" disabled={acting || busy(main)} onClick={() => act({ entity: entity.id, action: isCharacter ? "sheet" : "image" })}>
                        {done(main) ? <RotateCcw aria-hidden /> : <Sparkles aria-hidden />}
                        {done(main) ? "全部重做" : "生成"}
                        <b>
                            <Sparkles aria-hidden />
                            {money(PRICE.picture)}
                        </b>
                    </button>
                )}
                <span className="sd-agent-spacer" />
                {entity.words ? null : (
                    <>
                        <button type="button" className="sd-foot-ghost" disabled={!historyURLs.length} onClick={() => setHistory(!history)}>
                            <RotateCcw aria-hidden />
                            历史
                        </button>
                        <button type="button" className="sd-foot-ghost" onClick={() => onEditInChat({ entity: entity.id, name: entity.name, image: pictureOf(entity) })}>
                            <PenLine aria-hidden />
                            在聊天里修改
                        </button>
                    </>
                )}
            </div>
            {zoom ? <Lightbox url={zoom} onClose={() => setZoom(null)} /> : null}
        </li>
    );
}

/** 第 2 步「角色与场景」，对应 Higgs 的 /cast。 */
export function ShortDramaCastStep({ project, onChange, onContinue, onEditInChat }: { project: ShortDramaProject; onChange: (next: ShortDramaProject) => void; onContinue: () => void; onEditInChat: (target: ShortDramaChatTarget) => void }) {
    const { message, modal } = App.useApp();
    const cast = project.state?.cast;
    const [acting, setActing] = useState(false);
    const [tab, setTab] = useState<Tab>("all");
    const [query, setQuery] = useState("");
    const [searching, setSearching] = useState(false);
    const [episodeFilter, setEpisodeFilter] = useState(0);
    const [picker, setPicker] = useState(false);
    const pickerRef = useRef<HTMLDivElement>(null);
    useEffect(() => {
        if (!picker) return;
        const close = (event: MouseEvent) => {
            if (!pickerRef.current?.contains(event.target as Node)) setPicker(false);
        };
        const esc = (event: KeyboardEvent) => event.key === "Escape" && setPicker(false);
        window.addEventListener("mousedown", close);
        window.addEventListener("keydown", esc);
        return () => {
            window.removeEventListener("mousedown", close);
            window.removeEventListener("keydown", esc);
        };
    }, [picker]);
    const episodeRefs = projectEpisodes(project);
    const chosenEpisode = episodeRefs.find((episode) => episode.number === episodeFilter);
    const inChosen = (entity: ShortDramaCastEntity) => !chosenEpisode || chosenEpisode.ids.has(`${entity.kind}:${entity.id}`);
    const entities = (cast?.entities || []).filter(inChosen);
    const pictured = entities.filter((entity) => !entity.words);
    const ready = pictured.filter(entityReady).length;
    const cost = remainingCost(entities);
    const hidden = entities.filter((entity) => entity.words);

    const act = async (action: ShortDramaCastAction) => {
        setActing(true);
        try {
            onChange(await actShortDramaCast(project.id, action));
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        } finally {
            setActing(false);
        }
    };

    const retryCast = async () => {
        setActing(true);
        try {
            onChange(await startShortDramaCast(project.id));
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        } finally {
            setActing(false);
        }
    };

    const generateAll = () =>
        modal.confirm({
            title: "全部生成",
            content: `会为每个角色生成 4 张脸给你挑，也会生成所有场景和道具，约 ${creditText(cost)}。挑好脸之后，服装和设定图会自动生成，每个角色另外约 ${creditText(PRICE.outfit + PRICE.picture)}。`,
            okText: "生成",
            cancelText: "取消",
            onOk: () => act({ action: "all" }),
        });

    if (!cast || cast.status === "preparing") {
        return (
            <main className="sd-page">
                <div className="sd-page-head">
                    <h1 className="is-muted">正在准备角色与场景…</h1>
                </div>
                <section className="sd-card sd-cast-prep">
                    <Loader2 className="sd-spin" aria-hidden />
                    <div>
                        <strong>AI 正在为每个角色、场景和道具写生成图片的描述</strong>
                        <span>大约 2–4 分钟，这一步不收费。</span>
                    </div>
                </section>
            </main>
        );
    }
    if (cast.status === "failed") {
        return (
            <main className="sd-page">
                <div className="sd-page-head">
                    <h1>准备角色没有完成</h1>
                </div>
                <section className="sd-card sd-cast-prep">
                    <div>
                        <strong>{translateKnownText(cast.error || "") || "出错了"}</strong>
                        <span>这一步不收费，可以直接重新准备。</span>
                    </div>
                    <button type="button" className="sd-btn is-accent" disabled={acting} onClick={retryCast}>
                        {acting ? <Loader2 className="sd-spin" aria-hidden /> : <RotateCcw aria-hidden />}
                        重新准备
                    </button>
                </section>
            </main>
        );
    }
    const allReady = pictured.length > 0 && ready === pictured.length;
    const count = (kind: Tab) => {
        const list = pictured.filter((entity) => kind === "all" || entity.kind === kind);
        return `${list.filter(entityReady).length}/${list.length}`;
    };
    const groups: { title: string; kind: ShortDramaCastEntity["kind"] }[] = [
        { title: "角色", kind: "character" },
        { title: "地点", kind: "location" },
        { title: "道具", kind: "prop" },
    ];
    const visible = (entity: ShortDramaCastEntity) => (tab === "all" || entity.kind === tab) && (!query.trim() || entity.name.toLowerCase().includes(query.trim().toLowerCase()));
    return (
        <main className="sd-page sd-cast">
            <div className="sd-page-head">
                <div className="sd-head-title">
                    <h1>设定角色与场景</h1>
                    <div className="sd-dd-wrap" ref={pickerRef}>
                        <button type="button" className="sd-btn-dd" aria-haspopup="listbox" aria-expanded={picker} onClick={() => setPicker(!picker)}>
                            {chosenEpisode ? chosenEpisode.title : "全部剧集"}
                            <ChevronDown aria-hidden />
                        </button>
                        {picker ? (
                            <div className="sd-ep-picker" role="listbox" aria-label="选择剧集">
                                <p>选择剧集</p>
                                {[{ number: 0, title: "全部剧集" }, ...episodeRefs].map((option) => {
                                    const list = (cast?.entities || []).filter((entity) => !entity.words && (option.number === 0 || episodeRefs.find((e) => e.number === option.number)?.ids.has(`${entity.kind}:${entity.id}`)));
                                    return (
                                        <button
                                            key={option.number}
                                            type="button"
                                            role="option"
                                            aria-selected={episodeFilter === option.number}
                                            className={episodeFilter === option.number ? "is-active" : undefined}
                                            onClick={() => {
                                                setEpisodeFilter(option.number);
                                                setPicker(false);
                                            }}
                                        >
                                            <span className="sd-ep-picker-mark">{option.number ? String(option.number).padStart(2, "0") : <Film aria-hidden />}</span>
                                            <span>
                                                <strong>{option.title}</strong>
                                                <small>
                                                    {list.filter(entityReady).length}/{list.length} 角色与场景
                                                </small>
                                            </span>
                                        </button>
                                    );
                                })}
                            </div>
                        ) : null}
                    </div>
                </div>
                <div className="sd-page-actions">
                    {allReady ? (
                        <button type="button" className="sd-btn is-light" onClick={onContinue}>
                            继续到剧集
                            <ArrowRight aria-hidden />
                        </button>
                    ) : (
                        <button type="button" className="sd-btn is-accent" disabled={acting || cost === 0} onClick={generateAll}>
                            全部生成{" "}
                            <span className="sd-btn-dim">
                                {ready}/{pictured.length}
                            </span>
                            <Sparkles aria-hidden />
                            {cost ? money(cost) : null}
                        </button>
                    )}
                </div>
            </div>
            <div className="sd-cast-tabs">
                {(
                    [
                        ["all", "全部"],
                        ["character", "角色"],
                        ["location", "地点"],
                        ["prop", "道具"],
                    ] as const
                ).map(([id, label]) => (
                    <button key={id} type="button" className={tab === id ? "is-active" : undefined} onClick={() => setTab(id)}>
                        {label} <i>{count(id)}</i>
                    </button>
                ))}
                {hidden.length ? (
                    <span className="sd-cast-tab-note">
                        只用文字 <i>{hidden.length}</i>
                    </span>
                ) : null}
                <span className="sd-agent-spacer" />
                <button type="button" className="sd-cast-tool" disabled>
                    <Filter aria-hidden />
                    筛选
                </button>
                {searching ? (
                    <input className="sd-cast-search" autoFocus value={query} placeholder="搜索名字" onChange={(event) => setQuery(event.target.value)} onBlur={() => !query && setSearching(false)} />
                ) : (
                    <button type="button" className="sd-cast-tool" onClick={() => setSearching(true)}>
                        <Search aria-hidden />
                        搜索
                    </button>
                )}
            </div>
            {groups.map((group) => {
                const items = entities.filter((entity) => entity.kind === group.kind && visible(entity));
                if (!items.length) return null;
                const all = pictured.filter((entity) => entity.kind === group.kind);
                return (
                    <section key={group.kind} className="sd-cast-group">
                        <h2>
                            {group.title}{" "}
                            <span>
                                {all.filter(entityReady).length}/{all.length}
                            </span>
                        </h2>
                        <ul>
                            {(group.kind === "character" ? ageFamilies(items, cast.entities) : items.map((entity) => [entity])).map((family) => {
                                const card = (entity: ShortDramaCastEntity) => (
                                    <EntityCard
                                        key={entity.id}
                                        entity={entity}
                                        episodes={episodesLabel(entity, episodeRefs)}
                                        voiceOwner={entity.voiceFrom ? cast.entities.find((other) => other.kind === "character" && other.id === entity.voiceFrom) : undefined}
                                        act={(action) => void act(action)}
                                        acting={acting}
                                        onEditInChat={onEditInChat}
                                    />
                                );
                                if (family.length === 1) return card(family[0]);
                                return (
                                    <li key={`family-${family[0].id}`} className="sd-age-family">
                                        <div className="sd-age-family-head">
                                            <strong>{family[0].name}</strong>
                                            <span>同一个人 · {family.map((entity) => ageLabel(entity.age) || entity.name).join(" / ")}</span>
                                        </div>
                                        <ul>{family.map(card)}</ul>
                                    </li>
                                );
                            })}
                        </ul>
                    </section>
                );
            })}
        </main>
    );
}
