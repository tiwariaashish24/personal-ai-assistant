const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("lisaGuidanceOverlay", {
  onUpdate: (listener) => {
    if (typeof listener !== "function") return () => {};
    const handler = (_event, update) => listener(update);
    ipcRenderer.on("lisa:guidance-overlay-update", handler);
    return () => ipcRenderer.removeListener("lisa:guidance-overlay-update", handler);
  },
});
