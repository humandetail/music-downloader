"""UVR MDX-Net Inst HQ 3. Read interleaved float PCM and write a stereo backing track."""
import hashlib
import sys
import wave

import numpy as np
import onnxruntime as ort

model, source, target, rate, channels = sys.argv[1:]
rate, channels = int(rate), int(channels)
with open(model, "rb") as f:
    if hashlib.file_digest(f, "sha256").hexdigest() != "317554b07fe1ea5279a77f2b1520a41ea4b93432560c4ffd08792c30fddf9adc":
        raise ValueError("Invalid Inst HQ 3 model")

options = ort.SessionOptions()
options.intra_op_num_threads = 4
session = ort.InferenceSession(model, sess_options=options, providers=["CPUExecutionProvider"])
input_name = session.get_inputs()[0].name
fft, bins, frames, hop = 6144, 3072, 256, 1024
length = hop * (frames - 1)
step = length // 2
window = np.hanning(fft + 1)[:-1].astype("f")
blend = np.hanning(length)
scale = np.zeros(length + fft)
for i in range(0, length + 1, hop):
    scale[i:i + fft] += window ** 2


def predict(chunk):
    padded = np.pad(chunk, ((0, 0), (fft // 2, fft // 2)), mode="reflect")
    blocks = np.lib.stride_tricks.sliding_window_view(padded, fft, axis=-1)[:, ::hop]
    z = np.fft.rfft(blocks * window)[:, :, :bins].transpose(0, 2, 1)
    data = np.stack([z.real, z.imag], axis=1).reshape(1, 4, bins, frames).astype("f")
    data[:, :, :3] = 0
    result = session.run(None, {input_name: data})[0][0]
    z = (result[::2] + 1j * result[1::2]).transpose(0, 2, 1)
    blocks = np.fft.irfft(z, n=fft) * window
    padded.fill(0)
    for j in range(frames):
        padded[:, j * hop:j * hop + fft] += blocks[:, j]
    return padded[:, fft // 2:-fft // 2] / scale[fft // 2:-fft // 2]


pcm = np.memmap(source, dtype="<f4", mode="r").reshape(-1, channels)
if len(pcm) < 2:
    raise ValueError("Empty recording")
total = round(len(pcm) * 44100 / rate)
tail = np.zeros((2, step))
with wave.open(target, "wb") as output:
    output.setparams((2, 2, 44100, 0, "NONE", "NONE"))
    for start in range(-step, total, step):
        # Reflect both ends and overlap adjacent predictions by half a window.
        pos = np.arange(start, start + length) * (rate / 44100)
        period = 2 * (len(pcm) - 1)
        pos = np.abs((pos + period / 2) % period - period / 2)
        idx = pos.astype(np.int64)
        chunk = pcm[idx] + (pcm[np.minimum(idx + 1, len(pcm) - 1)] - pcm[idx]) * (pos - idx)[:, None]
        stereo = chunk[:, [0, min(channels - 1, 1)]].T.astype("f")
        prediction = predict(stereo) * blend
        if start >= 0:
            block = (tail + prediction[:, :step])[:, :total - start] * 1.022
            if not np.isfinite(block).all():
                raise ValueError("Invalid model output")
            output.writeframesraw((block.T.clip(-1, 1) * 32767).round().astype("<i2").tobytes())
            print(min(99, (start + step) * 100 // total), flush=True)
        tail = prediction[:, step:]
