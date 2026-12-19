import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, App, Button, Form, Input, InputNumber, Popconfirm, Select, Skeleton, Tabs } from "antd";
import type { ColumnsType } from "antd/es/table";
import { Ban, Plus, RotateCcw, Trash2, Wallet } from "lucide-react";
import { useRef, useState } from "react";
import { useNavigate, useParams } from "react-router";

import { AgencyLimitInput, AgencyMemberUsage } from "@/components/agency/agency-members";
import { AgencyStatementPanel } from "@/components/agency/agency-statement";
import { agencyLedgerTitle } from "@/components/agency/agency-wallet-modal";
import { fromRinggit, ringgitText } from "@/lib/agency-money";
import { addAgencyClientMember, getAgencyClientLedger, listAgencyClients, removeAgencyClientMember, topupAgencyClient, updateAgencyClient, updateAgencyClientMember, type AgencyClient, type AgencyMember, type AgencyRole } from "@/services/api/agency-clients";
import type { CreditLedgerEntry } from "@/services/api/wallet";
import { AgencyStatGrid, formatTime } from "../agencies/agency-components";
import { AdminPageFrame } from "../components/admin-shell";
import { AdminDataTable, AdminStatTile, AdminTableEmpty, PaginationBar, SettingsSectionCard } from "../components/admin-ui";
import { agencyClientsQueryKey } from "./agency-clients-page";
import { AgencyPriceSheet } from "./agency-price-sheet";

const ROLE_OPTIONS: Array<{ value: AgencyRole; label: string }> = [
    { value: "owner", label: "负责人" },
    { value: "staff", label: "员工" },
];
const errorText = (error: unknown, fallback: string) => (error instanceof Error ? error.message : fallback);

function BalanceTab({ client, onChanged }: { client: AgencyClient; onChanged: () => void }) {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const [form] = Form.useForm<{ amountRM: number; note?: string }>();
    const [saving, setSaving] = useState(false);
    const [page, setPage] = useState(1);
    const [pageSize, setPageSize] = useState(20);
    // 同一张表单重复提交只入账一次；成功后才换新的标识。
    const idempotencyKey = useRef(crypto.randomUUID());
    const ledger = useQuery({ queryKey: ["admin", "agency-client-ledger", client.id, page, pageSize], queryFn: ({ signal }) => getAgencyClientLedger(client.id, page, pageSize, signal), placeholderData: keepPreviousData });
    const amount = Form.useWatch("amountRM", form);
    const columns: ColumnsType<CreditLedgerEntry> = [
        { title: "时间", width: 150, render: (_, entry) => formatTime(entry.createdAt) },
        { title: "类型", width: 110, render: (_, entry) => agencyLedgerTitle(entry) },
        { title: "模型", width: 200, render: (_, entry) => <span className="break-all">{entry.model || "—"}</span> },
        { title: "备注", width: 240, render: (_, entry) => <span className="line-clamp-2">{entry.note || "—"}</span> },
        { title: "金额", width: 130, align: "right", render: (_, entry) => <span className={entry.amountMicrocredits > 0 ? "admin-agency-positive tabular-nums" : "tabular-nums"}>{entry.amountMicrocredits > 0 ? "+" : ""}{ringgitText(entry.amountMicrocredits)}</span> },
        { title: "之后余额", width: 130, align: "right", render: (_, entry) => <span className="tabular-nums">{ringgitText(entry.availableAfterMicrocredits, 2)}</span> },
    ];
    return (
        <div className="admin-agency-stack">
            <SettingsSectionCard title="加余额" description="收到转账后在这里入账，RM 多少就加多少。填负数可以扣回来（要写原因）。" layout="stacked">
                <Form
                    form={form}
                    layout="vertical"
                    requiredMark={false}
                    className="admin-agency-inline-form"
                    onFinish={async (values) => {
                        setSaving(true);
                        try {
                            await topupAgencyClient(client.id, { amountSen: Math.round(values.amountRM * 100), note: values.note?.trim() || "", idempotencyKey: idempotencyKey.current });
                            idempotencyKey.current = crypto.randomUUID();
                            message.success(values.amountRM > 0 ? "余额已加上" : "余额已扣回");
                            form.resetFields();
                            setPage(1);
                            void queryClient.invalidateQueries({ queryKey: ["admin", "agency-client-ledger", client.id] });
                            onChanged();
                        } catch (error) {
                            message.error(errorText(error, "没有入账"));
                        } finally {
                            setSaving(false);
                        }
                    }}
                >
                    <Form.Item name="amountRM" label="金额（RM）" rules={[{ required: true, message: "请填写金额" }]}>
                        <InputNumber min={-1_000_000} max={1_000_000} step={100} precision={2} style={{ width: 180 }} placeholder="1000.00" />
                    </Form.Item>
                    <Form.Item name="note" label="备注（例如转账参考号，公司看得到）" rules={[{ required: typeof amount === "number" && amount < 0, message: "扣回余额要写原因" }]}>
                        <Input autoComplete="off" maxLength={200} style={{ width: 340 }} />
                    </Form.Item>
                    <Button type="primary" htmlType="submit" icon={<Wallet className="size-4" />} loading={saving}>
                        {typeof amount === "number" && amount < 0 ? "扣回" : "入账"}
                    </Button>
                </Form>
            </SettingsSectionCard>
            <AdminDataTable<CreditLedgerEntry>
                fitContent
                table={{ rowKey: "id", loading: ledger.isLoading, columns, dataSource: ledger.data?.entries || [], pagination: false, size: "small", scroll: { x: 960 } }}
                empty={<AdminTableEmpty title="还没有收支记录" />}
                footer={<PaginationBar alwaysShow current={page} pageSize={pageSize} total={ledger.data?.total || 0} onChange={(next, size) => { setPage(size !== pageSize ? 1 : next); setPageSize(size); }} />}
            />
        </div>
    );
}

