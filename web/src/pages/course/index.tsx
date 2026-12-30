import "@fontsource-variable/space-grotesk/index.css";
import { useMutation, useQuery } from "@tanstack/react-query";
import { App } from "antd";
import { ArrowRight, Check, ChevronDown, Eye, Heart, Send, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { AuthDialog } from "@/components/auth/auth-dialog";
import { BrandLogo } from "@/components/brand/brand-logo";
import { LandingMedia } from "@/pages/landing";
import { createPaymentOrder, getTopupProduct, listPaymentProviders } from "@/services/api/payments";
import { listStudioToolCovers } from "@/services/api/studio";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { useAuthGateStore } from "@/stores/use-auth-gate-store";
import { useUserStore } from "@/stores/use-user-store";
import "../landing/landing.css";
import "./course.css";

/** 后台里课程商品的编号：隐藏商品，只能从这个页面购买。 */
const COURSE_PRODUCT_ID = "course-599";
/** 课程原价，页面上划掉显示。 */
const ORIGINAL_PRICE = 1599;

/** 学完带走的六种作品；画面优先用后台「课程页」栏位上传的素材，没有时退回平台作品。 */
const WORKS = [
    { title: "Personal IP", text: "不用拍、不用剪，30 秒成片", covers: ["site-course-1", "quick-presenter", "site-hero-6"] },
    { title: "Story Animation", text: "不出镜，也一直有内容发", covers: ["site-course-2"], fallback: "/course-works/story-animation.mp4#video" },
    { title: "UGC Video", text: "AI 人物出镜介绍你的产品", covers: ["site-course-3", "site-case-ugc", "quick-ugc"] },
    { title: "Short Drama", text: "一个点子，变成一集短剧", covers: ["site-course-4", "site-case-short-drama", "quick-short-drama"] },
    { title: "Drama Ads", text: "把你的产品放进一段故事里", covers: ["site-course-5", "site-case-product-ad", "quick-product-ad"] },
    { title: "Viral Remake", text: "照着爆款的拍法，做成你自己的", covers: ["site-course-6", "site-case-food", "quick-food"] },
];

type ShowcaseWork = { id: string; kind: string; name: string; handle: string; views?: string; likes?: string; shares?: string; url: string; wide?: boolean };

/** 用户自己发在社交平台的作品：画面是原帖的一帧，点开是原帖。只放读得到或用户本人给的数字（2026-12-30）。 */
const USER_WORKS: ShowcaseWork[] = [
    { id: "chris-pang", kind: "Personal IP", name: "Chris Pang", handle: "@chris_pang6843", views: "19 万", likes: "365", url: "https://www.instagram.com/reel/DhZ4minBfEf/" },
    { id: "pixelmalaysia", kind: "Story Animation", name: "像素大马 Pixel Malaysia", handle: "Facebook", views: "4.2 万", likes: "344", shares: "15", url: "https://www.facebook.com/reel/3047510598915061" },
    { id: "pohwin", kind: "Short Drama", name: "Poh Win Jewellers", handle: "@pohwinjewellers", views: "3.68 万", likes: "1,107", url: "https://www.instagram.com/reel/DfELgrho6SH/", wide: true },
    { id: "mylucidmotion", kind: "Story Animation", name: "@mylucidmotion", handle: "Instagram", views: "2.14 万", likes: "137", url: "https://www.instagram.com/reel/DhXMbJ-zYud/" },
    { id: "rexx-palm", kind: "Personal IP", name: "Rexx Law", handle: "@rexxlaw68", views: "9,459", likes: "154", url: "https://www.instagram.com/reel/DggrRgTPWfE/" },
    { id: "kelvin-father-son", kind: "Short Drama", name: "吴忠齐", handle: "@itskelvin.goo", views: "2,423", likes: "72", url: "https://www.instagram.com/reel/DhMvqpcPVQ-/" },
    { id: "ahmaholiao", kind: "Drama Ads", name: "阿嬷好料 Ah Ma Ho Liao", handle: "@ahmaholiao.malaysia", views: "1,947", likes: "20", url: "https://www.instagram.com/reel/Dhc_USJBxT4/" },
    { id: "rexx-mv", kind: "MV Video", name: "Rexx Law", handle: "@rexxlaw68", views: "1,821", likes: "31", url: "https://www.instagram.com/reel/DgywxDERqBJ/", wide: true },
    { id: "rexx-sticker", kind: "Personal IP", name: "Rexx Law", handle: "@rexxlaw68", views: "1,659", likes: "21", url: "https://www.instagram.com/reel/DgobEAZPdIJ/" },
    { id: "rexx-wrong-god", kind: "Drama Ads", name: "Rexx Law", handle: "@rexxlaw68", likes: "76", url: "https://www.instagram.com/reel/DfBi8CdFuv9/" },
    { id: "rexx-dinding", kind: "Short Drama", name: "Rexx Law", handle: "@rexxlaw68", likes: "35", url: "https://www.instagram.com/reels/DgeMcsWPd_s/" },
];

/** 现在和上完课的对照：左边是做生意的人现在卡住的地方，右边是学完能自己做到的事。 */
const SHIFTS = [
    { before: "请人拍一条广告，要约时间、要花钱。产品一多，每一个都要拍", after: "口播、分享式广告、剧情广告，自己一条一条做出来" },
    { before: "不想出镜，也没有模特，内容发几天就断", after: "AI 人物替你出镜，不露脸也一直有内容发" },
    { before: "看到同行的广告爆了，只能看着羡慕", after: "照着那条爆款的拍法，做成你自己产品的版本" },
    { before: "想做短剧、剧情广告，一问报价就放弃", after: "一个点子，自己做出一集短剧" },
    { before: "听说要学一堆指令，打开 AI 不知道从哪里下手", after: "讲清楚你要什么就行，给 AI 看的指令由 AI 自己写" },
];

/** 课程表只放每堂课的名字和带走的成果，课堂内容不在页面上展开。 */
const LESSONS = [
    { title: "一句话，AI 就开工", take: "你的第一张 AI 图" },
    { title: "不用拍、不用剪，口播自己出来", take: "一条 30 秒的口播成片" },
    { title: "像交代员工一样交代 AI", take: "一份照着填就能用的需求清单" },
    { title: "不花冤枉钱：贵的和便宜的怎么选", take: "知道什么时候用贵的，什么时候用便宜的" },
    { title: "不露脸，也能一直有内容发", take: "一条不用真人出镜的短片" },
    { title: "不用找人拍，也有真人感的分享式广告", take: "一条分享式的产品视频" },
    { title: "一个点子，变成一集短剧", take: "一集你自己的短剧" },
    { title: "把产品放进故事里：剧情广告", take: "一条你自己产品的剧情广告" },
    { title: "看到爆款，照着做成你自己的", take: "一条照爆款拍法做的广告" },
    { title: "学会之后，怎么把它变成钱", take: "一个清楚的下一步" },
];

const FAQS = [
    { q: "完全没做过 AI 视频，跟得上吗？", a: "可以。这门课就是给没做过的人上的，每一步都带着做。还没有 Claude 账户的话，第一堂课带你开。" },
    { q: "要自己写提示词吗？", a: "不用。给 AI 看的指令由 AI 自己写，你只需要会讲需求。课上会教你怎么讲。" },
    { q: "上课要准备什么？", a: "一台电脑、一个 Claude 账户、一张产品照片，还有一张出镜人物的正面照片（可以是你自己，也可以是你的代言人）。" },
    { q: "送的 Credit 怎么用？", a: "付款后直接加进你的 OmniMuse 账户，课堂上的练习就用它。用剩的留在账户里，照常使用。" },
];

const two = (value: number) => String(value).padStart(2, "0");

/** 课程报名页：整页只有一个动作，报名。访客点报名先注册，再直接跳到付款页。推广链接 ?ref= 在入口处已记录。 */
export default function CoursePage() {
    const brandName = useAppearanceStore((state) => state.appearance.brandName) || "OmniMuse";
    const user = useUserStore((state) => state.user);
    const openAuth = useAuthGateStore((state) => state.openAuth);
    const { message } = App.useApp();
    const rootRef = useRef<HTMLDivElement>(null);
    const wantsToBuy = useRef(false);
    const [scrolled, setScrolled] = useState(false);
    const coversQuery = useQuery({ queryKey: ["studio", "tool-covers"], queryFn: async () => (await listStudioToolCovers()).covers, staleTime: 10 * 60_000 });
    const productQuery = useQuery({ queryKey: ["course", "product", user?.id || ""], queryFn: async () => (await getTopupProduct(COURSE_PRODUCT_ID)).product, retry: false, staleTime: 60_000 });
    const covers = coversQuery.data || {};
    const product = productQuery.data;
    const price = product ? product.amountFen / 100 : 599;
    const credits = (product ? Math.floor(product.creditsMicrocredits / 1_000_000) : 29_900).toLocaleString("en-US");
    const joined = Boolean(user && product && !product.canPurchase && product.saleStatus === "purchase_limit");

    const checkout = useMutation({
        mutationFn: async () => {
            const { product: latest } = await getTopupProduct(COURSE_PRODUCT_ID);
            const { providers } = await listPaymentProviders();
            const currency = (latest.currency || "CNY").toUpperCase();
            const provider = providers.find((item) => item.enabled && item.pluginEnabled && item.configured && item.checkoutMode === "redirect" && (item.currency || "CNY").toUpperCase() === currency);
            if (!provider) throw new Error("暂时无法付款，请联系我们");
            const { order } = await createPaymentOrder({ productId: latest.id, providerId: provider.id, idempotencyKey: crypto.randomUUID() });
            if (order.checkout.mode !== "redirect" || !order.checkout.url) throw new Error("暂时无法付款，请联系我们");
            return order.checkout.url;
        },
        onSuccess: (url) => window.location.assign(url),
        onError: (error) => message.error(error instanceof Error ? error.message : "创建支付订单失败"),
    });
    const startCheckout = checkout.mutate;

    const buy = () => {
        if (joined || checkout.isPending) return;
        if (user) return startCheckout();
        wantsToBuy.current = true;
        openAuth({ mode: "register" });
    };

    // 访客点了报名再注册：注册完成后接着去付款，不用再点一次。
    useEffect(() => {
        if (!user || !wantsToBuy.current) return;
        wantsToBuy.current = false;
        startCheckout();
    }, [user, startCheckout]);

    useEffect(() => {
        document.title = `${brandName} 实战课 · 一台手机，就能做出广告`;
    }, [brandName]);

    useEffect(() => {
        const root = rootRef.current;
        if (!root) return;
        const update = () => setScrolled(root.scrollTop > 24);
        root.addEventListener("scroll", update, { passive: true });
        return () => root.removeEventListener("scroll", update);
    }, []);

    const cover = (work: { covers: string[]; fallback?: string }) => work.covers.map((slot) => covers[slot]).find(Boolean) ?? work.fallback;
    const buyLabel = joined ? "你已经报名" : checkout.isPending ? "正在前往付款…" : `RM${price} 报名，送 ${credits} Credit`;
    const heroWorks = [WORKS[3], WORKS[0], WORKS[2]];
    const showcase = (works: ShowcaseWork[]) => (
        <div className="course-works">
            {works.map((work) => (
                <a key={work.id} className="course-work course-showcase" href={work.url} target="_blank" rel="noopener noreferrer">
                    <div className={`course-work-media${work.wide ? " is-wide" : ""}`}>
                        <img src={`/course-works/${work.id}.jpg`} alt={`${work.name} · ${work.kind}`} loading="lazy" />
                        <span className="course-showcase-kind">{work.kind}</span>
                    </div>
                    <div className="course-showcase-text">
                        <strong>{work.name}</strong>
                        <span>{work.handle}</span>
                        <span className="course-showcase-stats">
                            {work.views ? (
                                <span title="观看">
                                    <Eye aria-hidden />
                                    {work.views}
                                </span>
                            ) : null}
                            {work.likes ? (
                                <span title="赞">
                                    <Heart aria-hidden />
                                    {work.likes}
                                </span>
                            ) : null}
                            {work.shares ? (
                                <span title="分享">
                                    <Send aria-hidden />
                                    {work.shares}
                                </span>
                            ) : null}
                        </span>
                    </div>
                </a>
            ))}
        </div>
    );
    const buyButton = (
        <button type="button" className="landing-button is-primary is-large" onClick={buy} disabled={joined}>
            {buyLabel}
            {joined ? null : <ArrowRight aria-hidden />}
        </button>
    );

    return (
        <div ref={rootRef} className="landing course">
            <header className={`landing-bar${scrolled ? " is-solid" : ""}`}>
                <div className="landing-wrap landing-bar-inner">
                    <span className="landing-brand">
                        <BrandLogo className="landing-logo" theme="dark" fallback={<span className="landing-logo" />} />
                        <span>{brandName}</span>
                    </span>
                </div>
            </header>

            <main id="top">
                <section className="course-hero">
                    <div className="landing-wrap course-hero-inner">
                        <div className="course-hero-copy">
                            <span className="course-eyebrow">{brandName} 实战课 · 零基础也能上</span>
                            <h1>
                                一台手机，
                                <br />
                                <em>就能做出广告</em>
                            </h1>
                            <p className="course-hero-lead">5 小时跟着做，带 6 种作品回家。做完那天，你的第一条广告已经可以发出去。</p>
                            <ul className="course-ticks">
                                {["不用拍", "不用剪", "不用写提示词"].map((item) => (
                                    <li key={item}>
                                        <Check aria-hidden />
                                        {item}
                                    </li>
                                ))}
                            </ul>
                            <p className="course-hero-price">
                                <del>RM{ORIGINAL_PRICE}</del>
                                <strong>RM{price}</strong>
                            </p>
                        </div>
                        <div className="course-phones" aria-hidden>
                            {heroWorks.map((work) => (
                                <figure key={work.title} className="course-phone">
                                    <LandingMedia src={cover(work)} label="" eager />
                                    <figcaption>{work.title}</figcaption>
                                </figure>
                            ))}
                        </div>
                        <div className="course-hero-cta">
                            {buyButton}
                            <p className="course-hero-note">
                                报名就送 <strong>{credits} Credit（价值 RM299）</strong>
                            </p>
                        </div>
                    </div>
                </section>

                <section className="landing-section">
                    <div className="landing-wrap">
                        <div className="landing-head">
                            <div>
                                <h2>做生意的人，广告素材永远不够用</h2>
                                <p>请人拍太贵，自己做又不会。这门课把它变成你自己就做得到的事。</p>
                            </div>
                        </div>
                        <div className="course-shift">
                            <div className="course-shift-head" aria-hidden>
                                <span>现在</span>
                                <span>上完课</span>
                            </div>
                            {SHIFTS.map((item) => (
                                <div key={item.after} className="course-shift-row">
                                    <p className="is-before">
                                        <X aria-hidden />
                                        <span className="landing-sr-only">现在：</span>
                                        {item.before}
                                    </p>
                                    <p className="is-after">
                                        <Check aria-hidden />
                                        <span className="landing-sr-only">上完课：</span>
                                        {item.after}
                                    </p>
                                </div>
                            ))}
                        </div>
                    </div>
                </section>

                <section className="landing-section">
                    <div className="landing-wrap">
                        <div className="landing-head">
                            <div>
                                <h2>学完，这六种你都亲手做过</h2>
                                <p>课堂上做的是你自己的产品。做出来的不是练习作业，是可以直接发的素材。</p>
                            </div>
                        </div>
                        <div className="course-works">
                            {WORKS.map((work) => (
                                <figure key={work.title} className="course-work">
                                    <div className="course-work-media">
                                        <LandingMedia src={cover(work)} label={work.title} />
                                    </div>
                                    <figcaption>
                                        <strong>{work.title}</strong>
                                        <span>{work.text}</span>
                                    </figcaption>
                                </figure>
                            ))}
                        </div>
                    </div>
                </section>

                <section className="landing-section">
                    <div className="landing-wrap course-lessons-wrap">
                        <div className="course-lessons-head">
                            <h2>十堂课，堂堂有成品</h2>
                            <p>每堂课先看成品，再跟着动手做出来。8 成时间在做，不是在听。</p>
                            {buyButton}
                        </div>
                        <ol className="course-lessons">
                            {LESSONS.map((lesson, index) => (
                                <li key={lesson.title}>
                                    <span className="course-lesson-no">{two(index + 1)}</span>
                                    <strong>{lesson.title}</strong>
                                    <p className="course-lesson-take">
                                        <span>带走</span>
                                        {lesson.take}
                                    </p>
                                </li>
                            ))}
                        </ol>
                    </div>
                </section>

                <section className="landing-section">
                    <div className="landing-wrap">
                        <div className="landing-head">
                            <div>
                                <h2>学员作品</h2>
                                <p>都是学员自己发出去的帖子，点开可以看原帖。</p>
                            </div>
                        </div>
                        {showcase(USER_WORKS)}
                    </div>
                </section>

                <section id="buy" className="landing-section">
                    <div className="landing-wrap course-buy">
                        <div>
                            <h2>一次报名，你拿到这些</h2>
                            <ul className="course-included">
                                <li>
                                    <Check aria-hidden />
                                    <div>
                                        <strong>10 堂实战课</strong>
                                        <span>约 5 小时，8 成时间在动手做</span>
                                    </div>
                                </li>
                                <li>
                                    <Check aria-hidden />
                                    <div>
                                        <strong>6 种作品 Formula</strong>
                                        <span>我们已经做成 Formula 了，你跟着就能出到视频</span>
                                    </div>
                                </li>
                                <li className="is-bonus">
                                    <span className="course-bonus">加送</span>
                                    <div>
                                        <strong>{credits} Credit（价值 RM299）</strong>
                                        <span>付款后直接进账户。课堂练习就用它，用剩的照常使用</span>
                                    </div>
                                </li>
                                <li className="is-bonus">
                                    <span className="course-bonus">加送</span>
                                    <div>
                                        <strong>4 份随课资料</strong>
                                        <span>需求清单、模型对照表、应用指令清单、常见问题，照着用</span>
                                    </div>
                                </li>
                                <li className="is-bonus">
                                    <span className="course-bonus">加送</span>
                                    <div>
                                        <strong>Member Community</strong>
                                        <span>在 Telegram 里面和其他学员互相交流，一起学习，一起成长</span>
                                    </div>
                                </li>
                            </ul>
                        </div>
                        <div className="course-price">
                            <span className="course-price-label">{brandName} 实战课</span>
                            <del className="course-price-was">RM{ORIGINAL_PRICE}</del>
                            <div className="course-price-figure">
                                <span>RM</span>
                                {price}
                            </div>
                            <p className="course-price-gift">
                                送 {credits} Credit
                                <span>价值 RM299</span>
                            </p>
                            {buyButton}
                        </div>
                    </div>
                </section>

                <section className="landing-section">
                    <div className="landing-wrap course-faq">
                        <h2>报名前，你可能想问</h2>
                        <div className="course-faq-list">
                            {FAQS.map((item) => (
                                <details key={item.q}>
                                    <summary>
                                        {item.q}
                                        <ChevronDown aria-hidden />
                                    </summary>
                                    <p>{item.a}</p>
                                </details>
                            ))}
                        </div>
                    </div>
                </section>

                <section className="landing-final course-final">
                    <div className="landing-final-media" aria-hidden>
                        <LandingMedia src={covers["site-final"] || covers["quick-brand-film"]} label="" />
                    </div>
                    <div className="landing-wrap">
                        <h2>你的第一条广告，从这里开始</h2>
                        <p>5 小时之后，你不用再等别人帮你拍。</p>
                        {buyButton}
                        <p className="landing-final-note">送 {credits} Credit（价值 RM299）</p>
                    </div>
                </section>
            </main>

            <footer className="landing-footer">
                <div className="landing-wrap landing-footer-inner">
                    <span>
                        © {new Date().getFullYear()} {brandName}
                    </span>
                </div>
            </footer>

            {joined ? null : (
                <div className="course-sticky">
                    <div>
                        <strong>
                            RM{price}
                            <del>RM{ORIGINAL_PRICE}</del>
                        </strong>
                        <span>送 {credits} Credit（价值 RM299）</span>
                    </div>
                    <button type="button" className="landing-button is-primary" onClick={buy}>
                        {checkout.isPending ? "正在前往付款…" : "立即报名"}
                    </button>
                </div>
            )}
            <AuthDialog />
        </div>
    );
}
