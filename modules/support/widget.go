package support

import (
	"encoding/json"
	"fmt"
	"time"

	"go.laravel.com/lang"
	"go.laravel.com/urls"
	"go.laravel.com/web"
)

// widgetScript puts a chat button on any page that loads it. The chat opens
// in a window of its own: inside the page, in a frame, the browser would keep
// the chat's session cookie from it.
const widgetScript = `(function () {
  if (document.getElementById('support-chat-button')) return;
  var url = %s, label = %s;
  var button = document.createElement('button');
  button.id = 'support-chat-button';
  button.type = 'button';
  button.textContent = label;
  button.setAttribute('aria-label', label);
  button.style.cssText = 'position:fixed;right:20px;bottom:20px;z-index:2147483647;padding:12px 18px;border:0;border-radius:999px;background:#18181b;color:#fff;font:600 14px/1 system-ui,sans-serif;box-shadow:0 4px 14px rgba(0,0,0,.25);cursor:pointer';
  var badge = document.createElement('span');
  badge.style.cssText = 'display:none;margin-left:8px;min-width:18px;padding:2px 6px;border-radius:999px;background:#ef4444;color:#fff;font-size:12px';
  button.appendChild(badge);
  // The chat's window reports messages that arrived while it was in the background.
  window.addEventListener('message', function (event) {
    if (event.origin !== new URL(url).origin || !event.data || event.data.type !== 'support-unread') return;
    badge.textContent = event.data.count;
    badge.style.display = event.data.count > 0 ? 'inline-block' : 'none';
  });
  button.onclick = function () {
    window.open(url + '?from=' + encodeURIComponent(location.href), 'support-chat', 'width=420,height=680,noopener=no').focus();
  };
  (document.body || document.documentElement).appendChild(button);
})();
`

// WidgetScript is the chat button script a site embeds with
// <script src="…/support/widget.js" async></script>. While support isn't
// answered here it adds nothing.
func WidgetScript(r *web.Request) *web.Response {
	s, err := loadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	js := "/* support is off */\n"
	if s.Mode != ModeOff {
		chat, err := urls.Route(r, "public.support.show")
		if err != nil {
			return web.Fail(err)
		}
		url, _ := json.Marshal(chat)
		label, _ := json.Marshal(lang.Get(r, "Chat with us"))
		js = fmt.Sprintf(widgetScript, url, label)
	}
	return web.Text(js).
		WithHeader("Content-Type", "text/javascript; charset=utf-8").
		WithHeader("Cache-Control", fmt.Sprintf("public, max-age=%d", int(5*time.Minute/time.Second)))
}
