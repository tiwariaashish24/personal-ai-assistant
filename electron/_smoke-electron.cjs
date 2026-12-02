const { app, BrowserWindow, nativeImage } = require("electron");
const fs = require("node:fs");

app.whenReady().then(() => {
  const win = new BrowserWindow({
    width: 1280,
    height: 800,
    show: false,
    webPreferences: { sandbox: true },
  });
  const messages = [];
  win.webContents.on("console-message", (event) => {
    if (event.level >= 2) messages.push(`[console] ${event.message}`);
  });
  win.webContents.on("render-process-gone", (event, details) => {
    messages.push(`[render-gone] ${details.reason}`);
  });
  win.loadFile(require("path").join(__dirname, "index.html"));
  setTimeout(() => {
    win.webContents.executeJavaScript(`({
      fxNebula: document.body.classList.contains("fx-nebula"),
      fxUnavailable: document.body.classList.contains("fx-unavailable"),
      canvas: !!document.getElementById("fx-nebula"),
    })`).then((info) => {
      console.log("STATE:", JSON.stringify(info));
      console.log("ERRORS:", messages.length ? messages.slice(0, 25).join("\n") : "none");
      win.capturePage().then((img) => {
        const file = require("path").join(__dirname, "smoke-nebula.png");
        fs.writeFileSync(file, img.toPNG());
        const bmp = nativeImage.createFromPath(file).getBitmap();
        const { width, height } = nativeImage.createFromPath(file).getSize();
        let lit = 0, gold = 0, cyan = 0, total = 0;
        for (let i = 0; i < bmp.length; i += 4 * 97) {
          const b = bmp[i], g = bmp[i + 1], r = bmp[i + 2];
          const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;
          total += 1;
          if (lum > 30) lit += 1;
          if (r > 120 && g > 60 && b < 90) gold += 1;
          if (b > 120 && g > 100 && r < 120) cyan += 1;
        }
        console.log(`PIXELS sampled=${total} lit=${lit} gold=${gold} cyan=${cyan}`);
        app.exit(0);
      });
    }).catch((e) => { console.log("EVAL FAIL", e.message); app.exit(1); });
  }, 7000);
});
