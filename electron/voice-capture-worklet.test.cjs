const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const vm = require("node:vm");
const path = require("node:path");

test("AudioWorklet batches ordered samples, flushes its tail, and keeps output silent", async () => {
  const source = await fs.readFile(path.join(__dirname, "voice-capture-worklet.js"), "utf8");
  const messages = [];
  let processorName;
  let Processor;
  const context = {
    sampleRate: 1000,
    AudioWorkletProcessor: class {
      constructor() {
        this.port = {
          onmessage: null,
          postMessage(data, transfer) {
            messages.push({ data, transfer });
          },
        };
      }
    },
    Float32Array,
    registerProcessor(name, processor) {
      processorName = name;
      Processor = processor;
    },
  };
  vm.runInNewContext(source, context);

  const processor = new Processor();
  const input = Float32Array.from({ length: 53 }, (_, index) => index / 100);
  const output = [[new Float32Array(input.length).fill(1)]];
  assert.equal(processor.process([[input]], output), true);
  assert.equal(processorName, "lisa-capture");
  assert.equal(messages.length, 2);
  assert.deepEqual(Array.from(messages[0].data.samples), Array.from(input.slice(0, 20)));
  assert.deepEqual(Array.from(messages[1].data.samples), Array.from(input.slice(20, 40)));
  assert.equal(messages[0].data.sequence, 0);
  assert.equal(messages[1].data.sequence, 1);
  assert.equal(messages[0].data.sampleOffset, 0);
  assert.equal(messages[1].data.sampleOffset, 20);
  assert.deepEqual(Array.from(messages[0].transfer), [messages[0].data.samples.buffer]);
  assert.deepEqual(Array.from(output[0][0]), new Array(input.length).fill(0));

  processor.process([[]], [[]]);
  assert.equal(messages.length, 2);
  processor.port.onmessage({ data: { type: "flush" } });
  assert.equal(messages.length, 3);
  assert.deepEqual(Array.from(messages[2].data.samples), Array.from(input.slice(40)));
  assert.equal(messages[2].data.sampleOffset, 40);
});

test("AudioWorklet downmixes all negotiated input channels to mono", async () => {
  const source = await fs.readFile(path.join(__dirname, "voice-capture-worklet.js"), "utf8");
  const messages = [];
  let Processor;
  vm.runInNewContext(source, {
    sampleRate: 1000,
    AudioWorkletProcessor: class { constructor() { this.port = { onmessage: null, postMessage: (data) => messages.push(data) }; } },
    Float32Array,
    registerProcessor(_name, processor) { Processor = processor; },
  });
  const processor = new Processor();
  processor.process([[new Float32Array(20).fill(0.4), new Float32Array(20).fill(-0.2)]], [[new Float32Array(20)]]);
  assert.ok(Array.from(messages[0].samples).every((sample) => Math.abs(sample - 0.1) < 1e-6));
});
