import "@fontsource-variable/space-grotesk/index.css";
import { useMutation, useQuery } from "@tanstack/react-query";
import { App } from "antd";
import { ArrowRight, Check, ChevronDown, Clapperboard, Eye, Heart, Megaphone, Send, User, X } from "lucide-react";
import { type CSSProperties, useEffect, useRef, useState } from "react";

import { AuthDialog } from "@/components/auth/auth-dialog";
import { BrandLogo } from "@/components/brand/brand-logo";
import { LandingMedia } from "@/pages/landing";
import { readReferralCode } from "@/lib/referral";
import { claimGuestPaymentOrder, createGuestPaymentOrder, getTopupProduct, setGuestPaymentPassword } from "@/services/api/payments";
import { currentLocale } from "@/lib/i18n/runtime";
import { COURSE_LESSONS as LESSONS, COURSE_ORIGINAL_PRICE as ORIGINAL_PRICE, COURSE_PRODUCT_ID, courseCheckoutUrl } from "./course-shared";
import { listStudioToolCovers } from "@/services/api/studio";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { useAuthGateStore } from "@/stores/use-auth-gate-store";
import { useUserStore } from "@/stores/use-user-store";
import "../landing/landing.css";
import "./course.css";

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
    { before: "看到别人接 AI 视频的单，自己不知道从哪里开始", after: "六种作品都亲手做过，可以帮别的老板做，收服务费" },
];

/** 学会了还能接单：每一种服务对应课上亲手做过的作品。只讲能做什么，不写收入数字。 */
const SERVICES = [
    { icon: Megaphone, title: "帮商家做产品广告", works: "UGC Video · Drama Ads · Viral Remake" },
    { icon: User, title: "帮老板做个人 IP 口播", works: "Personal IP" },
    { icon: Clapperboard, title: "帮品牌做故事内容", works: "Short Drama · Story Animation" },
];

const FAQS = [
    { q: "完全没做过 AI 视频，跟得上吗？", a: "可以。这门课就是给没做过的人上的，每一步都带着做。还没有 Claude 账户的话，第一堂课带你开。" },
    { q: "要自己写提示词吗？", a: "不用。给 AI 看的指令由 AI 自己写，你只需要会讲需求。课上会教你怎么讲。" },
    { q: "上课要准备什么？", a: "一台电脑、一个 Claude 账户、一张产品照片，还有一张出镜人物的正面照片（可以是你自己，也可以是你的代言人）。" },
    { q: "学会了可以帮别人做、收服务费吗？", a: "可以。课上做的六种作品，正是商家花钱请人做的内容。第十堂课会讲怎么开始接单。" },
    { q: "送的 Credit 怎么用？", a: "付款后直接加进你的 OmniMuse 账户，课堂上的练习就用它。用剩的留在账户里，照常使用。" },
];

/** 市场价：马来西亚请人做一支同类视频的公开报价里最低的一档（2026 年资料）；Story Animation 和 Drama Ads 的价是 Rexx 定的。用来算接单一个月能收多少。 */
const MARKET = [
    { name: "Personal IP", what: "老板口播短视频", unit: "支", price: 500 },
    { name: "Story Animation", what: "动画短片", unit: "支", price: 300 },
    { name: "UGC Video", what: "产品实测短视频", unit: "支", price: 150 },
    { name: "Short Drama", what: "90 秒短剧", unit: "集", price: 750 },
    { name: "Drama Ads", what: "剧情广告", unit: "支", price: 500 },
    { name: "Viral Remake", what: "短视频广告", unit: "支", price: 300 },
];
const MAX_GIGS = 30;

const two = (value: number) => String(value).padStart(2, "0");

/** 访客不用注册就能付款：浏览器自己生成一个凭证存着，付款回来凭它查订单、进入新开的账号。 */
const GUEST_ORDER_KEY = "yc_course_guest_order";
const GUEST_WAIT_UNPAID_MS = 12_000;
const GUEST_WAIT_PAID_MS = 3 * 60_000;