function MembersTab({ client, onChanged }: { client: AgencyClient; onChanged: () => void }) {
    const { message } = App.useApp();
    const [form] = Form.useForm<{ account: string; role: AgencyRole; limitRM?: number | null }>();
    const [saving, setSaving] = useState(false);
    const run = async (action: () => Promise<unknown>, success: string) => {
        try {
            await action();
            message.success(success);
            onChanged();
        } catch (error) {
            message.error(errorText(error, "没有保存到"));
            throw error;
        }
    };
    const columns: ColumnsType<AgencyMember> = [
        { title: "成员", width: 240, render: (_, member) => <div className="min-w-0"><div className="truncate font-medium">{member.displayName || member.username}</div><div className="truncate text-xs text-foreground/50">{member.email || member.username}</div></div> },
        { title: "身份", width: 130, render: (_, member) => <Select<AgencyRole> size="small" aria-label={`${member.username} 的身份`} value={member.role} options={ROLE_OPTIONS} style={{ width: 96 }} onChange={(role) => void run(() => updateAgencyClientMember(client.id, member.userId, { role, monthlyLimitMicrocredits: member.monthlyLimitMicrocredits }), "身份已更改").catch(() => undefined)} /> },
        { title: "这个月用了", width: 150, align: "right", render: (_, member) => <span className="tabular-nums"><AgencyMemberUsage member={member} /></span> },
        { title: "每月上限", width: 180, render: (_, member) => <AgencyLimitInput key={`${member.userId}:${member.monthlyLimitMicrocredits}`} member={member} onSave={(limit) => run(() => updateAgencyClientMember(client.id, member.userId, { role: member.role, monthlyLimitMicrocredits: limit }), "上限已保存")} /> },
        {
            title: "",
            width: 90,
            render: (_, member) => (
                <Popconfirm title={`移除 ${member.displayName || member.username}？`} description="账号会变回普通用户，用自己的积分。以前的账单保留。" okText="移除" okButtonProps={{ danger: true }} cancelText="取消" onConfirm={() => run(() => removeAgencyClientMember(client.id, member.userId), "成员已移除").catch(() => undefined)}>
                    <Button size="small" danger icon={<Trash2 className="size-3.5" />}>移除</Button>
                </Popconfirm>
            ),
        },
    ];
    return (
        <div className="admin-agency-stack">
            <SettingsSectionCard title="加成员" description="对方先在网站注册，再填注册的邮箱或用户名。负责人看得到余额和全公司账单，员工只可以生成和看自己的用量。" layout="stacked">
                <Form
                    form={form}
                    layout="vertical"
                    requiredMark={false}
                    className="admin-agency-inline-form"
                    initialValues={{ role: client.members.some((member) => member.role === "owner") ? "staff" : "owner" }}
                    onFinish={async (values) => {
                        setSaving(true);
                        try {
                            await run(() => addAgencyClientMember(client.id, { account: values.account.trim(), role: values.role, monthlyLimitMicrocredits: values.limitRM ? fromRinggit(values.limitRM) : 0 }), "成员已加入");
                            form.resetFields(["account", "limitRM"]);
                            form.setFieldValue("role", "staff");
                        } catch {
                            // 已提示
                        } finally {
                            setSaving(false);
                        }
                    }}
                >
                    <Form.Item name="account" label="邮箱或用户名" rules={[{ required: true, message: "请填写账号" }]}>
                        <Input autoComplete="off" style={{ width: 280 }} />
                    </Form.Item>
                    <Form.Item name="role" label="身份">
                        <Select options={ROLE_OPTIONS} style={{ width: 110 }} />
                    </Form.Item>
                    <Form.Item name="limitRM" label="每月上限（RM，可留空）">
                        <InputNumber min={0} max={1_000_000} precision={2} placeholder="不限" style={{ width: 170 }} />
                    </Form.Item>
                    <Button type="primary" htmlType="submit" icon={<Plus className="size-4" />} loading={saving}>加入</Button>
                </Form>
            </SettingsSectionCard>
            <AdminDataTable<AgencyMember> fitContent table={{ rowKey: "userId", columns, dataSource: client.members, pagination: false, size: "small", scroll: { x: 790 } }} empty={<AdminTableEmpty title="还没有成员" />} />
        </div>
    );
}

