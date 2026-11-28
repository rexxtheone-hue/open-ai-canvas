import { useState } from "react";
import { App } from "antd";

import { actShortDramaCast, type ShortDramaCastAction, type ShortDramaCastEntity, type ShortDramaGen, type ShortDramaProject } from "@/services/api/short-drama";
import { translateKnownText } from "@/lib/i18n/runtime";
import { ArrowRight, Check, Loader2, RefreshCw, Sparkles } from "../studio-icons";

// 单价（积分），与后台模型价格一致：Midjourney 一次 4 张脸、Nano Banana 2K 服装、Seedream 5.5 2K 设定图/场景/道具。
const PRICE = { faces: 79, outfit: 40, picture: 19.72 };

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

function money(value: number) {
    return value.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
}

/** 生成「全部生成」还要花的积分：每个还没有的东西各算一次。 */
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
        if (!entity.face) total += PRICE.faces;
    }
    return total;
}

function Pending({ label }: { label: string }) {
    return (
        <span className="sd-gen-pending">
            <Loader2 className="sd-spin" aria-hidden />
            {label}
        </span>
    );
}

function StatusPill({ entity }: { entity: ShortDramaCastEntity }) {
    if (entity.words) return <span className="sd-pill">只用文字描述</span>;
    if (entityReady(entity)) {
        return (
            <span className="sd-pill is-ok">
                <Check aria-hidden />
                完成
            </span>
        );
    }
    if (entity.kind === "character" && !entity.drawn && done(entity.face) && !entity.face?.media) return <span className="sd-pill is-warn">挑一张脸</span>;
    if ([entity.face, entity.outfit, entity.sheet, entity.image].some(busy)) return <span className="sd-pill">生成中</span>;
    return <span className="sd-pill">还没生成</span>;
}

function CharacterCard({ entity, act, acting }: { entity: ShortDramaCastEntity; act: (action: ShortDramaCastAction) => void; acting: boolean }) {
    const face = entity.face;
    const candidates = [...(face?.results || [])];
    const picked = face?.picked;
    const sheetBusy = busy(entity.outfit) || busy(entity.sheet);
    return (
        <article className="sd-card sd-cast-card">
            <header className="sd-cast-head">
                <strong>{entity.name}</strong>
                <StatusPill entity={entity} />
            </header>
            {entity.description ? <p className="sd-cast-desc">{[entity.role, entity.description].filter(Boolean).join(" · ")}</p> : null}
            <div className="sd-cast-media">
                {entity.drawn ? null : picked ? (
                    <figure className="sd-face is-picked">
                        <img src={picked} alt="" />
                        <figcaption>脸</figcaption>
                    </figure>
                ) : busy(face) ? (
                    <div className="sd-face-grid is-loading">
                        {[0, 1, 2, 3].map((index) => (
                            <span key={index} className="sd-face-slot">
                                <Loader2 className="sd-spin" aria-hidden />
                            </span>
                        ))}
                    </div>
                ) : candidates.length ? (
                    <div className="sd-face-grid">
                        {candidates.map((url, index) => (
                            <button key={url} type="button" className="sd-face-option" disabled={acting || !face?.resources?.[index]} onClick={() => act({ entity: entity.id, action: "pick", resource: face?.resources?.[index] })} title="选这张脸">
                                <img src={url} alt="" />
                                <span>选这张</span>
                            </button>
                        ))}
                    </div>
                ) : (
                    <div className="sd-face-empty">
                        <strong>还没有脸</strong>
                        <span>一次生成 4 张，挑一张。</span>
                    </div>
                )}
                {entity.drawn || picked ? (
                    <figure className="sd-sheet">
                        {done(entity.sheet) ? <img src={entity.sheet?.results?.[0]} alt="" /> : sheetBusy ? <Pending label={busy(entity.outfit) ? "正在做服装" : "正在做设定图"} /> : <span className="sd-gen-empty">{entity.sheet?.status === "failed" ? translateKnownText(entity.sheet.error || "") || "生成失败" : "设定图"}</span>}
                        <figcaption>设定图</figcaption>
                    </figure>
                ) : null}
            </div>
            <footer className="sd-cast-foot">
                {entity.drawn ? (
                    <button type="button" className="sd-btn is-small is-light" disabled={acting || busy(entity.sheet)} onClick={() => act({ entity: entity.id, action: "sheet" })}>
                        {done(entity.sheet) ? <RefreshCw aria-hidden /> : <Sparkles aria-hidden />}
                        {done(entity.sheet) ? "重做设定图" : "生成设定图"} <b>{money(PRICE.picture)}</b>
                    </button>
                ) : (
                    <>
                        <button type="button" className="sd-btn is-small is-light" disabled={acting || busy(face)} onClick={() => act({ entity: entity.id, action: "faces" })}>
                            {face ? <RefreshCw aria-hidden /> : <Sparkles aria-hidden />}
                            {face ? "重新生成 4 张脸" : "生成 4 张脸"} <b>{money(PRICE.faces)}</b>
                        </button>
                        {picked ? (
                            <button type="button" className="sd-btn is-small is-dark" disabled={acting || sheetBusy} onClick={() => act({ entity: entity.id, action: "sheet" })}>
                                <RefreshCw aria-hidden />
                                重做设定图 <b>{money(PRICE.picture)}</b>
                            </button>
                        ) : null}
                    </>
                )}
            </footer>
        </article>
    );
}

