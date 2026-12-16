import { useQuery } from "@tanstack/react-query";
import { App, Button } from "antd";
import { useState } from "react";

import { AppModal } from "@/components/ui/product/app-modal";
import { answerAgencyInvite, listMyAgencyInvites } from "@/services/api/agency-clients";
import { useUserStore } from "@/stores/use-user-store";
import "./agency.css";

// 换页面时组件会重建，这一次打开网站里只问一遍。
let askedLater = false;

/** 收到公司邀请时弹出：答应后账号改从公司余额付款。关掉窗口等于以后再说，下次打开网站还会问。 */
export function AgencyInvitePrompt() {
    const { message } = App.useApp();
    const user = useUserStore((state) => state.user);
    const agency = useUserStore((state) => state.agency);
    const [later, setLater] = useState(askedLater);
    const [saving, setSaving] = useState<"accept" | "decline" | null>(null);
    const query = useQuery({ queryKey: ["agency-invites", user?.id], queryFn: ({ signal }) => listMyAgencyInvites(signal), enabled: user?.role === "user" && Boolean(user.email) && !agency, staleTime: 5 * 60_000, retry: false });
    const invite = query.data?.invites[0];
    const answer = async (accept: boolean) => {
        if (!invite || saving) return;
        setSaving(accept ? "accept" : "decline");
        try {
            await answerAgencyInvite(invite.id, accept);
            if (accept) {
                // 价钱、模型和余额都换成公司的，整页重新载入最稳妥。
                window.location.reload();
                return;
            }
            await query.refetch();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "没有保存成功，请再试一次");
        }
        setSaving(null);
    };
    if (!invite) return null;
    return (
        <AppModal
            open={!later}
            centered
            width={460}
            title={`「${invite.clientName}」邀请你加入公司账户`}
            onCancel={() => { askedLater = true; setLater(true); }}
            footer={
                <div className="agency-invite-actions">
                    <Button disabled={saving === "accept"} loading={saving === "decline"} onClick={() => void answer(false)}>不加入</Button>
                    <Button type="primary" disabled={saving === "decline"} loading={saving === "accept"} onClick={() => void answer(true)}>加入公司</Button>
                </div>
            }
        >
            <ul className="agency-invite-points">
                <li>以后生成的费用从公司余额扣，价钱显示马币（RM）。</li>
                <li>公司负责人看得到你用了多少，也可以给你设每月上限。</li>
                <li>你自己的积分会保留，但在公司里不能用；离开公司后可以继续用。</li>
            </ul>
        </AppModal>
    );
}