function newGuestToken() {
    return Array.from(crypto.getRandomValues(new Uint8Array(32)), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

function readGuestOrder(): { orderId: string; token: string } | undefined {
    try {
        const value = JSON.parse(window.localStorage.getItem(GUEST_ORDER_KEY) || "null") as { orderId?: unknown; token?: unknown } | null;
        return value && typeof value.orderId === "string" && typeof value.token === "string" ? { orderId: value.orderId, token: value.token } : undefined;
    } catch {
        return undefined;
    }
}

type PaidNotice = { state: "processing" | "slow" } | { state: "done" | "password"; email: string };
const rm = (value: number) => `RM${value.toLocaleString("en-US")}`;

/** 课程报名页：整页只有一个动作，报名。访客点报名直接去付款，付款时填的邮箱自动成为账号。推广链接 ?ref= 在入口处已记录，随订单带走。 */
export default function CoursePage() {
    const brandName = useAppearanceStore((state) => state.appearance.brandName) || "OmniMuse";
    const user = useUserStore((state) => state.user);
    const openAuth = useAuthGateStore((state) => state.openAuth);
    const { message } = App.useApp();
    const rootRef = useRef<HTMLDivElement>(null);
    const wantsToBuy = useRef(false);
    const [scrolled, setScrolled] = useState(false);
    const [gigKind, setGigKind] = useState(0);
    const [gigCount, setGigCount] = useState(8);
    const [paidNotice, setPaidNotice] = useState<PaidNotice | null>(null);
    const [newPassword, setNewPassword] = useState("");
    // 只在进页面时读一次：地址里的订单号要和这台浏览器存的凭证是同一笔。
    const [returnedOrder] = useState(() => {
        const saved = readGuestOrder();
        return saved && saved.orderId === new URLSearchParams(window.location.search).get("paidOrder") ? saved : undefined;
    });
    const gig = MARKET[gigKind];
    const coversQuery = useQuery({ queryKey: ["studio", "tool-covers"], queryFn: async () => (await listStudioToolCovers()).covers, staleTime: 10 * 60_000 });
    const productQuery = useQuery({ queryKey: ["course", "product", user?.id || ""], queryFn: async () => (await getTopupProduct(COURSE_PRODUCT_ID)).product, retry: false, staleTime: 60_000 });
    const covers = coversQuery.data || {};
    const product = productQuery.data;
    const price = product ? product.amountFen / 100 : 599;
    const credits = (product ? Math.floor(product.creditsMicrocredits / 1_000_000) : 29_900).toLocaleString("en-US");
    const joined = Boolean(user && product && !product.canPurchase && product.saleStatus === "purchase_limit");

    const checkout = useMutation({
        mutationFn: courseCheckoutUrl,
        onSuccess: (url) => window.location.assign(url),
        onError: (error) => message.error(error instanceof Error ? error.message : "创建支付订单失败"),
    });
    const startCheckout = checkout.mutate;

    const guestCheckout = useMutation({
        mutationFn: async () => {
            const token = newGuestToken();
            const { order } = await createGuestPaymentOrder({ productId: COURSE_PRODUCT_ID, idempotencyKey: crypto.randomUUID(), guestToken: token, referralCode: readReferralCode() });
            if (!order.checkoutUrl) throw new Error("暂时无法付款，请联系我们");
            window.localStorage.setItem(GUEST_ORDER_KEY, JSON.stringify({ orderId: order.id, token }));
            return order.checkoutUrl;
        },
        onSuccess: (url) => window.location.assign(url),
        // 游客付款走不通（比如浏览器不让存凭证）时，退回原来的路：先注册，再付款。
        onError: () => {
            wantsToBuy.current = true;
            openAuth({ mode: "register" });
        },
    });
    const startGuestCheckout = guestCheckout.mutate;
    const paying = checkout.isPending || guestCheckout.isPending;

    const buy = () => {
        if (joined || paying) return;
        if (user) return startCheckout();
        startGuestCheckout();
    };

    // 访客付款后回到这里：等订单入账。账号是这笔订单新开的就已经登录，直接进 Studio；
    // 邮箱原本就有账号的，告诉对方用这个邮箱登录。没付款就回来的，什么都不显示。
    useEffect(() => {
        if (!returnedOrder) return;
        const { orderId, token } = returnedOrder;
        // 这一步走完才把订单从地址和浏览器里清掉；中途刷新页面可以接着走。
        const finish = () => {
            window.localStorage.removeItem(GUEST_ORDER_KEY);
            window.history.replaceState(null, "", window.location.pathname);
        };
        const startedAt = Date.now();
        let stopped = false;
        let paid = false;
        let timer = 0;
        const check = async () => {
            try {
                const { claim } = await claimGuestPaymentOrder(orderId, token);
                if (stopped) return;
                if (claim.status === "credited") {
                    // 新开的账号没有密码：先让对方设一个，再进 Studio。
                    if (claim.needsPassword) return setPaidNotice({ state: "password", email: claim.email || "" });
                    finish();
                    if (claim.signedIn) return window.location.assign("/studio/course");
                    return setPaidNotice({ state: "done", email: claim.email || "" });
                }
                if (claim.status === "closed" || claim.status === "create_failed") {
                    finish();
                    return setPaidNotice(null);
                }
                if (claim.processing && !paid) {
                    paid = true;
                    setPaidNotice({ state: "processing" });
                }
            } catch {
                if (stopped) return;
            }
            const waited = Date.now() - startedAt;
            if (!paid && waited > GUEST_WAIT_UNPAID_MS) return window.history.replaceState(null, "", window.location.pathname);
            if (paid && waited > GUEST_WAIT_PAID_MS) return setPaidNotice({ state: "slow" });
            timer = window.setTimeout(check, 2500);
        };
        void check();
        return () => {
            stopped = true;
            window.clearTimeout(timer);
        };
    }, [returnedOrder]);

    // 访客点了报名再注册：注册完成后接着去付款，不用再点一次。
    useEffect(() => {
        if (!user || !wantsToBuy.current) return;
        wantsToBuy.current = false;
        startCheckout();
    }, [user, startCheckout]);

    const savePassword = useMutation({
        mutationFn: async () => {
            if (!returnedOrder) throw new Error("请重新登录");
            await setGuestPaymentPassword(returnedOrder.orderId, returnedOrder.token, newPassword);
        },
        onSuccess: () => {
            window.localStorage.removeItem(GUEST_ORDER_KEY);
            window.location.assign("/studio/course");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "密码没有设成功，请再试一次"),
    });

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
    const buyLabel = joined ? "你已经报名" : paying ? "正在前往付款…" : `RM${price} 报名，送 ${credits} Credit`;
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
                            <p className="course-hero-lead">
                                5 小时跟着做，带 6 种作品回家。自己的广告自己做，学会了
                                <span className="course-circled">
                                    还能接单帮别人做
                                    <svg viewBox="0 0 200 60" preserveAspectRatio="none" aria-hidden>
                                        <path pathLength={1} d="M22 12C70 2 150 3 184 16C204 26 196 48 150 54C100 60 36 58 12 44C-4 32 8 12 60 7C90 4 130 6 160 10" />
                                    </svg>
                                </span>
                            </p>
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
                    <div className="landing-wrap">
                        <div className="course-earn">
                            <div>
                                <h2>
                                    学会了，不只自己用，
                                    <br />
                                    <em>还能接单帮别人做</em>
                                </h2>
                                <p className="course-earn-lead">课上做的六种作品，正是商家花钱请人做的东西。自己会做，就能帮别人做，收服务费。</p>
                            </div>
                            <div>
                                <ul className="course-earn-list">
                                    {SERVICES.map((service) => (
                                        <li key={service.title}>
                                            <span className="course-earn-icon">
                                                <service.icon aria-hidden />
                                            </span>
                                            <div>
                                                <strong>{service.title}</strong>
                                                <span>{service.works}</span>
                                            </div>
                                        </li>
                                    ))}
                                </ul>
                                <p className="course-earn-note">第十堂课带你走第一步：怎么开始接单。</p>
                            </div>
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

                <section className="landing-section">
                    <div className="landing-wrap">
                        <div className="landing-head">
                            <div>
                                <h2>一支视频，市场收多少</h2>
                                <p>这是马来西亚请人做一支同类视频的市场价。选一种，拉一下数量，看一个月能收多少。</p>
                            </div>
                        </div>
                        <div className="course-gig">
                            <div className="course-gig-kinds" role="radiogroup" aria-label="作品种类">
                                {MARKET.map((item, index) => (
                                    <button key={item.name} type="button" role="radio" aria-checked={index === gigKind} className={index === gigKind ? "course-gig-kind is-active" : "course-gig-kind"} onClick={() => setGigKind(index)}>
                                        <span className="course-gig-name">
                                            <strong>{item.name}</strong>
                                            <small>{item.what}</small>
                                        </span>
                                        <span className="course-gig-rate">
                                            {rm(item.price)}
                                            <small> / {item.unit}</small>
                                        </span>
                                    </button>
                                ))}
                            </div>
                            <div className="course-gig-calc">
                                <label className="course-gig-count" htmlFor="course-gig-count">
                                    一个月接
                                    <strong>{gigCount}</strong>
                                    {currentLocale === "en" && gigCount !== 1 ? `${gig.unit}s` : gig.unit}
                                </label>
                                <input
                                    id="course-gig-count"
                                    type="range"
                                    min={1}
                                    max={MAX_GIGS}
                                    step={1}
                                    value={gigCount}
                                    onChange={(event) => setGigCount(Number(event.target.value))}
                                    style={{ "--fill": `${((gigCount - 1) / (MAX_GIGS - 1)) * 100}%` } as CSSProperties}
                                />
                                <p className="course-gig-label">按市场价，一个月可以收</p>
                                <p className="course-gig-total">{rm(gig.price * gigCount)}</p>
                                <p className="course-gig-base">
                                    {gig.name} 市场价 {rm(gig.price)} 一{gig.unit}
                                </p>
                            </div>
                        </div>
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
            {paidNotice ? (
                <div className="course-paid" role="status" aria-live="polite">
                    <div className="course-paid-card">
                        {paidNotice.state === "password" ? (
                            <form
                                className="course-paid-form"
                                onSubmit={(event) => {
                                    event.preventDefault();
                                    if (newPassword.length >= 8 && !savePassword.isPending) savePassword.mutate();
                                }}
                            >
                                <span className="course-paid-mark">
                                    <Check aria-hidden />
                                </span>
                                <h2>付款成功</h2>
                                <p>
                                    {credits} Credit 已经存入 <strong>{paidNotice.email}</strong> 的账户。设一个密码，下次用这个邮箱登录。
                                </p>
                                <input type="email" name="username" autoComplete="username" value={paidNotice.email} readOnly hidden />
                                <input
                                    type="password"
                                    name="new-password"
                                    className="course-paid-input"
                                    autoComplete="new-password"
                                    aria-label="密码"
                                    placeholder="密码，至少 8 位"
                                    minLength={8}
                                    value={newPassword}
                                    onChange={(event) => setNewPassword(event.target.value)}
                                    autoFocus
                                    required
                                />
                                <button type="submit" className="landing-button is-primary is-large" disabled={newPassword.length < 8 || savePassword.isPending}>
                                    {savePassword.isPending ? "正在进入…" : `进入 ${brandName}`}
                                    <ArrowRight aria-hidden />
                                </button>
                            </form>
                        ) : paidNotice.state === "done" ? (
                            <>
                                <span className="course-paid-mark">
                                    <Check aria-hidden />
                                </span>
                                <h2>付款成功</h2>
                                <p>
                                    {credits} Credit 已经存入 <strong>{paidNotice.email}</strong> 的账户，用这个邮箱登录就能开始。
                                </p>
                                <button type="button" className="landing-button is-primary is-large" onClick={() => openAuth({ mode: "login", next: "/studio/course" })}>
                                    登录
                                    <ArrowRight aria-hidden />
                                </button>
                            </>
                        ) : paidNotice.state === "slow" ? (
                            <>
                                <span className="course-paid-mark">
                                    <Check aria-hidden />
                                </span>
                                <h2>付款已收到</h2>
                                <p>账户还在开通。过几分钟，用付款时填的邮箱登录就能开始。</p>
                                <button type="button" className="landing-button is-primary is-large" onClick={() => openAuth({ mode: "login", next: "/studio/course" })}>
                                    登录
                                    <ArrowRight aria-hidden />
                                </button>
                            </>
                        ) : (
                            <>
                                <span className="course-paid-mark is-waiting" aria-hidden />
                                <h2>付款成功，正在开通你的账户</h2>
                                <p>请留在这一页，开通后会直接带你进去。</p>
                            </>
                        )}
                    </div>
                </div>
            ) : null}
            <AuthDialog />
        </div>
    );
}
