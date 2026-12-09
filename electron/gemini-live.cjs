const { GoogleGenAI, Modality } = require("@google/genai");

const INPUT_MIME_TYPE = "audio/pcm;rate=16000";
const OUTPUT_SAMPLE_RATE = 24000;
const MAX_AUDIO_CHUNK_BYTES = 256 * 1024;

const DEFAULT_SYSTEM_INSTRUCTION =
  "You are LISA, a personal AI assistant. " +
  "Respond naturally and concisely in an ongoing voice conversation. " +
  "Remember the conversation context within this Live session and understand follow-up questions without requiring the user to repeat context. " +
  "The user may speak English, Hindi, or Hinglish; reply in the same language. " +
  "Keep replies short enough to speak aloud. Use the desktop command tool only when the user asks for a desktop action.";

function errorMessage(error) {
  return error instanceof Error ? error.message : String(error);
}

class GeminiLiveBridge {
  constructor({ apiKey, model, systemInstruction, onEvent = () => {}, onFunctionCall = async () => "" }) {
    if (!apiKey) {
      throw new Error("GEMINI_API_KEY is not configured.");
    }
    this.apiKey = apiKey;
    this.model = model || "gemini-3.8-live";
    this.systemInstruction = systemInstruction || DEFAULT_SYSTEM_INSTRUCTION;
    this.onEvent = onEvent;
    this.onFunctionCall = onFunctionCall;
    this.ai = new GoogleGenAI({
      apiKey: this.apiKey,
      httpOptions: { apiVersion: "v1beta" },
    });
    this.session = null;
    this.state = "idle";
    this.readyPromise = null;
    this.readyResolve = null;
    this.readyReject = null;
    this.readyTimer = null;
    this.pendingOutputText = "";
    this.pendingInputText = "";
    this.intentionalClose = false;
  }

  emit(event) {
    try {
      this.onEvent(event);
    } catch {
      // Renderer delivery failures must not break the live session.
    }
  }

  get status() {
    return {
      configured: true,
      model: this.model,
      state: this.state,
    };
  }

  settleReady(error) {
    if (this.readyTimer) {
      clearTimeout(this.readyTimer);
      this.readyTimer = null;
    }
    if (!this.readyReject) {
      return;
    }
    const resolve = this.readyResolve;
    const reject = this.readyReject;
    this.readyResolve = null;
    this.readyReject = null;
    if (error) {
      reject(error);
    } else {
      resolve(this.status);
    }
  }

  async connect(timeoutMs = 20000) {
    if (this.session && this.state === "ready") {
      return this.status;
    }
    if (this.readyPromise) {
      return this.readyPromise;
    }
    this.close();
    this.intentionalClose = false;
    this.state = "connecting";
    this.emit({ type: "state", state: "connecting", detail: this.model });
    this.readyPromise = new Promise((resolve, reject) => {
      this.readyResolve = resolve;
      this.readyReject = reject;
      this.readyTimer = setTimeout(() => {
        this.settleReady(new Error("Gemini Live connection timed out."));
      }, timeoutMs);
      this.ai.live.connect({
        model: this.model,
        config: {
          responseModalities: [Modality.AUDIO],
          inputAudioTranscription: {},
          outputAudioTranscription: {},
          systemInstruction: this.systemInstruction,
          tools: [{ functionDeclarations: [{
            name: "run_desktop_command",
            description: "Route a user requested desktop command to LISA. Existing Go permissions and confirmations still apply.",
            parameters: {
              type: "OBJECT",
              properties: { command: { type: "STRING", description: "The user's requested desktop action." } },
              required: ["command"],
            },
          }] }],
        },
        callbacks: {
          onmessage: (message) => this.handleMessage(message),
          onerror: (error) => {
            if (this.intentionalClose) {
              return;
            }
            const message = errorMessage(error?.message || error);
            this.state = "error";
            this.emit({ type: "error", message: `Gemini Live error: ${message}` });
            this.emit({ type: "state", state: "error", detail: message });
            this.settleReady(new Error(`Gemini Live error: ${message}`));
          },
          onclose: (event) => {
            const wasReady = this.state === "ready";
            this.state = "closed";
            this.session = null;
            if (!this.intentionalClose) {
              this.emit({
                type: "state",
                state: "closed",
                detail: wasReady ? "Gemini Live session ended." : `Gemini Live closed (${event?.code ?? "?"}).`,
              });
            }
            this.settleReady(new Error("Gemini Live connection closed during setup."));
          },
        },
      }).then((session) => {
        this.session = session;
        this.state = "waiting-setup";
      }).catch((error) => {
        this.state = "error";
        this.settleReady(error instanceof Error ? error : new Error(errorMessage(error)));
      });
    });
    try {
      return await this.readyPromise;
    } finally {
      this.readyPromise = null;
    }
  }

