// 读剧本文件成纯文字：PDF、DOCX、FDX（Final Draft）、TXT、MD，最大 10 MB，与 Higgs 上传规则一致。

export const SCRIPT_ACCEPT = ".pdf,.docx,.fdx,.txt,.md";
export const SCRIPT_MAX_BYTES = 10 * 1024 * 1024;

function extension(name: string) {
    const dot = name.lastIndexOf(".");
    return dot < 0 ? "" : name.slice(dot + 1).toLowerCase();
}

function tidy(text: string) {
    return text
        .replace(/\r\n?/g, "\n")
        .replace(/[ \t]+\n/g, "\n")
        .replace(/\n{3,}/g, "\n\n")
        .trim();
}

function readFdx(xml: string) {
    const doc = new DOMParser().parseFromString(xml, "application/xml");
    const paragraphs = Array.from(doc.querySelectorAll("Content > Paragraph"));
    const lines: string[] = [];
    for (const paragraph of paragraphs) {
        const type = paragraph.getAttribute("Type") || "";
        const text = Array.from(paragraph.querySelectorAll(":scope > Text")).map((node) => node.textContent || "").join("").trim();
        if (!text) continue;
        if (type === "Scene Heading") lines.push("", text.toUpperCase(), "");
        else if (type === "Character") lines.push("", text.toUpperCase());
        else if (type === "Parenthetical" || type === "Dialogue") lines.push(text);
        else lines.push("", text);
    }
    return lines.join("\n");
}

async function readPdf(buffer: ArrayBuffer) {
    const pdfjs = await import("pdfjs-dist");
    const worker = await import("pdfjs-dist/build/pdf.worker.min.mjs?url");
    // ?v=2：这个档曾以错误的类型（octet-stream）被浏览器快取一年，换个网址让浏览器重新抓。
    pdfjs.GlobalWorkerOptions.workerSrc = `${worker.default}?v=2`;
    const pdf = await pdfjs.getDocument({ data: new Uint8Array(buffer) }).promise;
    const pages: string[] = [];
    for (let index = 1; index <= pdf.numPages; index++) {
        const page = await pdf.getPage(index);
        const content = await page.getTextContent();
        let lastY: number | null = null;
        let line = "";
        const lines: string[] = [];
        for (const item of content.items) {
            if (!("str" in item)) continue;
            const y = Math.round(item.transform[5]);
            if (lastY !== null && Math.abs(y - lastY) > 2) {
                lines.push(line.trimEnd());
                if (Math.abs(y - lastY) > 18) lines.push("");
                line = "";
            }
            line += item.str;
            lastY = y;
        }
        if (line) lines.push(line.trimEnd());
        pages.push(lines.join("\n"));
    }
    return pages.join("\n\n");
}

export async function readScriptFile(file: File): Promise<string> {
    if (file.size > SCRIPT_MAX_BYTES) throw new Error("文件超过 10 MB");
    const ext = extension(file.name);
    let text = "";
    if (ext === "txt" || ext === "md") text = await file.text();
    else if (ext === "fdx") text = readFdx(await file.text());
    else if (ext === "docx") {
        const mammoth = await import("mammoth");
        text = (await mammoth.extractRawText({ arrayBuffer: await file.arrayBuffer() })).value;
    } else if (ext === "pdf") text = await readPdf(await file.arrayBuffer());
    else throw new Error("只支持 PDF、DOCX、FDX、TXT、MD 文件");
    text = tidy(text);
    if (!text) throw new Error("文件里没有读到文字");
    return text;
}
