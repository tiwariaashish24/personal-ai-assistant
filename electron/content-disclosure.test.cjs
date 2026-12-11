const test = require("node:test");
const assert = require("node:assert/strict");
const { mayExposePrivateContent } = require("./content-disclosure.cjs");

test("flags requests that can return private application content to Gemini", () => {
  for (const command of [
    "Read my last WhatsApp message",
    "What did he say in the chat?",
    "Can you check my WhatsApp messages?",
    "Get my unread WhatsApp messages",
    "Summarize the conversation",
    "Search WhatsApp messages from Rahul",
    "Show my unread email notifications",
    "What is on my screen?",
    "Tell me what is in the clipboard",
    "Find the document I was editing",
  ]) {
    assert.equal(mayExposePrivateContent(command), true, command);
  }
});

test("does not prompt for actions that do not read private content", () => {
  for (const command of [
    "Open WhatsApp",
    "Turn the volume up",
    "Type hello in Notepad",
    "Send a WhatsApp message to Rahul saying I am late",
    "",
    null,
  ]) {
    assert.equal(mayExposePrivateContent(command), false, String(command));
  }
});
