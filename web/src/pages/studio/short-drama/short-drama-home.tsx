import { App } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router";

import { deleteShortDramaProject, listShortDramaProjects } from "@/services/api/short-drama";
import { useUserStore } from "@/stores/use-user-store";
import { StudioShell } from "../studio-shell";
import { Clapperboard, FileText, Trash2 } from "../studio-icons";
import { shortDramaStyle } from "./short-drama-styles";
import { ShortDramaShowcase } from "./short-drama-showcase";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import ClaudeLogo from "@lobehub/icons/es/Claude/components/Mono";
import OpenAILogo from "@lobehub/icons/es/OpenAI/components/Mono";
import "./short-drama.css";

/** Short Drama Studio 首页：只能在 Claude / ChatGPT 里通过 MCP 开始，这里看我的项目。 */
export default function ShortDramaHomePage() {
    const { modal } = App.useApp();
    const queryClient = useQueryClient();
    const user = useUserStore((state) => state.user);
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
                        <p>在 Claude 或 ChatGPT 里把剧本做成一整部短剧，从角色、场景到每一集成片。</p>
                        <div className="sd-home-try">
                            <a href={claudeLink} target="_blank" rel="noopener noreferrer" className="sd-home-alt is-primary">
                                <ClaudeLogo size={16} />
                                在 Claude 里开始
                            </a>
                            <a href={chatgptLink} target="_blank" rel="noopener noreferrer" className="sd-home-alt">
                                <OpenAILogo size={16} />
                                在 ChatGPT 里开始
                            </a>
                        </div>
                        <ol className="sd-home-how">
                            <li>
                                <b>1</b>
                                <span>
                                    <strong>连上 {brand}</strong>
                                    <small>
                                        第一次用，先在 Claude 或 ChatGPT 加上 {brand}。<Link to="/studio/mcp">看连接教程</Link>
                                    </small>
                                </span>
                            </li>
                            <li>
                                <b>2</b>
                                <span>
                                    <strong>把剧本交给它</strong>
                                    <small>贴上文字或传文件，它先给你看改编方案，你确认后才开始生成。</small>
                                </span>
                            </li>
                            <li>
                                <b>3</b>
                                <span>
                                    <strong>回来这里看成果</strong>
                                    <small>角色、场景和每一集都会出现在下面的「我的项目」。</small>
                                </span>
                            </li>
                        </ol>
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
                            <p>在 Claude 或 ChatGPT 里开始的短剧，会自动出现在这里。</p>
                            <a href={claudeLink} target="_blank" rel="noopener noreferrer" className="sd-btn is-light">
                                <ClaudeLogo size={16} />
                                在 Claude 里开始
                            </a>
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
