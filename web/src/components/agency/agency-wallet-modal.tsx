import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Skeleton } from "antd";
import { Building2, ChevronLeft, ChevronRight, FileText, History, UsersRound } from "lucide-react";
import { useState } from "react";

import { AppModal } from "@/components/ui/product/app-modal";
import { ringgitText } from "@/lib/agency-money";
import { cn } from "@/lib/utils";
import { listMyAgencyMembers, setMyAgencyMemberLimit } from "@/services/api/agency-clients";
import { getWallet, type CreditLedgerEntry } from "@/services/api/wallet";
import type { AgencyMembership } from "@/stores/use-user-store";
import { AgencyLimitInput, AgencyMemberUsage } from "./agency-members";
import { AgencyStatementPanel } from "./agency-statement";
import "./agency.css";

const PAGE_SIZE = 20;
type Tab = "statement" | "history" | "members";

/** 代理公司成员的钱包：负责人看余额、账单和成员上限，员工只看自己的用量。 */
export function AgencyWalletModal({ agency, open, onClose }: { agency: AgencyMembership; open: boolean; onClose: () => void }) {
    const owner = agency.role === "owner";
    const [tab, setTab] = useState<Tab>("statement");
    const [page, setPage] = useState(1);
    const wallet = useQuery({ queryKey: ["agency-wallet", agency.clientId, page], queryFn: () => getWallet(page, PAGE_SIZE), enabled: open, staleTime: 0, placeholderData: keepPreviousData });
    const account = wallet.data?.account;
    const mine = wallet.data?.agency;
    const tabs: Array<{ id: Tab; label: string; icon: typeof History }> = [
        { id: "statement", label: "月结单", icon: FileText },
        { id: "history", label: owner ? "收支记录" : "我的记录", icon: History },
        ...(owner ? [{ id: "members" as const, label: "成员与上限", icon: UsersRound }] : []),
    ];
    return (
        <AppModal flush open={open} title={null} footer={null} centered width="min(880px, calc(100vw - 28px))" onCancel={onClose} rootClassName="workspace-wallet-modal">
            <div className="workspace-wallet-shell">
                <header className="workspace-wallet-header">
                    <div>
                        <span className="workspace-wallet-kicker">
                            <Building2 />
                            公司账户
                        </span>
                        <h2>{agency.name}</h2>
                        <p>{owner ? "加余额请转账后联系我们入账。生成失败会自动退回。" : "费用从公司余额扣，生成失败会自动退回。"}</p>
                    </div>
                    <div className="workspace-wallet-balance">
                        <span>{owner ? "可用余额" : "我这个月用了"}</span>
                        <strong>{owner ? (account ? ringgitText(account.availableMicrocredits, 2) : "--") : mine ? ringgitText(mine.monthSpentMicrocredits, 2) : "--"}</strong>
                        <small>{owner ? `生成中 ${account ? ringgitText(account.reservedMicrocredits, 2) : "--"}` : mine?.monthlyLimitMicrocredits ? `每月上限 ${ringgitText(mine.monthlyLimitMicrocredits, 2)}` : "没有上限"}</small>
                    </div>
                </header>
                <div className="workspace-wallet-tabs" role="tablist" aria-label="公司账户">
                    {tabs.map((item) => (
                        <button key={item.id} type="button" role="tab" aria-selected={tab === item.id} onClick={() => setTab(item.id)}>
                            <item.icon />
                            {item.label}
                        </button>
                    ))}
                </div>
                <div className="workspace-wallet-content thin-scrollbar is-agency">
                    {tab === "statement" ? (
                        <AgencyStatementPanel personal={!owner} />
                    ) : tab === "members" ? (
                        <MembersTab clientId={agency.clientId} />
                    ) : wallet.error ? (
                        <p className="agency-empty" role="alert">记录读取失败：{wallet.error instanceof Error ? wallet.error.message : String(wallet.error)}</p>
                    ) : !wallet.data ? (
                        <Skeleton active paragraph={{ rows: 5 }} />
                    ) : (
                        <LedgerTab entries={wallet.data.entries} total={wallet.data.total} page={page} showBalance={owner} onPage={setPage} />
                    )}
                </div>
            </div>
        </AppModal>
    );
}

