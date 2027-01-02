import { App } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router";

import { deleteShortDramaProject, listShortDramaProjects } from "@/services/api/short-drama";
import { useUserStore } from "@/stores/use-user-store";
import AgentStudioPage from "../agent-studio/agent-studio";
import { Clapperboard, Trash2 } from "../studio-icons";
import { shortDramaStyle } from "./short-drama-styles";
import "./short-drama.css";

/** Short Drama Studio 首页：和其他智能体 Studio 同一版面，只能在 Claude / ChatGPT 里开始，标题下面是我的项目。 */
export default function ShortDramaHomePage() {
    const { modal } = App.useApp();
    const queryClient = useQueryClient();
    const user = useUserStore((state) => state.user);
    const projectsQuery = useQuery({ queryKey: ["short-drama", "projects"], queryFn: async () => (await listShortDramaProjects()).items, enabled: Boolean(user) });
    const projects = projectsQuery.data || [];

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
        <AgentStudioPage slug="short-drama">
            <section className="as-works sd-projects" aria-labelledby="sd-projects-title">
                <h2 id="sd-projects-title">我的项目</h2>
                {projects.length === 0 ? (
                    <p className="as-note">{projectsQuery.isLoading ? "正在读取…" : "在 Claude 或 ChatGPT 里开始的短剧，会自动出现在这里。"}</p>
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
        </AgentStudioPage>
    );
}
