import { useEffect, useState } from "react";

import { Check, Loader2 } from "../studio-icons";

const STAGES = 3;
const STAGE_MS = 5200;

function useStage() {
    const reduced = typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    const [stage, setStage] = useState(0);
    useEffect(() => {
        if (reduced) return;
        const timer = window.setInterval(() => setStage((value) => (value + 1) % STAGES), STAGE_MS);
        return () => window.clearInterval(timer);
    }, [reduced]);
    return stage;
}

/** 首页右边的动画介绍：分析剧本 → 设定角色与场景 → 生成剧集，循环播放（用我们自己的介面画出来，不用影片）。 */
export function ShortDramaShowcase() {
    const stage = useStage();
    return (
        <div className="sd-showcase" aria-hidden>
            <div className="sd-showcase-dots" />
            {stage === 0 ? (
                <div key="analysis" className="sd-showcase-scene">
                    <h3>正在分析剧本</h3>
                    <div className="sd-showcase-bar">
                        <span />
                    </div>
                    <div className="sd-showcase-card is-blur-in">
                        <small>剧集设定</small>
                        <p>夜市面摊的第三代老板娘梅玲，拒绝把父亲留下的摊位卖给来收地的年轻开发商。一碗面，让两个人的立场开始动摇。</p>
                        <div className="sd-showcase-tags">
                            {["家庭剧", "传承", "对手变心", "都市更新", "当代"].map((tag, index) => (
                                <span key={tag} style={{ animationDelay: `${1.2 + index * 0.25}s` }}>
                                    {tag}
                                </span>
                            ))}
                        </div>
                    </div>
                </div>
            ) : null}
            {stage === 1 ? (
                <div key="cast" className="sd-showcase-scene">
                    <h3>设定角色与场景</h3>
                    <div className="sd-showcase-cast">
                        {[
                            { name: "梅玲", role: "女主角 · 27", tone: "linear-gradient(160deg, #6b4a3a, #1d1715)" },
                            { name: "Darren", role: "男主角 · 30", tone: "linear-gradient(160deg, #3c4656, #14171c)" },
                            { name: "夜市面摊", role: "地点", tone: "linear-gradient(160deg, #5a4a24, #17140c)" },
                        ].map((item, index) => (
                            <div key={item.name} className="sd-showcase-person" style={{ animationDelay: `${index * 0.45}s` }}>
                                <span className="sd-showcase-face" style={{ background: item.tone }}>
                                    <i style={{ animationDelay: `${0.6 + index * 0.45}s` }} />
                                </span>
                                <strong>{item.name}</strong>
                                <small>{item.role}</small>
                                <em style={{ animationDelay: `${2.2 + index * 0.45}s` }}>
                                    <Check aria-hidden />
                                    设定图完成
                                </em>
                            </div>
                        ))}
                    </div>
                </div>
            ) : null}
            {stage === 2 ? (
                <div key="episodes" className="sd-showcase-scene">
                    <h3>生成剧集</h3>
                    <div className="sd-showcase-card">
                        <small>1. 最后一碗面</small>
                        <div className="sd-showcase-clips">
                            {[0, 1, 2, 3].map((index) => (
                                <span key={index} style={{ animationDelay: `${0.5 + index * 0.8}s` }}>
                                    <Loader2 className="sd-spin" aria-hidden />
                                    <b>{index + 1}</b>
                                </span>
                            ))}
                        </div>
                        <p className="sd-showcase-done">
                            <Check aria-hidden />
                            4 段都好了，可以剪辑
                        </p>
                    </div>
                </div>
            ) : null}
            <div className="sd-showcase-steps">
                {["剧本", "角色与场景", "剧集"].map((label, index) => (
                    <span key={label} className={index === stage ? "is-on" : undefined}>
                        {index + 1} · {label}
                    </span>
                ))}
            </div>
        </div>
    );
}
