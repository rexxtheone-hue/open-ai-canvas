import type { AgencyMembership } from "@/stores/use-user-store";
import { apiBaseURL, http } from "./request";
import type { PaymentOrder } from "./payments";
import type { AgencyTier, CreditLedgerEntry } from "./wallet";

/** 代理公司（马币钱包）：1 RM = 1 亿微积分。 */
export type AgencyRole = "owner" | "staff";

export type AgencyMember = {
    userId: string;
    username: string;
    displayName: string;
    email: string;
    role: AgencyRole;
    monthlyLimitMicrocredits: number;
    monthMicrocredits: number;
};

export type AgencyClient = {
    id: string;
    name: string;
    note: string;
    status: "active" | "disabled";
    activeTaskLimit: number;
    createdAt: string;
    availableMicrocredits: number;
    reservedMicrocredits: number;
    monthSpentMicrocredits: number;
    pricedSpecs: number;
    tier: AgencyTier | null;
    members: AgencyMember[];
};

export type AgencyClientInput = { name: string; note: string; status?: AgencyClient["status"]; activeTaskLimit: number; copyFrom?: string; ownerAccount?: string };

export type AgencyPriceOption = {
    channelModelId: string;
    supplier: string;
    minSeconds: number;
    maxSeconds: number;
    /** 没有单独设置时就会走这条线路。 */
    default: boolean;
    costMicrocredits: number | null;
};

export type AgencyPriceRow = {
    channelModelId: string;
    selectorKey: string;
    selector: Record<string, string>;
    billingMode: "per_second" | "fixed_request";
    capability: "video" | "image" | "audio";
    /** 不填公司价也能用，按积分面值收；生成视频的规格必须填。 */
    optional: boolean;
    retailMicrocredits: number;
    officialMicrocredits: number | null;
    /** 每秒参考视频价 ÷ 每秒输出价；0 = 参考视频不另收费。 */
    referenceRatio: number;
    options: AgencyPriceOption[];
    unitPriceMicrocredits: number | null;
    referenceSecondMicrocredits: number | null;
    /** null = 跟随默认线路；空数组 = 全部关掉。 */
    channels: string[] | null;
};

export type AgencyPriceModel = { channelModelId: string; name: string; rows: AgencyPriceRow[] };

export type AgencyPriceItem = Pick<AgencyPriceRow, "channelModelId" | "selectorKey" | "unitPriceMicrocredits" | "referenceSecondMicrocredits" | "channels">;

export type AgencyStatement = {
    clientName: string;
    month: string;
    totalMicrocredits: number;
    topupMicrocredits: number;
    lines: Array<{
        userId: string;
        username: string;
        displayName: string;
        model: string;
        modelName: string;
        capability: string;
        selectorKey: string;
        selector: Record<string, string> | null;
        billingMode: string;
        jobs: number;
        quantity: number;
        amountMicrocredits: number;
    }>;
};

const admin = (id: string, rest = "") => `/admin/agency-clients/${encodeURIComponent(id)}${rest}`;

export const listAgencyClients = (signal?: AbortSignal) => http.get<{ clients: AgencyClient[] }>("/admin/agency-clients", { signal });
export const createAgencyClient = (input: AgencyClientInput) => http.post<{ client: AgencyClient }>("/admin/agency-clients", input);
export const updateAgencyClient = (id: string, input: AgencyClientInput) => http.put<{ client: AgencyClient }>(admin(id), input);
export const topupAgencyClient = (id: string, input: { amountSen: number; note: string; idempotencyKey: string }) => http.post<{ client: AgencyClient }>(admin(id, "/topups"), input);
export const getAgencyClientLedger = (id: string, page: number, pageSize: number, signal?: AbortSignal) => http.get<{ entries: CreditLedgerEntry[]; total: number }>(admin(id, `/ledger?page=${page}&pageSize=${pageSize}`), { signal });
export const getAgencyClientPrices = (id: string, signal?: AbortSignal) => http.get<{ models: AgencyPriceModel[] }>(admin(id, "/prices"), { signal });
export const saveAgencyClientPrices = (id: string, items: AgencyPriceItem[]) => http.put<{ ok: boolean }>(admin(id, "/prices"), { items });
export const saveAgencyPriceReference = (input: { channelModelId: string; selectorKey: string; officialMicrocredits: number | null; costMicrocredits: number | null }) => http.put<{ channelModelIds: string[] }>("/admin/agency-price-references", input);
export const addAgencyClientMember = (id: string, input: { account: string; role: AgencyRole; monthlyLimitMicrocredits: number }) => http.post<{ members: AgencyMember[] }>(admin(id, "/members"), input);
export const updateAgencyClientMember = (id: string, userId: string, input: { role: AgencyRole; monthlyLimitMicrocredits: number }) => http.put<{ members: AgencyMember[] }>(admin(id, `/members/${encodeURIComponent(userId)}`), input);
export const removeAgencyClientMember = (id: string, userId: string) => http.delete<{ members: AgencyMember[] }>(admin(id, `/members/${encodeURIComponent(userId)}`));

/** clientId 为空时读自己公司的：负责人看全公司，员工只看自己。 */
const statementPath = (clientId: string | undefined, suffix = "") => `${clientId ? admin(clientId, "/statement") : "/agency-client/statement"}${suffix}`;
export const getAgencyStatement = (clientId: string | undefined, month: string, signal?: AbortSignal) => http.get<AgencyStatement>(`${statementPath(clientId)}?month=${month}`, { signal });
export const agencyStatementCsvUrl = (clientId: string | undefined, month: string) => `${String(apiBaseURL).replace(/\/+$/, "")}${statementPath(clientId, ".csv")}?month=${month}`;

/** 负责人管理员工：invites 是已发出、对方还没答应的邀请。 */
export type AgencyTeam = { members: AgencyMember[]; invites: Array<{ id: string; email: string; createdAt: string }> };

export const getMyAgencyTeam = (signal?: AbortSignal) => http.get<AgencyTeam>("/agency-client/members", { signal });
export const inviteAgencyStaff = (email: string) => http.post<AgencyTeam>("/agency-client/invites", { email });
export const cancelAgencyInvite = (id: string) => http.delete<AgencyTeam>(`/agency-client/invites/${encodeURIComponent(id)}`);
export const removeMyAgencyStaff = (userId: string) => http.delete<AgencyTeam>(`/agency-client/members/${encodeURIComponent(userId)}`);

/** 自己收到的公司邀请。 */
export type AgencyInvite = { id: string; clientName: string };

export const listMyAgencyInvites = (signal?: AbortSignal) => http.get<{ invites: AgencyInvite[] }>("/agency-invites", { signal });
export const answerAgencyInvite = (id: string, accept: boolean) => http.post<{ ok: boolean }>(`/agency-invites/${encodeURIComponent(id)}/${accept ? "accept" : "decline"}`, {});
export const setMyAgencyMemberLimit = (userId: string, monthlyLimitMicrocredits: number) => http.put<AgencyTeam>(`/agency-client/members/${encodeURIComponent(userId)}/limit`, { monthlyLimitMicrocredits });

/** 负责人给公司账户充值：付多少马币，余额加多少。 */
export function createAgencyTopupOrder(input: { amountSen: number; providerId: string; idempotencyKey: string }) {
    return http.post<{ order: PaymentOrder }>("/agency-client/topup-orders", input);
}
