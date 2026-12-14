const test = require("node:test");
const assert = require("node:assert/strict");
const { retrieveDocumentEvidence } = require("./document-context.cjs");

test("document retrieval ranks relevant sections and keeps page references", () => {
  const document = {
    name: "manual.pdf",
    sections: [
      { index: 1, page: 1, heading: "Introduction", text: "A general overview of this system." },
      { index: 2, page: 5, heading: "Microphone recovery", text: "The microphone reconnect process retries capture after a disconnected device." },
    ],
    tables: [],
  };
  const evidence = retrieveDocumentEvidence(document, "How does microphone recovery work?");
  assert.equal(evidence[0].location, "page 5; Microphone recovery");
  assert.match(evidence[0].text, /retries capture/u);
});

test("document retrieval includes tables, bounds output, and handles Hindi tokens", () => {
  const document = {
    name: "report.xlsx",
    sections: [],
    pages: [{ number: 1, label: "Sheet Summary", text: "कुल बिक्री और लाभ का सारांश" }],
    tables: [{ index: 1, name: "Sales", rows: [[{ reference: "A1", value: "Month" }, { reference: "B1", value: "Revenue" }]] }],
  };
  const evidence = retrieveDocumentEvidence(document, "बिक्री revenue", { maxChars: 1000, maxEvidence: 2 });
  assert.ok(evidence.some((entry) => entry.text.includes("Revenue")));
  assert.ok(evidence.some((entry) => entry.text.includes("बिक्री")));
  assert.ok(evidence.reduce((sum, entry) => sum + entry.text.length, 0) <= 1000);
  assert.deepEqual(retrieveDocumentEvidence(null, "anything"), []);
});

test("long document sections split into bounded references", () => {
  const evidence = retrieveDocumentEvidence({ name: "large.txt", sections: [{ index: 1, heading: "Chapter", text: "word ".repeat(2000) }] }, "chapter", { maxEvidence: 3, maxChars: 8000 });
  assert.equal(evidence.length, 3);
  assert.match(evidence[1].location, /excerpt/u);
});
