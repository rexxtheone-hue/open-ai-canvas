import { useRef, useState } from "react";
import { App } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router";

import { createShortDramaProject, deleteShortDramaProject, listShortDramaProjects } from "@/services/api/short-drama";
import { readScriptFile, SCRIPT_ACCEPT } from "@/lib/short-drama/script-import";
import { requireUser } from "@/stores/use-auth-gate-store";
import { useUserStore } from "@/stores/use-user-store";
import { StudioShell } from "../studio-shell";
import { Clapperboard, FileText, Loader2, Trash2, Upload } from "../studio-icons";
import { shortDramaStyle } from "./short-drama-styles";
import { ShortDramaShowcase } from "./short-drama-showcase";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { currentLocale } from "@/lib/i18n/runtime";
import ClaudeLogo from "@lobehub/icons/es/Claude/components/Mono";
import OpenAILogo from "@lobehub/icons/es/OpenAI/components/Mono";
import "./short-drama.css";

/** Short Drama Studio 首页：上传剧本建项目，下面是我的项目。 */
export default function ShortDramaHomePage() {
    const { message, modal } = App.useApp();
    const navigate = useNavigate();
    const queryClient = useQueryClient();
    const user = useUserStore((state) => state.user);
    const inputRef = useRef<HTMLInputElement>(null);
    const [busy, setBusy] = useState(false);
    const [dragging, setDragging] = useState(false);
    const projectsQuery = useQuery({ queryKey: ["short-drama", "projects"], queryFn: async () => (await listShortDramaProjects()).items, enabled: Boolean(user) });
    const projects = projectsQuery.data || [];
    const brand = useAppearanceStore((state) => state.appearance.brandName) || "OmniMuse";
    const origin = typeof window !== "undefined" ? window.location.origin : "https://omnimuse.io";
    const ask =
        "Use /short-drama to turn my script into a cinematic episodic series. Ask me to upload my script first. Break it into episodes and shots with a consistent cast and visual style. Plan the dialogue, camera movement, and action, and end each episode with strong cliffhangers. Show me the adaptation plan for approval before generating any scenes.";
    const claudeLink = `https://claude.ai/new?q=${encodeURIComponent(`${ask}

If ${brand} is not connected, ask me to [connect ${brand}](https://claude.ai/customize/connectors?modal=add-custom-connector) using ${origin}/mcp before continuing.`)}`;
    const chatgptLink = `https://chatgpt.com/?q=${encodeURIComponent(`@${brand}

${ask}

If the ${brand} plugin is not installed, ask me to [add ${brand}](${origin}/studio/mcp#chatgpt) using ${origin}/mcp before continuing.`)}`;

    const startFromFile = async (file: File | undefined) => {
        if (!file || busy) return;
        if (!requireUser()) return;
        setBusy(true);
        try {
            const scriptText = await readScriptFile(file);
            const project = await createShortDramaProject({ scriptText, scriptFileName: file.name, locale: currentLocale });
            void queryClient.invalidateQueries({ queryKey: ["short-drama", "projects"] });
            navigate(`/studio/short-drama/${encodeURIComponent(project.id)}`);
        } catch (cause) {
            message.error(cause instanceof Error ? cause.message : "读取剧本失败，请换一个文件");
            setBusy(false);
        }
    };

    const remove = (id: string, title: string) => {
        modal.confirm({
            title: `删除「${title}」？`,
            content: "剧本、角色和剧集都会删除，已生成的图片和视频仍保留在作品库。",
            okText: "删除",
            cancelText: "取消",
            okButtonProps: { danger: true },
            onOk: async () => {
                await deleteShortDramaProject(id);
                await queryClient.invalidateQueries({ queryKey: ["short-drama", "projects"] });
            },
        });
    };

    return (
        <StudioShell title="Short Drama Studio">
            <div className="sd-home">
                <section className="sd-home-hero">
                    <div className="sd-home-intro">
                        <div className="sd-home-mark">
                            <span>SHORT</span>
                            <span>DRAMA</span>
                            <small>STUDIO</small>
                        </div>
                        <p>把你的剧本做成一整部短剧，从角色、场景到每一集成片。</p>
                        <button
                            type="button"
                            className={`sd-dropzone${dragging ? " is-dragging" : ""}`}
                            disabled={busy}
                            onClick={() => inputRef.current?.click()}
                            onDragOver={(event) => {
                                event.preventDefault();
                                setDragging(true);
                            }}
                            onDragLeave={() => setDragging(false)}
                            onDrop={(event) => {
                                event.preventDefault();
                                setDragging(false);
                                void startFromFile(event.dataTransfer.files[0]);
                            }}
                        >
                            <span className="sd-dropzone-icon">{busy ? <Loader2 className="sd-spin" aria-hidden /> : <Upload aria-hidden />}</span>
                            <strong>{busy ? "正在读取剧本…" : "上传剧本"}</strong>
                            <span>PDF、DOCX、FDX、TXT 或 MD · 最大 10 MB</span>
                        </button>
                        <input
                            ref={inputRef}
                            type="file"
                            accept={SCRIPT_ACCEPT}
                            hidden
                            onChange={(event) => {
                                const file = event.target.files?.[0];
                                event.target.value = "";
                                void startFromFile(file);
                            }}
                        />
                        <div className="sd-home-or">
                            <span>或</span>
                        </div>
                        <div className="sd-home-try">
                            <a href={claudeLink} target="_blank" rel="noopener noreferrer" className="sd-home-alt">
                                <ClaudeLogo size={16} />
                                在 Claude 里试
                            </a>
                            <a href={chatgptLink} target="_blank" rel="noopener noreferrer" className="sd-home-alt">
                                <OpenAILogo size={16} />
                                在 ChatGPT 里试
                            </a>
                        </div>
                    </div>
                    <ShortDramaShowcase />
                </section>

                <section className="sd-home-projects" aria-labelledby="sd-projects-title">
                    <div className="sd-tabs">
                        <span id="sd-projects-title" className="sd-tab is-active">
                            <FileText aria-hidden />
                            我的项目
                        </span>
                    </div>
                    {projects.length === 0 ? (
                        <div className="sd-empty">
                            <span className="sd-empty-icon">
                                <Clapperboard aria-hidden />
                            </span>
                            <strong>{projectsQuery.isLoading ? "正在读取…" : "还没有项目"}</strong>
                            <p>上传一个剧本，做成一整部短剧：从角色、场景到每一集成片。</p>
                            <button type="button" className="sd-btn is-light" disabled={busy} onClick={() => inputRef.current?.click()}>
                                建立第一个项目
                            </button>
                        </div>
                    ) : (
                        <div className="sd-project-grid">
                            {projects.map((project) => {
                                const style = shortDramaStyle(project.style);
                                return (
                                    <div key={project.id} className="sd-project-card">
                                        <Link to={`/studio/short-drama/${encodeURIComponent(project.id)}`} className="sd-project-link">
                                            <span className="sd-project-poster" style={{ background: project.posterUrl ? undefined : `linear-gradient(160deg, ${style.tint}, #0b0b0c)` }}>
                                                {project.posterUrl ? <img src={project.posterUrl} alt="" /> : <Clapperboard aria-hidden />}
                                            </span>
                                            <strong>{project.title}</strong>
                                            <small>
                                                {project.aspectRatio} · {style.label} · {new Date(project.updatedAt).toLocaleDateString("zh-CN", { month: "numeric", day: "numeric" })}
                                            </small>
                                        </Link>
                                        <button type="button" className="sd-icon-btn" aria-label={`删除 ${project.title}`} onClick={() => remove(project.id, project.title)}>
                                            <Trash2 aria-hidden />
                                        </button>
                                    </div>
                                );
                            })}
                        </div>
                    )}
                </section>
            </div>
        </StudioShell>
    );
}
