package engine

import "strings"

type toolCapability string

const (
	capabilityDesktop       toolCapability = "desktop"
	capabilityScreen        toolCapability = "screen"
	capabilityFiles         toolCapability = "files"
	capabilityCommunication toolCapability = "communication"
	capabilityMedia         toolCapability = "media"
	capabilityBrowser       toolCapability = "browser"
	capabilitySystem        toolCapability = "system"
	capabilityReminders     toolCapability = "reminders"
	capabilityPermissions   toolCapability = "permissions"
)

// selectAIToolsForInput gives the provider only tools that match an explicit
// desktop or service capability in the request. Ordinary conversation uses no
// tools, which avoids unnecessary latency and repeated tool-call loops.
func selectAIToolsForInput(input string) []chatTool {
	capabilities := inferToolCapabilities(input)
	if len(capabilities) == 0 {
		return nil
	}
	selected := make([]chatTool, 0, len(aiTools))
	for _, tool := range aiTools {
		for _, capability := range capabilitiesForTool(tool.Function.Name) {
			if capabilities[capability] {
				selected = append(selected, tool)
				break
			}
		}
	}
	return selected
}

func inferToolCapabilities(input string) map[toolCapability]bool {
	text := strings.ToLower(strings.TrimSpace(input))
	if text == "" {
		return nil
	}
	caps := make(map[toolCapability]bool)
	add := func(capability toolCapability, terms ...string) {
		for _, term := range terms {
			if strings.Contains(text, term) {
				caps[capability] = true
				return
			}
		}
	}

	add(capabilityScreen, "screen", "desktop", "visible on", "selected text", "button", "input field", "textbox", "search bar", "form", "field", "click", "right-click", "double-click", "middle-click", "drag", "mouse", "cursor", "type in", "fill ", "submit", "scroll", "highlight", "par click", "likho", "bharo", "dabao", "neeche", "niche", "upar", "daaye", "baaye")
	add(capabilityDesktop, "open app", "open the app", "open it in", "open in vscode", "launch ", "close app", "close the app", "switch to", "minimize", "maximize", "restore window", "focus window", "manage window")
	add(capabilityFiles, " file", "file.", "folder", "directory", "document", "workspace", "rename ", "copy file", "move file", "save ", "save to", "write to", "create project", "react", ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".csv", ".ppt", ".pptx", ".txt", ".md")
	add(capabilityCommunication, "whatsapp", "sms", "text message", "email", "e-mail", "gmail", "outlook", "calendar", "meeting", "send a message", "reply to", "forward ", "inbox", "contact")
	add(capabilityMedia, "song", "music", "playlist", "spotify", "youtube", "media player", "volume", "pause the", "resume the", "skip track", "next track")
	add(capabilityBrowser, "website", "web page", "webpage", "browser", "http://", "https://", "navigate to", "search the web", "look up online", "find online")
	add(capabilitySystem, "battery", "system status", "system info", "system information", "cpu", "memory usage", "storage space", "running processes", "hardware", "admin status")
	add(capabilityReminders, "remind me", "reminder", "set a reminder", "schedule a reminder")
	add(capabilityPermissions, "permission", "permissions", "allow access", "deny access", "grant access")
	add(capabilitySystem, "shutdown", "restart my computer", "sleep my pc", "lock my computer")
	add(capabilityMedia, "play ", "pause ", "resume ", "stop the music", "turn the volume")
	add(capabilityFiles, "create file", "make a file", "read file", "list files", "delete file", "append to")
	add(capabilityBrowser, "search google", "search online", "google search")
	add(capabilityCommunication, "send ", "reply ", "delete email", "archive email")
	return caps
}

func capabilitiesForTool(name string) []toolCapability {
	switch name {
	case "open_app", "manage_applications":
		return []toolCapability{capabilityDesktop}
	case "ui_automate":
		return []toolCapability{capabilityScreen, capabilityDesktop}
	case "device_control":
		return []toolCapability{capabilitySystem, capabilityMedia, capabilityBrowser, capabilityDesktop}
	case "inspect_desktop", "system_info":
		return []toolCapability{capabilitySystem}
	case "manage_files_advanced", "create_file", "read_file", "list_files", "create_directory", "append_file", "create_react_project":
		return []toolCapability{capabilityFiles}
	case "manage_permissions":
		return []toolCapability{capabilityPermissions}
	case "open_website":
		return []toolCapability{capabilityBrowser}
	case "media_control":
		return []toolCapability{capabilityMedia}
	case "schedule_reminder":
		return []toolCapability{capabilityReminders}
	case "search_gmail", "read_gmail_message", "send_gmail", "reply_gmail", "forward_gmail", "archive_gmail", "trash_gmail", "download_gmail_attachment", "list_google_calendar", "create_google_event", "update_google_event", "delete_google_event", "send_whatsapp", "send_sms", "whatsapp_desktop", "outlook_desktop":
		return []toolCapability{capabilityCommunication}
	default:
		if strings.HasPrefix(name, "browser_") {
			return []toolCapability{capabilityBrowser}
		}
		return nil
	}
}
