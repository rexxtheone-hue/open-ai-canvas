import { useEffect } from "react";
import { App, Button } from "antd";

const CHECK_INTERVAL_MS = 5 * 60 * 1000;
const NOTICE_KEY = "canvas-new-release";

function entryPath(src: string) {
    return new URL(src, window.location.href).pathname;
}

function loadedEntry() {
    const script = document.querySelector<HTMLScriptElement>('script[type="module"][src*="/assets/"]');
    return script ? entryPath(script.src) : "";
}

async function publishedEntry(signal: AbortSignal) {
    const response = await fetch(`/index.html?release=${Date.now()}`, { cache: "no-store", signal });
    if (!response.ok) return "";
    const match = (await response.text()).match(/<script[^>]*type="module"[^>]*src="([^"]*\/assets\/[^"]+)"/);
    return match ? entryPath(match[1]) : "";
}

/** 部署后旧页面继续可用；发现入口文件换了就提示刷新，由用户决定什么时候换到新版。 */
export function ReleaseWatcher() {
    const { notification } = App.useApp();

    useEffect(() => {
        const current = loadedEntry();
        if (!current) return;
        let notified = false;
        let controller: AbortController | null = null;
        const check = async () => {
            if (notified || document.visibilityState !== "visible") return;
            controller?.abort();
            controller = new AbortController();
            try {
                const latest = await publishedEntry(controller.signal);
                if (!latest || latest === current || notified) return;
                notified = true;
                notification.info({
                    key: NOTICE_KEY,
                    title: "有新版本",
                    description: "刷新页面即可使用最新功能，正在生成的作品不受影响。",
                    duration: 0,
                    actions: (
                        <Button type="primary" size="small" onClick={() => window.location.reload()}>
                            刷新
                        </Button>
                    ),
                });
            } catch {
                // 网络波动时等下一次检查。
            }
        };
        const onVisible = () => {
            if (document.visibilityState === "visible") void check();
        };
        const timer = window.setInterval(() => void check(), CHECK_INTERVAL_MS);
        document.addEventListener("visibilitychange", onVisible);
        return () => {
            window.clearInterval(timer);
            document.removeEventListener("visibilitychange", onVisible);
            controller?.abort();
        };
    }, [notification]);

    return null;
}
