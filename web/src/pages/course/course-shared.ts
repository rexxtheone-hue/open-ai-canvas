import { createPaymentOrder, getTopupProduct, listPaymentProviders } from "@/services/api/payments";

export const COURSE_PRODUCT_ID = "course-599";
export const COURSE_ORIGINAL_PRICE = 1599;

/** 课程表只放每堂课的名字和带走的成果，课堂内容不在页面上展开。报名页和 Studio 的「实战课」共用。这是中文课，课名和带走的成果在英文界面也显示中文。 */
export const COURSE_LESSONS = [
    { title: /* i18n-ignore */ "一句话，AI 就开工", take: /* i18n-ignore */ "你的第一张 AI 图" },
    { title: /* i18n-ignore */ "不用拍、不用剪，口播自己出来", take: /* i18n-ignore */ "一条 30 秒的口播成片" },
    { title: /* i18n-ignore */ "像交代员工一样交代 AI", take: /* i18n-ignore */ "一份照着填就能用的需求清单" },
    { title: /* i18n-ignore */ "不花冤枉钱：贵的和便宜的怎么选", take: /* i18n-ignore */ "知道什么时候用贵的，什么时候用便宜的" },
    { title: /* i18n-ignore */ "不露脸，也能一直有内容发", take: /* i18n-ignore */ "一条不用真人出镜的短片" },
    { title: /* i18n-ignore */ "不用找人拍，也有真人感的分享式广告", take: /* i18n-ignore */ "一条分享式的产品视频" },
    { title: /* i18n-ignore */ "一个点子，变成一集短剧", take: /* i18n-ignore */ "一集你自己的短剧" },
    { title: /* i18n-ignore */ "把产品放进故事里：剧情广告", take: /* i18n-ignore */ "一条你自己产品的剧情广告" },
    { title: /* i18n-ignore */ "看到爆款，照着做成你自己的", take: /* i18n-ignore */ "一条照爆款拍法做的广告" },
    { title: /* i18n-ignore */ "学会之后，怎么接单帮别人做", take: /* i18n-ignore */ "知道怎么开始接第一张单" },
];

/** 已登录的账号买课：建好订单，返回付款页地址。 */
export async function courseCheckoutUrl() {
    const { product } = await getTopupProduct(COURSE_PRODUCT_ID);
    const { providers } = await listPaymentProviders();
    const currency = (product.currency || "CNY").toUpperCase();
    const provider = providers.find((item) => item.enabled && item.pluginEnabled && item.configured && item.checkoutMode === "redirect" && (item.currency || "CNY").toUpperCase() === currency);
    if (!provider) throw new Error("暂时无法付款，请联系我们");
    const { order } = await createPaymentOrder({ productId: product.id, providerId: provider.id, idempotencyKey: crypto.randomUUID() });
    if (order.checkout.mode !== "redirect" || !order.checkout.url) throw new Error("暂时无法付款，请联系我们");
    return order.checkout.url;
}
