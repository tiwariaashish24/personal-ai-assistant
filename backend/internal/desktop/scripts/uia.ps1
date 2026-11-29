# JARVIS desktop automation helper.
# Driven by Go via: powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass
#   -File uia.ps1 -App whatsapp|outlook -Action <action>
# Parameters are passed as a JSON object in the JARVIS_UIA_PARAMS env var.
# Always prints exactly one JSON object on stdout: { ok, error?, ...data }.

param(
  [Parameter(Mandatory = $true)][string]$App,
  [Parameter(Mandatory = $true)][string]$Action
)

$ErrorActionPreference = 'Stop'
$script:Response = @{ ok = $true }

function Write-Response {
  $script:Response | ConvertTo-Json -Depth 8 -Compress
}

try {
  Add-Type -AssemblyName UIAutomationClient -ErrorAction SilentlyContinue
  Add-Type -AssemblyName UIAutomationTypes -ErrorAction SilentlyContinue
  Add-Type -AssemblyName System.Windows.Forms -ErrorAction SilentlyContinue
  Add-Type -AssemblyName System.Drawing -ErrorAction SilentlyContinue
} catch {
  $script:Response = @{ ok = $false; error = "UI Automation assemblies unavailable: $($_.Exception.Message)" }
  Write-Response
  exit 0
}

Add-Type @"
using System;
using System.Runtime.InteropServices;
public static class JarvisMouse {
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint flags, uint dx, uint dy, uint data, IntPtr extra);
  public static void Click(int x, int y) {
    SetCursorPos(x, y);
    System.Threading.Thread.Sleep(60);
    mouse_event(0x0002, 0, 0, 0, IntPtr.Zero);
    System.Threading.Thread.Sleep(40);
    mouse_event(0x0004, 0, 0, 0, IntPtr.Zero);
  }
}
"@

$AE = [System.Windows.Automation.AutomationElement]
$TS = [System.Windows.Automation.TreeScope]
$CT = [System.Windows.Automation.ControlType]

$script:Params = @{}
if ($env:JARVIS_UIA_PARAMS) {
  try { $script:Params = $env:JARVIS_UIA_PARAMS | ConvertFrom-Json } catch { $script:Params = @{} }
}

function Get-Param($name, $default = $null) {
  if ($script:Params -is [System.Collections.IDictionary]) {
    if ($script:Params.ContainsKey($name)) { return $script:Params[$name] }
  } else {
    $prop = $script:Params.PSObject.Properties[$name]
    if ($prop) { return $prop.Value }
  }
  return $default
}

function Get-Window($pattern) {
  $root = $AE::RootElement
  $windows = $root.FindAll($TS::Children, [System.Windows.Automation.Condition]::TrueCondition)
  foreach ($w in $windows) {
    try {
      if ($w.Current.ControlType -eq $CT::Window -and $w.Current.Name -match $pattern) {
        return $w
      }
    } catch {}
  }
  return $null
}

function Find-Window($pattern, [int]$timeoutMs = 0) {
  $deadline = (Get-Date).AddMilliseconds($timeoutMs)
  do {
    $w = Get-Window $pattern
    if ($w) { return $w }
    if ($timeoutMs -le 0) { break }
    Start-Sleep -Milliseconds 400
  } while ((Get-Date) -lt $deadline)
  return $null
}

function Get-Elements($root, $controlType, $namePattern, [int]$max = 400) {
  $results = New-Object System.Collections.ArrayList
  if (-not $root) { return $results }
  try {
    $all = $root.FindAll($TS::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
  } catch { return $results }
  $count = 0
  foreach ($el in $all) {
    if ($count -ge $max) { break }
    $count++
    try {
      if ($controlType -and $el.Current.ControlType -ne $controlType) { continue }
      if ($namePattern -and $el.Current.Name -notmatch $namePattern) { continue }
      [void]$results.Add($el)
    } catch {}
  }
  return $results
}

function Get-ElementValue($el) {
  try {
    $pattern = $el.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern)
    if ($pattern -and $pattern.Current.Value) { return [string]$pattern.Current.Value }
  } catch {}
  try { return [string]$el.Current.Name } catch {}
  return ""
}

