import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button, Input, Popconfirm, Skeleton } from "antd";
import { Building2, ChevronLeft, ChevronRight, FileText, History, UsersRound } from "lucide-react";
import { useState } from "react";

import { AppModal } from "@/components/ui/product/app-modal";
import { ringgitText } from "@/lib/agency-money";
import { cn } from "@/lib/utils";
import { cancelAgencyInvite, getMyAgencyTeam, inviteAgencyStaff, removeMyAgencyStaff, setMyAgencyMemberLimit, type AgencyTeam } from "@/services/api/agency-clients";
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
                        {mine ? <small>公司正在生成 {mine.activeTasks} / {mine.activeTaskLimit} 个</small> : null}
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
    const [email, setEmail] = useState("");
    const [inviting, setInviting] = useState(false);
    const query = useQuery({ queryKey: key, queryFn: ({ signal }) => getMyAgencyTeam(signal) });
    if (query.error) return <p className="agency-empty" role="alert">成员读取失败：{query.error instanceof Error ? query.error.message : String(query.error)}</p>;
    if (!query.data) return <Skeleton active paragraph={{ rows: 4 }} />;
    const save = async (work: Promise<AgencyTeam>, done: string, failed: string) => {
        try {
            queryClient.setQueryData(key, await work);
            message.success(done);
        } catch (error) {
            message.error(error instanceof Error ? error.message : failed);
            throw error;
        }
    };
    const invite = async () => {
        if (!email.trim() || inviting) return;
        setInviting(true);
        try {
            await save(inviteAgencyStaff(email.trim()), "已邀请，请通知对方登录网站点「加入公司」", "没有邀请成功");
            setEmail("");
        } catch {
            // 失败原因已经提示，保留填好的邮箱。
        } finally {
            setInviting(false);
        }
    };
    return (
        <div className="agency-statement">
            <form className="agency-invite" onSubmit={(event) => { event.preventDefault(); void invite(); }}>
                <Input type="email" aria-label="员工邮箱" placeholder="员工的邮箱" autoComplete="off" value={email} onChange={(event) => setEmail(event.target.value)} />
                <Button type="primary" htmlType="submit" loading={inviting} disabled={!email.trim()}>邀请员工</Button>
            </form>
            <p className="agency-hint">我们不会发邮件，请自己通知对方：用这个邮箱在网站注册或登录，再点「加入公司」。员工花的钱从公司余额扣。上限留空就是不限，到了上限这个月不能再生成，下个月 1 号重新算。</p>
            <div className="agency-table-scroll thin-scrollbar">
                <table className="agency-table">
                    <thead>
                        <tr>
                            <th>成员</th>
                            <th>身份</th>
                            <th className="is-number">这个月用了</th>
                            <th>每月上限</th>
                            <th aria-label="操作" />
                        </tr>
                    </thead>
                    <tbody>
                        {query.data.members.map((member) => (
                            <tr key={member.userId}>
                                <td><span className="agency-member">{member.displayName || member.username}<small>{member.email}</small></span></td>
                                <td>{member.role === "owner" ? "负责人" : "员工"}</td>
                                <td className="is-number"><AgencyMemberUsage member={member} /></td>
                                <td><AgencyLimitInput member={member} onSave={(limit) => save(setMyAgencyMemberLimit(member.userId, limit), "上限已保存", "上限没有保存到")} /></td>
                                <td className="is-action">
                                    {member.role === "staff" ? (
                                        <Popconfirm title={`移除 ${member.displayName || member.username}？`} description="对方马上不能再用公司余额，已经生成的作品还在他自己的账号里。" okText="移除" cancelText="取消" okButtonProps={{ danger: true }} onConfirm={() => save(removeMyAgencyStaff(member.userId), "已移除", "没有移除成功").catch(() => undefined)}>
                                            <Button size="small">移除</Button>
                                        </Popconfirm>
                                    ) : null}
                                </td>
                            </tr>
                        ))}
                        {query.data.invites.map((item) => (
                            <tr key={item.id}>
                                <td>{item.email}</td>
                                <td colSpan={3} className="agency-pending">等对方加入</td>
                                <td className="is-action"><Button size="small" onClick={() => void save(cancelAgencyInvite(item.id), "邀请已撤回", "没有撤回成功").catch(() => undefined)}>撤回</Button></td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
        </div>
    );
}
