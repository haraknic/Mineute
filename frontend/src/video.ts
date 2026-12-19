// A frame is independently decodable. Keep at most one pending decode and
// replace it with the newest arrival instead of building a playback queue.
export function playback(
  socket: WebSocket,
  canvas: HTMLCanvasElement,
  shown: () => void,
) {
  const ctx = canvas.getContext("2d", { alpha: false, desynchronized: true })!;
  let decoder: VideoDecoder | undefined,
    config = "",
    closed = false,
    failed = false;
  let pending: { data: ArrayBuffer; ack: boolean; at: number } | undefined;
  let decoding = false,
    serial = 0,
    timer = 0;
  const send = (msg: string) => {
    if (socket.readyState === 1) socket.send(msg);
  };
  const ack = (needed: boolean) => {
    if (needed) send("ack");
  };
  function draw(
    image: ImageBitmap | VideoFrame,
    width: number,
    height: number,
    at: number,
  ) {
    if (!closed && performance.now() - at < (pending ? 24 : 100)) {
      if (canvas.width !== width || canvas.height !== height) {
        canvas.width = width;
        canvas.height = height;
      }
      ctx.drawImage(image, 0, 0, width, height);
      shown();
    }
    image.close();
  }
  let finish = () => {};
  function reset() {
    closed = true;
    clearTimeout(timer);
    if (decoder && decoder.state !== "closed") decoder.close();
    pending = undefined;
  }
  function fallback() {
    if (!closed && !failed) {
      if (decoder && decoder.state !== "closed") decoder.close();
      failed = true;
      send("cpu");
    }
    finish();
  }
  async function pump() {
    if (closed || decoding || !pending) return;
    const { data, ack: needsAck, at } = pending;
    pending = undefined;
    decoding = true;
    const id = ++serial;
    finish = () => {
      if (!decoding || id !== serial) return;
      clearTimeout(timer);
      decoding = false;
      ack(needsAck);
      queueMicrotask(pump);
    };
    const done = finish;
    if (new Uint8Array(data)[0] === 2) {
      if (failed) {
        done();
        return;
      }
      try {
        const length = new DataView(data).getUint16(1);
        const description = new Uint8Array(data, 3, length);
        const signature = description.join(".");
        if (!decoder || config !== signature) {
          decoder?.close();
          config = signature;
          decoder = new VideoDecoder({
            output(frame) {
              draw(
                frame,
                frame.displayWidth,
                frame.displayHeight,
                frame.timestamp / 1000,
              );
              finish();
            },
            error: fallback,
          });
          const codec =
            "avc1." +
            Array.from(description.slice(1, 4), (b) =>
              b.toString(16).padStart(2, "0"),
            ).join("");
          decoder.configure({
            codec,
            description,
            optimizeForLatency: true,
            hardwareAcceleration: "no-preference",
          });
        }
        timer = window.setTimeout(fallback, 1000);
        decoder.decode(
          new EncodedVideoChunk({
            type: "key",
            timestamp: Math.round(at * 1000),
            data: new Uint8Array(data, 3 + length),
          }),
        );
      } catch {
        fallback();
      }
    } else {
      try {
        const image = await createImageBitmap(
          new Blob([data], { type: "image/jpeg" }),
        );
        draw(image, image.width, image.height, at);
      } catch {
        /* Resume at the next independent frame. */
      } finally {
        done();
      }
    }
  }
  function accept(data: ArrayBuffer, acknowledge = true) {
    if (closed) return;
    if (pending) ack(pending.ack);
    pending = { data, ack: acknowledge, at: performance.now() };
    void pump();
  }
  return { accept, reset };
}
