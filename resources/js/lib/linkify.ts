export type TextPart = { text: string; href?: string };

// Stops at whitespace and at CJK punctuation, which often follows a link with no space between.
const link = /\b(?:https?:\/\/|www\.)[^\s<>"'，。！？、；：（）【】「」《》]+/gi;
// Sentence punctuation right after a link belongs to the sentence, not the link.
const trailing = /[.,;:!?)\]}'"]+$/;

/** Splits text into plain runs and web links (http, https or www.), never any other scheme. */
export function linkParts(text: string): TextPart[] {
    const parts: TextPart[] = [];
    let at = 0;
    for (const match of text.matchAll(link)) {
        const url = match[0].replace(trailing, '');
        const start = match.index;
        if (start > at) parts.push({ text: text.slice(at, start) });
        parts.push({ text: url, href: url.toLowerCase().startsWith('www.') ? `https://${url}` : url });
        at = start + url.length;
    }
    if (at < text.length) parts.push({ text: text.slice(at) });
    return parts;
}
