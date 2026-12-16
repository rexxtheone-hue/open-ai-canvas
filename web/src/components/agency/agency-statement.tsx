import { useQuery } from "@tanstack/react-query";
import { Button, Select, Skeleton } from "antd";
import { Download } from "lucide-react";
import { useState } from "react";

import { agencySpecLabel, recentMonths, ringgitText } from "@/lib/agency-money";
import { agencyStatementCsvUrl, getAgencyStatement } from "@/services/api/agency-clients";
import "./agency.css";

/** 月结单：按成员、模型、规格合计。后台传 clientId；公司成员自己看时不传。 */
export function AgencyStatementPanel({ clientId, personal = false }: { clientId?: string; personal?: boolean }) {
    const months = recentMonths();
    const [month, setMonth] = useState(months[0]);
    const query = useQuery({ queryKey: ["agency-statement", clientId || "mine", month], queryFn: ({ signal }) => getAgencyStatement(clientId, month, signal) });
    const statement = query.data;
    return (
        <section className="agency-statement">
            <div className="agency-statement-bar">
                <Select aria-label="月份" value={month} onChange={setMonth} options={months.map((value) => ({ value, label: value }))} style={{ width: 120 }} />
                {statement ? (
                    <p>
                        {personal ? "我用了" : "合计"} <b>{ringgitText(statement.totalMicrocredits)}</b>
                        {!personal && statement.topupMicrocredits ? <span>，这个月加余额 {ringgitText(statement.topupMicrocredits)}</span> : null}
                    </p>
                ) : null}
                <Button icon={<Download className="size-4" />} href={agencyStatementCsvUrl(clientId, month)} disabled={!statement?.lines.length}>
                    下载 CSV
                </Button>
            </div>
            {query.error ? (
                <p className="agency-empty" role="alert">月结单读取失败：{query.error instanceof Error ? query.error.message : String(query.error)}</p>
            ) : !statement ? (
                <Skeleton active paragraph={{ rows: 4 }} />
            ) : statement.lines.length ? (
                <div className="agency-table-scroll thin-scrollbar">
                    <table className="agency-table">
                        <thead>
                            <tr>
                                {personal ? null : <th>成员</th>}
                                <th>模型</th>
                                <th>规格</th>
                                <th className="is-number">次数</th>
                                <th className="is-number">计费秒数</th>
                                <th className="is-number">金额</th>
                            </tr>
                        </thead>
                        <tbody>
                            {statement.lines.map((line) => (
                                <tr key={`${line.userId}|${line.model}|${line.selectorKey}|${line.billingMode}`}>
                                    {personal ? null : <td>{line.displayName || line.username || "已删除的账号"}</td>}
                                    <td>{line.modelName}</td>
                                    <td>{line.selector && Object.keys(line.selector).length ? agencySpecLabel(line.selector) : "—"}</td>
                                    <td className="is-number">{line.jobs}</td>
                                    <td className="is-number">{line.billingMode === "per_second" ? line.quantity : "—"}</td>
                                    <td className="is-number">{ringgitText(line.amountMicrocredits)}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            ) : (
                <p className="agency-empty">{month} 没有收费记录。</p>
            )}
        </section>
    );
}