  handleMessage(message) {
    const functionCalls = message.toolCall?.functionCalls || message.tool_call?.function_calls;
    if (Array.isArray(functionCalls) && functionCalls.length > 0) {
      void this.handleFunctionCalls(functionCalls);
    }
    if (message.setupComplete) {
      this.state = "ready";
      this.emit({ type: "state", state: "ready", detail: this.model });
      this.settleReady();
      return;
    }
    const content = message.serverContent;
    if (!content) {
      return;
    }
    const modelTurn = content.modelTurn;
    if (modelTurn?.parts) {
      for (const part of modelTurn.parts) {
        const inline = part.inlineData || part.inline_data;
        if (inline?.data) {
          this.emit({
            type: "audio",
            data: inline.data,
            mimeType: inline.mimeType || inline.mime_type || "audio/pcm;rate=24000",
          });
        }
      }
    }
    if (content.inputTranscription?.text) {
      this.pendingInputText += content.inputTranscription.text;
      this.emit({ type: "user-transcript", text: this.pendingInputText, final: false });
    }
    if (content.interimInputTranscription?.text) {
      this.emit({ type: "user-transcript", text: content.interimInputTranscription.text, interim: true });
    }
    if (content.outputTranscription?.text) {
      this.pendingOutputText += content.outputTranscription.text;
      this.emit({ type: "assistant-transcript", text: this.pendingOutputText, final: false });
    }
    if (content.interrupted) {
      // Discard the abandoned assistant turn so its partial transcript cannot
      // be joined to the next response. Keep any pending user transcript.
      this.pendingOutputText = "";
      this.emit({ type: "interrupted" });
    }
    if (content.turnComplete) {
      if (this.pendingInputText) {
        this.emit({ type: "user-transcript", text: this.pendingInputText, final: true });
        this.pendingInputText = "";
      }
      if (this.pendingOutputText) {
        this.emit({ type: "assistant-transcript", text: this.pendingOutputText, final: true });
        this.pendingOutputText = "";
      }
      this.emit({ type: "turn-complete" });
      this.emit({ type: "state", state: "ready", detail: "Listening" });
    }
  }

  async handleFunctionCalls(calls) {
    const responses = await Promise.all(calls.map(async (call) => {
      const name = call.name || "run_desktop_command";
      try {
        if (name !== "run_desktop_command" || typeof call.args?.command !== "string") {
          throw new Error("Invalid desktop command tool request.");
        }
        const output = await this.onFunctionCall(call.args.command);
        return { id: call.id, name, response: { output: String(output || "Command completed.") } };
      } catch (error) {
        return { id: call.id, name, response: { error: errorMessage(error) } };
      }
    }));
    try {
      this.session?.sendToolResponse({ functionResponses: responses });
    } catch (error) {
      this.emit({ type: "error", message: `Gemini tool response failed: ${errorMessage(error)}` });
    }
  }

  sendAudio(pcm16) {
    if (!this.session || this.state !== "ready") {
      return false;
    }
    const buffer = pcm16 instanceof ArrayBuffer
      ? pcm16
      : ArrayBuffer.isView(pcm16)
        ? pcm16.buffer.slice(pcm16.byteOffset, pcm16.byteOffset + pcm16.byteLength)
        : null;
    if (!buffer || buffer.byteLength === 0 || buffer.byteLength > MAX_AUDIO_CHUNK_BYTES) {
      return false;
    }
    try {
      this.session.sendRealtimeInput({
        audio: {
          data: Buffer.from(buffer).toString("base64"),
          mimeType: INPUT_MIME_TYPE,
        },
      });
      return true;
    } catch {
      return false;
    }
  }

  sendAudioStreamEnd() {
    if (!this.session || this.state !== "ready") {
      return;
    }
    try {
      this.session.sendRealtimeInput({ audioStreamEnd: true });
    } catch {
      // Session may already be closing.
    }
  }

  close() {
    this.intentionalClose = true;
    const session = this.session;
    this.session = null;
    this.pendingInputText = "";
    this.pendingOutputText = "";
    if (this.readyTimer) {
      clearTimeout(this.readyTimer);
      this.readyTimer = null;
    }
    try {
      session?.close();
    } catch {
      // Ignore close errors during shutdown.
    }
    if (this.state !== "idle") {
      this.state = "closed";
    }
    this.settleReady(new Error("Gemini Live session closed."));
  }
}

module.exports = { GeminiLiveBridge, DEFAULT_SYSTEM_INSTRUCTION, OUTPUT_SAMPLE_RATE };
