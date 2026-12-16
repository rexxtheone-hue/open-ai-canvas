import { useUserStore } from "@/stores/use-user-store";

/** 代理公司成员用公司的马币钱包付款：1 积分 = RM0.01，页面上只显示 RM。 */
export function paysRinggit() {
    return Boolean(useUserStore.getState().agency);
}

function ringgitNumber(credits: number, maximumFractionDigits = 4) {
    return (credits / 100).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: Math.max(2, maximumFractionDigits) });
}

/** 配合 CreditSymbol 使用的纯数字：积分数，或换算好的马币。 */
export function creditNumber(credits: number, maximumFractionDigits = 2) {
    return paysRinggit() ? ringgitNumber(credits) : credits.toLocaleString("zh-CN", { maximumFractionDigits });
}

/** 带单位的金额：「12 积分」或「RM0.12」。 */
export function creditText(credits: number, maximumFractionDigits = 2) {
    return paysRinggit() ? `RM${ringgitNumber(credits)}` : `${credits.toLocaleString("zh-CN", { maximumFractionDigits })} 积分`;
}

/** 价格区间，suffix 以「积分」开头，例如「积分/秒」。 */
export function creditRangeText(values: number[], suffix: string) {
    const unique = Array.from(new Set(values)).sort((left, right) => left - right);
    const ends = unique.length === 1 ? unique : [unique[0], unique[unique.length - 1]];
    if (paysRinggit()) return `RM${ends.map((value) => ringgitNumber(value)).join("-")}${suffix.replace(/^积分/, "")}`;
    return `${ends.map((value) => value.toLocaleString("zh-CN", { maximumFractionDigits: 6 })).join("-")} ${suffix}`;
}

/** 余额：代理公司只显示到仙。 */
export function balanceNumber(microcredits: number | null, empty = "--", maximumFractionDigits = 2) {
    if (microcredits === null) return empty;
    return paysRinggit() ? `RM${ringgitNumber(microcredits / 1_000_000, 2)}` : (microcredits / 1_000_000).toLocaleString("zh-CN", { maximumFractionDigits });
}
