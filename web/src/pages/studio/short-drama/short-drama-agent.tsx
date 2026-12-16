import { useEffect, useRef, useState } from "react";
import { App } from "antd";

import { creditNumber, creditText, paysRinggit } from "@/lib/credit-display";
import { decideShortDramaChat, sendShortDramaChat, type ShortDramaChatMessage, type ShortDramaProject } from "@/services/api/short-drama";
import { translateKnownText } from "@/lib/i18n/runtime";
import { BrandLogo } from "@/components/brand/brand-logo";
import { useUserStore } from "@/stores/use-user-store";
import { ArrowUp, Check, ChevronRight, Clapperboard, Loader2, Maximize2, Mic, PenLine, Plus, Sparkles, X } from "../studio-icons";

export type ShortDramaChatTarget = { entity: string; name: string; image?: string };

const SUGGESTIONS = ["生成第一集已经准备好的部分", "还有哪些剧集缺角色？", "先把缺的角色做好"];

/** 图标旁的价格：积分只写数字，马币带 RM。 */
function money(value: number) {
    return paysRinggit() ? creditText(value) : creditNumber(value);
}

function seconds(value?: number) {
    if (!value) return "";
    const m = Math.floor(value / 60);
    return m ? `${m}m ${value % 60}s` : `${value}s`;
}

function Message({ message, entityName, project, onChange }: { message: ShortDramaChatMessage; entityName: (id: string) => ShortDramaChatTarget | undefined; project: ShortDramaProject; onChange: (next: ShortDramaProject) => void }) {
    const { message: toast } = App.useApp();
    const [open, setOpen] = useState(false);
    const [busy, setBusy] = useState(false);
    const decide = async (approve: boolean) => {
        if (!message.action) return;
        setBusy(true);
        try {
            onChange(await decideShortDramaChat(project.id, message.action.id, approve));
        } catch (cause) {
            toast.error(cause instanceof Error ? cause.message : "操作失败");
        } finally {
            setBusy(false);
        }
    };
    if (message.role === "user") {
        const target = message.entity ? entityName(message.entity) : undefined;
        return (
            <div className="sd-msg-user">
                {target ? (
                    <span className="sd-msg-chip">
                        {target.image ? <img src={target.image} alt="" /> : null}
                        {target.name}
                    </span>
                ) : null}
                {message.text}
            </div>
        );
    }
    if (message.role === "note") {
        return (
            <div className="sd-msg-note">
                <Check aria-hidden />
                <span>{message.text}</span>
            </div>
        );
    }
    const action = message.action;
    return (
        <div className="sd-msg-assistant">
            {message.steps?.length ? (
                <button type="button" className="sd-msg-worked" onClick={() => setOpen(!open)}>
                    <ChevronRight aria-hidden className={open ? "is-open" : undefined} />
                    工作了 {seconds(message.seconds) || "一下"}
                </button>
            ) : null}
            {open
                ? message.steps?.map((step, index) => (
                      <div key={index} className="sd-msg-step">
                          <Check aria-hidden />
                          {step.label}
                      </div>
                  ))
                : null}
            {message.text ? <p>{message.text}</p> : null}
            {action ? (
                <div className={`sd-action-card is-${action.status}`}>
                    <div className="sd-action-title">
                        {action.title}。费用：{creditText(action.cost)}。
                    </div>
                    {action.detail ? <div className="sd-action-detail">{action.detail}</div> : null}
                    <div className="sd-action-row">
                        <span className="sd-action-kind">
                            <PenLine aria-hidden />
                            {action.kind === "clip" ? "生成片段" : action.kind === "faces" ? "生成 4 张脸" : "改一张图"}
                        </span>
                        {action.status === "pending" ? (
                            <span className="sd-action-buttons">
                                <button type="button" className="sd-btn is-small is-dark" disabled={busy} onClick={() => void decide(false)}>
                                    停止
                                </button>
                                <button type="button" className="sd-btn is-small is-accent" disabled={busy} onClick={() => void decide(true)}>
                                    批准 <Sparkles aria-hidden /> {money(action.cost)}
                                </button>
                            </span>
                        ) : (
                            <span className="sd-action-state">{action.status === "done" ? "已批准" : action.status === "stopped" ? "已停止" : translateKnownText(action.error || "") || "失败"}</span>
                        )}
                    </div>
                </div>
            ) : null}
        </div>
    );
}

