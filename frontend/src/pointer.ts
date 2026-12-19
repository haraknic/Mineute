import type { PointerEvent, WheelEvent } from "react";

export function gamePointer(send: (payload: object) => void) {
  let held = 0,
    x = 0,
    y = 0,
    pending = 0;
  function flush() {
    pending = 0;
    send({ Mouse: { X: x, Y: y, Buttons: held, Wheel: 0 } });
  }
  function release() {
    cancelAnimationFrame(pending);
    pending = 0;
    if (held) send({ Mouse: { X: x, Y: y, Buttons: 0 } });
    held = 0;
  }
  function handle(e: PointerEvent<HTMLElement> | WheelEvent<HTMLElement>) {
    const el = e.currentTarget as HTMLVideoElement | HTMLCanvasElement;
    const w = el instanceof HTMLVideoElement ? el.videoWidth : el.width,
      h = el instanceof HTMLVideoElement ? el.videoHeight : el.height;
    if (!w || !h) return;
    const rect = el.getBoundingClientRect(),
      scale = Math.min(rect.width / w, rect.height / h);
    const nx = (e.clientX - rect.left - rect.width / 2) / (w * scale) + 0.5;
    const ny = (e.clientY - rect.top - rect.height / 2) / (h * scale) + 0.5;
    if (!held && (nx < 0 || nx > 1 || ny < 0 || ny > 1)) return;
    const buttons = e.buttons & 7;

    if (e.type === "pointerdown" && "pointerId" in e)
      el.setPointerCapture(e.pointerId);
    x = Math.min(1, Math.max(0, nx));
    y = Math.min(1, Math.max(0, ny));
    if (e.type === "pointermove" && buttons === held) {
      if (!pending) pending = requestAnimationFrame(flush);
      return;
    }
    cancelAnimationFrame(pending);
    pending = 0;
    held = buttons;
    send({
      Mouse: {
        X: x,
        Y: y,
        Buttons: held,
        Wheel: "deltaY" in e ? -Math.sign(e.deltaY) : 0,
      },
    });
  }
  return {
    release,
    events: {
      onPointerDown: handle,
      onPointerMove: handle,
      onPointerUp: handle,
      onPointerCancel: release,
      onLostPointerCapture: release,
      onWheel: handle,
      onContextMenu: (e: React.MouseEvent) => e.preventDefault(),
    },
  };
}
