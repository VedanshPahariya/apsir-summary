import { useEffect, useRef, useState } from "react";
import { Browser } from "@wailsio/runtime";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { AppService } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { noticeDocument, outsideLink } from "@/lib/server-notice";

const EVERY = 30 * 60_000;

/**
 * ServerNotice shows the server's renewal notice to a signed-in Super Admin
 * while the server asks for it (Go checks the role too). It is a reminder: it can be closed and returns at the next start, and
 * it goes away by itself once the month is paid. It keeps its own timer:
 * cached reads are repeated after every save, and this one must not be.
 */
export function ServerNotice() {
  const { state, session } = useAuth();
  const ready = state === "READY" || state === "READY_OFFLINE";
  const admin = ready && session?.super_admin ? session.user_id : "";
  const [html, setHtml] = useState("");
  const [closed, setClosed] = useState("");
  useEffect(() => {
    if (!admin) return;
    let live = true;
    const ask = () =>
      AppService.ServerInfo()
        .then((i) => live && setHtml(i.show_popup ? i.html : ""))
        .catch(() => {});
    void ask();
    const t = setInterval(ask, EVERY);
    return () => {
      live = false;
      clearInterval(t);
      setHtml("");
      setClosed("");
    };
  }, [admin]);
  const open = !!admin && !!html && closed !== html;
  return (
    <Dialog open={open} onOpenChange={(o) => !o && setClosed(html)}>
      <DialogContent className="gap-0 overflow-hidden p-0 sm:max-w-[560px]" showCloseButton={false}>
        <DialogTitle className="sr-only">Message from the server</DialogTitle>
        <DialogDescription className="sr-only">Server renewal notice</DialogDescription>
        <NoticeFrame html={html} />
        <div className="flex justify-end border-t bg-card px-4 py-3">
          <Button onClick={() => setClosed(html)}>Close</Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

/** NoticeFrame shows server HTML in a frame that cannot run scripts, submit
 *  forms or reach the app. allow-same-origin only lets the app measure it. */
function NoticeFrame({ html }: { html: string }) {
  const frame = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState(160);
  const stop = useRef<(() => void) | null>(null);
  useEffect(() => () => stop.current?.(), []);

  function onLoad() {
    stop.current?.();
    const doc = frame.current?.contentDocument;
    if (!doc?.body) return;
    const measure = () => setHeight(Math.ceil(doc.documentElement.getBoundingClientRect().height));
    const watch = new ResizeObserver(measure);
    watch.observe(doc.documentElement);
    const onClick = (e: MouseEvent) => {
      const a = (e.target as Element | null)?.closest?.("a[href]");
      if (!a) return;
      e.preventDefault();
      const url = outsideLink(a.getAttribute("href"));
      if (url) void Browser.OpenURL(url).catch(() => {});
    };
    doc.addEventListener("click", onClick);
    stop.current = () => (watch.disconnect(), doc.removeEventListener("click", onClick));
    measure();
  }

  return <iframe ref={frame} title="Message from the server" sandbox="allow-same-origin" srcDoc={noticeDocument(html)} onLoad={onLoad} className="block max-h-[calc(100dvh-8rem)] w-full bg-white" style={{ height }} />;
}
