class LisaCaptureProcessor extends AudioWorkletProcessor {
  constructor() {
    super();
    this.chunkSize = Math.max(1, Math.round(sampleRate * 0.02));
    this.buffer = new Float32Array(this.chunkSize);
    this.bufferedSamples = 0;
    this.sequence = 0;
    this.sampleOffset = 0;
    this.port.onmessage = ({ data }) => {
      if (data?.type === "flush") {
        this.flush();
      }
    };
  }

  process(inputs, outputs) {
    const channels = inputs[0];
    const frameCount = channels && channels[0] ? channels[0].length : 0;
    if (frameCount > 0) {
      let inputOffset = 0;
      while (inputOffset < frameCount) {
        const copyLength = Math.min(frameCount - inputOffset, this.chunkSize - this.bufferedSamples);
        if (channels.length === 1) {
          this.buffer.set(channels[0].subarray(inputOffset, inputOffset + copyLength), this.bufferedSamples);
        } else {
          for (let frame = 0; frame < copyLength; frame += 1) {
            let sum = 0;
            for (const channel of channels) sum += channel[inputOffset + frame] || 0;
            this.buffer[this.bufferedSamples + frame] = sum / channels.length;
          }
        }
        this.bufferedSamples += copyLength;
        inputOffset += copyLength;
        if (this.bufferedSamples === this.chunkSize) {
          this.flush();
        }
      }
    }
    for (const output of outputs) {
      for (const channel of output) {
        channel.fill(0);
      }
    }
    return true;
  }

  flush() {
    if (this.bufferedSamples === 0) {
      return;
    }
    const samples = this.bufferedSamples === this.chunkSize
      ? this.buffer
      : this.buffer.slice(0, this.bufferedSamples);
    this.port.postMessage({
      sequence: this.sequence,
      sampleOffset: this.sampleOffset,
      samples,
    }, [samples.buffer]);
    this.sequence += 1;
    this.sampleOffset += this.bufferedSamples;
    this.bufferedSamples = 0;
    this.buffer = new Float32Array(this.chunkSize);
  }
}

registerProcessor("lisa-capture", LisaCaptureProcessor);
