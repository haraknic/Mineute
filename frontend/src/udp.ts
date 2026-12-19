// Each chunk carries a frame number, byte offset, total size and host time.
// Track excess delay against the best observed offset, without requiring NTP.
export function assembler(receive: (frame: ArrayBuffer) => void) {
  let newest = 0,
    delivered = 0,
    best = Infinity,
    started = 0;
  let frame = new Uint8Array(0);
  const offsets = new Set<number>();
  return (packet: ArrayBuffer) => {
    if (packet.byteLength <= 20) return;
    const h = new DataView(packet),
      seq = h.getUint32(0),
      off = h.getUint32(4),
      size = h.getUint32(8),
      stamp = Number(h.getBigUint64(12));
    const now = performance.now();
    if (
      size > 8388608 ||
      off % 12288 !== 0 ||
      off >= size ||
      packet.byteLength - 20 !== Math.min(12288, size - off) ||
      seq < newest ||
      seq <= delivered
    )
      return;
    if (seq !== newest) {
      newest = seq;
      started = now;
      frame = new Uint8Array(size);
      offsets.clear();
    }
    if (offsets.has(off) || size !== frame.length) return;
    frame.set(new Uint8Array(packet, 20), off);
    offsets.add(off);
    if (offsets.size * 12288 >= size) {
      delivered = seq;
      const lag = now - stamp;
      best = Math.min(lag, best + 0.02);
      if (lag - best < 55 && now - started < 55) receive(frame.buffer);
    }
  };
}
export async function answer(
  socket: WebSocket,
  sdp: string,
  onPacket: (p: ArrayBuffer) => void,
  save: (pc: RTCPeerConnection) => void,
) {
  let pc: RTCPeerConnection | undefined;
  function stop() {
    pc?.close();
    if (socket.readyState === 1) socket.send("tcp");
  }
  try {
    pc = new RTCPeerConnection({ iceServers: [] });
    save(pc);
    pc.ondatachannel = (e) => {
      const channel = e.channel;
      if (channel.label !== "video") {
        channel.close();
        return;
      }
      channel.binaryType = "arraybuffer";
      channel.onmessage = (e) => {
        if (e.data instanceof ArrayBuffer) onPacket(e.data);
      };
      channel.onclose = stop;
    };
    pc.onconnectionstatechange = () => {
      if (pc?.connectionState === "failed") stop();
    };
    await pc.setRemoteDescription({ type: "offer", sdp });
    await pc.setLocalDescription(await pc.createAnswer());
    if (pc.iceGatheringState !== "complete")
      await new Promise<void>((resolve) => {
        const timeout = setTimeout(resolve, 1500);
        pc!.onicegatheringstatechange = () => {
          if (pc?.iceGatheringState === "complete") {
            clearTimeout(timeout);
            resolve();
          }
        };
      });
    if (socket.readyState === 1)
      socket.send("answer:" + pc.localDescription!.sdp);
  } catch {
    stop();
  }
}
