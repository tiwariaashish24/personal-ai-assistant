const fs = require("node:fs");
const path = require("node:path");

const root = __dirname;
const html = fs.readFileSync(path.join(root, "index.html"), "utf8");
const body = html.match(/<body[^>]*>([\s\S]*?)<\/body>/i)?.[1];
if (body === undefined) {
  throw new Error("Could not find the JARVIS UI body in index.html.");
}

const writeFile = (relativePath, contents) => {
  const target = path.join(root, relativePath);
  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.writeFileSync(target, contents);
};

writeFile("app/legacy-markup.ts", `export const legacyMarkup = ${JSON.stringify(body)};\n`);

for (const file of ["voice-core.js", "renderer.js", "fx.js", "voice-capture-worklet.js"]) {
  fs.copyFileSync(path.join(root, file), path.join(root, "public", file));
}
for (const file of ["index.global.js", "shapes.global.js"]) {
  const target = path.join(root, "public", "vendor", "glowdots", file);
  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.copyFileSync(path.join(root, "vendor", "glowdots", file), target);
}
