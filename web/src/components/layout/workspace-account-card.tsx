import { Button } from "antd";
import { ArrowUpRight, Coins, Crown, History, LogOut, RefreshCw, Settings, ShieldCheck, UserRound, WalletCards } from "lucide-react";
import { Link } from "react-router";
import { balanceNumber } from "@/lib/credit-display";
import { useWalletBalance } from "@/hooks/use-wallet-balance";
import { useWorkspaceLogout } from "@/hooks/use-workspace-logout";
import { openWorkspaceWallet } from "@/lib/workspace-wallet";
import { useUserStore } from "@/stores/use-user-store";
import { UserAvatar } from "./user-avatar";
import "./workspace-account-card.css";

/** 同一账户卡片用于顶部和侧栏；余额与退出均复用真实服务。 */
export function WorkspaceAccountCard({ onWallet, onNavigate, studio = false }: { onWallet: () => void; onNavigate: () => void; studio?: boolean }) {
    const user = useUserStore((state) => state.user);
    const creditsEnabled = useUserStore((state) => state.features.creditsEnabled);
    const agency = useUserStore((state) => state.agency);
    const { availableMicrocredits, refreshing, refresh } = useWalletBalance(user?.id, creditsEnabled);
    const { handleLogout, loggingOut } = useWorkspaceLogout();
    if (!user) return null;
    return <section className="workspace-account-card" aria-label="我的账户">
        <header className="workspace-account-card-identity">
            <UserAvatar user={user} className="workspace-account-card-avatar" />
            <div><strong>{user.displayName || user.username}</strong><span>@{user.username}</span></div>
            <em>{agency ? agency.name : user.role === "admin" ? "管理员" : "创作者"}</em>
        </header>
        {creditsEnabled && agency ? <div className="workspace-account-card-wallet">
            <div className="workspace-account-card-balance"><span><WalletCards />{agency.role === "owner" ? "公司余额" : "公司账户"}</span>{agency.role === "owner" ? <strong>{balanceNumber(availableMicrocredits, "—")}</strong> : null}</div>
            <button type="button" onClick={onWallet}>{agency.role === "owner" ? "账单与成员" : "我的用量"}<ArrowUpRight /></button>
        </div> : null}
        {creditsEnabled && !agency ? <div className="workspace-account-card-wallet">
            <div className="workspace-account-card-balance"><span><Coins />可用积分</span><strong>{availableMicrocredits === null ? "—" : (availableMicrocredits / 1_000_000).toLocaleString("zh-CN", { maximumFractionDigits: 2 })}</strong></div>
            {availableMicrocredits === null ? <Button size="small" loading={refreshing} icon={<RefreshCw />} onClick={() => void refresh()}>刷新余额</Button> : <button type="button" onClick={onWallet}>充值 / 兑换<ArrowUpRight /></button>}
        </div> : null}
        <nav className="workspace-account-card-actions" aria-label="账户操作">
            <Link to={studio ? "/studio/settings?section=profile" : "/settings?section=profile"} onClick={onNavigate}><Settings /><span>账户与设置</span><ArrowUpRight /></Link>
            {studio ? <Link to="/studio/profile" onClick={onNavigate}><UserRound /><span>我的主页</span><ArrowUpRight /></Link> : null}
            {studio && creditsEnabled && !agency ? <Link to="/studio/pricing" onClick={onNavigate}><Crown /><span>充值积分</span><ArrowUpRight /></Link> : null}
            {studio && creditsEnabled && !agency ? <button type="button" onClick={() => { onNavigate(); openWorkspaceWallet({ tab: "history" }); }}><History /><span>积分记录</span><ArrowUpRight /></button> : null}
            {user.role === "admin" || user.role === "tenant_admin" ? <Link to="/admin" onClick={onNavigate}><ShieldCheck /><span>管理员后台</span><ArrowUpRight /></Link> : null}
            <Button danger type="text" icon={<LogOut />} loading={loggingOut} onClick={() => void handleLogout()}>退出登录</Button>
        </nav>
    </section>;
}