function SettingsTab({ client, onChanged }: { client: AgencyClient; onChanged: () => void }) {
    const { message } = App.useApp();
    const [saving, setSaving] = useState(false);
    const base = { name: client.name, note: client.note, activeTaskLimit: client.activeTaskLimit, status: client.status };
    const save = async (input: Partial<typeof base>, success: string) => {
        setSaving(true);
        try {
            await updateAgencyClient(client.id, { ...base, ...input });
            message.success(success);
            onChanged();
        } catch (error) {
            message.error(errorText(error, "没有保存到"));
        } finally {
            setSaving(false);
        }
    };
    const disabled = client.status === "disabled";
    return (
        <div className="admin-agency-stack">
            <SettingsSectionCard title="基本资料" layout="stacked">
                <Form<{ name: string; note?: string; activeTaskLimit: number | null }> layout="vertical" requiredMark={false} className="admin-agency-inline-form" initialValues={base} onFinish={(values) => save({ name: values.name.trim(), note: values.note?.trim() || "", activeTaskLimit: values.activeTaskLimit || 10 }, "资料已保存")}>
                    <Form.Item name="name" label="公司名称" rules={[{ required: true, message: "请填写公司名称" }]}>
                        <Input maxLength={60} style={{ width: 260 }} />
                    </Form.Item>
                    <Form.Item name="note" label="备注（只有后台看到）">
                        <Input maxLength={200} style={{ width: 320 }} />
                    </Form.Item>
                    <Form.Item name="activeTaskLimit" label="整家公司同时生成几个（10 起）">
                        <InputNumber min={10} max={100} precision={0} style={{ width: 130 }} />
                    </Form.Item>
                    <Button htmlType="submit" loading={saving}>保存</Button>
                </Form>
            </SettingsSectionCard>
            <SettingsSectionCard title={disabled ? "恢复这家公司" : "停用这家公司"} description={disabled ? "恢复后成员马上可以再生成。" : "停用后成员还能登录和看作品，但不能生成。余额和价钱都保留。"} layout="stacked">
                <div className="px-4 py-4">
                    {disabled ? (
                        <Button type="primary" icon={<RotateCcw className="size-4" />} loading={saving} onClick={() => void save({ status: "active" }, "公司已恢复")}>恢复</Button>
                    ) : (
                        <Popconfirm title={`停用 ${client.name}？`} description="成员会马上不能生成。" okText="停用" okButtonProps={{ danger: true }} cancelText="取消" onConfirm={() => save({ status: "disabled" }, "公司已停用")}>
                            <Button danger icon={<Ban className="size-4" />} loading={saving}>停用</Button>
                        </Popconfirm>
                    )}
                </div>
            </SettingsSectionCard>
        </div>
    );
}

