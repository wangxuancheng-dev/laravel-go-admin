/** The admin shell scrolls inside `<main>`, not the document. */

export function mainScroller(): HTMLElement | null {
    return document.querySelector('main');
}

export function scrollMainTo(top: number, behavior: ScrollBehavior = 'smooth') {
    mainScroller()?.scrollTo({ top: Math.max(0, top), behavior });
}

/** Align an element to the top of the main scroller (with a small gap). */
export function scrollMainToElement(el: HTMLElement, behavior: ScrollBehavior = 'smooth') {
    const main = mainScroller();
    if (!main) return;
    const gap = 12;
    const top = el.getBoundingClientRect().top - main.getBoundingClientRect().top + main.scrollTop - gap;
    scrollMainTo(top, behavior);
}

export function scrollMainToId(id: string, behavior: ScrollBehavior = 'smooth') {
    const el = document.getElementById(id);
    if (el) scrollMainToElement(el, behavior);
}