function Get-Rect($el) {
  try { return $el.Current.BoundingRectangle } catch { return $null }
}

function Invoke-Element($el) {
  try {
    $pattern = $el.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern)
    if ($pattern) { $pattern.Invoke(); return $true }
  } catch {}
  $rect = Get-Rect $el
  if ($rect -and $rect.Width -gt 0 -and $rect.Height -gt 0) {
    try {
      [JarvisMouse]::Click([int]($rect.X + $rect.Width / 2), [int]($rect.Y + $rect.Height / 2))
      return $true
    } catch {}
  }
  try { $el.SetFocus(); Start-Sleep -Milliseconds 100; [System.Windows.Forms.SendKeys]::SendWait("{ENTER}"); return $true } catch {}
  return $false
}

function Send-Text($text) {
  if ($null -eq $text) { return }
  $text = [string]$text
  if ($text.Length -eq 0) { return }
  Set-Clipboard -Value $text
  Start-Sleep -Milliseconds 120
  [System.Windows.Forms.SendKeys]::SendWait("^v")
  Start-Sleep -Milliseconds 150
}

function Focus-AndType($el, $text) {
  try { $el.SetFocus() } catch {}
  Start-Sleep -Milliseconds 150
  [System.Windows.Forms.SendKeys]::SendWait("^a")
  Start-Sleep -Milliseconds 60
  Send-Text $text
}

function Wait-ForWindow($pattern, [int]$timeoutMs = 8000) {
  return Find-Window $pattern $timeoutMs
}

# ---------- shared app launchers ----------

function Start-WhatsApp {
  $aumids = @(
    '5319275A.WhatsAppDesktop_cv1g1gvanyjgm!App',
    '5319275A.WhatsAppDesktop_cv1g1gvanyjgm!WhatsApp',
    'WhatsApp.WhatsAppDesktop!App'
  )
  foreach ($id in $aumids) {
    try {
      Start-Process "explorer.exe" -ArgumentList "shell:AppsFolder\$id" -ErrorAction Stop
      return $true
    } catch {}
  }
  try {
    $app = Get-StartApps -ErrorAction Stop | Where-Object { $_.Name -match 'WhatsApp' } | Select-Object -First 1
    if ($app) {
      Start-Process "shell:AppsFolder\$($app.AppID)"
      return $true
    }
  } catch {}
  return $false
}

function Start-Outlook {
  $candidates = @(
    "$env:ProgramFiles\Microsoft Office\root\Office16\OUTLOOK.EXE",
    "${env:ProgramFiles(x86)}\Microsoft Office\root\Office16\OUTLOOK.EXE",
    "$env:LOCALAPPDATA\Microsoft\WindowsApps\OUTLOOK.EXE",
    'OUTLOOK.EXE'
  )
  foreach ($candidate in $candidates) {
    try {
      if ($candidate -eq 'OUTLOOK.EXE') {
        $cmd = Get-Command OUTLOOK.EXE -ErrorAction Stop
        Start-Process $cmd.Source
      } else {
        if (-not (Test-Path $candidate)) { continue }
        Start-Process $candidate
      }
      return $true
    } catch {}
  }
  try {
    $app = Get-StartApps -ErrorAction Stop | Where-Object { $_.Name -match 'Outlook' } | Select-Object -First 1
    if ($app) {
      Start-Process "shell:AppsFolder\$($app.AppID)"
      return $true
    }
  } catch {}
  return $false
}

# ---------- WhatsApp ----------

function Get-WhatsAppWindow { return Find-Window 'WhatsApp' 0 }

function Find-ChatSearchBox($win) {
  $edits = Get-Elements $win $CT::Edit $null
  $best = $null
  $bestY = [double]::MaxValue
  foreach ($el in $edits) {
    $rect = Get-Rect $el
    if (-not $rect -or $rect.Height -le 0) { continue }
    if ($rect.Y -lt $bestY -and $rect.Y -lt 400) {
      $name = ""
      try { $name = $el.Current.Name } catch {}
      if ($name -match 'message|type a|search' -or $best -eq $null) {
        $best = $el
        $bestY = $rect.Y
      }
    }
  }
  if (-not $best -and $edits.Count -gt 0) { $best = $edits[0] }
  return $best
}

