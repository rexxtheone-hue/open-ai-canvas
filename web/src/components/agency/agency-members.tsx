import { InputNumber } from "antd";
import { useState } from "react";

import { fromRinggit, ringgitText, toRinggit } from "@/lib/agency-money";
import type { AgencyMember } from "@/services/api/agency-clients";
import "./agency.css";

/** 每月上限输入：留空 = 不限，离开输入框才保存。 */
export function AgencyLimitInput({ member, onSave }: { member: AgencyMember; onSave: (limitMicrocredits: number) => Promise<unknown> }) {
    const saved = member.monthlyLimitMicrocredits ? toRinggit(member.monthlyLimitMicrocredits) : null;
    const [value, setValue] = useState<number | null>(saved);
    const [saving, setSaving] = useState(false);
    const commit = async () => {
        if (value === saved || saving) return;
        setSaving(true);
        try {
            await onSave(value ? fromRinggit(value) : 0);
        } catch {
            setValue(saved);
        } finally {
            setSaving(false);
        }
    };
    return <InputNumber aria-label={`${member.displayName || member.username} 每月上限`} prefix="RM" min={0} max={1_000_000} precision={2} placeholder="不限" value={value} disabled={saving} onChange={setValue} onBlur={() => void commit()} onPressEnter={(event) => event.currentTarget.blur()} style={{ width: 150 }} />;
}

export function AgencyMemberUsage({ member }: { member: AgencyMember }) {
    const limit = member.monthlyLimitMicrocredits;
    const over = limit > 0 && member.monthMicrocredits >= limit;
    return <span className={over ? "agency-over" : undefined}>{ringgitText(member.monthMicrocredits)}{over ? "（到上限）" : ""}</span>;
}
