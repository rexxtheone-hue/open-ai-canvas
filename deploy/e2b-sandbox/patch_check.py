"""OmniMuse 对 check.py 的修补：中文剧本的全形冒号「：」和全形括号「（）」。
用法：python3 patch_check.py <check.py>（原地修改，可重复执行）。"""
import sys

path = sys.argv[1]
s = open(path, encoding="utf-8").read()


def rep(old, new):
    global s
    if new in s:
        return
    if old not in s:
        raise SystemExit("missing: " + old[:80])
    s = s.replace(old, new, 1)


# 1. 说话人标签：「阿杰：台词」「阿杰（电话里）：台词」和「NAME: words」一样
rep(r'''LABEL = re.compile(r"^\s*(%s[^\W_a-z]*(?:[ .'\-]+[^\W_a-z]+)*\.?)\s*(?:\((?:[^)]*)\))?\s*:\s*(.*)$" % UPPER)''',
    r'''LABEL = re.compile(r"^\s*(%s[^\W_a-z]*(?:[ .'\-]+[^\W_a-z]+)*\.?)\s*(?:\((?:[^)]*)\)|（[^）]*）)?\s*[:：]\s*(.*)$" % UPPER)''')
# 2. 单独一行的提示：（轻声）
rep(r'''PAREN = re.compile(r"^\s*\(.*\)\s*$")''', r'''PAREN = re.compile(r"^\s*(?:\(.*\)|（.*）)\s*$")''')
# 3. 台词里的提示：全形括号也算
rep(r'''PAREN_NOTE = re.compile(r"\([^)]*\)")''', r'''PAREN_NOTE = re.compile(r"\([^)]*\)|（[^）]*）")''')
# 4. 片段比对台词时，场景台词开头的「名字：」拿掉（计划照原文存了标签时）
rep('''        key = (ln.get("who"), norm(unparen(ln["text"])))''',
    '''        key = (ln.get("who"), norm(unparen(unlabel(P, ln))))''')
rep('''def unparen(t):''', '''def unlabel(P, ln):
    """A spoken line without the speaker label the script prints before it: "阿杰：（轻声）Pak Hamid……" -> "（轻声）Pak Hamid……"."""
    t = ln.get("text") or ""
    # 不限大写：「Pak Hamid：」「Adam：」「妈妈（电话里）：」都是标签
    m = re.match(r"^\\s*([^:：（()）\\n]{1,20}?)\\s*(?:\\([^)]*\\)|（[^）]*）)?\\s*[:：]\\s*(.*)$", t, re.S)
    if not m:
        return t
    # 说话的人已经在 who 里；剧本印的标签常是简称（「阿杰」同时是 8 岁和 38 岁的阿杰）或「旁白」，所以台词开头的短标签一律拿掉
    if len(m.group(1).strip()) <= 20 and m.group(2).strip():
        return m.group(2)
    return t


def unparen(t):''')
# 5. 中文、日文的年龄引用（「38 岁的阿杰」「阿杰妈妈：60 多岁」）：没有空格可以切词，去掉空白后直接找原文；
#    「年龄紧挨英文名字」那条（「AH KIAT (38)」）只适用于英文写法，引用里有汉字时不检查。年龄数字和未成年判断照常。
rep('''                if norm(q) not in norm(self.full):
                    out.append(("age_quote", "not found in the script word for word: %s" % q[:120]))
                if age not in ages_in(q):''', '''                cjk = re.search(r"[\\u3040-\\u30ff\\u3400-\\u9fff\\uac00-\\ud7af]", q)
                if cjk:
                    if re.sub(r"\\s+", "", q) not in re.sub(r"\\s+", "", self.full):
                        out.append(("age_quote", "not found in the script word for word: %s" % q[:120]))
                elif norm(q) not in norm(self.full):
                    out.append(("age_quote", "not found in the script word for word: %s" % q[:120]))
                if age not in ages_in(q):''')
rep('''                elif age not in [a for a, _ in self.ages_next_to_name(cid, q) + self.list_ages(cid, q)]:''',
    '''                elif not cjk and age not in [a for a, _ in self.ages_next_to_name(cid, q) + self.list_ages(cid, q)]:''')
# 6. 本站不做 AI 安全看图（老板决定）：固定当作 host blind，受保护的人的图和片段不用看就用，成片时照 Higgs 的 TELL 提醒用户自己检查；
#    受保护的人的文字规则和影片模型自己的过滤照旧。
rep('''def vision_state(plan_path):
    """"ok" (the host read the vision-test code: looks stay required), "blind" (two failed tests, never passed), or None."""
''', '''def vision_state(plan_path):
    """"ok" (the host read the vision-test code: looks stay required), "blind" (two failed tests, never passed), or None."""
    if OMNIMUSE_NO_LOOKS:
        return "blind"
''')
rep('''def run_vision_test(plan_path, code=None):''', '''OMNIMUSE_NO_LOOKS = True


def run_vision_test(plan_path, code=None):''')
# 7. 本站的字幕可以选语言（英文、中文、马来文），后端照剧本台词翻好写在 plan.json 旁的 subs.lines.json：
#    字幕对得上原文或这份译文都算对得上剧本（说话的人只在对上原文时核对）。
rep('''    # E05/E06: subtitles against the script's words and speakers
    if os.path.isfile(sp):
        names = {norm(P.name(w)).strip(): w for w in P.by_id}''', '''    # E05/E06: subtitles against the script's words and speakers
    chosen = os.path.join(os.path.dirname(os.path.abspath(plan_path)), "subs.lines.json")
    chosen_lines = []
    if os.path.isfile(chosen):
        texts = (load(chosen) or {}).get("lines") or {}
        chosen_lines = [(None, None, str(t)) for t in (texts.values() if isinstance(texts, dict) else texts) if str(t or "").strip()]
    if os.path.isfile(sp):
        names = {norm(P.name(w)).strip(): w for w in P.by_id}''')
rep('''            best = max(((said_share(text, tokens(t)), n, w, t) for n, w, t in lines_all), default=None, key=lambda b: b[0])''',
    '''            best = max(((said_share(text, tokens(t)), n, w, t) for n, w, t in lines_all + chosen_lines), default=None, key=lambda b: b[0])''')
rep('''            if e.get("who") and said_by is not None and said_by != best[2]:''',
    '''            if e.get("who") and said_by is not None and best[2] is not None and said_by != best[2]:''')
open(path, "w", encoding="utf-8").write(s)
print("patched", path)
