import { useState, type ReactNode } from "react";
import { Link, Navigate } from "react-router";

import { StudioShell } from "../studio-shell";
import { CircleHelp, Heart, Play } from "../studio-icons";
import { useStudioToolCovers } from "../use-studio-tool-meta";
import { AppModal } from "@/components/ui/product/app-modal/app-modal";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import ClaudeLogo from "@lobehub/icons/es/Claude/components/Mono";
import OpenAILogo from "@lobehub/icons/es/OpenAI/components/Mono";
import "./agent-studio.css";

type Work = { id: string; slot?: string; src?: string; name?: string; views?: string; likes?: string; url?: string };

type Agent = {
    slug: string;
    title: string;
    mark: [string, string];
    intro: string;
    ask: string;
    steps: [string, string][];
    examples: string[];
    works: Work[];
};

/** 每个 Studio 后台可放的作品位数：agent-<slug>-1 … agent-<slug>-N，排在默认作品前面。 */
export const AGENT_STUDIO_WORK_SLOTS = 10;

export const AGENT_STUDIOS: Agent[] = [
    {
        slug: "promo-reel",
        title: "Promo Reel Studio",
        mark: ["PROMO", "REEL"],
        intro: "AI 主持人用你的声音讲你的稿子，剪成大约 1 分钟的口播成片",
        ask: "Use /promo-reel to make a finished talking-presenter reel of about one minute. Ask me for my topic or script and a 10-second recording of my voice first. Show me the price, make the first segment for me to check, then generate the rest.",
        steps: [
            ["告诉它你要讲什么", "给它主题或稿子，再录 10 秒你的声音。它先报价，你确认后才开始。"],
            ["先看第一段", "第一段满意了再做其余的，最后剪成有字幕、画面和音乐的成片。"],
        ],
        examples: ["用我的稿子做一条口播短片，介绍我美容院的开业优惠", "做一条 1 分钟口播：为什么小老板一定要做个人 IP", "我有一个参考的视频，照它的剪法帮我做一条口播"],
        works: [
            { id: "chris-pang", src: "/course-works/chris-pang.jpg", name: "Chris Pang", views: "19 万", likes: "365", url: "https://www.instagram.com/reel/DhZ4minBfEf/" },
            { id: "rexx-palm", src: "/course-works/rexx-palm.jpg", name: "Rexx Law", views: "9,459", likes: "154", url: "https://www.instagram.com/reel/DggrRgTPWfE/" },
            { id: "rexx-sticker", src: "/course-works/rexx-sticker.jpg", name: "Rexx Law", views: "1,659", likes: "21", url: "https://www.instagram.com/reel/DgobEAZPdIJ/" },
            { id: "quick-presenter", slot: "quick-presenter" },
        ],
    },
    {
        slug: "story-animation",
        title: "Story Animation Studio",
        mark: ["STORY", "ANIMATION"],
        intro: "给它一个「如果……会怎样」的题目，做成不用出镜的 60 秒动画短片",
        ask: "Use /story-animation to make a faceless what-if story animation of about 60 seconds. Ask me for the what-if topic first, and show me the story, the style and the price before generating.",
        steps: [
            ["给它一个题目", "例如「如果马来西亚所有提款机停摆三天」。它先给你看故事和画风，你确认后才开始。"],
            ["画面和配音一起做", "每一镜用程序画出来，配上一条旁白，只有配音花 Credit。"],
        ],
        examples: ["做一支故事动画：如果马来西亚所有提款机停摆三天", "做一支故事动画：如果榴莲变成全世界最贵的水果", "做一支故事动画：如果一天有 30 个小时"],
        works: [
            { id: "story-animation", src: "/course-works/story-animation.mp4#video" },
            { id: "pixelmalaysia", src: "/course-works/pixelmalaysia.jpg", name: "像素大马 Pixel Malaysia", views: "4.2 万", likes: "344", url: "https://www.facebook.com/reel/3047510598915061" },
            { id: "mylucidmotion", src: "/course-works/mylucidmotion.jpg", name: "@mylucidmotion", views: "2.14 万", likes: "137", url: "https://www.instagram.com/reel/DhXMbJ-zYud/" },
        ],
    },
    {
        slug: "ugc-video",
        title: "UGC Video Studio",
        mark: ["UGC", "VIDEO"],
        intro: "AI 人物拿着你的产品测评、开箱、试穿或教学，做成完整的带货成片",
        ask: "Use /ugc-video to make a finished UGC video for my product. Ask me for the product photos or link and the kind of video first, and show me the creator, the script and the price before generating.",
        steps: [
            ["把产品交给它", "传产品照或网址，说要测评、开箱、试穿还是教程。它先给你看人物和脚本。"],
            ["确认后开拍", "人物拿着你的产品讲话，嘴型对上台词，剪成可以直接投放的成片。"],
        ],
        examples: ["为我的护肤品做一条达人测评视频", "做一条开箱视频，介绍我的蓝牙耳机", "为我的网站做一条 30 秒的导览视频"],
        works: [
            { id: "site-case-ugc", slot: "site-case-ugc" },
            { id: "quick-ugc", slot: "quick-ugc" },
            { id: "site-hero-6", slot: "site-hero-6" },
        ],
    },
    {
        slug: "short-drama",
        title: "Short Drama Studio",
        mark: ["SHORT", "DRAMA"],
        intro: "把剧本做成一整部短剧，从角色、场景到每一集成片",
        ask: "Use /short-drama to turn my script into a cinematic episodic series. Ask me to upload my script first. Break it into episodes and shots with a consistent cast and visual style. Plan the dialogue, camera movement, and action, and end each episode with strong cliffhangers. Show me the adaptation plan for approval before generating any scenes.",
        steps: [
            ["把剧本交给它", "贴上文字或传文件，它先给你看改编方案，你确认后才开始生成。"],
            ["回来这里看成果", "角色、场景和每一集都会出现在这一页的「我的项目」。"],
        ],
        examples: ["把我的剧本做成一部 5 集短剧", "写一部短剧：夜市面摊老板娘和来收地的开发商", "把这个故事点子做成短剧第一集"],
        works: [
            { id: "pohwin", src: "/course-works/pohwin.jpg", name: "Poh Win Jewellers", views: "3.68 万", likes: "1,107", url: "https://www.instagram.com/reel/DfELgrho6SH/" },
            { id: "kelvin-father-son", src: "/course-works/kelvin-father-son.jpg", name: "吴忠齐", views: "2,423", likes: "72", url: "https://www.instagram.com/reel/DhMvqpcPVQ-/" },
            { id: "rexx-dinding", src: "/course-works/rexx-dinding.jpg", name: "Rexx Law", likes: "35", url: "https://www.instagram.com/reels/DgeMcsWPd_s/" },
            { id: "site-case-short-drama", slot: "site-case-short-drama" },
            { id: "quick-short-drama", slot: "quick-short-drama" },
        ],
    },
    {
        slug: "drama-ads",
        title: "Drama Ads Studio",
        mark: ["DRAMA", "ADS"],
        intro: "把你的产品放进一段故事，拍成角色亲口说台词的短剧广告",
        ask: "Use /drama-ads to make a short drama ad for my product. Ask me for my product photos or link first, let me pick a story, and show me the script, the cast and the price before generating.",
        steps: [
            ["告诉它你卖什么", "传产品照或网址，从几个故事里挑一个。它先写剧本，给你看人物和场景。"],
            ["确认后开拍", "角色亲口说台词，剪成有字幕和音乐的短剧广告成片。"],
        ],
        examples: ["为我的护肤品拍一支短剧广告", "拍一支短剧广告：主角因为我的产品翻身", "为我的餐厅拍一支家庭剧风格的广告"],
        works: [
            { id: "ahmaholiao", src: "/course-works/ahmaholiao.jpg", name: "阿嬷好料 Ah Ma Ho Liao", views: "1,947", likes: "20", url: "https://www.instagram.com/reel/Dhc_USJBxT4/" },
            { id: "rexx-wrong-god", src: "/course-works/rexx-wrong-god.jpg", name: "Rexx Law", likes: "76", url: "https://www.instagram.com/reel/DfBi8CdFuv9/" },
            { id: "site-case-product-ad", slot: "site-case-product-ad" },
            { id: "quick-product-ad", slot: "quick-product-ad" },
        ],
    },
    {
        slug: "viral",
        title: "Viral Remake Studio",
        mark: ["VIRAL", "REMAKE"],
        intro: "给它一条爆款视频，照它的拍法一镜一镜复刻，内容换成你自己的",
        ask: "Use /viral to remake a video that works, shot for shot, with my own product, words and people. Ask me for the reference video link and what I am promoting first, and show me the shot-for-shot plan and the price before generating.",
        steps: [
            ["贴上爆款链接", "TikTok、Instagram 或 Facebook 的链接，再说你要推什么。"],
            ["先看对照表", "它量出参考视频的每一镜，列出参考和你的版本对照，报价后你确认才开拍。"],
        ],
        examples: ["复刻一条爆款视频，换成我的咖啡店", "照这条 TikTok 的拍法，为我的产品做一条", "复刻竞争对手那条广告，换成我的品牌"],
        works: [
            { id: "site-case-food", slot: "site-case-food" },
            { id: "quick-food", slot: "quick-food" },
        ],
    },
];

