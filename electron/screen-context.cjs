const MAX_TEXT_CHARS = 6000;
const MAX_UI_ELEMENTS = 60;
const MAX_RECENT_CHANGES = 12;

const SENSITIVE_LABELS = /\b(password|passcode|one[- ]?time(?: password| code| pin)?|verification code|authentication code|security code|cvv|cvc|social security number|private key|api key|access token|secret key)\b/i;
const SECRET_ASSIGNMENT = /\b(?:api[_-]?key|access[_-]?token|secret|private[_-]?key)\b\s*[:=]\s*[A-Za-z0-9_./+=-]{12,}/i;
const OTP_WITH_LABEL = /\b(?:one[- ]?time|verification|authentication|security)\s+(?:password|code|pin)\b.{0,40}\b\d{4,8}\b/i;

function normalizeText(value, max = MAX_TEXT_CHARS) {
  return typeof value === "string" ? value.replace(/\u0000/g, "").slice(0, max) : "";
}

function detectSensitiveContent({ visibleText = "", ocrText = "", selectedText = "", windowTitle = "", elements = [] } = {}) {
  const names = Array.isArray(elements)
    ? elements.map((element) => `${element?.name || ""} ${element?.controlType || ""}`).join("\n")
    : "";
  const content = `${windowTitle}\n${names}\n${visibleText}\n${ocrText}\n${selectedText}`;
  const reasons = [];
  if (SENSITIVE_LABELS.test(content)) reasons.push("sensitive-field-label");
  if (OTP_WITH_LABEL.test(content)) reasons.push("authentication-code-pattern");
  if (SECRET_ASSIGNMENT.test(content)) reasons.push("secret-assignment-pattern");
  return { detected: reasons.length > 0, reasons };
}

function sanitizeElements(elements) {
  return (Array.isArray(elements) ? elements : []).slice(0, MAX_UI_ELEMENTS).map((element) => ({
    index: Number.isSafeInteger(element?.index) ? element.index : 0,
    name: normalizeText(element?.name, 300),
    automationId: normalizeText(element?.automationId, 200),
    controlType: normalizeText(element?.controlType, 80),
    x: Number.isFinite(element?.x) ? element.x : 0,
    y: Number.isFinite(element?.y) ? element.y : 0,
    width: Number.isFinite(element?.width) ? element.width : 0,
    height: Number.isFinite(element?.height) ? element.height : 0,
  }));
}

class ScreenContextStore {
  constructor({ now = Date.now } = {}) {
    this.now = now;
    this.revision = 0;
    this.current = this.emptyContext();
    this.recentChanges = [];
  }

  emptyContext() {
    return {
      sourceType: "",
      sourceLabel: "",
      processName: "",
      windowTitle: "",
      hwnd: 0,
      pid: 0,
      monitorId: "",
      captureFallback: false,
      pageOrDocumentTitle: "",
      visibleText: "",
      ocrText: "",
      selectedText: "",
      elements: [],
      currentTask: "",
      previouslySuggestedActions: [],
      sensitiveContentDetected: false,
      sensitiveReasons: [],
      updatedAt: null,
      lastChangeAt: null,
      changeScore: 0,
    };
  }

  update({ source = {}, window = {}, visibleText = "", ocrText = "", selectedText = "", elements = [], change = {} } = {}) {
    const windowTitle = normalizeText(window.title || source.name, 500);
    const visible = normalizeText(visibleText);
    const ocr = normalizeText(ocrText);
    const safeElements = sanitizeElements(elements);
    const sensitivity = detectSensitiveContent({
      windowTitle,
      visibleText: visible,
      ocrText: ocr,
      selectedText: normalizeText(selectedText, 1000),
      elements: safeElements,
    });
    const timestamp = new Date(this.now()).toISOString();
    this.current = {
      ...this.current,
      sourceType: normalizeText(source.type, 32),
      sourceLabel: normalizeText(source.label || source.name, 500),
      processName: normalizeText(window.process, 200),
      windowTitle,
      hwnd: Number.isSafeInteger(window.hwnd) ? window.hwnd : 0,
      pid: Number.isSafeInteger(window.pid) ? window.pid : 0,
      monitorId: normalizeText(source.displayId || window.monitorId || "", 64),
      captureFallback: Boolean(source.fallback),
      pageOrDocumentTitle: windowTitle,
      visibleText: visible,
      ocrText: ocr,
      selectedText: normalizeText(selectedText, 1000),
      elements: safeElements,
      sensitiveContentDetected: sensitivity.detected,
      sensitiveReasons: sensitivity.reasons,
      updatedAt: timestamp,
      lastChangeAt: timestamp,
      changeScore: Number.isFinite(change.score) ? change.score : 0,
    };
    this.revision += 1;
    this.recentChanges.push({
      at: timestamp,
      sourceType: this.current.sourceType,
      sourceLabel: this.current.sourceLabel,
      score: this.current.changeScore,
    });
    if (this.recentChanges.length > MAX_RECENT_CHANGES) {
      this.recentChanges.splice(0, this.recentChanges.length - MAX_RECENT_CHANGES);
    }
    return this.snapshot;
  }

  setCurrentTask(task) {
    this.current.currentTask = normalizeText(task, 500);
    this.current.updatedAt = new Date(this.now()).toISOString();
    return this.snapshot;
  }

  get snapshot() {
    return {
      ...this.current,
      revision: this.revision,
      elements: this.current.elements.map((element) => ({ ...element })),
      previouslySuggestedActions: [...this.current.previouslySuggestedActions],
      sensitiveReasons: [...this.current.sensitiveReasons],
      recentChanges: this.recentChanges.map((change) => ({ ...change })),
    };
  }

  clear() {
    this.current = this.emptyContext();
    this.recentChanges = [];
    this.revision += 1;
  }
}

module.exports = {
  MAX_TEXT_CHARS,
  MAX_UI_ELEMENTS,
  MAX_RECENT_CHANGES,
  detectSensitiveContent,
  sanitizeElements,
  ScreenContextStore,
};
