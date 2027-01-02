import { useMutation, useQuery } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { Navigate } from "react-router";
import { App } from "antd";

import { formatDuration } from "@/lib/image-utils";
import { COURSE_LESSONS, COURSE_ORIGINAL_PRICE, COURSE_PRODUCT_ID, courseCheckoutUrl } from "@/pages/course/course-shared";
import { getStudioCourse } from "@/services/api/course";
import { getTopupProduct } from "@/services/api/payments";
import { useAppearanceStore } from "@/stores/use-appearance-store";
import { useUserStore } from "@/stores/use-user-store";
import { Lock, Play } from "./studio-icons";
import { StudioShell } from "./studio-shell";
import "./studio-course.css";

/** 封面是放在 web/public/course-covers 里的图：大图给播放器，-s 小图给课程表。 */
const coverUrl = (slot: number | "intro", small = false) => `/course-covers/${slot}${small ? "-s" : ""}.jpg`;

const WORKS = ["Personal IP", "Story Animation", "UGC Video", "Short Drama", "Drama Ads", "Viral Remake"];

// i18n-ignore-file：这是中文课，这一页在英文界面也全部显示中文。
/** 实战课：没报名的看介绍视频和报名入口，报名了的在这里上 10 堂课。公司（Agency）账户没有这一页。 */
export default function StudioCoursePage() {
    const { message } = App.useApp();
    const user = useUserStore((state) => state.user);
    const agency = useUserStore((state) => state.agency);
    const isPlatform = useAppearanceStore((state) => state.appearance.isPlatform !== false);
    const open = Boolean(user) && !agency && isPlatform;
    // 播放地址有时效，放久了再点会失效：这时重新取一次。每个地址只重取一次，免得真坏了的视频一直重试。
    const courseQuery = useQuery({ queryKey: ["studio", "course", user?.id || ""], queryFn: async () => (await getStudioCourse()).course, enabled: open, staleTime: 30 * 60_000, refetchOnWindowFocus: false });
    const productQuery = useQuery({ queryKey: ["course", "product", user?.id || ""], queryFn: async () => (await getTopupProduct(COURSE_PRODUCT_ID)).product, enabled: open, retry: false, staleTime: 60_000 });
    const [picked, setPicked] = useState<number | null>(null);
    const retried = useRef("");
    const checkout = useMutation({
        mutationFn: courseCheckoutUrl,
        onSuccess: (url) => window.location.assign(url),
        onError: (error) => message.error(error instanceof Error ? error.message : "创建支付订单失败"),
    });

    if (agency || !isPlatform) return <Navigate to="/studio" replace />;

    const course = courseQuery.data;
    const product = productQuery.data;
    const price = product ? product.amountFen / 100 : 599;
    const credits = (product ? Math.floor(product.creditsMicrocredits / 1_000_000) : 29_900).toLocaleString("en-US");
    const lessons = COURSE_LESSONS.map((lesson, index) => ({ ...lesson, number: index + 1, url: course?.lessons[index]?.url, durationMs: course?.lessons[index]?.durationMs }));
    const current = lessons.find((lesson) => lesson.number === picked) ?? lessons.find((lesson) => lesson.url) ?? lessons[0];
    const refreshOnce = (url?: string) => {
        if (!url || retried.current === url) return;
        retried.current = url;
        void courseQuery.refetch();
    };
    const player = (url: string | undefined, waiting: string, poster: string) =>
        url ? (
            <video key={url} className="studio-course-video" src={url} poster={poster} controls playsInline preload="metadata" controlsList="nodownload" disablePictureInPicture onContextMenu={(event) => event.preventDefault()} onError={() => refreshOnce(url)} />
        ) : (
            <div className="studio-course-video is-empty">
                <Play aria-hidden />
                <span>{waiting}</span>
            </div>
        );

    return (
        <StudioShell title="实战课">
            <div className="studio-home studio-page studio-course">
                <div className="studio-section-head">
                    <div>
                        <h2>实战课</h2>
                        <p>10 堂课，跟着做出 6 种作品</p>
                    </div>
                </div>
                {courseQuery.isLoading ? <p className="studio-hint">正在读取…</p> : null}
                {courseQuery.isError ? (
                    <div className="studio-empty" role="alert">
                        <strong>读取失败</strong>
                        <button type="button" className="studio-course-retry" onClick={() => void courseQuery.refetch()}>
                            重试
                        </button>
                    </div>
                ) : null}
                {course?.owned ? (
                    <div className="studio-course-watch">
                        <div className="studio-course-stage">
                            {player(current.url, "这堂课的视频上线后在这里观看", coverUrl(current.number))}
                            <div className="studio-course-now">
                                <small>第 {current.number} 堂</small>
                                <h3>{current.title}</h3>
                                <p>这堂课带走：{current.take}</p>
                            </div>
                        </div>
                        <ol className="studio-course-list" aria-label="课程表">
                            {lessons.map((lesson) => (
                                <li key={lesson.number}>
                                    <button type="button" className="studio-course-item" aria-current={lesson.number === current.number ? "true" : undefined} onClick={() => setPicked(lesson.number)}>
                                        <img className="studio-course-thumb" src={coverUrl(lesson.number, true)} alt="" width={480} height={270} loading="lazy" />
                                        <span className="studio-course-item-text">
                                            <strong>{lesson.title}</strong>
                                            <small>{lesson.url ? (lesson.durationMs ? formatDuration(lesson.durationMs) : "可以观看") : "即将上线"}</small>
                                        </span>
                                        {lesson.url ? <Play aria-hidden /> : null}
                                    </button>
                                </li>
                            ))}
                        </ol>
                    </div>
                ) : null}
                {course && !course.owned ? (
                    <>
                        <div className="studio-course-pitch">
                            <div className="studio-course-stage">{player(course.introUrl, "课程介绍", coverUrl("intro"))}</div>
                            <aside className="studio-course-offer">
                                <h3>
                                    一台手机，
                                    <br />
                                    就能做出广告
                                </h3>
                                <ul className="studio-course-works">
                                    {WORKS.map((work) => (
                                        <li key={work}>{work}</li>
                                    ))}
                                </ul>
                                <div className="studio-course-price">
                                    <s>RM{COURSE_ORIGINAL_PRICE}</s>
                                    <strong>RM{price}</strong>
                                </div>
                                <p className="studio-course-bonus">送 {credits} Credit（价值 RM299）</p>
                                <button type="button" className="studio-course-buy" disabled={checkout.isPending} onClick={() => checkout.mutate()}>
                                    {checkout.isPending ? "正在前往付款…" : `RM${price} 报名，送 ${credits} Credit`}
                                </button>
                            </aside>
                        </div>
                        <ol className="studio-course-grid" aria-label="课程表">
                            {lessons.map((lesson) => (
                                <li key={lesson.number} className="studio-course-card">
                                    <div className="studio-course-card-cover">
                                        <img src={coverUrl(lesson.number, true)} alt="" width={480} height={270} loading="lazy" />
                                        <Lock aria-hidden />
                                    </div>
                                    <strong>{lesson.title}</strong>
                                    <small>带走：{lesson.take}</small>
                                </li>
                            ))}
                        </ol>
                    </>
                ) : null}
            </div>
        </StudioShell>
    );
}
