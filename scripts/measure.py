"""Measure paced raw frame submission to complete packet receipt, including pipes."""
import statistics
import subprocess
import sys
import threading
import time

fps = int(sys.argv[1]) if len(sys.argv) > 1 else 60
pixel = 'bgra' if '--bgra' in sys.argv else 'nv12'
clock = time.perf_counter
source = subprocess.check_output(
    ['ffmpeg', '-v', 'error', '-f', 'lavfi', '-i', f'testsrc2=size=1280x720:rate={fps}',
     '-frames:v', '32', '-pix_fmt', pixel, '-f', 'rawvideo', 'pipe:1'])
size = len(source) // 32
frames = [source[i:i+size] for i in range(0, len(source), size)]


def measure(label, codec, options, mux):
    args = f'-v error -f rawvideo -pix_fmt {pixel} -s 1280x720 -framerate {fps} -i pipe:0 -an -c:v {codec} -flush_packets 1 -fps_mode passthrough {options} -g 1 -bf 0 -b:v 12M {mux} pipe:1'
    if pixel == 'bgra':
        scale = "scale=w='trunc(min(1280,iw)/2)*2':h=-2:flags=fast_bilinear,format=nv12"
        if 'hwupload' in options:
            args = args.replace('-vf hwupload', '-vf ' + scale + ',hwupload')
        else:
            args = args.replace('-an', '-vf ' + scale + ' -an')
    if 'hwupload' in options:
        args = '-init_hw_device d3d11va=hw -filter_hw_device hw ' + args
    proc = subprocess.Popen(['ffmpeg', *args.split()], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    submitted, received = [], []
    read = proc.stdout.read

    def collect():
        if 'flv' in mux:
            read(13)
            while header := read(11):
                packet = read(int.from_bytes(header[1:4], 'big') + 4)
                if header[0] == 9 and packet[1] == 1:
                    received.append(clock())
        else:
            while header := read(8):
                read(int.from_bytes(header[:4], 'big') - 8)
                if header[4:] == b'mdat':
                    received.append(clock())

    reader = threading.Thread(target=collect)
    reader.start()
    try:
        for i in range(156):
            submitted.append(clock())
            proc.stdin.write(frames[i % 32])
            proc.stdin.flush()
            time.sleep(max(0, submitted[-1] + 1/fps - clock()))
    except BrokenPipeError:
        pass
    proc.stdin.close()
    reader.join()
    if proc.wait() or len(received) != 156:
        raise RuntimeError(f'{label}: received {len(received)} frames')
    delays = sorted((b-a)*1000 for a, b in zip(submitted[36:-20], received[36:-20]))
    print(f'{label:<24} median {statistics.median(delays):.2f} ms, p95 {delays[94]:.2f} ms', flush=True)


mp4 = '-movflags +frag_every_frame+empty_moov+default_base_moof -f mp4'
flv = '-flvflags no_duration_filesize -f flv'
base = '-usage ultralowlatency'
fast = base + ' -async_depth 1 -quality speed -latency 1 -preanalysis 0'
measure('0.4 AMF', 'h264_amf', base, mp4)
measure('AMF depth 1', 'h264_amf', fast, mp4)
measure('AMF immediate', 'h264_amf', fast, flv)
measure('AMF low delay', 'h264_amf', fast + ' -flags +low_delay', flv)
measure('AMF minimal', 'h264_amf', base + ' -flags +low_delay -async_depth 1', flv)
measure('AMF NV12 upload', 'h264_amf', fast + ' -flags +low_delay -vf hwupload', flv)
measure('x264', 'libx264', '-preset ultrafast -tune zerolatency -flags +low_delay', flv)