function Find-MessageBox($win) {
  $edits = Get-Elements $win $CT::Edit $null
  $best = $null
  $bestY = -1.0
  foreach ($el in $edits) {
    $rect = Get-Rect $el
    if (-not $rect -or $rect.Height -le 0) { continue }
    $name = ""
    try { $name = $el.Current.Name } catch {}
    if ($name -match 'message|type a') {
      if ($rect.Y -gt $bestY) { $best = $el; $bestY = $rect.Y }
      continue
    }
    if ($rect.Y -gt $bestY -and $rect.Y -gt 300) { $best = $el; $bestY = $rect.Y }
  }
  if (-not $best -and $edits.Count -gt 0) { $best = $edits[$edits.Count - 1] }
  return $best
}

function Open-WhatsAppChat($contact) {
  if ([string]::IsNullOrWhiteSpace($contact)) { return $true }
  $win = Get-WhatsAppWindow
  if (-not $win) { throw "WhatsApp window is not open; run the open action first or restore WhatsApp from the system tray" }
  $box = Find-ChatSearchBox $win
  if (-not $box) { throw "Could not locate the WhatsApp search box" }
  try { $box.SetFocus() } catch {}
  Start-Sleep -Milliseconds 200
  [System.Windows.Forms.SendKeys]::SendWait("^a")
  Start-Sleep -Milliseconds 80
  Send-Text $contact
  Start-Sleep -Milliseconds 1200
  [System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
  Start-Sleep -Milliseconds 900
  return $true
}

function Send-WhatsAppText($body) {
  $win = Get-WhatsAppWindow
  if (-not $win) { throw "WhatsApp window is not open; run the open action first or restore WhatsApp from the system tray" }
  $box = Find-MessageBox $win
  if (-not $box) { throw "Could not locate the WhatsApp message box" }
  try { $box.SetFocus() } catch {}
  Start-Sleep -Milliseconds 200
  Send-Text $body
  Start-Sleep -Milliseconds 250
  [System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
  Start-Sleep -Milliseconds 400
  return $true
}

function Get-WhatsAppMessages($limit) {
  $win = Get-WhatsAppWindow
  if (-not $win) { throw "WhatsApp window is not open; run the open action first or restore WhatsApp from the system tray" }
  $messages = New-Object System.Collections.ArrayList
  $texts = Get-Elements $win $CT::Text $null 800
  $chrome = 'WhatsApp|Search or start|Type a message|Attach|Voice call|Video call|Menu|Archive|Pinned|Muted|Unread'
  foreach ($el in $texts) {
    $value = ""
    try { $value = Get-ElementValue $el } catch {}
    $value = ($value -replace '\s+', ' ').Trim()
    if ($value.Length -lt 1 -or $value.Length -gt 2000) { continue }
    if ($value -match $chrome) { continue }
    if ($value -match '^\d{1,2}:\d{2}\s*(AM|PM)?$' -or $value -match '^\d{1,2}/\d{1,2}/\d{2,4}$') { continue }
    $rect = Get-Rect $el
    $outgoing = $false
  if ($rect) {
      $winRect = Get-Rect $win
      if ($winRect -and ($rect.X + $rect.Width / 2) -gt ($winRect.X + $winRect.Width * 0.55)) { $outgoing = $true }
    }
    [void]$messages.Add(@{ body = $value; outgoing = $outgoing })
    if ($messages.Count -ge [int]$limit * 3) { break }
  }
  $tail = @()
  if ($messages.Count -gt [int]$limit) { $tail = $messages[$messages.Count - [int]$limit..($messages.Count - 1)] }
  else { $tail = @($messages) }
  return @($tail)
}

function Get-WhatsAppNotifications {
  $win = Get-WhatsAppWindow
  if (-not $win) { return @() }
  $notifications = New-Object System.Collections.ArrayList
  $items = Get-Elements $win $CT::ListItem $null 600
  $seen = @{}
  foreach ($item in $items) {
    $name = ""
    try { $name = $item.Current.Name } catch {}
    if (-not $name) { continue }
    $name = ($name -replace '\s+', ' ').Trim()
    if ($name.Length -lt 3) { continue }
    # Chat list rows often embed unread counts/badges in child text.
    $unread = 0
    $children = Get-Elements $item $null $null 20
    $preview = ""
    foreach ($child in $children) {
      $cv = ""
      try { $cv = (Get-ElementValue $child -replace '\s+', ' ').Trim() } catch {}
      if ($cv -match '^\d{1,3}$') { $unread = [Math]::Max($unread, [int]$cv) }
      if ($cv -match 'unread') { $unread = [Math]::Max($unread, 1) }
      if (-not $preview -and $cv -and $cv -ne $name -and $cv.Length -gt 2 -and $cv -notmatch '^\d{1,2}:\d{2}') {
        $preview = $cv
      }
    }
    if ($name -match 'unread' -or $unread -gt 0) {
      $contact = ($name -split "`n|\r")[0]
      if (-not $contact) { $contact = ($name -split '\s{2,}')[0] }
      $key = "$contact|$preview"
      if (-not $seen.ContainsKey($key)) {
        $seen[$key] = $true
        [void]$notifications.Add(@{
          app = 'whatsapp'; contact = $contact; title = $contact
          body = $preview; unread = $unread
        })
      }
    }
  }
  return @($notifications)
}

function Invoke-WhatsAppFileSend($contact, $path) {
  if (-not (Test-Path $path)) { throw "File not found: $path" }
  Open-WhatsAppChat $contact | Out-Null
  $win = Get-WhatsAppWindow
  if (-not $win) { throw "WhatsApp window is not open; run the open action first or restore WhatsApp from the system tray" }
  $attach = $null
  $buttons = Get-Elements $win $CT::Button $null 300
  foreach ($b in $buttons) {
    $bn = ""
    try { $bn = $b.Current.Name } catch {}
    if ($bn -match '(?i)attach|clip') { $attach = $b; break }
  }
  if (-not $attach) { throw "Could not find the WhatsApp attach button" }
  Invoke-Element $attach | Out-Null
  Start-Sleep -Milliseconds 900
  # Menu: prefer "Document", otherwise first menu item.
  $doc = $null
  $items = Get-Elements $win $CT::MenuItem $null 100
  foreach ($m in $items) {
    $mn = ""
    try { $mn = $m.Current.Name } catch {}
    if ($mn -match '(?i)document') { $doc = $m; break }
  }
  if (-not $doc -and $items.Count -gt 0) { $doc = $items[0] }
  if ($doc) { Invoke-Element $doc | Out-Null; Start-Sleep -Milliseconds 1200 }
  # File-open dialog: type the full path and confirm.
  $dialog = Find-Window '(?i)(open|select|choose|whatsapp)' 4000
  if (-not $dialog) { throw "File picker dialog did not appear" }
  $edits = Get-Elements $dialog $CT::Edit $null 50
  $nameEdit = $null
  foreach ($e in $edits) {
    $en = ""
    try { $en = $e.Current.Name } catch {}
    if ($en -match '(?i)file name|filename') { $nameEdit = $e; break }
  }
  if (-not $nameEdit -and $edits.Count -gt 0) { $nameEdit = $edits[$edits.Count - 1] }
  if (-not $nameEdit) { throw "Could not locate the file name field" }
  Focus-AndType $nameEdit $path | Out-Null
  Start-Sleep -Milliseconds 300
  [System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
  Start-Sleep -Milliseconds 1500
  # Caption/preview: press Enter to send, then try the send button as fallback.
  [System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
  Start-Sleep -Milliseconds 500
  $win2 = Get-WhatsAppWindow
  if ($win2) {
    $sendBtn = $null
    foreach ($b in (Get-Elements $win2 $CT::Button $null 300)) {
      $bn = ""
      try { $bn = $b.Current.Name } catch {}
      if ($bn -match '(?i)^send$|send message') { $sendBtn = $b; break }
    }
    if ($sendBtn) { Invoke-Element $sendBtn | Out-Null }
  }
  return $true
}

function Invoke-WhatsAppCall($contact, $video) {
  Open-WhatsAppChat $contact | Out-Null
  $win = Get-WhatsAppWindow
  if (-not $win) { throw "WhatsApp window is not open; run the open action first or restore WhatsApp from the system tray" }
  $pattern = if ($video) { '(?i)video call' } else { '(?i)(voice|audio|phone)?\s*call' }
  $button = $null
  foreach ($b in (Get-Elements $win $CT::Button $null 400)) {
    $bn = ""
    try { $bn = $b.Current.Name } catch {}
    if ($bn -match $pattern) { $button = $b; break }
  }
  if (-not $button) { throw "Could not find the WhatsApp call button" }
  Invoke-Element $button | Out-Null
  return $true
}

# ---------- Outlook ----------

function Get-OutlookWindow { return Find-Window '(?i)outlook|inbox' 0 }

function Get-OutlookMessages($limit) {
  $win = Get-OutlookWindow
  if (-not $win) { throw "Outlook window is not open; run the open action first" }
  $messages = New-Object System.Collections.ArrayList
  $items = Get-Elements $win $CT::ListItem $null 800
  foreach ($item in $items) {
    $name = ""
    try { $name = ($item.Current.Name -replace '\s+', ' ').Trim() } catch {}
    if ($name.Length -lt 3 -or $name.Length -gt 500) { continue }
    # Skip navigation/ribbon rows.
    if ($name -match '(?i)^(file|home|send|folder|view|help|new|reply|forward|delete|junk|archive)') { continue }
    [void]$messages.Add(@{ body = $name })
    if ($messages.Count -ge [int]$limit) { break }
  }
  return @($messages)
}

function Focus-OutlookSearch($win) {
  $edits = Get-Elements $win $CT::Edit $null 200
  foreach ($el in $edits) {
    $en = ""
    try { $en = $el.Current.Name } catch {}
    if ($en -match '(?i)search|instant') {
      try { $el.SetFocus() } catch {}
      return $true
    }
  }
  # Fallback: topmost edit in the window.
  $best = $null; $bestY = [double]::MaxValue
  foreach ($el in $edits) {
    $rect = Get-Rect $el
    if ($rect -and $rect.Y -lt $bestY) { $best = $el; $bestY = $rect.Y }
  }
  if ($best) { try { $best.SetFocus() } catch {}; return $true }
  return $false
}

function Invoke-OutlookSearch($query, $limit) {
  $win = Get-OutlookWindow
  if (-not $win) { throw "Outlook window is not open; run the open action first" }
  if (-not (Focus-OutlookSearch $win)) { throw "Could not locate the Outlook search box" }
  Start-Sleep -Milliseconds 300
  [System.Windows.Forms.SendKeys]::SendWait("^a")
  Send-Text $query
  Start-Sleep -Milliseconds 400
  [System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
  Start-Sleep -Milliseconds 1800
  return Get-OutlookMessages $limit
}

function Invoke-OutlookCompose($to, $subject, $body) {
  $win = Get-OutlookWindow
  if (-not $win) { throw "Outlook window is not open; run the open action first" }
  # Prefer the "New Email" button; fall back to Ctrl+N.
  $clicked = $false
  foreach ($b in (Get-Elements $win $CT::Button $null 400)) {
    $bn = ""
    try { $bn = $b.Current.Name } catch {}
    if ($bn -match '(?i)new (e-?mail|mail|message)') { $clicked = Invoke-Element $b; break }
  }
  if (-not $clicked) { [System.Windows.Forms.SendKeys]::SendWait("^n"); Start-Sleep -Milliseconds 1200 }
  $compose = Wait-ForWindow '(?i)(message|compose|new email|untitled)' 8000
  if (-not $compose) { $compose = Get-OutlookWindow }
  if (-not $compose) { throw "Could not open a new Outlook message window" }
  Start-Sleep -Milliseconds 800

  function Set-OutlookField($composeWin, $pattern, $text) {
    foreach ($el in (Get-Elements $composeWin $CT::Edit $null 200)) {
      $en = ""
      try { $en = $el.Current.Name } catch {}
      if ($en -match $pattern) { Focus-AndType $el $text; return $true }
    }
    return $false
  }

  if (-not (Set-OutlookField $compose '(?i)^to$|recipient' $to)) { throw "Could not locate the To field" }
  Set-OutlookField $compose '(?i)^subject' $subject | Out-Null
  # Body: largest edit area.
  $bodyEl = $null; $bestArea = -1.0
  foreach ($el in (Get-Elements $compose $CT::Edit $null 200)) {
    $rect = Get-Rect $el
    if ($rect -and ($rect.Width * $rect.Height) -gt $bestArea) { $bodyEl = $el; $bestArea = $rect.Width * $rect.Height }
  }
  if (-not $bodyEl) { throw "Could not locate the message body" }
  try { $bodyEl.SetFocus() } catch {}
  Start-Sleep -Milliseconds 200
  Send-Text $body
  Start-Sleep -Milliseconds 400
  [System.Windows.Forms.SendKeys]::SendWait("^({ENTER})")
  Start-Sleep -Milliseconds 800
  return $true
}

function Invoke-OutlookReply($body) {
  $win = Get-OutlookWindow
  if (-not $win) { throw "Outlook window is not open; run the open action first" }
  $replyBtn = $null
  foreach ($b in (Get-Elements $win $CT::Button $null 400)) {
    $bn = ""
    try { $bn = $b.Current.Name } catch {}
    if ($bn -match '(?i)^reply$|reply all') { $replyBtn = $b; break }
  }
  if (-not $replyBtn) {
    # Keyboard fallback: Ctrl+R replies to the selected message.
    [System.Windows.Forms.SendKeys]::SendWait("^r")
    Start-Sleep -Milliseconds 1500
  } else {
    Invoke-Element $replyBtn | Out-Null
    Start-Sleep -Milliseconds 1500
  }
  $compose = Wait-ForWindow '(?i)(message|compose|reply)' 8000
  if (-not $compose) { $compose = Get-OutlookWindow }
  $bodyEl = $null; $bestArea = -1.0
  foreach ($el in (Get-Elements $compose $CT::Edit $null 300)) {
    $rect = Get-Rect $el
    if ($rect -and ($rect.Width * $rect.Height) -gt $bestArea) { $bodyEl = $el; $bestArea = $rect.Width * $rect.Height }
  }
  if ($bodyEl) {
    try { $bodyEl.SetFocus() } catch {}
    Start-Sleep -Milliseconds 200
    Send-Text $body
    Start-Sleep -Milliseconds 400
  }
  [System.Windows.Forms.SendKeys]::SendWait("^({ENTER})")
  Start-Sleep -Milliseconds 800
  return $true
}

function Get-OutlookNotifications {
  # Outlook unread mail surfaces as items; use Instant Search "unread:yes".
  try {
    $msgs = Invoke-OutlookSearch 'unread:yes' 10
    $notifications = New-Object System.Collections.ArrayList
    foreach ($m in $msgs) {
      [void]$notifications.Add(@{
        app = 'outlook'; title = [string]$m.body; body = ''; unread = 1
      })
    }
    return @($notifications)
  } catch { return @() }
}

# ---------- dispatch ----------

try {
  $app = "$App".ToLowerInvariant()
  if ($app -eq 'whatsapp') {
    switch ($Action) {
      'open' {
        if (-not (Start-WhatsApp)) { throw "Could not find WhatsApp Desktop; install it from the Microsoft Store" }
        $win = Wait-ForWindow 'WhatsApp' 8000
        if (-not $win) {
          # The app may already be running minimized to the tray; relaunch to restore its window.
          Start-WhatsApp | Out-Null
          $win = Wait-ForWindow 'WhatsApp' 8000
        }
        $script:Response.running = $true
        $script:Response.window = [bool]$win
        if (-not $win) { $script:Response.note = "its window is hidden (possibly in the system tray)." }
      }
      'status' {
        $win = Get-WhatsAppWindow
        $proc = Get-Process WhatsApp.Root -ErrorAction SilentlyContinue
        $script:Response.running = [bool]($win -or $proc)
        $script:Response.visible = [bool]$win
        if ($win) { $script:Response.window = $win.Current.Name }
        elseif ($proc) { $script:Response.note = "its window is hidden (possibly in the system tray)." }
      }
      'search' {
        $contact = [string](Get-Param 'contact')
        if (-not $contact) { throw "contact is required" }
        Open-WhatsAppChat $contact | Out-Null
        $script:Response.chat = $contact
      }
      'read' {
        $limit = [int](Get-Param 'limit' 20)
        if ($limit -lt 1) { $limit = 20 }; if ($limit -gt 100) { $limit = 100 }
        $script:Response.messages = @(Get-WhatsAppMessages $limit)
      }
      'send' {
        $body = [string](Get-Param 'body')
        if (-not $body) { throw "body is required" }
        $contact = [string](Get-Param 'contact')
        if ($contact) { Open-WhatsAppChat $contact | Out-Null }
        Send-WhatsAppText $body | Out-Null
        $script:Response.sent = $true
      }
      'reply' {
        $body = [string](Get-Param 'body')
        if (-not $body) { throw "body is required" }
        Send-WhatsAppText $body | Out-Null
        $script:Response.sent = $true
      }
      'send_file' {
        $path = [string](Get-Param 'path')
        if (-not $path) { throw "path is required" }
        $contact = [string](Get-Param 'contact')
        Invoke-WhatsAppFileSend $contact $path | Out-Null
        $script:Response.sent = $true
      }
      'call' {
        $contact = [string](Get-Param 'contact')
        $video = [bool](Get-Param 'video' $false)
        Invoke-WhatsAppCall $contact $video | Out-Null
        $script:Response.calling = $true
      }
      'notifications' {
        $script:Response.notifications = @(Get-WhatsAppNotifications)
      }
      default { throw "unsupported WhatsApp action: $Action" }
    }
  } elseif ($app -eq 'outlook') {
    switch ($Action) {
      'open' {
        if (-not (Start-Outlook)) { throw "Could not find Outlook; install Microsoft Outlook desktop" }
        $win = Wait-ForWindow '(?i)outlook|inbox' 10000
        if (-not $win) {
          Start-Outlook | Out-Null
          $win = Wait-ForWindow '(?i)outlook|inbox' 8000
        }
        $script:Response.running = $true
        $script:Response.window = [bool]$win
      }
      'status' {
        $win = Get-OutlookWindow
        $proc = Get-Process OUTLOOK -ErrorAction SilentlyContinue
        $script:Response.running = [bool]($win -or $proc)
        $script:Response.visible = [bool]$win
        if ($win) { $script:Response.window = $win.Current.Name }
        elseif ($proc) { $script:Response.note = "its window is hidden." }
      }
      'read' {
        $limit = [int](Get-Param 'limit' 20)
        if ($limit -lt 1) { $limit = 20 }; if ($limit -gt 100) { $limit = 100 }
        $script:Response.messages = @(Get-OutlookMessages $limit)
      }
      'search' {
        $query = [string](Get-Param 'query')
        if (-not $query) { throw "query is required" }
        $limit = [int](Get-Param 'limit' 20)
        if ($limit -lt 1) { $limit = 20 }; if ($limit -gt 100) { $limit = 100 }
        $script:Response.messages = @(Invoke-OutlookSearch $query $limit)
      }
      'unread' {
        $script:Response.messages = @(Invoke-OutlookSearch 'unread:yes' 20)
      }
      'compose' {
        $to = [string](Get-Param 'to')
        $subject = [string](Get-Param 'subject')
        $body = [string](Get-Param 'body')
        if (-not $to -or -not $subject -or -not $body) { throw "to, subject, and body are required" }
        Invoke-OutlookCompose $to $subject $body | Out-Null
        $script:Response.sent = $true
      }
      'reply' {
        $body = [string](Get-Param 'body')
        if (-not $body) { throw "body is required" }
        Invoke-OutlookReply $body | Out-Null
        $script:Response.sent = $true
      }
      'notifications' {
        $script:Response.notifications = @(Get-OutlookNotifications)
      }
      default { throw "unsupported Outlook action: $Action" }
    }
  } else {
    throw "unsupported app: $App"
  }
} catch {
  $script:Response = @{ ok = $false; error = $_.Exception.Message }
}

Write-Response
