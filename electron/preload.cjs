const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("jarvis", {
  executeCommand: (command, stream = false, options = {}) => ipcRenderer.invoke("jarvis:execute", command, stream, options),
  cancelAll: () => ipcRenderer.invoke("jarvis:cancel-all"),
  clearConversation: () => ipcRenderer.invoke("jarvis:clear-conversation"),
  getIntegrations: () => ipcRenderer.invoke("jarvis:integrations"),
  getTasks: () => ipcRenderer.invoke("jarvis:tasks"),
  getNotifications: () => ipcRenderer.invoke("jarvis:notifications"),
  getVoiceSettings: () => ipcRenderer.invoke("jarvis:voice-settings"),
  setVoiceSetting: (key, value) => ipcRenderer.invoke("jarvis:voice-setting", key, value),
  logVoiceDiagnostic: (record) => ipcRenderer.invoke("jarvis:voice-diagnostic-log", record),
  getDiagnostics: () => ipcRenderer.invoke("jarvis:diagnostics"),
  getVoiceDiagnostics: () => ipcRenderer.invoke("jarvis:voice-diagnostics"),
  setVoiceControl: (action) => ipcRenderer.invoke("jarvis:voice-control", action),
  transcribeAudio: (audio, language) => ipcRenderer.invoke("jarvis:voice-transcribe", audio, language),
  speak: (text, options = {}) => ipcRenderer.invoke("jarvis:voice-speak", text, options),
  geminiStart: () => ipcRenderer.invoke("jarvis:gemini-start"),
  geminiStop: () => ipcRenderer.invoke("jarvis:gemini-stop"),
  geminiAudio: (audio) => ipcRenderer.send("jarvis:gemini-audio", audio),
  interruptSpeech: () => ipcRenderer.invoke("jarvis:voice-interrupt"),
  duckAudio: () => ipcRenderer.invoke("jarvis:media-duck"),
  restoreAudio: () => ipcRenderer.invoke("jarvis:media-restore"),
  getMediaState: () => ipcRenderer.invoke("jarvis:media-state"),
  getAIStatus: () => ipcRenderer.invoke("jarvis:ai-status"),
  setVoiceState: (state, detail) => ipcRenderer.send("jarvis:voice-state", { state, detail }),
  getWorkspace: () => ipcRenderer.invoke("jarvis:workspace"),
  setWindowMode: (mode) => ipcRenderer.invoke("jarvis:window-mode", mode),
  chooseWorkspace: () => ipcRenderer.invoke("jarvis:choose-workspace"),
  onVoiceAction: (listener) => {
    const handler = (_event, action) => listener(action);
    ipcRenderer.on("jarvis:voice-action", handler);
    return () => ipcRenderer.removeListener("jarvis:voice-action", handler);
  },
  onAssistantDelta: (listener) => {
    const handler = (_event, update) => listener(update);
    ipcRenderer.on("jarvis:assistant-delta", handler);
    return () => ipcRenderer.removeListener("jarvis:assistant-delta", handler);
  },
  onVoiceState: (listener) => {
    const handler = (_event, state) => listener(state);
    ipcRenderer.on("jarvis:voice-state", handler);
    return () => ipcRenderer.removeListener("jarvis:voice-state", handler);
  },
  onGeminiEvent: (listener) => {
    const handler = (_event, update) => listener(update);
    ipcRenderer.on("jarvis:gemini-event", handler);
    return () => ipcRenderer.removeListener("jarvis:gemini-event", handler);
  },
  onTaskEvent: (listener) => {
    const handler = (_event, task) => listener(task);
    ipcRenderer.on("jarvis:task-event", handler);
    return () => ipcRenderer.removeListener("jarvis:task-event", handler);
  },
});