export default function AgencyClientDetailPage() {
    const { id = "" } = useParams();
    const navigate = useNavigate();
    const query = useQuery({ queryKey: agencyClientsQueryKey, queryFn: async ({ signal }) => (await listAgencyClients(signal)).clients });
    const client = query.data?.find((item) => item.id === id);
    const back = { label: "返回代理公司", onClick: () => navigate("/admin/agency-clients") };
    if (!client) {
        return (
            <AdminPageFrame title="代理公司" back={back}>
                {query.error ? <Alert type="error" showIcon title="读取失败" description={errorText(query.error, "")} /> : query.isLoading ? <Skeleton active paragraph={{ rows: 8 }} /> : <AdminTableEmpty title="找不到这家公司" />}
            </AdminPageFrame>
        );
    }
    const changed = () => void query.refetch();
    return (
        <AdminPageFrame title={client.name} description={client.status === "disabled" ? "已停用，成员不能生成" : client.note || undefined} back={back} scroll>
            <div className="admin-agency-stack">
                <AgencyStatGrid>
                    <AdminStatTile label="可用余额" value={ringgitText(client.availableMicrocredits, 2)} detail={client.availableMicrocredits > 0 ? "全公司共用" : "没有余额，不能生成"} />
                    <AdminStatTile label="生成中" value={ringgitText(client.reservedMicrocredits, 2)} detail="失败会自动退回" />
                    <AdminStatTile label="这个月用了" value={ringgitText(client.monthSpentMicrocredits, 2)} detail={`${client.members.length} 个成员`} />
                    <AdminStatTile label="等级" value={client.tier?.name || "—"} detail={client.tier ? `近 90 天用了 ${ringgitText(client.tier.spentMicrocredits, 2)}，充值送 ${client.tier.bonusPercent}%` : ""} />
                    <AdminStatTile label="已填价钱" value={`${client.pricedSpecs} 个规格`} detail="没填的规格顾客看不到" />
                </AgencyStatGrid>
                <Tabs
                    destroyOnHidden
                    items={[
                        { key: "prices", label: "每秒售价与渠道", children: <AgencyPriceSheet clientId={client.id} /> },
                        { key: "balance", label: "余额与收支", children: <BalanceTab client={client} onChanged={changed} /> },
                        { key: "members", label: `成员 ${client.members.length}`, children: <MembersTab client={client} onChanged={changed} /> },
                        { key: "statement", label: "月结单", children: <AgencyStatementPanel clientId={client.id} /> },
                        { key: "settings", label: "设置", children: <SettingsTab client={client} onChanged={changed} /> },
                    ]}
                />
            </div>
        </AdminPageFrame>
    );
}