export function agencyLedgerTitle(entry: CreditLedgerEntry) {
    if (entry.type === "consume") return "生成";
    if (entry.type === "refund") return "退回预扣款";
    if (entry.type === "admin_grant" || entry.type === "payment_topup") return "加余额";
    return "余额调整";
}

function LedgerTab({ entries, total, page, showBalance, onPage }: { entries: CreditLedgerEntry[]; total: number; page: number; showBalance: boolean; onPage: (page: number) => void }) {
    const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
    if (!entries.length) return <p className="agency-empty">还没有记录。</p>;
    return (
        <div className="agency-statement">
            <div className="agency-table-scroll thin-scrollbar">
                <table className="agency-table">
                    <thead>
                        <tr>
                            <th>时间</th>
                            <th>类型</th>
                            <th>模型 / 备注</th>
                            <th className="is-number">金额</th>
                            {showBalance ? <th className="is-number">余额</th> : null}
                        </tr>
                    </thead>
                    <tbody>
                        {entries.map((entry) => (
                            <tr key={entry.id}>
                                <td className="whitespace-nowrap">{new Date(entry.createdAt).toLocaleString("zh-CN", { hour12: false })}</td>
                                <td>{agencyLedgerTitle(entry)}</td>
                                <td>{entry.model || entry.note || "—"}</td>
                                <td className={cn("is-number", entry.amountMicrocredits > 0 && "agency-income")}>{entry.amountMicrocredits > 0 ? "+" : ""}{ringgitText(entry.amountMicrocredits)}</td>
                                {showBalance ? <td className="is-number">{ringgitText(entry.availableAfterMicrocredits, 2)}</td> : null}
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
            <div className="workspace-wallet-pagination">
                <span>第 {page} / {pages} 页</span>
                <button type="button" disabled={page <= 1} aria-label="上一页" onClick={() => onPage(page - 1)}><ChevronLeft /></button>
                <button type="button" disabled={page >= pages} aria-label="下一页" onClick={() => onPage(page + 1)}><ChevronRight /></button>
            </div>
        </div>
    );
}

function MembersTab({ clientId }: { clientId: string }) {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const key = ["agency-members", clientId];
    const query = useQuery({ queryKey: key, queryFn: async ({ signal }) => (await listMyAgencyMembers(signal)).members });
    if (query.error) return <p className="agency-empty" role="alert">成员读取失败：{query.error instanceof Error ? query.error.message : String(query.error)}</p>;
    if (!query.data) return <Skeleton active paragraph={{ rows: 4 }} />;
    return (
        <div className="agency-statement">
            <p className="agency-hint">上限留空就是不限。到了上限，这位成员这个月不能再生成，下个月 1 号重新算。要加人或移除成员，请联系我们。</p>
            <div className="agency-table-scroll thin-scrollbar">
                <table className="agency-table">
                    <thead>
                        <tr>
                            <th>成员</th>
                            <th>身份</th>
                            <th className="is-number">这个月用了</th>
                            <th>每月上限</th>
                        </tr>
                    </thead>
                    <tbody>
                        {query.data.map((member) => (
                            <tr key={member.userId}>
                                <td>{member.displayName || member.username}</td>
                                <td>{member.role === "owner" ? "负责人" : "员工"}</td>
                                <td className="is-number"><AgencyMemberUsage member={member} /></td>
                                <td>
                                    <AgencyLimitInput
                                        member={member}
                                        onSave={async (limit) => {
                                            try {
                                                const result = await setMyAgencyMemberLimit(member.userId, limit);
                                                queryClient.setQueryData(key, result.members);
                                                message.success("上限已保存");
                                            } catch (error) {
                                                message.error(error instanceof Error ? error.message : "上限没有保存到");
                                                throw error;
                                            }
                                        }}
                                    />
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
        </div>
    );
}
