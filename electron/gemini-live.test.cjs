const test = require("node:test");
const assert = require("node:assert/strict");
const { GeminiLiveBridge } = require("./gemini-live.cjs");

function attachReadySession(bridge, session = {}) {
  bridge.connectionGeneration = 1;
  bridge.connectionAttempt = {
    generation: 1,
    session,
    setupComplete: true,
    connectResolved: true,
    settled: true,
  };
  bridge.session = session;
  bridge.state = "ready";
}

test("Gemini Live function calls route only through the injected Go command handler", async () => {
  const routed = [];
  let response;
  const bridge = new GeminiLiveBridge({
    apiKey: "test-key",
    onFunctionCall: async (command) => {
      routed.push(command);
      return "Opened Chrome.";
    },
  });
  attachReadySession(bridge, { sendToolResponse: (value) => { response = value; } });
  bridge.handleMessage({ toolCall: { functionCalls: [
    { id: "call-1", name: "run_desktop_command", args: { command: "open chrome" } },
    { id: "call-2", name: "other_tool", args: {} },
  ] } });
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(routed, ["open chrome"]);
  assert.deepEqual(response.functionResponses.map((item) => item.id), ["call-1", "call-2"]);
  assert.deepEqual(response.functionResponses[0].response, { output: "Opened Chrome." });
  assert.match(response.functionResponses[1].response.error, /Invalid desktop command/);
});

test("duplicate Gemini tool calls dispatch a desktop command once", async () => {
  let invocations = 0;
  let releaseCommand;
  let response;
  const bridge = new GeminiLiveBridge({
    apiKey: "test-key",
    onFunctionCall: async () => {
      invocations += 1;
      await new Promise((resolve) => { releaseCommand = resolve; });
      return "Action completed.";
    },
  });
  attachReadySession(bridge, { sendToolResponse: (value) => { response = value; } });
  bridge.handleMessage({ toolCall: { functionCalls: [
    { id: "duplicate-1", name: "run_desktop_command", args: { command: "open chrome" } },
    { id: "duplicate-2", name: "run_desktop_command", args: { command: "  OPEN   CHROME " } },
    { id: "duplicate-1", name: "run_desktop_command", args: { command: "open chrome" } },
  ] } });
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(invocations, 1);
  releaseCommand();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(response.functionResponses.length, 2);
  assert.deepEqual(response.functionResponses.map((item) => item.response.output), [
    "Action completed.",
    "Action completed.",
  ]);
});

test("Gemini Live emits final user and assistant transcripts once per completed turn", () => {
  const events = [];
  const bridge = new GeminiLiveBridge({ apiKey: "test-key", onEvent: (event) => events.push(event) });
  attachReadySession(bridge);
  bridge.handleMessage({ serverContent: {
    inputTranscription: { text: "What is the weather?" },
    outputTranscription: { text: "It is sunny." },
    turnComplete: true,
  } });

  assert.deepEqual(events.filter((event) => event.type === "user-transcript" && event.final).map((event) => event.text), ["What is the weather?"]);
  assert.deepEqual(events.filter((event) => event.type === "assistant-transcript" && event.final).map((event) => event.text), ["It is sunny."]);
  assert.equal(events.filter((event) => event.type === "turn-complete").length, 1);
  assert.equal(bridge.pendingInputText, "");
  assert.equal(bridge.pendingOutputText, "");
});

test("Gemini interruption drops abandoned assistant transcript but keeps the user turn", () => {
  const events = [];
  const bridge = new GeminiLiveBridge({ apiKey: "test-key", onEvent: (event) => events.push(event) });
  attachReadySession(bridge);
  bridge.pendingInputText = "Wait, actually ";
  bridge.pendingOutputText = "The answer is twenty";
  bridge.handleMessage({ serverContent: { interrupted: true } });
  bridge.handleMessage({ serverContent: { outputTranscription: { text: "Let's reconsider." }, turnComplete: true } });

  assert.equal(bridge.pendingInputText, "");
  assert.equal(bridge.pendingOutputText, "");
  assert.deepEqual(events.filter((event) => event.type === "assistant-transcript" && event.final).map((event) => event.text), ["Let's reconsider."]);
  assert.equal(events.filter((event) => event.type === "interrupted").length, 1);
});

test("Gemini Live becomes ready only after both transport connection and setupComplete", async () => {
  let callbacks;
  let resolveSession;
  const bridge = new GeminiLiveBridge({ apiKey: "test-key" });
  bridge.ai.live.connect = async (options) => {
    callbacks = options.callbacks;
    return new Promise((resolve) => { resolveSession = resolve; });
  };

  let connected = false;
  const connecting = bridge.connect(1000).then((status) => {
    connected = true;
    return status;
  });
  callbacks.onmessage({ setupComplete: true });
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(bridge.state, "connecting");
  assert.equal(connected, false);

  const session = { close() {} };
  resolveSession(session);
  const status = await connecting;
  assert.equal(status.state, "ready");
  assert.equal(bridge.session, session);
});

test("Closing Gemini during setup rejects the active connection attempt", async () => {
  let callbacks;
  const bridge = new GeminiLiveBridge({ apiKey: "test-key" });
  bridge.ai.live.connect = async (options) => {
    callbacks = options.callbacks;
    return { close() {} };
  };

  const connecting = bridge.connect(1000);
  await new Promise((resolve) => setImmediate(resolve));
  bridge.close();
  await assert.rejects(connecting, /session closed/i);
  callbacks.onmessage({ setupComplete: true });
  assert.equal(bridge.state, "closed");
});
