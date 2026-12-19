import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, App, Button, Form, Input, InputNumber, Select } from "antd";
import type { ColumnsType } from "antd/es/table";
import { Plus, RefreshCw, Search } from "lucide-react";
import { useMemo, useState } from "react";
import { useNavigate } from "react-router";

import { ringgitText } from "@/lib/agency-money";
import { createAgencyClient, listAgencyClients, type AgencyClient } from "@/services/api/agency-clients";
import { AdminPageFrame } from "../components/admin-shell";
import { AdminDataTable, AdminStatusBadge, AdminTableEmpty } from "../components/admin-ui";
import { AdminModal } from "../ui/overlays";
import "../agencies/agencies.css";

export const agencyClientsQueryKey = ["admin", "agency-clients"] as const;

type CreateValues = { name: string; ownerAccount?: string; copyFrom?: string; note?: string; activeTaskLimit?: number };

function CreateModal({ open, clients, onClose, onCreated }: { open: boolean; clients: AgencyClient[]; onClose: () => void; onCreated: (id: string) => void }) {
    const { message } = App.useApp();
    const [form] = Form.useForm<CreateValues>();
    const [saving, setSaving] = useState(false);
    return (
        <AdminModal title="新增代理公司" open={open} width={520} okText="新增" cancelText="取消" confirmLoading={saving} onCancel={onClose} onOk={() => form.submit()}>
            <Form<CreateValues>
                form={form}
                layout="vertical"
                requiredMark={false}
                onFinish={async (values) => {
                    setSaving(true);
                    try {
                        const { client } = await createAgencyClient({ name: values.name.trim(), note: values.note?.trim() || "", activeTaskLimit: values.activeTaskLimit || 10, copyFrom: values.copyFrom || "", ownerAccount: values.ownerAccount?.trim() || "" });
                        message.success("代理公司已新增");
                        onCreated(client.id);
                    } catch (error) {
                        message.error(error instanceof Error ? error.message : "新增失败");
                    } finally {
                        setSaving(false);
                    }
                }}
            >
                <Form.Item name="name" label="公司名称" rules={[{ required: true, message: "请填写公司名称" }]}>
                    <Input autoComplete="off" maxLength={60} />
                </Form.Item>
                <Form.Item name="ownerAccount" label="负责人账号" extra="对方先在网站注册，再填注册的邮箱或用户名。也可以之后再加。加入后原本的积分会保留，但这个账号改用公司的马币付款。">
                    <Input autoComplete="off" />
                </Form.Item>
                {clients.length ? (
                    <Form.Item name="copyFrom" label="复制价目表" extra="把另一家的每秒售价和渠道开关复制过来，之后可以分开改。">
                        <Select allowClear placeholder="不复制，从空白开始" options={clients.map((client) => ({ value: client.id, label: client.name }))} />
                    </Form.Item>
                ) : null}
                <Form.Item name="activeTaskLimit" label="整家公司同时生成几个" initialValue={10} extra="全公司的人合计，10 个起，之后可以调高。">
                    <InputNumber min={10} max={100} precision={0} style={{ width: 130 }} />
                </Form.Item>
                <Form.Item name="note" label="备注（只有后台看到）">
                    <Input autoComplete="off" maxLength={200} />
                </Form.Item>
            </Form>
        </AdminModal>
    );
}

export default function AgencyClientsPage() {
    const navigate = useNavigate();
    const queryClient = useQueryClient();
    const [keyword, setKeyword] = useState("");
    const [createOpen, setCreateOpen] = useState(false);
    const query = useQuery({ queryKey: agencyClientsQueryKey, queryFn: async ({ signal }) => (await listAgencyClients(signal)).clients });
    const rows = useMemo(() => {
        const needle = keyword.trim().toLowerCase();
        return (query.data || []).filter((client) => !needle || [client.name, client.note, ...client.members.flatMap((member) => [member.username, member.displayName, member.email])].some((value) => value?.toLowerCase().includes(needle)));
    }, [keyword, query.data]);
    const openClient = (id: string) => navigate(`/admin/agency-clients/${encodeURIComponent(id)}`);

    const columns: ColumnsType<AgencyClient> = [
        {
            title: "公司",
            width: 260,
            fixed: "left",
            render: (_, client) => (
                <div className="min-w-0">
                    <button type="button" className="admin-agency-name-link truncate" onClick={() => openClient(client.id)}>
                        {client.name}
                    </button>
                    {client.note ? <div className="truncate text-xs text-foreground/50">{client.note}</div> : null}
                </div>
            ),
        },
        { title: "状态", width: 90, render: (_, client) => <AdminStatusBadge label={client.status === "active" ? "正常" : "已停用"} tone={client.status === "active" ? "success" : "error"} /> },
        { title: "余额", width: 140, align: "right", render: (_, client) => <span className="tabular-nums">{ringgitText(client.availableMicrocredits, 2)}</span> },
        { title: "这个月用了", width: 140, align: "right", render: (_, client) => <span className="tabular-nums">{ringgitText(client.monthSpentMicrocredits, 2)}</span> },
        { title: "等级", width: 150, render: (_, client) => (client.tier ? <span className="tabular-nums">{client.tier.name}{client.tier.bonusPercent ? ` · 充值送 ${client.tier.bonusPercent}%` : ""}</span> : "—") },
        { title: "已填价钱", width: 110, align: "right", render: (_, client) => (client.pricedSpecs ? `${client.pricedSpecs} 个规格` : <span className="admin-agency-negative">还没填</span>) },
        { title: "成员", width: 220, render: (_, client) => (client.members.length ? <span className="line-clamp-1">{client.members.map((member) => member.displayName || member.username).join("、")}</span> : <span className="text-foreground/40">还没有</span>) },
        { title: "", width: 90, render: (_, client) => <Button size="small" onClick={() => openClient(client.id)}>管理</Button> },
    ];

    return (
        <AdminPageFrame
            title="代理公司（马币）"
            description="用马币余额付款的公司客户：每家有自己的每秒售价和渠道"
            actions={
                <>
                    <Button icon={<RefreshCw className="size-4" />} loading={query.isFetching} onClick={() => void query.refetch()}>刷新</Button>
                    <Button type="primary" icon={<Plus className="size-4" />} onClick={() => setCreateOpen(true)}>新增公司</Button>
                </>
            }
        >
            {query.error ? <Alert type="error" showIcon title="代理公司读取失败" description={query.error instanceof Error ? query.error.message : String(query.error)} /> : null}
            <AdminDataTable<AgencyClient>
                toolbar={<Input allowClear className="app-list-search" prefix={<Search className="size-4 text-foreground/40" />} value={keyword} placeholder="搜索公司、成员或邮箱" aria-label="搜索代理公司" onChange={(event) => setKeyword(event.target.value)} />}
                empty={<AdminTableEmpty filtered={Boolean(keyword)} title={keyword ? "没有匹配的公司" : "还没有代理公司"} description={keyword ? undefined : "点右上角「新增公司」开第一家。"} />}
                table={{ rowKey: "id", dataSource: rows, columns, loading: query.isLoading, pagination: false, size: "small", scroll: { x: 1050 } }}
            />
            <CreateModal
                open={createOpen}
                clients={query.data || []}
                onClose={() => setCreateOpen(false)}
                onCreated={(id) => {
                    setCreateOpen(false);
                    void queryClient.invalidateQueries({ queryKey: agencyClientsQueryKey });
                    openClient(id);
                }}
            />
        </AdminPageFrame>
    );
}
