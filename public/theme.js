// Runs before first paint so a dark page never flashes white. A file rather
// than an inline script, which the Content-Security-Policy blocks.
(function () {
    try {
        var root = document.documentElement;
        // A signed-in user's saved theme beats this browser's.
        var theme = root.dataset.theme || localStorage.getItem('theme');
        var dark =
            theme === 'dark' ||
            ((theme === 'system' || theme === null) && window.matchMedia('(prefers-color-scheme: dark)').matches);
        if (dark) root.classList.add('dark');
    } catch (e) {}
})();
