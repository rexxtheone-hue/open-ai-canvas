import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, App, Checkbox, InputNumber, Select, Skeleton } from "antd";
import { useMemo, useRef, useState } from "react";

import { agencySpecLabel, fromRinggit, toRinggit } from "@/lib/agency-money";
import { cn } from "@/lib/utils";
import { getAgencyClientPrices, listAgencyClients, saveAgencyClientPrices, saveAgencyPriceReference, type AgencyPriceModel, type AgencyPriceOption, type AgencyPriceRow } from "@/services/api/agency-clients";
import { agencyClientsQueryKey } from "./agency-clients-page";
import "./agency-price-sheet.css";

/** 平台最便宜的用户价：RM999 配套 = 109,900 积分，所以 100 积分 = RM0.909。 */
const RETAIL_RATE = 0.909;
const THIN_MARGIN = 0.15;
const SUPPLIER_ORDER = ["tack2ai", "Tencent", "Cloudwise"];

const money = (microcredits: number) => toRinggit(microcredits).toFixed(3);
const rowId = (row: AgencyPriceRow) => `${row.channelModelId}|${row.selectorKey}`;

export function openChannels(row: AgencyPriceRow) {
    const ids = row.options.map((option) => option.channelModelId);
    // 图片、音频这类规格不分线路开关，平台走哪条就是哪条。
    if (row.optional) return ids;
    return row.channels ? ids.filter((id) => row.channels!.includes(id)) : row.options.filter((option) => option.default).map((option) => option.channelModelId);
}

/** 和默认线路一样时存 null，以后平台改线路会跟着走。 */
export function withChannels(row: AgencyPriceRow, open: string[]): AgencyPriceRow {
    const defaults = row.options.filter((option) => option.default).map((option) => option.channelModelId);
    const same = open.length === defaults.length && defaults.every((id) => open.includes(id));
    return { ...row, channels: same ? null : row.options.map((option) => option.channelModelId).filter((id) => open.includes(id)) };
}

export function discountText(price: number, official: number | null) {
    if (!official) return "—";
    const discount = (1 - price / official) * 100;
    const text = Math.abs(discount).toFixed(1).replace(/\.0$/, "");
    return text === "0" ? "0%" : discount > 0 ? `${text}%` : `贵 ${text}%`;
}

const losesMoney = (row: AgencyPriceRow) => {
    const open = openChannels(row);
    return row.options.some((option) => open.includes(option.channelModelId) && option.costMicrocredits !== null && row.unitPriceMicrocredits !== null && row.unitPriceMicrocredits < option.costMicrocredits);
};

function optionLabel(option: AgencyPriceOption) {
    const { minSeconds: low, maxSeconds: high } = option;
    const range = high > 0 ? (low > 1 ? `${low}–${high} 秒` : `${high} 秒以内`) : low > 1 ? `${low} 秒以上` : "";
    return range ? `${option.supplier}（${range}）` : option.supplier;
}

function Profit({ price, option, open }: { price: number; option: AgencyPriceOption; open: boolean }) {
    if (!open) return <span className="text-foreground/45">已关</span>;
    if (option.costMicrocredits === null) return <span className="text-foreground/45">没有成本</span>;
    const gain = price - option.costMicrocredits;
    const margin = gain / price;
    return (
        <span className={cn("agency-price-tag", gain < 0 ? "is-loss" : margin < THIN_MARGIN && "is-thin")}>
            {gain < 0 ? "−" : ""}{money(Math.abs(gain))}（{gain < 0 ? "亏 " : ""}{Math.abs(Math.round(margin * 100))}%）
        </span>
    );
}

