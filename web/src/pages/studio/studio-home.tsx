import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, Film, ImageIcon } from "./studio-icons";
import { Link } from "react-router";

import { modelDisplayName, selectableModelsByCapability, useEffectiveConfig } from "@/stores/use-config-store";
import { loadGalleryPool } from "@/services/inspiration-catalog";
import { StudioPosterCard } from "./studio-poster-card";
import { STUDIO_AGENTS, StudioShell } from "./studio-shell";
import { useStudioTemplateLauncher } from "./studio-templates";
import { useAvailableStudioTools } from "./use-available-tools";
import { useStudioToolCovers } from "./use-studio-tool-meta";

export default function StudioHomePage() {
    const config = useEffectiveConfig();
    const tools = useAvailableStudioTools();
    const covers = useStudioToolCovers();
    // 热门模板取自 AI Canvas 的模板库（首页用较小的画廊池，精选的排前面）。
    const templatesQuery = useQuery({
        queryKey: ["studio", "home-templates"],
        queryFn: async () => {
            const pool = (await loadGalleryPool()).filter((item) => (item.mode === "image" || item.mode === "video") && item.image);
            return [...pool.filter((item) => item.featured), ...pool.filter((item) => !item.featured)].slice(0, 12);
        },
        staleTime: 30 * 60_000,
    });
    const templates = templatesQuery.data || [];
    const launchTemplate = useStudioTemplateLauncher();

    // 只列后台已开启的模型，每类取前几个。
    const latestModels = useMemo(() => {
        const video = selectableModelsByCapability(config, "video").slice(0, 4).map((model) => ({ model, kind: "video" as const }));
        const image = selectableModelsByCapability(config, "image").slice(0, 4).map((model) => ({ model, kind: "image" as const }));
        const seen = new Set<string>();
        return [...video, ...image].filter((item) => {
            const key = `${item.kind}:${modelDisplayName(config, item.model) || item.model}`;
            if (seen.has(key)) return false;
            seen.add(key);
            return true;
        });
    }, [config]);

    return (
        <StudioShell title="首页">
            <div className="studio-home is-wide">
                <section className="studio-hero" aria-labelledby="studio-hero-title">
                    <div className="studio-section-head">
                        <h1 id="studio-hero-title">今天想做什么？</h1>
                        <span className="studio-hero-note">智能体在 Claude 或 ChatGPT 里从头做到成片</span>
                    </div>
                    <div className="studio-agent-grid">
                        {STUDIO_AGENTS.map((agent) => (
                            <Link key={agent.slug} to={`/studio/${agent.slug}`} className="studio-agent-card">
                                <img src={`/agent-studio/cards/${agent.slug}.jpg`} alt="" loading="lazy" />
                                <span className="studio-agent-card-body">
                                    <strong>{agent.title}</strong>
                                    <small>{agent.text}</small>
                                </span>
                                <ArrowRight aria-hidden className="studio-agent-card-arrow" />
                            </Link>
                        ))}
                    </div>
                </section>

                {templates.length ? (
                    <section className="studio-section" aria-labelledby="studio-templates-title">
                        <div className="studio-section-head">
                            <h2 id="studio-templates-title">热门模板</h2>
                            <Link to="/studio/templates" className="studio-more-link">全部模板<ArrowRight aria-hidden /></Link>
                        </div>
                        <div className="studio-community-grid">
                            {templates.map((item) => (
                                <button key={item.id || item.title} type="button" className="studio-post-card studio-template-card" title="使用模板" onClick={() => launchTemplate(item)}>
                                    <span className="studio-post-media">
                                        <img src={item.image} alt="" loading="lazy" />
                                    </span>
                                    <span className="studio-post-body"><strong>{item.title}</strong></span>
                                </button>
                            ))}
                        </div>
                    </section>
                ) : null}

                <section className="studio-section" aria-labelledby="studio-tools-title">
                    <div className="studio-section-head">
                        <h2 id="studio-tools-title">工具</h2>
                        <Link to="/studio/video" className="studio-more-link">全部工具<ArrowRight aria-hidden /></Link>
                    </div>
                    <div className="studio-poster-grid">
                        {tools.slice(0, 12).map((tool) => (
                            <StudioPosterCard key={tool.id} to={tool.path} title={tool.label} icon={tool.icon} gradient={tool.gradient} cover={covers[tool.id]} badge={tool.badge} />
                        ))}
                    </div>
                </section>

                {latestModels.length ? (
                    <section className="studio-section" aria-labelledby="studio-models-title">
                        <div className="studio-section-head">
                            <h2 id="studio-models-title">可用模型</h2>
                        </div>
                        <div className="studio-model-pills">
                            {latestModels.map((item) => (
                                <Link key={`${item.kind}:${item.model}`} to={`${item.kind === "video" ? "/studio/create-video" : "/studio/create-image"}?model=${encodeURIComponent(item.model)}`}>
                                    {item.kind === "video" ? <Film aria-hidden /> : <ImageIcon aria-hidden />}
                                    <strong>{modelDisplayName(config, item.model) || item.model}</strong>
                                    <span>{item.kind === "video" ? "视频" : "图片"}</span>
                                </Link>
                            ))}
                        </div>
                    </section>
                ) : null}
            </div>
        </StudioShell>
    );
}