/** 右边的 Agent 栏，对应 Higgs 的 drama-producer 聊天。 */
export function ShortDramaAgentPanel({
    project,
    screen,
    onChange,
    target,
    onClearTarget,
    onCollapse,
}: {
    project: ShortDramaProject;
    screen: string;
    onChange: (next: ShortDramaProject) => void;
    target: ShortDramaChatTarget | null;
    onClearTarget: () => void;
    onCollapse: () => void;
}) {
    const { message } = App.useApp();
    const user = useUserStore((state) => state.user);
    const chat = project.state?.chat;
    const messages = chat?.messages || [];
    const [text, setText] = useState("");
    const [sending, setSending] = useState(false);
    const inputRef = useRef<HTMLTextAreaElement>(null);
    const listRef = useRef<HTMLDivElement>(null);
    const entities = project.state?.cast?.entities || [];

    const entityName = (id: string): ShortDramaChatTarget | undefined => {
        const entity = entities.find((item) => item.id === id);
        if (!entity) return undefined;
        return { entity: id, name: entity.name, image: entity.face?.picked || entity.sheet?.results?.[0] || entity.image?.results?.[0] };
    };

    useEffect(() => {
        if (!target) return;
        setText((current) => (current.startsWith("应用这些修改：") ? current : "应用这些修改："));
        window.setTimeout(() => inputRef.current?.focus(), 0);
    }, [target]);

    useEffect(() => {
        listRef.current?.scrollTo({ top: listRef.current.scrollHeight, behavior: "smooth" });
    }, [messages.length, chat?.running]);

    const send = async (value: string) => {
        const body = value.trim();
        if (!body || sending) return;
        setSending(true);
        try {
            onChange(await sendShortDramaChat(project.id, { text: body, entity: target?.entity, screen }));
            setText("");
            onClearTarget();
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "发送失败");
        } finally {
            setSending(false);
        }
    };

    const toggleAuto = async () => {
        try {
            onChange(await sendShortDramaChat(project.id, { autoRun: !chat?.autoRun }));
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "操作失败");
        }
    };

    const pending = [...messages].reverse().find((item) => item.action?.status === "pending")?.action;

    return (
        <aside className="sd-agent" aria-label="Agent">
            <header className="sd-agent-head">
                <span className="sd-agent-title">
                    <span className="sd-agent-dot">
                        <BrandLogo theme="dark" alt="" fallback={<Clapperboard aria-hidden />} />
                    </span>
                    Agent
                </span>
                <button type="button" className="sd-agent-icon" aria-label="收起 Agent" onClick={onCollapse}>
                    <Maximize2 aria-hidden />
                </button>
            </header>
            <div className="sd-agent-body" ref={listRef}>
                {messages.length === 0 ? (
                    <div className="sd-agent-empty">
                        <div className="sd-agent-hello">
                            <span className="sd-agent-logo">
                                <BrandLogo theme="dark" alt="" fallback={<Clapperboard aria-hidden />} />
                            </span>
                            <div>
                                <strong>{user?.displayName || user?.username || ""},</strong>
                                <strong>要从哪里开始？</strong>
                            </div>
                        </div>
                        <div className="sd-agent-suggest">
                            {SUGGESTIONS.map((item) => (
                                <button key={item} type="button" onClick={() => void send(item)}>
                                    <span aria-hidden>↳</span>
                                    {item}
                                </button>
                            ))}
                        </div>
                    </div>
                ) : (
                    <div className="sd-agent-messages">
                        {messages.map((item) => (
                            <Message key={item.id} message={item} entityName={entityName} project={project} onChange={onChange} />
                        ))}
                        {chat?.running ? (
                            <div className="sd-msg-thinking">
                                <Loader2 className="sd-spin" aria-hidden />
                                正在想…
                            </div>
                        ) : null}
                    </div>
                )}
            </div>
            <div className="sd-agent-composer">
                {pending ? (
                    <div className="sd-agent-pending">
                        <PenLine aria-hidden />
                        <span>{pending.title}</span>
                        <b>
                            <Sparkles aria-hidden />
                            {money(pending.cost)}
                        </b>
                    </div>
                ) : (
                    <button type="button" className="sd-agent-auto" onClick={() => void toggleAuto()} aria-pressed={Boolean(chat?.autoRun)}>
                        <span className="sd-agent-auto-dot" />
                        <b>Auto-run</b>
                        <span>让 Agent 帮你一路做下去</span>
                        <span className={`sd-switch${chat?.autoRun ? " is-on" : ""}`} aria-hidden />
                    </button>
                )}
                <div className="sd-agent-input">
                    {target ? (
                        <span className="sd-msg-chip">
                            {target.image ? <img src={target.image} alt="" /> : null}
                            {target.name}
                            <button type="button" aria-label="取消" onClick={onClearTarget}>
                                <X aria-hidden />
                            </button>
                        </span>
                    ) : null}
                    <textarea
                        ref={inputRef}
                        value={text}
                        rows={2}
                        placeholder="请 Agent 修改内容，或做一集"
                        onChange={(event) => setText(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
                                event.preventDefault();
                                void send(text);
                            }
                        }}
                    />
                    <div className="sd-agent-input-bar">
                        <button type="button" className="sd-agent-icon" aria-label="附加" disabled>
                            <Plus aria-hidden />
                        </button>
                        <span className="sd-agent-mode">
                            <b>Auto mode</b> Ask
                        </span>
                        <span className="sd-agent-spacer" />
                        <button type="button" className="sd-agent-icon" aria-label="语音" disabled>
                            <Mic aria-hidden />
                        </button>
                        <button type="button" className="sd-agent-send" aria-label="发送" disabled={!text.trim() || sending} onClick={() => void send(text)}>
                            {sending ? <Loader2 className="sd-spin" aria-hidden /> : <ArrowUp aria-hidden />}
                        </button>
                    </div>
                </div>
            </div>
        </aside>
    );
}