/** 官方价和成本平时是文字，点一下可以改；所有公司共用。 */
function EditableMoney({ value, label, onSave }: { value: number | null; label: string; onSave: (value: number | null) => void }) {
    const [editing, setEditing] = useState(false);
    const draft = useRef<number | null>(null);
    if (!editing) {
        return (
            <button type="button" className="agency-price-edit" aria-label={`修改${label}`} title={`点一下修改${label}`} onClick={() => { draft.current = value === null ? null : toRinggit(value); setEditing(true); }}>
                {value === null ? "没有" : money(value)}
            </button>
        );
    }
    const close = () => {
        setEditing(false);
        const next = draft.current === null ? null : fromRinggit(Math.round(draft.current * 10_000) / 10_000);
        if (next !== value && (next === null || (next > 0 && draft.current! <= 100))) onSave(next);
    };
    return <InputNumber autoFocus size="small" controls={false} aria-label={label} min={0} max={100} defaultValue={value === null ? undefined : toRinggit(value)} onChange={(next) => { draft.current = next === null ? null : Number(next); }} onBlur={close} onPressEnter={(event) => event.currentTarget.blur()} style={{ width: 84 }} />;
}

export function AgencyPriceSheet({ clientId }: { clientId: string }) {
    const queryClient = useQueryClient();
    const key = ["admin", "agency-client-prices", clientId];
    const query = useQuery({ queryKey: key, queryFn: async ({ signal }) => (await getAgencyClientPrices(clientId, signal)).models, staleTime: Infinity, gcTime: 0, refetchOnWindowFocus: false });
    const models = query.data;
    const { modal } = App.useApp();
    const others = (useQuery({ queryKey: agencyClientsQueryKey, queryFn: async ({ signal }) => (await listAgencyClients(signal)).clients }).data || []).filter((client) => client.id !== clientId && client.pricedSpecs > 0);
    const [status, setStatus] = useState("可以填，会自动保存");
    const [failed, setFailed] = useState(false);
    const pending = useRef(0);
    const queue = useRef<Promise<unknown>>(Promise.resolve());
    // 打开时就没填价钱的模型收到下面；只在打开那一刻分组，填价时行不会跳走。
    const parked = useRef<Set<string> | null>(null);
    if (models && !parked.current) {
        const needed = models.filter((model) => model.rows.some((row) => !row.optional));
        const empty = needed.filter((model) => model.rows.every((row) => row.optional || row.unitPriceMicrocredits === null));
        parked.current = new Set(empty.length === needed.length ? [] : empty.map((model) => model.channelModelId));
    }

    const rows = useMemo(() => (models || []).flatMap((model) => model.rows), [models]);
    // 线路开关和「已填」只算必须定价的视频规格。
    const routed = useMemo(() => rows.filter((row) => !row.optional), [rows]);
    const suppliers = useMemo(() => [...new Set([...SUPPLIER_ORDER, ...routed.flatMap((row) => row.options.map((option) => option.supplier))])].filter((name) => routed.some((row) => row.options.some((option) => option.supplier === name))), [routed]);

    const enqueue = (work: () => Promise<unknown>, retryHint: string) => {
        pending.current += 1;
        setFailed(false);
        setStatus("保存中…");
        queue.current = queue.current.then(work).then(
            () => {
                pending.current -= 1;
                if (!pending.current) setStatus((current) => (current === "保存中…" ? "已保存" : current));
                void queryClient.invalidateQueries({ queryKey: agencyClientsQueryKey });
            },
            (error) => {
                pending.current -= 1;
                setFailed(true);
                // 换回服务器上的数字，同一个价钱再填一次才会重新保存。
                void queryClient.invalidateQueries({ queryKey: key });
                setStatus(`没有保存到，${retryHint}${error instanceof Error ? `（${error.message}）` : ""}`);
            },
        );
    };
    const mapRows = (change: (row: AgencyPriceRow) => AgencyPriceRow) => queryClient.setQueryData<AgencyPriceModel[]>(key, (current) => current?.map((model) => ({ ...model, rows: model.rows.map(change) })));
    const patchRows = (changed: AgencyPriceRow[]) => {
        const index = new Map(changed.map((row) => [rowId(row), row]));
        mapRows((row) => index.get(rowId(row)) || row);
    };
    const patchReference = (ids: string[], selectorKey: string, value: { official: number | null; cost: number | null }) =>
        mapRows((row) =>
            row.selectorKey !== selectorKey
                ? row
                : {
                      ...row,
                      officialMicrocredits: ids.includes(row.channelModelId) ? value.official : row.officialMicrocredits,
                      options: row.options.map((option) => (ids.includes(option.channelModelId) ? { ...option, costMicrocredits: value.cost } : option)),
                  },
        );
    // Seedance 2.5 和它的 NSFW 版调用同一个上游模型，服务端会一起改，再按返回的名单更新页面。
    const saveReference = (channelModelId: string, selectorKey: string, value: { official: number | null; cost: number | null }, retryHint: string) => {
        patchReference([channelModelId], selectorKey, value);
        enqueue(async () => patchReference((await saveAgencyPriceReference({ channelModelId, selectorKey, officialMicrocredits: value.official, costMicrocredits: value.cost })).channelModelIds, selectorKey, value), retryHint);
    };
    const saveRows = (changed: AgencyPriceRow[]) => {
        if (!changed.length) return;
        patchRows(changed);
        const items = changed.map(({ channelModelId, selectorKey, unitPriceMicrocredits, referenceSecondMicrocredits, channels }) => ({ channelModelId, selectorKey, unitPriceMicrocredits, referenceSecondMicrocredits, channels }));
        enqueue(() => saveAgencyClientPrices(clientId, items), "请再改一次这一格");
    };
    const setPrice = (row: AgencyPriceRow, value: number | null) => {
        if (value !== null && !(value > 0 && value <= 100)) {
            setFailed(true);
            setStatus("请填大过 0、不超过 100 的数字");
            return false;
        }
        const next = value === null ? null : fromRinggit(Math.round(value * 10_000) / 10_000);
        if (next !== row.unitPriceMicrocredits) saveRows([{ ...row, unitPriceMicrocredits: next }]);
        return true;
    };
    const toggle = (row: AgencyPriceRow, option: AgencyPriceOption, open: boolean) => {
        const current = openChannels(row).filter((id) => id !== option.channelModelId);
        saveRows([withChannels(row, open ? [...current, option.channelModelId] : current)]);
    };
    const toggleSupplier = (supplier: string, open: boolean) => {
        const changed: AgencyPriceRow[] = [];
        for (const row of routed) {
            const ids = row.options.filter((option) => option.supplier === supplier).map((option) => option.channelModelId);
            if (!ids.length) continue;
            const current = openChannels(row);
            const next = open ? [...new Set([...current, ...ids])] : current.filter((id) => !ids.includes(id));
            if (next.length !== current.length) changed.push(withChannels(row, next));
        }
        saveRows(changed);
    };
    // 整张照抄另一家：售价、参考视频价和渠道开关都换成那家的，那家没填的这里也清空。
    const copyFrom = (sourceId: string, name: string) =>
        modal.confirm({
            title: `套用「${name}」的价目表？`,
            content: "这家公司现在填的价钱和渠道开关会全部换成那家的，之后两家可以分开改。",
            okText: "套用",
            cancelText: "取消",
            onOk: async () => {
                const source = new Map((await getAgencyClientPrices(sourceId)).models.flatMap((model) => model.rows).map((row) => [rowId(row), row]));
                const same = (a: string[] | null, b: string[] | null) => (a === null || b === null ? a === b : a.length === b.length && a.every((id) => b.includes(id)));
                const changed = rows.flatMap((row) => {
                    const from = source.get(rowId(row));
                    const next = { ...row, unitPriceMicrocredits: from?.unitPriceMicrocredits ?? null, referenceSecondMicrocredits: from?.referenceSecondMicrocredits ?? null, channels: from?.channels ?? null };
                    return next.unitPriceMicrocredits === row.unitPriceMicrocredits && next.referenceSecondMicrocredits === row.referenceSecondMicrocredits && same(next.channels, row.channels) ? [] : [next];
                });
                parked.current = null;
                for (let start = 0; start < changed.length; start += 400) saveRows(changed.slice(start, start + 400));
                if (!changed.length) setStatus("两家的价目表本来就一样");
            },
        });
    const saveOfficial = (row: AgencyPriceRow, value: number | null) => {
        saveReference(row.channelModelId, row.selectorKey, { official: value, cost: row.options.find((option) => option.channelModelId === row.channelModelId)?.costMicrocredits ?? null }, "请再改一次官方价");
    };
    const saveCost = (row: AgencyPriceRow, option: AgencyPriceOption, value: number | null) => {
        saveReference(option.channelModelId, row.selectorKey, { official: rows.find((item) => item.channelModelId === option.channelModelId && item.selectorKey === row.selectorKey)?.officialMicrocredits ?? null, cost: value }, "请再改一次成本");
    };

    if (query.error) return <Alert type="error" showIcon title="价目表读取失败，暂时不能填" description={query.error instanceof Error ? query.error.message : String(query.error)} />;
    if (!models) return <Skeleton active paragraph={{ rows: 10 }} />;

    const filled = routed.filter((row) => row.unitPriceMicrocredits !== null);
    const losing = rows.filter((row) => row.unitPriceMicrocredits !== null && losesMoney(row)).length;
    const closed = filled.filter((row) => !openChannels(row).length).length;
    const extras = models.filter((model) => model.rows.every((row) => row.optional));
    const shown = models.filter((model) => !extras.includes(model) && !parked.current?.has(model.channelModelId));
    const hidden = models.filter((model) => parked.current?.has(model.channelModelId));
    const table = (items: AgencyPriceModel[], extra = false) => (
        <div className="agency-price-scroll thin-scrollbar">
            <table className="agency-price-table">
                <thead>
                    <tr>
                        <th>规格</th>
                        <th className="is-number">官方价</th>
                        <th className="is-number">普通用户付</th>
                        <th className="is-number">渠道成本</th>
                        <th className="is-number">{extra ? "我收客户 RM" : "我收客户 RM／秒"}</th>
                        <th className="is-number">折扣</th>
                        <th className="is-number">{extra ? "每次赚" : "每秒赚"}</th>
                    </tr>
                </thead>
                {items.map((model) => (
                    <tbody key={model.channelModelId}>
                        <tr className="is-model">
                            <th colSpan={7} scope="rowgroup">{model.name}</th>
                        </tr>
                        {model.rows.map((row) => (
                            <PriceRow key={rowId(row)} row={row} plain={model.rows.some((item) => item.selector.videoInput === "true")} modelName={model.name} onPrice={setPrice} onToggle={toggle} onOfficial={saveOfficial} onCost={saveCost} />
                        ))}
                    </tbody>
                ))}
            </table>
        </div>
    );
    return (
        <div className="agency-price-sheet">
            <div className="agency-price-bar">
                <b>这个顾客开哪些渠道</b>
                {suppliers.map((supplier) => {
                    let total = 0;
                    let open = 0;
                    for (const row of routed) {
                        const current = openChannels(row);
                        for (const option of row.options) if (option.supplier === supplier) { total += 1; if (current.includes(option.channelModelId)) open += 1; }
                    }
                    return <Checkbox key={supplier} checked={open === total} indeterminate={open > 0 && open < total} onChange={(event) => toggleSupplier(supplier, event.target.checked)}>{supplier}</Checkbox>;
                })}
                {others.length ? <Select className="agency-price-copy" size="small" value={null} placeholder="套用另一家的价目表" options={others.map((client) => ({ value: client.id, label: `${client.name}（${client.pricedSpecs} 个规格）` }))} onChange={(id: string | null) => { const picked = others.find((client) => client.id === id); if (picked) copyFrom(picked.id, picked.name); }} /> : null}
            </div>
            <div className="agency-price-bar">
                <span>{`已填 ${filled.length} / ${routed.length}`}{losing ? `，${losing} 个有渠道会亏` : ""}{closed ? `，${closed} 个规格没有渠道，不能卖` : ""}</span>
                <span role="status" className={failed ? "agency-price-failed" : "text-foreground/55"}>{status}</span>
            </div>
            {table(shown)}
            {extras.length ? (
                <details className="agency-price-hidden" open>
                    <summary>{`图片、音频和视频处理（${extras.length} 个模型，不填就按普通用户价收）`}</summary>
                    {table(extras, true)}
                </details>
            ) : null}
            {hidden.length ? (
                <details className="agency-price-hidden">
                    <summary>{`没有定价的模型（${hidden.length} 个，这个顾客看不到）`}</summary>
                    {table(hidden)}
                </details>
            ) : null}
            <p className="agency-price-note">
                视频是每秒 RM。红色是会亏，黄色是赚不到 15%。清空格子就删掉那个价钱，顾客就看不到那个规格。折扣跟官方价比。官方价和渠道成本点一下可以改，所有代理公司共用，只有后台看得到。
                图片、音频和视频处理可以不填：不填就按普通用户价收，填了就按填的价钱收，这个顾客照样看得到。
            </p>
        </div>
    );
}

