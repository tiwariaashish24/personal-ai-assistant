const test = require("node:test");
const assert = require("node:assert/strict");
const { GeminiLiveBridge } = require("./gemini-live.cjs");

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
  bridge.session = { sendToolResponse: (value) => { response = value; } };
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

test("Gemini Live emits final user and assistant transcripts once per completed turn", () => {
  const events = [];
  const bridge = new GeminiLiveBridge({ apiKey: "test-key", onEvent: (event) => events.push(event) });
  bridge.session = {};
  bridge.state = "ready";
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
  bridge.session = {};
  bridge.state = "ready";
  bridge.pendingInputText = "Wait, actually ";
  bridge.pendingOutputText = "The answer is twenty";
  bridge.handleMessage({ serverContent: { interrupted: true } });
  bridge.handleMessage({ serverContent: { outputTranscription: { text: "Let's reconsider." }, turnComplete: true } });

  assert.equal(bridge.pendingInputText, "");
  assert.equal(bridge.pendingOutputText, "");
  assert.deepEqual(events.filter((event) => event.type === "assistant-transcript" && event.final).map((event) => event.text), ["Let's reconsider."]);
  assert.equal(events.filter((event) => event.type === "interrupted").length, 1);
});
