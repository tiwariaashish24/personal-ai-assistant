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