function PriceRow({ row, plain, modelName, onPrice, onToggle, onOfficial, onCost }: { row: AgencyPriceRow; plain: boolean; modelName: string; onPrice: (row: AgencyPriceRow, value: number | null) => boolean; onToggle: (row: AgencyPriceRow, option: AgencyPriceOption, open: boolean) => void; onOfficial: (row: AgencyPriceRow, value: number | null) => void; onCost: (row: AgencyPriceRow, option: AgencyPriceOption, value: number | null) => void }) {
    const saved = row.unitPriceMicrocredits === null ? null : toRinggit(row.unitPriceMicrocredits);
    const [draft, setDraft] = useState<number | null>(saved);
    const [focused, setFocused] = useState(false);
    const open = openChannels(row);
    const price = row.unitPriceMicrocredits;
    // 没填时按普通用户价收，利润也按这个价算。
    const charged = price ?? (row.optional && row.retailMicrocredits ? Math.round(row.retailMicrocredits * RETAIL_RATE) : null);
    const spec = `${agencySpecLabel(row.selector, plain)}${row.billingMode === "fixed_request" ? (row.capability === "image" ? "（按张收）" : "（按次收）") : row.optional ? "（按秒收）" : ""}`;
    const extraReference = !plain && row.referenceRatio > 0 && price !== null ? row.referenceSecondMicrocredits ?? Math.round(price * row.referenceRatio) : 0;
    return (
        <tr>
            <td>
                {spec}
                {extraReference ? <div className="agency-price-sub">{`参考视频另收 ${money(extraReference)}／秒`}</div> : null}
            </td>
            <td className="is-number"><EditableMoney value={row.officialMicrocredits} label={`${modelName} ${spec} 官方价`} onSave={(value) => onOfficial(row, value)} /></td>
            <td className="is-number">{row.retailMicrocredits ? money(row.retailMicrocredits * RETAIL_RATE) : "—"}</td>
            <td className="is-number">
                {row.options.map((option) => (
                    <div key={option.channelModelId} className={cn("agency-price-channel", !open.includes(option.channelModelId) && "is-off")}>
                        {row.optional ? <span>{optionLabel(option)}</span> : <Checkbox checked={open.includes(option.channelModelId)} onChange={(event) => onToggle(row, option, event.target.checked)}>{optionLabel(option)}</Checkbox>}
                        <EditableMoney value={option.costMicrocredits} label={`${option.supplier} 成本`} onSave={(value) => onCost(row, option, value)} />
                    </div>
                ))}
            </td>
            <td className="is-number">
                <InputNumber
                    className={cn("agency-price-input", saved !== null && "is-filled")}
                    controls={false}
                    inputMode="decimal"
                    aria-label={row.optional ? `${modelName} ${spec} 收客户多少 RM` : `${modelName} ${spec} 每秒收客户多少 RM`}
                    placeholder={row.optional && row.retailMicrocredits ? money(row.retailMicrocredits * RETAIL_RATE) : undefined}
                    value={focused ? draft : saved}
                    onFocus={() => { setDraft(saved); setFocused(true); }}
                    onChange={(value) => setDraft(value === null ? null : Number(value))}
                    onBlur={() => { setFocused(false); onPrice(row, draft); }}
                    onPressEnter={(event) => event.currentTarget.blur()}
                />
            </td>
            <td className="is-number agency-price-discount">{price === null ? "" : discountText(price, row.officialMicrocredits)}</td>
            <td className="is-number">{charged === null ? null : row.options.map((option) => <div key={option.channelModelId} className="agency-price-line"><Profit price={charged} option={option} open={open.includes(option.channelModelId)} /></div>)}</td>
        </tr>
    );
}
