/** noticeDocument wraps the server's HTML as a page of its own, so the app's
 *  styles do not change it and its styles do not change the app. */
export const noticeDocument = (html: string) =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>html{color-scheme:light}body{margin:0;padding:16px;background:#fff;color:#111;font:16px/1.5 system-ui,"Segoe UI",sans-serif;overflow-wrap:anywhere}img{max-width:100%}</style></head><body>${html}</body></html>`;

/** outsideLink returns a link the notice may open outside the app: a web
 *  page, an email or a phone number. Anything else is ignored. */
export function outsideLink(href: string | null): string | null {
  try {
    const u = new URL(href ?? "");
    return ["https:", "http:", "mailto:", "tel:"].includes(u.protocol) ? u.href : null;
  } catch {
    return null;
  }
}