function Media({ src, className }: { src: string; className?: string }) {
    if (src.endsWith("#video") || /\.(mp4|webm|mov)(\?|$)/i.test(src)) {
        return <video className={className} src={src.replace(/#video$/, "")} autoPlay muted loop playsInline preload="metadata" />;
    }
    return <img className={className} src={src} alt="" loading="lazy" />;
}

/** 智能体 Studio 页：这些智能体只能在 Claude / ChatGPT 里通过 MCP 使用。版面照 Higgs 的 Studio：大字标题、两个开始按钮，下面是作品。 */
export default function AgentStudioPage({ slug, children }: { slug: string; children?: ReactNode }) {
    const brand = useAppearanceStore((state) => state.appearance.brandName) || "OmniMuse";
    const covers = useStudioToolCovers();
    const [howOpen, setHowOpen] = useState(false);
    const agent = AGENT_STUDIOS.find((item) => item.slug === slug);
    if (!agent) return <Navigate to="/studio" replace />;

    const origin = typeof window !== "undefined" ? window.location.origin : "https://omnimuse.io";
    const claudeLink = (request?: string) =>
        `https://claude.ai/new?q=${encodeURIComponent(`${agent.ask}${request ? `\n\nMy request: ${request}` : ""}

If ${brand} is not connected, ask me to [connect ${brand}](https://claude.ai/customize/connectors?modal=add-custom-connector) using ${origin}/mcp before continuing.`)}`;
    const chatgptLink = `https://chatgpt.com/?q=${encodeURIComponent(`@${brand}

${agent.ask}

If the ${brand} plugin is not installed, ask me to [add ${brand}](${origin}/studio/mcp#chatgpt) using ${origin}/mcp before continuing.`)}`;

    const adminWorks: (Work & { src: string })[] = Array.from({ length: AGENT_STUDIO_WORK_SLOTS }, (_, index) => `agent-${agent.slug}-${index + 1}`)
        .filter((slot) => covers[slot])
        .map((slot) => ({ id: slot, src: covers[slot] }));
    const works = [...adminWorks, ...agent.works.map((work) => ({ ...work, src: work.slot ? covers[work.slot] : work.src })).filter((work): work is Work & { src: string } => Boolean(work.src))];
    const steps: [string, string][] = [[`连上 ${brand}`, `第一次用，先在 Claude 或 ChatGPT 加上 ${brand}，之后每次都能直接用。`], ...agent.steps];

    return (
        <StudioShell title={agent.title}>
            <div className="as-page">
                <section className="as-hero">
                    <div className="as-hero-bg" aria-hidden>
                        <img src={`/agent-studio/${agent.slug}.jpg`} alt="" />
                    </div>
                    <div className="as-hero-inner">
                        <h1 className="as-mark">
                            <span>
                                {agent.mark[0]} {agent.mark[1]}
                            </span>
                            <small>STUDIO</small>
                        </h1>
                        <p>{agent.intro}</p>
                        <div className="as-actions">
                            <a href={claudeLink()} target="_blank" rel="noopener noreferrer" className="as-btn is-primary">
                                <ClaudeLogo size={16} />
                                在 Claude 里开始
                            </a>
                            <a href={chatgptLink} target="_blank" rel="noopener noreferrer" className="as-btn">
                                <OpenAILogo size={16} />
                                在 ChatGPT 里开始
                            </a>
                        </div>
                        <button type="button" className="as-how-link" onClick={() => setHowOpen(true)}>
                            <CircleHelp aria-hidden />
                            怎么用？
                        </button>
                    </div>
                </section>

                {children}

                <section className="as-works" aria-labelledby="as-works-title">
                    <h2 id="as-works-title">用户作品</h2>
                    <div className="as-work-grid">
                        {works.map((work) => {
                            const body = (
                                <>
                                    <Media src={work.src} className="as-work-media" />
                                    {work.name || work.views || work.likes ? (
                                        <span className="as-work-meta">
                                            {work.name ? <b>{work.name}</b> : null}
                                            <span>
                                                {work.views ? (
                                                    <i>
                                                        <Play aria-hidden />
                                                        {work.views}
                                                    </i>
                                                ) : null}
                                                {work.likes ? (
                                                    <i>
                                                        <Heart aria-hidden />
                                                        {work.likes}
                                                    </i>
                                                ) : null}
                                            </span>
                                        </span>
                                    ) : null}
                                </>
                            );
                            return work.url ? (
                                <a key={work.id} href={work.url} target="_blank" rel="noopener noreferrer" className="as-work">
                                    {body}
                                </a>
                            ) : (
                                <div key={work.id} className="as-work">
                                    {body}
                                </div>
                            );
                        })}
                    </div>
                </section>

                <section className="as-examples" aria-labelledby="as-examples-title">
                    <h2 id="as-examples-title">可以这样开始</h2>
                    <div className="as-example-list">
                        {agent.examples.map((example) => (
                            <a key={example} href={claudeLink(example)} target="_blank" rel="noopener noreferrer" className="as-example">
                                <ClaudeLogo size={14} />
                                {example}
                            </a>
                        ))}
                    </div>
                    <p className="as-note">
                        做好的成片会存进 <Link to="/studio/media">媒体</Link>，在 Claude 或 ChatGPT 里也能直接下载。
                    </p>
                </section>
            </div>

            <AppModal rootClassName="studio-modal" open={howOpen} width="min(880px, calc(100vw - 32px))" title="怎么用？" footer={null} onCancel={() => setHowOpen(false)}>
                <ol className="as-how">
                    {steps.map(([title, text], index) => (
                        <li key={title}>
                            <b>{index + 1}</b>
                            <strong>{title}</strong>
                            <small>{text}</small>
                            {index === 0 ? <Link to="/studio/mcp">看连接教程</Link> : null}
                        </li>
                    ))}
                </ol>
                <div className="as-how-actions">
                    <a href={claudeLink()} target="_blank" rel="noopener noreferrer" className="as-btn is-primary">
                        <ClaudeLogo size={16} />
                        在 Claude 里开始
                    </a>
                </div>
            </AppModal>
        </StudioShell>
    );
}
