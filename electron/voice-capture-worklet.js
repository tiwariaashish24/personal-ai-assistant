class JarvisCaptureProcessor extends AudioWorkletProcessor {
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
    const input = inputs[0] && inputs[0][0];
    if (input && input.length > 0) {
      let inputOffset = 0;
      while (inputOffset < input.length) {
        const copyLength = Math.min(input.length - inputOffset, this.chunkSize - this.bufferedSamples);
        this.buffer.set(input.subarray(inputOffset, inputOffset + copyLength), this.bufferedSamples);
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

registerProcessor("jarvis-capture", JarvisCaptureProcessor);
