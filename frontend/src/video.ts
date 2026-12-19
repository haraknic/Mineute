// Bound each client to two in-flight frames. ACK only once the decoder has
// consumed a frame, so network stalls don't turn into a growing playback delay.
export function playback(
  socket: WebSocket,
  canvas: HTMLCanvasElement,
  video: HTMLVideoElement,
  shown: () => void,
) {
  let source: MediaSource | undefined,
    buffer: SourceBuffer | undefined,
    url = "",
    generation = 0,
    failed = false,
    seq = 0,
    painted = 0;
  let removing = false;
  let pending: ArrayBuffer[] = [],
    watch = 0;
  const send = (s: string) => {
    if (socket.readyState === 1) socket.send(s);
  };
  function reset() {
    generation++;
    removing = false;
    clearTimeout(watch);
    video.onerror = null;
    if (url) {
      video.removeAttribute("src");
      video.load();
      URL.revokeObjectURL(url);
    }
    url = "";
    pending = [];
    buffer = undefined;
    source = undefined;
    video.hidden = true;
    canvas.hidden = false;
  }
  function fallback() {
    if (failed) return;
    failed = true;
    reset();
    send("cpu");
  }
  function pump() {
    if (!buffer || buffer.updating) return;
    try {
      const ranges = video.buffered;
      if (ranges.length) {
        const end = ranges.end(ranges.length - 1);
        if (end - video.currentTime > 0.15)
          video.currentTime = Math.max(0, end - 0.05);
        if (video.currentTime - ranges.start(0) > 5) {
          removing = true;
          buffer.remove(0, video.currentTime - 1);
          return;
        }
      }
      if (pending.length) buffer.appendBuffer(pending.shift()!);
    } catch {
      fallback();
    }
  }
  function init(bytes: ArrayBuffer) {
    reset();
    failed = false;
    const gen = generation;
    try {
      source = new MediaSource();
      video.hidden = false;
      canvas.hidden = true;
      video.onerror = fallback;
      watch = window.setTimeout(fallback, 4000);
      source.onsourceopen = () => {
        if (gen !== generation || !source) return;
        try {
          buffer = source.addSourceBuffer('video/mp4; codecs="avc1.640028"');
          buffer.mode = "sequence";
          let first = true;
          buffer.onerror = () => {
            if (gen === generation) fallback();
          };
          buffer.onupdateend = () => {
            if (gen !== generation) return;
            if (removing) {
              removing = false;
              pump();
              return;
            }
            if (!first) {
              send("ack");
              shown();
            }
            first = false;
            pump();
          };
          buffer.appendBuffer(bytes);
          video
            .play()
            .then(() => {
              if (gen === generation) clearTimeout(watch);
            })
            .catch(() => {
              if (gen === generation) fallback();
            });
        } catch {
          fallback();
        }
      };
      url = URL.createObjectURL(source);
      video.src = url;
    } catch {
      fallback();
    }
  }
  async function accept(bytes: ArrayBuffer) {
    const type = new Uint8Array(bytes)[0];
    if (type === 1) {
      init(bytes.slice(1));
      return;
    }
    if (type === 2) {
      if (failed) {
        send("ack");
        return;
      }
      pending.push(bytes.slice(1));
      pump();
      return;
    }
    if (source) reset();
    const index = ++seq,
      gen = generation;
    try {
      const frame = await createImageBitmap(
        new Blob([bytes], { type: "image/jpeg" }),
      );
      if (gen === generation && index > painted) {
        painted = index;
        if (canvas.width !== frame.width || canvas.height !== frame.height) {
          canvas.width = frame.width;
          canvas.height = frame.height;
        }
        canvas.getContext("2d")?.drawImage(frame, 0, 0);
        shown();
      }
      frame.close();
    } catch {
      /* Drop damaged frames and resume at the next JPEG. */
    } finally {
      send("ack");
    }
  }
  return { accept, reset };
}
