// Keep stereo PCM contiguous on the audio clock, even when WebSocket
// messages arrive in bursts. Re-prime after an underrun or tab suspension.
export function soundQueue(ac: AudioContext) {
  let next = 0;
  const active = new Set<AudioBufferSourceNode>();
  return (packet: ArrayBuffer, delayMs: number) => {
    if (packet.byteLength !== 3841 || ac.state !== "running") return;
    const target = delayMs / 1000;
    const pcm = new Int16Array(packet.slice(1));
    const buf = ac.createBuffer(2, pcm.length / 2, 48000);
    for (let channel = 0; channel < 2; channel++) {
      const data = buf.getChannelData(channel);
      for (let i = 0; i < data.length; i++)
        data[i] = pcm[i * 2 + channel] / 32768;
    }
    const now = ac.currentTime;
    if (next > now + target + 0.24) {
      // A long stall can deliver a burst of obsolete audio.
      for (const src of active) src.stop();
      active.clear();
      next = 0;
    }
    if (next < now + 0.003) next = now + target;
    const lead = next - now;
    const src = ac.createBufferSource();
    // Gentle clock correction avoids dropping whole 20 ms blocks.
    const rate =
      lead > target + 0.05 ? 1.008 : lead < target - 0.04 ? 0.992 : 1;
    src.playbackRate.value = rate;
    src.buffer = buf;
    src.connect(ac.destination);
    active.add(src);
    src.onended = () => active.delete(src);
    src.start(next);
    next += buf.duration / rate;
  };
}
