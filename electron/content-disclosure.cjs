const READ_INTENT = /\b(read|show|summari[sz]e|search|find|list|inspect|copy|download|forward|check|review|retrieve|get|look\s+(?:up|at)|what(?:'s|\s+(?:is|did|was|were))|who(?:'s|\s+(?:is|did))|when\s+did|how\s+many|tell\s+me)\b/i;
const PRIVATE_SUBJECT = /\b(whats\s*app|chat|messages?|conversation|unread|notification|email|gmail|outlook|inbox|onenote|notepad|document|file|attachment|clipboard|screen|window|webpage|browser|selected\s+text|contact)\b/i;

function mayExposePrivateContent(command) {
  if (typeof command !== "string" || command.length === 0) return false;
  return READ_INTENT.test(command) && PRIVATE_SUBJECT.test(command);
}

module.exports = { mayExposePrivateContent };