function PlaceCard({ entity, act, acting }: { entity: ShortDramaCastEntity; act: (action: ShortDramaCastAction) => void; acting: boolean }) {
    const image = entity.image;
    return (
        <article className="sd-card sd-cast-card">
            <header className="sd-cast-head">
                <strong>{entity.name}</strong>
                <StatusPill entity={entity} />
            </header>
            {entity.description ? <p className="sd-cast-desc">{entity.description}</p> : null}
            {entity.words ? null : (
                <>
                    <div className="sd-cast-media">
                        <figure className="sd-sheet">
                            {done(image) ? <img src={image?.results?.[0]} alt="" /> : busy(image) ? <Pending label="生成中" /> : <span className="sd-gen-empty">{image?.status === "failed" ? translateKnownText(image.error || "") || "生成失败" : entity.kind === "location" ? "场景图" : "道具图"}</span>}
                        </figure>
                    </div>
                    <footer className="sd-cast-foot">
                        <button type="button" className="sd-btn is-small is-light" disabled={acting || busy(image)} onClick={() => act({ entity: entity.id, action: "image" })}>
                            {done(image) ? <RefreshCw aria-hidden /> : <Sparkles aria-hidden />}
                            {done(image) ? "重新生成" : "生成"} <b>{money(PRICE.picture)}</b>
                        </button>
                    </footer>
                </>
            )}
        </article>
    );
}

/** 第 2 步「角色与场景」，对应 Higgs 的 /cast。 */
export function ShortDramaCastStep({ project, onChange, onContinue }: { project: ShortDramaProject; onChange: (next: ShortDramaProject) => void; onContinue: () => void }) {
    const { message, modal } = App.useApp();
    const cast = project.state?.cast;
    const [acting, setActing] = useState(false);
    const entities = cast?.entities || [];
    const pictured = entities.filter((entity) => !entity.words);
    const ready = pictured.filter(entityReady).length;
    const cost = remainingCost(entities);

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

    const generateAll = () => {
        modal.confirm({
            title: "全部生成",
            content: `会为每个角色生成 4 张脸给你挑，也会生成所有场景和道具，约 ${money(cost)} 积分。挑好脸之后，服装和设定图会自动生成，每个角色另外约 ${money(PRICE.outfit + PRICE.picture)} 积分。`,
            okText: "生成",
            cancelText: "取消",
            onOk: () => act({ action: "all" }),
        });
    };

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
                        <span>大约 2–4 分钟，这一步不扣积分。</span>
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
                        <span>请回到上一步，再按一次「继续到角色与场景」。</span>
                    </div>
                </section>
            </main>
        );
    }
    const groups: { title: string; kind: ShortDramaCastEntity["kind"] }[] = [
        { title: "角色", kind: "character" },
        { title: "地点", kind: "location" },
        { title: "道具", kind: "prop" },
    ];
    const allReady = pictured.length > 0 && ready === pictured.length;
    return (
        <main className="sd-page sd-cast">
            <div className="sd-page-head">
                <h1>设定角色与场景</h1>
                <div className="sd-page-actions">
                    {allReady ? (
                        <button type="button" className="sd-btn is-light" onClick={onContinue}>
                            继续到剧集
                            <ArrowRight aria-hidden />
                        </button>
                    ) : (
                        <button type="button" className="sd-btn is-accent" disabled={acting || cost === 0} onClick={generateAll}>
                            全部生成 {ready}/{pictured.length}
                            <Sparkles aria-hidden />
                            {cost ? money(cost) : null}
                        </button>
                    )}
                </div>
            </div>
            {groups.map((group) => {
                const items = entities.filter((entity) => entity.kind === group.kind);
                if (!items.length) return null;
                return (
                    <section key={group.kind} className="sd-cast-group">
                        <h2>
                            {group.title} <span>{items.filter(entityReady).length}/{items.length}</span>
                        </h2>
                        {items.map((entity) =>
                            entity.kind === "character" ? <CharacterCard key={entity.id} entity={entity} act={(action) => void act(action)} acting={acting} /> : <PlaceCard key={entity.id} entity={entity} act={(action) => void act(action)} acting={acting} />,
                        )}
                    </section>
                );
            })}
        </main>
    );
}
