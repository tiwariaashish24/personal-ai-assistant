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

$win32Code = @"
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;

public static class JarvisMouse {
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint flags, uint dx, uint dy, uint data, IntPtr extra);
  public static void Click(int x, int y) {
    JarvisWin32.MouseClick(x, y, false, false);
  }
}

public static class JarvisWin32 {
  [StructLayout(LayoutKind.Sequential)]
  public struct POINT {
    public int X;
    public int Y;
  }
  public delegate bool EnumWindowsProc(IntPtr hWnd, IntPtr lParam);

  [StructLayout(LayoutKind.Sequential)]
  public struct RECT {
    public int Left, Top, Right, Bottom;
  }

  [StructLayout(LayoutKind.Sequential)]
  public struct MOUSEINPUT {
    public int dx;
    public int dy;
    public uint mouseData;
    public uint dwFlags;
    public uint time;
    public IntPtr dwExtraInfo;
  }

  [StructLayout(LayoutKind.Sequential)]
  public struct KEYBDINPUT {
    public ushort wVk;
    public ushort wScan;
    public uint dwFlags;
    public uint time;
    public IntPtr dwExtraInfo;
  }

  [StructLayout(LayoutKind.Sequential)]
  public struct HARDWAREINPUT {
    public uint uMsg;
    public ushort wParamL;
    public ushort wParamH;
  }

  [StructLayout(LayoutKind.Explicit)]
  public struct INPUTUNION {
    [FieldOffset(0)] public MOUSEINPUT mi;
    [FieldOffset(0)] public KEYBDINPUT ki;
    [FieldOffset(0)] public HARDWAREINPUT hi;
  }

  [StructLayout(LayoutKind.Sequential)]
  public struct INPUT {
    public uint type;
    public INPUTUNION U;
  }

  [DllImport("user32.dll")] public static extern bool EnumWindows(EnumWindowsProc lpEnumFunc, IntPtr lParam);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern int GetWindowTextLength(IntPtr hWnd);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowText(IntPtr hWnd, StringBuilder lpString, int nMaxCount);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint lpdwProcessId);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);
  [DllImport("user32.dll")] public static extern bool BringWindowToTop(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr hWnd, uint Msg, IntPtr wParam, IntPtr lParam);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr hWnd, out RECT lpRect);
  [DllImport("user32.dll")] public static extern bool GetCursorPos(out POINT point);
  [DllImport("user32.dll")] public static extern uint SendInput(uint nInputs, INPUT[] pInputs, int cbSize);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern uint GetCurrentThreadId();
  [DllImport("user32.dll")] public static extern bool AttachThreadInput(uint idAttach, uint idAttachTo, bool fAttach);
  [DllImport("user32.dll")] public static extern IntPtr FindWindow(string lpClassName, string lpWindowName);

  public const uint INPUT_MOUSE = 0;
  public const uint INPUT_KEYBOARD = 1;
  public const uint KEYEVENTF_KEYUP = 0x0002;
  public const uint KEYEVENTF_UNICODE = 0x0004;
  public const uint MOUSEEVENTF_LEFTDOWN = 0x0002;
  public const uint MOUSEEVENTF_LEFTUP = 0x0004;
  public const uint MOUSEEVENTF_RIGHTDOWN = 0x0008;
  public const uint MOUSEEVENTF_RIGHTUP = 0x0010;
  public const uint MOUSEEVENTF_MIDDLEDOWN = 0x0020;
  public const uint MOUSEEVENTF_MIDDLEUP = 0x0040;
  public const uint MOUSEEVENTF_WHEEL = 0x0800;
  public const uint MOUSEEVENTF_HWHEEL = 0x01000;
  public const uint MOUSEEVENTF_MOVE = 0x0001;
  public const uint MOUSEEVENTF_ABSOLUTE = 0x8000;
  public const uint WM_CLOSE = 0x0010;

  static JarvisWin32() {
    try { SetProcessDPIAware(); } catch {}
  }

  public static bool ForceForeground(IntPtr hWnd) {
    if (hWnd == IntPtr.Zero) return false;
    if (IsIconic(hWnd)) ShowWindow(hWnd, 9);
    else ShowWindow(hWnd, 5);
    IntPtr fg = GetForegroundWindow();
    if (fg == hWnd) return true;
    uint pid;
    uint fgThread = fg != IntPtr.Zero ? GetWindowThreadProcessId(fg, out pid) : 0;
    uint targetThread = GetWindowThreadProcessId(hWnd, out pid);
    uint curThread = GetCurrentThreadId();
    bool attachedFg = false, attachedTarget = false;
    try {
      if (fgThread != 0 && fgThread != curThread) attachedFg = AttachThreadInput(curThread, fgThread, true);
      if (targetThread != 0 && targetThread != curThread) attachedTarget = AttachThreadInput(curThread, targetThread, true);
      BringWindowToTop(hWnd);
      return SetForegroundWindow(hWnd);
    } finally {
      if (attachedFg) AttachThreadInput(curThread, fgThread, false);
      if (attachedTarget) AttachThreadInput(curThread, targetThread, false);
    }
  }

  public static void MouseClick(int x, int y, bool rightClick, bool doubleClick) {
    JarvisMouse.SetCursorPos(x, y);
    System.Threading.Thread.Sleep(45);
    uint down = rightClick ? MOUSEEVENTF_RIGHTDOWN : MOUSEEVENTF_LEFTDOWN;
    uint up = rightClick ? MOUSEEVENTF_RIGHTUP : MOUSEEVENTF_LEFTUP;
    INPUT[] inputs = new INPUT[2];
    inputs[0] = new INPUT { type = INPUT_MOUSE };
    inputs[0].U.mi = new MOUSEINPUT { dwFlags = down };
    inputs[1] = new INPUT { type = INPUT_MOUSE };
    inputs[1].U.mi = new MOUSEINPUT { dwFlags = up };
    int sz = Marshal.SizeOf(typeof(INPUT));
    SendInput(2, inputs, sz);
    if (doubleClick && !rightClick) {
      System.Threading.Thread.Sleep(55);
      SendInput(2, inputs, sz);
    }
  }

  public static POINT GetMousePosition() {
    POINT point = new POINT();
    GetCursorPos(out point);
    return point;
  }

  public static void MouseMove(int x, int y) {
    SetCursorPos(x, y);
  }

  public static void MouseClickButton(int x, int y, string button, bool doubleClick) {
    SetCursorPos(x, y);
    System.Threading.Thread.Sleep(45);
    uint down = MOUSEEVENTF_LEFTDOWN;
    uint up = MOUSEEVENTF_LEFTUP;
    if (button == "right") { down = MOUSEEVENTF_RIGHTDOWN; up = MOUSEEVENTF_RIGHTUP; }
    if (button == "middle") { down = MOUSEEVENTF_MIDDLEDOWN; up = MOUSEEVENTF_MIDDLEUP; }
    INPUT[] inputs = new INPUT[2];
    inputs[0] = new INPUT { type = INPUT_MOUSE };
    inputs[0].U.mi = new MOUSEINPUT { dwFlags = down };
    inputs[1] = new INPUT { type = INPUT_MOUSE };
    inputs[1].U.mi = new MOUSEINPUT { dwFlags = up };
    int sz = Marshal.SizeOf(typeof(INPUT));
    SendInput(2, inputs, sz);
    if (doubleClick) {
      System.Threading.Thread.Sleep(55);
      SendInput(2, inputs, sz);
    }
  }

  public static void MouseDrag(int fromX, int fromY, int toX, int toY) {
    SetCursorPos(fromX, fromY);
    System.Threading.Thread.Sleep(45);
    int sz = Marshal.SizeOf(typeof(INPUT));
    INPUT down = new INPUT { type = INPUT_MOUSE };
    down.U.mi = new MOUSEINPUT { dwFlags = MOUSEEVENTF_LEFTDOWN };
    SendInput(1, new INPUT[] { down }, sz);
    System.Threading.Thread.Sleep(45);
    SetCursorPos(toX, toY);
    System.Threading.Thread.Sleep(45);
    INPUT up = new INPUT { type = INPUT_MOUSE };
    up.U.mi = new MOUSEINPUT { dwFlags = MOUSEEVENTF_LEFTUP };
    SendInput(1, new INPUT[] { up }, sz);
  }

  public static void MouseWheel(int delta) {
    INPUT[] inputs = new INPUT[1];
    inputs[0] = new INPUT { type = INPUT_MOUSE };
    inputs[0].U.mi = new MOUSEINPUT { dwFlags = MOUSEEVENTF_WHEEL, mouseData = unchecked((uint)delta) };
    SendInput(1, inputs, Marshal.SizeOf(typeof(INPUT)));
  }

  public static void MouseHorizontalWheel(int delta) {
    INPUT[] inputs = new INPUT[1];
    inputs[0] = new INPUT { type = INPUT_MOUSE };
    inputs[0].U.mi = new MOUSEINPUT { dwFlags = MOUSEEVENTF_HWHEEL, mouseData = unchecked((uint)delta) };
    SendInput(1, inputs, Marshal.SizeOf(typeof(INPUT)));
  }

  public static void SendKeyCombo(ushort[] vks) {
    if (vks == null || vks.Length == 0) return;
    int count = vks.Length * 2;
    INPUT[] inputs = new INPUT[count];
    int idx = 0;
    for (int i = 0; i < vks.Length; i++) {
      inputs[idx] = new INPUT { type = INPUT_KEYBOARD };
      inputs[idx].U.ki = new KEYBDINPUT { wVk = vks[i] };
      idx++;
    }
    for (int i = vks.Length - 1; i >= 0; i--) {
      inputs[idx] = new INPUT { type = INPUT_KEYBOARD };
      inputs[idx].U.ki = new KEYBDINPUT { wVk = vks[i], dwFlags = KEYEVENTF_KEYUP };
      idx++;
    }
    SendInput((uint)count, inputs, Marshal.SizeOf(typeof(INPUT)));
  }

  public static void SendUnicodeText(string text) {
    if (string.IsNullOrEmpty(text)) return;
    var list = new List<INPUT>(text.Length * 2);
    foreach (char c in text) {
      if (c == '\r') continue;
      if (c == '\n') {
        var enterDown = new INPUT { type = INPUT_KEYBOARD };
        enterDown.U.ki = new KEYBDINPUT { wVk = 0x0D };
        var enterUp = new INPUT { type = INPUT_KEYBOARD };
        enterUp.U.ki = new KEYBDINPUT { wVk = 0x0D, dwFlags = KEYEVENTF_KEYUP };
        list.Add(enterDown);
        list.Add(enterUp);
        continue;
      }
      var d = new INPUT { type = INPUT_KEYBOARD };
      d.U.ki = new KEYBDINPUT { wScan = (ushort)c, dwFlags = KEYEVENTF_UNICODE };
      var u = new INPUT { type = INPUT_KEYBOARD };
      u.U.ki = new KEYBDINPUT { wScan = (ushort)c, dwFlags = KEYEVENTF_UNICODE | KEYEVENTF_KEYUP };
      list.Add(d);
      list.Add(u);
    }
    if (list.Count > 0) {
      SendInput((uint)list.Count, list.ToArray(), Marshal.SizeOf(typeof(INPUT)));
    }
  }

  public struct WinEntry {
    public long hwnd;
    public long pid;
    public string title;
    public bool minimized;
    public bool foreground;
    public int x, y, width, height;
  }

  public static List<WinEntry> ListOpenWindows() {
    var list = new List<WinEntry>();
    IntPtr fg = GetForegroundWindow();
    EnumWindows(delegate(IntPtr hWnd, IntPtr lParam) {
      if (!IsWindowVisible(hWnd)) return true;
      int len = GetWindowTextLength(hWnd);
      if (len <= 0) return true;
      var sb = new StringBuilder(len + 1);
      GetWindowText(hWnd, sb, sb.Capacity);
      string title = sb.ToString().Trim();
      if (string.IsNullOrEmpty(title)) return true;
      uint pid = 0;
      GetWindowThreadProcessId(hWnd, out pid);
      RECT r;
      GetWindowRect(hWnd, out r);
      list.Add(new WinEntry {
        hwnd = hWnd.ToInt64(),
        pid = (long)pid,
        title = title,
        minimized = IsIconic(hWnd),
        foreground = (hWnd == fg),
        x = r.Left, y = r.Top,
        width = r.Right - r.Left,
        height = r.Bottom - r.Top
      });
      return true;
    }, IntPtr.Zero);
    return list;
  }
}
"@

$win32CacheDir = Join-Path $env:TEMP 'jarvis-desktop'
if (-not (Test-Path $win32CacheDir)) { New-Item -ItemType Directory -Path $win32CacheDir -Force | Out-Null }
$win32Dll = Join-Path $win32CacheDir 'JarvisWin32_v4.dll'
if (Test-Path $win32Dll) {
  try {
    Add-Type -Path $win32Dll
  } catch {
    Add-Type -TypeDefinition $win32Code
  }
} else {
  try {
    Add-Type -TypeDefinition $win32Code -OutputAssembly $win32Dll
    Add-Type -Path $win32Dll
  } catch {
    Add-Type -TypeDefinition $win32Code
  }
}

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
  try {
    Start-Process "whatsapp:" -ErrorAction Stop
    return $true
  } catch {}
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
  try {
    Start-Process "https://web.whatsapp.com"
    return $true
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

function Get-WhatsAppWindow([bool]$autoLaunch = $false) {
  $win = Find-Window 'WhatsApp' 0
  if (-not $win -and $autoLaunch) {
    Start-WhatsApp | Out-Null
    $win = Wait-ForWindow 'WhatsApp' 3000
  }
  return $win
}

function Find-ChatSearchBox($win) {
  $winRect = Get-Rect $win
  $maxY = if ($winRect -and $winRect.Height -gt 0) { $winRect.Y + ($winRect.Height * 0.42) } else { 420.0 }
  $maxX = if ($winRect -and $winRect.Width -gt 0) { $winRect.X + ($winRect.Width * 0.55) } else { 650.0 }
  $edits = Get-Elements $win $CT::Edit $null
  $best = $null
  $bestY = [double]::MaxValue
  foreach ($el in $edits) {
    $rect = Get-Rect $el
    if (-not $rect -or $rect.Height -le 0) { continue }
    $name = ""
    $autoId = ""
    try { $name = [string]$el.Current.Name } catch {}
    try { $autoId = [string]$el.Current.AutomationId } catch {}
    if ($name -match '(?i)type a message|write a message') { continue }
    if (($name -match '(?i)search|start new chat' -or $autoId -match '(?i)search') -and $rect.Y -lt $maxY) {
      return $el
    }
    if ($rect.Y -lt $maxY -and $rect.X -lt $maxX -and $rect.Y -lt $bestY) {
      $best = $el
      $bestY = $rect.Y
    }
  }
  return $best
}

function Find-MessageBox($win) {
  $winRect = Get-Rect $win
  $minY = if ($winRect -and $winRect.Height -gt 0) { $winRect.Y + ($winRect.Height * 0.55) } else { 300.0 }
  $edits = Get-Elements $win $CT::Edit $null
  $best = $null
  $bestY = -1.0
  foreach ($el in $edits) {
    $rect = Get-Rect $el
    if (-not $rect -or $rect.Height -le 0) { continue }
    $name = ""
    try { $name = [string]$el.Current.Name } catch {}
    if ($name -match '(?i)search') { continue }
    if ($name -match '(?i)message|type a|write') {
      if ($rect.Y -gt $bestY) { $best = $el; $bestY = $rect.Y }
      continue
    }
    if ($rect.Y -gt $bestY -and $rect.Y -gt $minY) { $best = $el; $bestY = $rect.Y }
  }
  if (-not $best -and $edits.Count -gt 0) {
    $last = $edits[$edits.Count - 1]
    $lName = ""
    try { $lName = [string]$last.Current.Name } catch {}
    if ($lName -notmatch '(?i)search') { $best = $last }
  }
  return $best
}

function Open-WhatsAppChat($contact) {
  if ([string]::IsNullOrWhiteSpace($contact)) { throw "contact is required" }
  $win = Get-WhatsAppWindow $true
  if (-not $win) {
    throw "WhatsApp window did not open in time to search for '$contact'"
  }
  try {
    $hwnd = [IntPtr][int64]$win.Current.NativeWindowHandle
    if ($hwnd -ne [IntPtr]::Zero) { [void][JarvisWin32]::ForceForeground($hwnd) }
  } catch {}
  Start-Sleep -Milliseconds 180

  $box = Find-ChatSearchBox $win
  if (-not $box) {
    # Ctrl+F focuses search bar in WhatsApp Desktop (both UWP and WebView2 builds)
    [JarvisWin32]::SendKeyCombo(@(0x11, 0x46))
    Start-Sleep -Milliseconds 300
    $box = Find-ChatSearchBox $win
  }
  if ($box) {
    try { $box.SetFocus() } catch { [void](Invoke-Element $box) }
    Start-Sleep -Milliseconds 150
  }
  [JarvisWin32]::SendKeyCombo(@(0x11, 0x41)) # Ctrl+A
  Start-Sleep -Milliseconds 60
  [JarvisWin32]::SendUnicodeText($contact)
  Start-Sleep -Milliseconds 1000

  # Find matching chat row in left-side chat list and click/invoke it
  $clickedRow = $false
  $matchedTitle = ""
  $winRect = Get-Rect $win
  $splitX = if ($winRect -and $winRect.Width -gt 0) { $winRect.X + ($winRect.Width * 0.45) } else { 520.0 }
  $esc = [regex]::Escape($contact)
  $items = Get-Elements $win $CT::ListItem $null 120
  foreach ($item in $items) {
    try {
      $r = Get-Rect $item
      if ($r -and $r.Width -gt 0 -and $r.X -lt $splitX) {
        $rowName = ($item.Current.Name -replace '\s+', ' ').Trim()
        if ($rowName -match "(?i)$esc") {
          if (Invoke-Element $item) {
            $clickedRow = $true
            $matchedTitle = $rowName
            break
          }
        }
      }
    } catch {}
  }
  if (-not $clickedRow) {
    [JarvisWin32]::SendKeyCombo(@(0x28)) # Down
    Start-Sleep -Milliseconds 120
    [JarvisWin32]::SendKeyCombo(@(0x0D)) # Enter
  }
  Start-Sleep -Milliseconds 500
  $msgBox = Find-MessageBox $win
  return @{ opened = $true; verified = [bool]($clickedRow -or $msgBox); matched = $matchedTitle }
}

function Send-WhatsAppText($body) {
  $win = Get-WhatsAppWindow $true
  if (-not $win) {
    try {
      Start-Process "whatsapp://send?text=$([uri]::EscapeDataString($body))"
    } catch {
      Start-Process "https://web.whatsapp.com"
    }
    return $true
  }
  $box = Find-MessageBox $win
  if (-not $box) {
    try {
      Start-Process "whatsapp://send?text=$([uri]::EscapeDataString($body))"
    } catch {}
    return $true
  }
  try { $box.SetFocus() } catch {}
  Start-Sleep -Milliseconds 200
  Send-Text $body
  Start-Sleep -Milliseconds 250
  [System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
  Start-Sleep -Milliseconds 400
  return $true
}

function Get-WhatsAppMessages($limit) {
  $win = Get-WhatsAppWindow $false
  if (-not $win) { return @() }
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
  $win = Get-WhatsAppWindow $false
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
  if (-not $win) { return $true }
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
  if (-not $win) {
    try { Start-Process "whatsapp://send" } catch {}
    return $true
  }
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

# ---------- generic discovery, recovery, Win32, UIA & Windows OCR ----------

function Get-OpenWindowsList {
  $list = New-Object System.Collections.ArrayList
  $procs = @{}
  foreach ($p in (Get-Process -ErrorAction SilentlyContinue)) {
    $procs[$p.Id] = $p.ProcessName
  }
  foreach ($w in ([JarvisWin32]::ListOpenWindows())) {
    $pname = if ($procs.ContainsKey([int]$w.pid)) { $procs[[int]$w.pid] } else { "" }
    [void]$list.Add(@{
      hwnd       = $w.hwnd
      pid        = $w.pid
      process    = $pname
      title      = $w.title
      minimized  = $w.minimized
      foreground = $w.foreground
      rect       = @{ x = $w.x; y = $w.y; width = $w.width; height = $w.height }
    })
  }
  if ($list.Count -eq 0) {
    foreach ($p in (Get-Process -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 -and $_.MainWindowTitle -ne '' })) {
      [void]$list.Add(@{
        hwnd       = [int64]$p.MainWindowHandle
        pid        = [int64]$p.Id
        process    = $p.ProcessName
        title      = $p.MainWindowTitle
        minimized  = [JarvisWin32]::IsIconic($p.MainWindowHandle)
        foreground = ($p.MainWindowHandle -eq [JarvisWin32]::GetForegroundWindow())
        rect       = @{ x = 0; y = 0; width = 0; height = 0 }
      })
    }
  }
  return @($list)
}

function Find-TargetWindowHandle($target) {
  if ([string]::IsNullOrWhiteSpace($target) -or $target -eq 'foreground' -or $target -eq 'active') {
    $fg = [JarvisWin32]::GetForegroundWindow()
    if ($fg -ne [IntPtr]::Zero) {
      $wins = Get-OpenWindowsList | Where-Object { $_.hwnd -eq [int64]$fg }
      if ($wins) { return $wins[0] }
    }
    return $null
  }
  $escaped = [regex]::Escape($target)
  $wins = Get-OpenWindowsList
  $match = $wins | Where-Object { $_.process -match "(?i)^$escaped$" -or $_.title -match "(?i)$escaped" -or $_.process -match "(?i)$escaped" } | Select-Object -First 1
  return $match
}

function Get-AutomationWindowForHandle($winInfo) {
  if (-not $winInfo) { return $null }
  try {
    return $AE::FromHandle([IntPtr][int64]$winInfo.hwnd)
  } catch {
    if ($winInfo.title) {
      return Get-Window ([regex]::Escape($winInfo.title))
    }
    return $null
  }
}

function Resolve-VirtualKey($keyName) {
  $k = ("$keyName").Trim().ToLowerInvariant()
  switch ($k) {
    'ctrl' { return 0x11 }
    'control' { return 0x11 }
    'alt' { return 0x12 }
    'menu' { return 0x12 }
    'shift' { return 0x10 }
    'win' { return 0x5B }
    'lwin' { return 0x5B }
    'enter' { return 0x0D }
    'return' { return 0x0D }
    'tab' { return 0x09 }
    'esc' { return 0x1B }
    'escape' { return 0x1B }
    'space' { return 0x20 }
    'backspace' { return 0x08 }
    'delete' { return 0x2E }
    'del' { return 0x2E }
    'home' { return 0x24 }
    'end' { return 0x23 }
    'pgup' { return 0x21 }
    'pageup' { return 0x21 }
    'pgdn' { return 0x22 }
    'pagedown' { return 0x22 }
    'up' { return 0x26 }
    'down' { return 0x28 }
    'left' { return 0x25 }
    'right' { return 0x27 }
    'f1' { return 0x70 }
    'f2' { return 0x71 }
    'f3' { return 0x72 }
    'f4' { return 0x73 }
    'f5' { return 0x74 }
    'f11' { return 0x7A }
    'f12' { return 0x7B }
    'prtsc' { return 0x2C }
    'printscreen' { return 0x2C }
    default {
      if ($k.Length -eq 1) {
        $ch = [char]$k.ToUpperInvariant()
        if (($ch -ge 'A' -and $ch -le 'Z') -or ($ch -ge '0' -and $ch -le '9')) {
          return [uint16][int]$ch
        }
      }
      return 0
    }
  }
}

function Get-InstalledDesktopApps {
  $apps = New-Object System.Collections.ArrayList
  $seen = @{}
  function Add-DiscoveredApp($name, $source, $execPath, $appId, $arguments, $procName) {
    if ([string]::IsNullOrWhiteSpace($name)) { return }
    $cleanName = ($name -replace '\s+', ' ').Trim()
    $norm = $cleanName.ToLowerInvariant()
    if ($seen.ContainsKey($norm)) {
      $existing = $seen[$norm]
      if (-not $existing.execPath -and $execPath) { $existing.execPath = $execPath }
      if (-not $existing.appId -and $appId) { $existing.appId = $appId }
      return
    }
    $entry = @{
      name           = $cleanName
      normalizedName = $norm
      source         = $source
      execPath       = [string]$execPath
      appId          = [string]$appId
      arguments      = [string]$arguments
      processName    = [string]$procName
    }
    $seen[$norm] = $entry
    [void]$apps.Add($entry)
  }

  # 1. Start Menu shortcuts (.lnk)
  $startDirs = @(
    "$env:ProgramData\Microsoft\Windows\Start Menu\Programs",
    "$env:AppData\Microsoft\Windows\Start Menu\Programs"
  )
  try {
    $ws = New-Object -ComObject WScript.Shell
    foreach ($dir in $startDirs) {
      if (-not (Test-Path $dir)) { continue }
      Get-ChildItem -Path $dir -Filter '*.lnk' -Recurse -ErrorAction SilentlyContinue | Select-Object -First 250 | ForEach-Object {
        try {
          $sc = $ws.CreateShortcut($_.FullName)
          $target = [string]$sc.TargetPath
          if ($target -and $target -match '\.(exe|bat|cmd)$' -and $target -notmatch '(?i)unins|uninstall|setup') {
            $pname = [System.IO.Path]::GetFileNameWithoutExtension($target)
            Add-DiscoveredApp $_.BaseName 'start_menu' $target '' ([string]$sc.Arguments) $pname
          }
        } catch {}
      }
    }
  } catch {}

  # 2. Registry App Paths & Uninstall entries
  $appPathRoots = @(
    'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\*',
    'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\*'
  )
  foreach ($root in $appPathRoots) {
    Get-ItemProperty -Path $root -ErrorAction SilentlyContinue | ForEach-Object {
      $exe = [string]$_.PSObject.Properties['(default)'].Value
      if (-not $exe -and $_.PSObject.Properties['']) { $exe = [string]$_.PSObject.Properties[''].Value }
      $keyName = $_.PSChildName -replace '\.exe$',''
      if ($exe -and $keyName) {
        Add-DiscoveredApp $keyName 'registry_app_path' $exe '' '' $keyName
      }
    }
  }
  $uninstallRoots = @(
    'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
    'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
    'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
  )
  foreach ($root in $uninstallRoots) {
    Get-ItemProperty -Path $root -ErrorAction SilentlyContinue | Where-Object { $_.DisplayName -and -not $_.SystemComponent } | Select-Object -First 300 | ForEach-Object {
      $exe = ""
      if ($_.DisplayIcon) {
        $rawIcon = ([string]$_.DisplayIcon -split ',')[0].Trim('"').Trim()
        if ($rawIcon -match '\.exe$' -and (Test-Path $rawIcon)) { $exe = $rawIcon }
      }
      if ($exe) {
        $pname = [System.IO.Path]::GetFileNameWithoutExtension($exe)
        Add-DiscoveredApp ([string]$_.DisplayName) 'registry_uninstall' $exe '' '' $pname
      }
    }
  }

  # 3. Microsoft Store & StartApps
  try {
    Get-StartApps -ErrorAction SilentlyContinue | Select-Object -First 300 | ForEach-Object {
      $appid = [string]$_.AppID
      if ($appid -match '!') {
        Add-DiscoveredApp ([string]$_.Name) 'ms_store' '' $appid '' ''
      } else {
        Add-DiscoveredApp ([string]$_.Name) 'start_apps' '' $appid '' ''
      }
    }
  } catch {}

  # 4. Running processes with visible windows
  foreach ($w in (Get-OpenWindowsList)) {
    if ($w.process) {
      Add-DiscoveredApp $w.process 'running_process' '' '' '' $w.process
    }
  }

  return @($apps)
}

function Restore-AppFromTrayOrWindow($target, $appId, $execPath, $procName) {
  $win = Find-TargetWindowHandle $target
  if (-not $win -and $procName) { $win = Find-TargetWindowHandle $procName }
  if ($win) {
    [void][JarvisWin32]::ForceForeground([IntPtr][int64]$win.hwnd)
    return $win
  }
  # Check taskbar tray / overflow icons if matching target
  try {
    $trayWin = Get-Window 'Shell_TrayWnd'
    if ($trayWin) {
      $esc = [regex]::Escape($target)
      $trayBtn = Get-Elements $trayWin $CT::Button "(?i)$esc" 80 | Select-Object -First 1
      if ($trayBtn) {
        [void](Invoke-Element $trayBtn)
        Start-Sleep -Milliseconds 500
        $win = Find-TargetWindowHandle $target
        if ($win) { return $win }
      }
    }
  } catch {}
  # Re-invoking AUMID or executable restores UWP / single-instance tray apps (e.g., WhatsApp)
  if ($appId) {
    try { Start-Process "explorer.exe" -ArgumentList "shell:AppsFolder\$appId" } catch {}
    Start-Sleep -Milliseconds 900
    $win = Find-TargetWindowHandle $target
    if (-not $win -and $procName) { $win = Find-TargetWindowHandle $procName }
    if ($win) {
      [void][JarvisWin32]::ForceForeground([IntPtr][int64]$win.hwnd)
      return $win
    }
  }
  return $null
}

function Ensure-GenericAppReady {
  $target = [string](Get-Param 'name')
  $execPath = [string](Get-Param 'execPath')
  $appId = [string](Get-Param 'appId')
  $arguments = [string](Get-Param 'arguments')
  $procName = [string](Get-Param 'processName')
  $timeoutMs = [int](Get-Param 'timeoutMs' 8000)
  if ($timeoutMs -lt 1000) { $timeoutMs = 1000 }

  # 1-2. Check running window / restore from minimized or tray
  $win = Restore-AppFromTrayOrWindow $target $appId $execPath $procName
  if (-not $win) {
    # 3. Launch application automatically
    $launched = $false
    if ($execPath -and (Test-Path $execPath)) {
      if ($arguments) { Start-Process -FilePath $execPath -ArgumentList $arguments }
      else { Start-Process -FilePath $execPath }
      $launched = $true
    } elseif ($appId) {
      Start-Process "explorer.exe" -ArgumentList "shell:AppsFolder\$appId"
      $launched = $true
    } elseif ($target) {
      # Dynamic StartApps lookup fallback
      try {
        $esc = [regex]::Escape($target)
        $sa = Get-StartApps -ErrorAction SilentlyContinue | Where-Object { $_.Name -match "(?i)$esc" } | Select-Object -First 1
        if ($sa) {
          Start-Process "explorer.exe" -ArgumentList "shell:AppsFolder\$($sa.AppID)"
          $launched = $true
        }
      } catch {}
      if (-not $launched) {
        Start-Process $target -ErrorAction Stop
        $launched = $true
      }
    }
    if (-not $launched) { throw "Application '$target' could not be launched" }

    # 5. Wait until window is ready
    $deadline = (Get-Date).AddMilliseconds($timeoutMs)
    while ((Get-Date) -lt $deadline) {
      Start-Sleep -Milliseconds 350
      $win = Find-TargetWindowHandle $target
      if (-not $win -and $procName) { $win = Find-TargetWindowHandle $procName }
      if ($win) {
        [void][JarvisWin32]::ForceForeground([IntPtr][int64]$win.hwnd)
        break
      }
    }
  }
  return $win
}

function Invoke-WindowAction($action, $target) {
  $win = Find-TargetWindowHandle $target
  if (-not $win) { throw "No open window matching '$target'" }
  $hwnd = [IntPtr][int64]$win.hwnd
  switch ($action) {
    'focus'    { [void][JarvisWin32]::ForceForeground($hwnd) }
    'restore'  { [void][JarvisWin32]::ShowWindow($hwnd, 9); [void][JarvisWin32]::ForceForeground($hwnd) }
    'minimize' { [void][JarvisWin32]::ShowWindow($hwnd, 6) }
    'maximize' { [void][JarvisWin32]::ShowWindow($hwnd, 3); [void][JarvisWin32]::ForceForeground($hwnd) }
    'close'    {
      [void][JarvisWin32]::PostMessage($hwnd, [JarvisWin32]::WM_CLOSE, [IntPtr]::Zero, [IntPtr]::Zero)
      Start-Sleep -Milliseconds 250
    }
    'restart'  {
      $procObj = Get-Process -Id ([int]$win.pid) -ErrorAction SilentlyContinue
      $exePath = if ($procObj) { $procObj.Path } else { "" }
      Stop-Process -Id ([int]$win.pid) -Force -ErrorAction SilentlyContinue
      Start-Sleep -Milliseconds 400
      if ($exePath -and (Test-Path $exePath)) {
        Start-Process -FilePath $exePath
        Start-Sleep -Milliseconds 700
      } else {
        throw "Stopped $($win.process) but could not determine executable path to restart"
      }
    }
  }
  return $win
}

function Get-UIElementsSummary($target, [int]$max = 120) {
  $winInfo = Find-TargetWindowHandle $target
  if (-not $winInfo) { throw "No open window matching '$target'" }
  $aeWin = Get-AutomationWindowForHandle $winInfo
  if (-not $aeWin) { throw "UI Automation unavailable for window '$($winInfo.title)'" }
  $items = New-Object System.Collections.ArrayList
  $all = $aeWin.FindAll($TS::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
  foreach ($el in $all) {
    if ($items.Count -ge $max) { break }
    try {
      $ct = $el.Current.ControlType.ProgrammaticName -replace '^ControlType\.', ''
      if ($ct -notin @('Button','Edit','MenuItem','ListItem','TabItem','ComboBox','CheckBox','RadioButton','Hyperlink','Document','Text')) { continue }
      $name = ($el.Current.Name -replace '\s+', ' ').Trim()
      $autoId = [string]$el.Current.AutomationId
      if (-not $name -and -not $autoId -and $ct -ne 'Edit') { continue }
      $rect = $el.Current.BoundingRectangle
      if ($rect.IsEmpty -or $rect.Width -le 0 -or $rect.Height -le 0) { continue }
      [void]$items.Add(@{
        index        = $items.Count + 1
        name         = $name
        automationId = $autoId
        controlType  = $ct
        x            = [int]$rect.X
        y            = [int]$rect.Y
        width        = [int]$rect.Width
        height       = [int]$rect.Height
      })
    } catch {}
  }
  return @{ window = $winInfo; elements = @($items) }
}

function Invoke-WindowOCR($target) {
  Add-Type -AssemblyName System.Runtime.WindowsRuntime -ErrorAction Stop
  $asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1' })[0]
  function Await-WinRT($winRtTask, $resultType) {
    $netTask = $asTaskGeneric.MakeGenericMethod($resultType).Invoke($null, @($winRtTask))
    $netTask.Wait(-1) | Out-Null
    $netTask.Result
  }
  [void][Windows.Storage.Streams.InMemoryRandomAccessStream, Windows.Storage.Streams, ContentType=WindowsRuntime]
  [void][Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
  [void][Windows.Graphics.Imaging.SoftwareBitmap, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
  [void][Windows.Media.Ocr.OcrEngine, Windows.Media.Ocr, ContentType=WindowsRuntime]

  $winInfo = Find-TargetWindowHandle $target
  if ($winInfo -and $winInfo.rect.width -gt 20 -and $winInfo.rect.height -gt 20) {
    $x = [int]$winInfo.rect.x; $y = [int]$winInfo.rect.y
    $w = [int]$winInfo.rect.width; $h = [int]$winInfo.rect.height
  } else {
    $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
    $x = $b.X; $y = $b.Y; $w = $b.Width; $h = $b.Height
  }
  $bmp = New-Object System.Drawing.Bitmap($w, $h)
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.CopyFromScreen($x, $y, 0, 0, (New-Object System.Drawing.Size($w, $h)))
  $ms = New-Object System.IO.MemoryStream
  $bmp.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png)
  $bytes = $ms.ToArray()
  $g.Dispose(); $bmp.Dispose(); $ms.Dispose()

  $ras = New-Object Windows.Storage.Streams.InMemoryRandomAccessStream
  $writer = New-Object Windows.Storage.Streams.DataWriter($ras)
  $writer.WriteBytes($bytes)
  [void]($writer.StoreAsync().AsTask().Wait())
  [void]($writer.FlushAsync().AsTask().Wait())
  $ras.Seek(0)
  $decoder = Await-WinRT ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($ras)) ([Windows.Graphics.Imaging.BitmapDecoder])
  $sbmp = Await-WinRT ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
  $ocr = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
  if (-not $ocr) { throw "Windows OCR engine is unavailable for user profile languages" }
  $ocrRes = Await-WinRT ($ocr.RecognizeAsync($sbmp)) ([Windows.Media.Ocr.OcrResult])
  $ras.Dispose()

  $lines = New-Object System.Collections.ArrayList
  foreach ($line in $ocrRes.Lines) {
    $minX = [int]::MaxValue; $minY = [int]::MaxValue; $maxX = 0; $maxY = 0
    foreach ($word in $line.Words) {
      $r = $word.BoundingRect
      if ($r.X -lt $minX) { $minX = [int]$r.X }
      if ($r.Y -lt $minY) { $minY = [int]$r.Y }
      if (($r.X + $r.Width) -gt $maxX) { $maxX = [int]($r.X + $r.Width) }
      if (($r.Y + $r.Height) -gt $maxY) { $maxY = [int]($r.Y + $r.Height) }
    }
    if ($minX -eq [int]::MaxValue) { $minX = 0; $minY = 0 }
    [void]$lines.Add(@{
      text   = $line.Text
      x      = $x + $minX
      y      = $y + $minY
      width  = [Math]::Max(1, $maxX - $minX)
      height = [Math]::Max(1, $maxY - $minY)
    })
  }
  return @{ text = $ocrRes.Text; lines = @($lines) }
}

function Invoke-GenericClick {
  $targetWin = [string](Get-Param 'window')
  $name = [string](Get-Param 'name')
  $autoId = [string](Get-Param 'automationId')
  $index = [int](Get-Param 'index' 0)
  $useOcr = [bool](Get-Param 'useOcr' $true)
  $rightClick = [bool](Get-Param 'rightClick' $false)
  $doubleClick = [bool](Get-Param 'doubleClick' $false)

  $winInfo = Find-TargetWindowHandle $targetWin
  if (-not $winInfo) { throw "No active or matching window found" }
  [void][JarvisWin32]::ForceForeground([IntPtr][int64]$winInfo.hwnd)
  Start-Sleep -Milliseconds 100

  $aeWin = Get-AutomationWindowForHandle $winInfo
  if ($aeWin -and ($name -or $autoId -or $index -gt 0)) {
    $matches = New-Object System.Collections.ArrayList
    $all = $aeWin.FindAll($TS::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
    $esc = if ($name) { [regex]::Escape($name) } else { "" }
    foreach ($el in $all) {
      if ($matches.Count -ge 60) { break }
      try {
        $ct = $el.Current.ControlType
        if ($autoId -and $el.Current.AutomationId -eq $autoId) { [void]$matches.Add($el); continue }
        if ($esc -and $el.Current.Name -match "(?i)$esc") {
          if ($ct -in @($CT::Button, $CT::MenuItem, $CT::ListItem, $CT::TabItem, $CT::Hyperlink, $CT::CheckBox, $CT::RadioButton, $CT::ComboBox, $CT::Edit)) {
            [void]$matches.Add($el)
          }
        } elseif (-not $name -and -not $autoId -and $index -gt 0) {
          if ($ct -in @($CT::Button, $CT::ListItem, $CT::MenuItem, $CT::TabItem)) { [void]$matches.Add($el) }
        }
      } catch {}
    }
    $chosen = $null
    if ($matches.Count -gt 0) {
      if ($index -gt 0 -and $index -le $matches.Count) { $chosen = $matches[$index - 1] }
      else { $chosen = $matches[0] }
    }
    if ($chosen) {
      $rect = Get-Rect $chosen
      if ($rect -and $rect.Width -gt 0 -and $rect.Height -gt 0) {
        [JarvisWin32]::MouseClick([int]($rect.X + $rect.Width / 2), [int]($rect.Y + $rect.Height / 2), $rightClick, $doubleClick)
        return @{ method = 'uia_mouse'; clicked = [string]$chosen.Current.Name }
      }
      if (-not $rightClick -and (Invoke-Element $chosen)) {
        return @{ method = 'uia_invoke'; clicked = [string]$chosen.Current.Name }
      }
    }
  }

  # Windows OCR fallback when UI Automation tree doesn't expose element
  if ($useOcr -and $name) {
    $ocrRes = Invoke-WindowOCR $targetWin
    $esc = [regex]::Escape($name)
    foreach ($line in $ocrRes.lines) {
      if ($line.text -match "(?i)$esc") {
        [JarvisWin32]::MouseClick([int]($line.x + $line.width / 2), [int]($line.y + $line.height / 2), $rightClick, $doubleClick)
        return @{ method = 'ocr'; clicked = $line.text }
      }
    }
  }
  throw "Could not locate clickable element '$name'"
}

function Invoke-GenericType {
  $targetWin = [string](Get-Param 'window')
  $elementName = [string](Get-Param 'element')
  $text = [string](Get-Param 'text')
  $submit = [bool](Get-Param 'submit' $false)
  if ([string]::IsNullOrEmpty($text)) { throw "text is required" }

  if ($targetWin) {
    $winInfo = Find-TargetWindowHandle $targetWin
    if (-not $winInfo) { throw "No open window matching '$targetWin'" }
    [void][JarvisWin32]::ForceForeground([IntPtr][int64]$winInfo.hwnd)
    Start-Sleep -Milliseconds 120
    if ($elementName) {
      $aeWin = Get-AutomationWindowForHandle $winInfo
      $esc = [regex]::Escape($elementName)
      foreach ($el in (Get-Elements $aeWin $CT::Edit "(?i)$esc" 200)) {
        try { $el.SetFocus(); break } catch {}
      }
      Start-Sleep -Milliseconds 100
    }
  }
  [JarvisWin32]::SendUnicodeText($text)
  if ($submit) {
    Start-Sleep -Milliseconds 60
    [JarvisWin32]::SendKeyCombo(@(0x0D))
  }
  return @{ typed = $text.Length }
}

function Invoke-GenericScroll {
  $targetWin = [string](Get-Param 'window')
  $direction = ([string](Get-Param 'direction' 'down')).ToLowerInvariant()
  $amount = [int](Get-Param 'amount' 5)
  if ($amount -lt 1) { $amount = 5 }
  if ($targetWin) {
    $winInfo = Find-TargetWindowHandle $targetWin
    if ($winInfo) { [void][JarvisWin32]::ForceForeground([IntPtr][int64]$winInfo.hwnd); Start-Sleep -Milliseconds 80 }
  }
  $delta = if ($direction -eq 'up') { 120 * $amount } else { -120 * $amount }
  [JarvisWin32]::MouseWheel($delta)
  return @{ scrolled = $direction; amount = $amount }
}

function Invoke-MouseMove {
  $x = [int](Get-Param 'x' 0)
  $y = [int](Get-Param 'y' 0)
  $relative = [bool](Get-Param 'relative' $false)
  if ($relative) {
    $point = [JarvisWin32]::GetMousePosition()
    $x = $point.X + $x
    $y = $point.Y + $y
  }
  [JarvisWin32]::MouseMove($x, $y)
  $point = [JarvisWin32]::GetMousePosition()
  return @{ x = $point.X; y = $point.Y }
}

function Invoke-MouseClick {
  $x = [int](Get-Param 'x' 0)
  $y = [int](Get-Param 'y' 0)
  $button = ([string](Get-Param 'button' 'left')).ToLowerInvariant()
  if ($button -notin @('left', 'right', 'middle')) { throw "Unsupported mouse button '$button'" }
  $doubleClick = [bool](Get-Param 'doubleClick' $false)
  [JarvisWin32]::MouseClickButton($x, $y, $button, $doubleClick)
  $point = [JarvisWin32]::GetMousePosition()
  return @{ x = $point.X; y = $point.Y; button = $button }
}

function Invoke-MouseDrag {
  $fromX = [int](Get-Param 'fromX' 0)
  $fromY = [int](Get-Param 'fromY' 0)
  $toX = [int](Get-Param 'toX' 0)
  $toY = [int](Get-Param 'toY' 0)
  [JarvisWin32]::MouseDrag($fromX, $fromY, $toX, $toY)
  $point = [JarvisWin32]::GetMousePosition()
  return @{ x = $point.X; y = $point.Y }
}

function Invoke-MouseScroll {
  $direction = ([string](Get-Param 'direction' 'down')).ToLowerInvariant()
  $amount = [int](Get-Param 'amount' 5)
  if ($amount -lt 1) { $amount = 5 }
  switch ($direction) {
    'up' { [JarvisWin32]::MouseWheel(120 * $amount) }
    'down' { [JarvisWin32]::MouseWheel(-120 * $amount) }
    'left' { [JarvisWin32]::MouseHorizontalWheel(-120 * $amount) }
    'right' { [JarvisWin32]::MouseHorizontalWheel(120 * $amount) }
    default { throw "Unsupported mouse scroll direction '$direction'" }
  }
  return @{ scrolled = $direction; amount = $amount }
}

function Invoke-MouseGrid {
  $columns = [int](Get-Param 'columns' 3)
  $rows = [int](Get-Param 'rows' 3)
  if ($columns -lt 2) { $columns = 2 }
  if ($rows -lt 2) { $rows = 2 }
  if ($columns -gt 10) { $columns = 10 }
  if ($rows -gt 10) { $rows = 10 }
  $bounds = [System.Windows.Forms.Screen]::AllScreens | ForEach-Object { $_.Bounds }
  $minX = ($bounds | Measure-Object -Property X -Minimum).Minimum
  $minY = ($bounds | Measure-Object -Property Y -Minimum).Minimum
  $maxRight = ($bounds | ForEach-Object { $_.X + $_.Width } | Measure-Object -Maximum).Maximum
  $maxBottom = ($bounds | ForEach-Object { $_.Y + $_.Height } | Measure-Object -Maximum).Maximum
  $width = $maxRight - $minX
  $height = $maxBottom - $minY
  $cellWidth = [int][Math]::Floor($width / $columns)
  $cellHeight = [int][Math]::Floor($height / $rows)
  $cells = New-Object System.Collections.ArrayList
  $number = 1
  for ($row = 0; $row -lt $rows; $row++) {
    for ($column = 0; $column -lt $columns; $column++) {
      $x = $minX + ($column * $cellWidth)
      $y = $minY + ($row * $cellHeight)
      [void]$cells.Add(@{
        number = $number
        x = $x
        y = $y
        width = $cellWidth
        height = $cellHeight
      })
      $number++
    }
  }
  return @{ cells = @($cells); bounds = @{ x = $minX; y = $minY; width = $width; height = $height } }
}

function Invoke-NumberOverlay {
  $target = [string](Get-Param 'window')
  $durationSeconds = [int](Get-Param 'durationSeconds' 20)
  if ($durationSeconds -lt 5) { $durationSeconds = 5 }
  if ($durationSeconds -gt 60) { $durationSeconds = 60 }

  $winInfo = Find-TargetWindowHandle $target
  if (-not $winInfo) { throw "No active or matching window found for number overlay" }
  $aeWin = Get-AutomationWindowForHandle $winInfo
  if (-not $aeWin) { throw "UI Automation unavailable for number overlay" }

  $items = New-Object System.Collections.ArrayList
  foreach ($el in ($aeWin.FindAll($TS::Descendants, [System.Windows.Automation.Condition]::TrueCondition))) {
    try {
      $ct = $el.Current.ControlType
      if ($ct -notin @($CT::Button, $CT::Edit, $CT::MenuItem, $CT::ListItem, $CT::TabItem, $CT::ComboBox, $CT::CheckBox, $CT::RadioButton, $CT::Hyperlink)) { continue }
      $rect = $el.Current.BoundingRectangle
      if ($rect.IsEmpty -or $rect.Width -le 8 -or $rect.Height -le 8) { continue }
      [void]$items.Add(@{
        x = [int]$rect.X
        y = [int]$rect.Y
        width = [int]$rect.Width
        height = [int]$rect.Height
      })
    } catch {}
  }
  if ($items.Count -eq 0) { throw "No accessible UI elements found for number overlay" }

  $bounds = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $form = New-Object System.Windows.Forms.Form
  $form.FormBorderStyle = [System.Windows.Forms.FormBorderStyle]::None
  $form.StartPosition = [System.Windows.Forms.FormStartPosition]::Manual
  $form.Bounds = $bounds
  $form.TopMost = $true
  $form.ShowInTaskbar = $false
  $form.AllowTransparency = $true
  $form.BackColor = [System.Drawing.Color]::Magenta
  $form.TransparencyKey = [System.Drawing.Color]::Magenta
  $form.Opacity = 0.92

  for ($i = 0; $i -lt $items.Count; $i++) {
    $item = $items[$i]
    $label = New-Object System.Windows.Forms.Label
    $label.AutoSize = $false
    $label.Width = 34
    $label.Height = 34
    $label.Left = [Math]::Max($bounds.X, $item.x)
    $label.Top = [Math]::Max($bounds.Y, $item.y)
    $label.Text = [string]($i + 1)
    $label.TextAlign = [System.Drawing.ContentAlignment]::MiddleCenter
    $label.Font = New-Object System.Drawing.Font('Segoe UI', 12, [System.Drawing.FontStyle]::Bold)
    $label.ForeColor = [System.Drawing.Color]::Black
    $label.BackColor = [System.Drawing.Color]::FromArgb(255, 226, 74)
    $form.Controls.Add($label)
  }
  $form.Add_Shown({ $form.Activate() })
  $timer = New-Object System.Windows.Forms.Timer
  $timer.Interval = $durationSeconds * 1000
  $timer.Add_Tick({ $timer.Stop(); $form.Close() })
  $timer.Start()
  [void]$form.ShowDialog()
  $form.Dispose()
  $timer.Dispose()
  return @{ count = $items.Count }
}

function Invoke-MouseGridOverlay {
  $columns = [int](Get-Param 'columns' 3)
  $rows = [int](Get-Param 'rows' 3)
  $durationSeconds = [int](Get-Param 'durationSeconds' 20)
  if ($columns -lt 2) { $columns = 2 }
  if ($rows -lt 2) { $rows = 2 }
  if ($durationSeconds -lt 5) { $durationSeconds = 5 }
  if ($durationSeconds -gt 60) { $durationSeconds = 60 }

  $bounds = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $cellWidth = [int][Math]::Floor($bounds.Width / $columns)
  $cellHeight = [int][Math]::Floor($bounds.Height / $rows)
  $form = New-Object System.Windows.Forms.Form
  $form.FormBorderStyle = [System.Windows.Forms.FormBorderStyle]::None
  $form.StartPosition = [System.Windows.Forms.FormStartPosition]::Manual
  $form.Bounds = $bounds
  $form.TopMost = $true
  $form.ShowInTaskbar = $false
  $form.AllowTransparency = $true
  $form.BackColor = [System.Drawing.Color]::Magenta
  $form.TransparencyKey = [System.Drawing.Color]::Magenta

  $number = 1
  for ($row = 0; $row -lt $rows; $row++) {
    for ($column = 0; $column -lt $columns; $column++) {
      $label = New-Object System.Windows.Forms.Label
      $label.Width = [Math]::Max(44, [int]($cellWidth * 0.22))
      $label.Height = 44
      $label.Left = $column * $cellWidth + [int]($cellWidth / 2) - [int]($label.Width / 2)
      $label.Top = $row * $cellHeight + [int]($cellHeight / 2) - 22
      $label.Text = [string]$number
      $label.TextAlign = [System.Drawing.ContentAlignment]::MiddleCenter
      $label.Font = New-Object System.Drawing.Font('Segoe UI', 16, [System.Drawing.FontStyle]::Bold)
      $label.ForeColor = [System.Drawing.Color]::White
      $label.BackColor = [System.Drawing.Color]::FromArgb(220, 32, 99, 210)
      $form.Controls.Add($label)
      $number++
    }
  }
  $timer = New-Object System.Windows.Forms.Timer
  $timer.Interval = $durationSeconds * 1000
  $timer.Add_Tick({ $timer.Stop(); $form.Close() })
  $timer.Start()
  [void]$form.ShowDialog()
  $form.Dispose()
  $timer.Dispose()
  return @{ count = $number - 1 }
}

# ---------- dispatch ----------

try {
  $app = "$App".ToLowerInvariant()
  if ($app -eq 'whatsapp') {
    switch ($Action) {
      'open' {
        Start-WhatsApp | Out-Null
        $win = Wait-ForWindow 'WhatsApp' 3000
        $script:Response.running = $true
        $script:Response.window = [bool]$win
        if (-not $win) { $script:Response.note = "its window is hidden (possibly in the system tray)." }
      }
      'status' {
        $win = Get-WhatsAppWindow $false
        $proc = Get-Process WhatsApp.Root -ErrorAction SilentlyContinue
        $script:Response.running = [bool]($win -or $proc)
        $script:Response.visible = [bool]$win
        if ($win) { $script:Response.window = $win.Current.Name }
        elseif ($proc) { $script:Response.note = "its window is hidden (possibly in the system tray)." }
      }
      'search' {
        $contact = [string](Get-Param 'contact')
        if (-not $contact) { throw "contact is required" }
        $chatRes = Open-WhatsAppChat $contact
        $script:Response.chat = $contact
        $script:Response.verified = [bool]$chatRes.verified
        if ($chatRes.matched) { $script:Response.matched = $chatRes.matched }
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
  } elseif ($app -eq 'system') {
    switch ($Action) {
      'discover_apps' {
        $script:Response.apps = @(Get-InstalledDesktopApps)
      }
      'list_windows' {
        $script:Response.windows = @(Get-OpenWindowsList)
      }
      'active_window' {
        $script:Response.window = Find-TargetWindowHandle 'foreground'
      }
      'clipboard_get' {
        Add-Type -AssemblyName System.Windows.Forms
        $script:Response.text = [System.Windows.Forms.Clipboard]::GetText()
      }
      'clipboard_set' {
        $text = [string](Get-Param 'text')
        Add-Type -AssemblyName System.Windows.Forms
        [System.Windows.Forms.Clipboard]::SetText($text)
        $script:Response.copied = $true
      }
      default { throw "unsupported system action: $Action" }
    }
  } elseif ($app -eq 'generic') {
    switch ($Action) {
      'ensure_app' {
        $win = Ensure-GenericAppReady
        $script:Response.running = $true
        $script:Response.visible = [bool]$win
        if ($win) {
          $script:Response.window = $win.title
          $script:Response.hwnd = $win.hwnd
          $script:Response.pid = $win.pid
          $script:Response.process = $win.process
        }
      }
      'focus' { $script:Response.window = Invoke-WindowAction 'focus' ([string](Get-Param 'window')) }
      'restore' { $script:Response.window = Invoke-WindowAction 'restore' ([string](Get-Param 'window')) }
      'minimize' { $script:Response.window = Invoke-WindowAction 'minimize' ([string](Get-Param 'window')) }
      'maximize' { $script:Response.window = Invoke-WindowAction 'maximize' ([string](Get-Param 'window')) }
      'close' { $script:Response.window = Invoke-WindowAction 'close' ([string](Get-Param 'window')) }
      'restart' { $script:Response.window = Invoke-WindowAction 'restart' ([string](Get-Param 'window')) }
      'inspect_ui' {
        $max = [int](Get-Param 'max' 100)
        $res = Get-UIElementsSummary ([string](Get-Param 'window')) $max
        $script:Response.window = $res.window
        $script:Response.elements = $res.elements
      }
      'click' {
        $res = Invoke-GenericClick
        $script:Response.method = $res.method
        $script:Response.clicked = $res.clicked
      }
      'select' {
        $res = Invoke-GenericClick
        $script:Response.method = $res.method
        $script:Response.selected = $res.clicked
      }
      'type' {
        $res = Invoke-GenericType
        $script:Response.typed = $res.typed
      }
      'press_keys' {
        $winTarget = [string](Get-Param 'window')
        if ($winTarget) {
          $winInfo = Find-TargetWindowHandle $winTarget
          if ($winInfo) { [void][JarvisWin32]::ForceForeground([IntPtr][int64]$winInfo.hwnd); Start-Sleep -Milliseconds 80 }
        }
        $keysParam = Get-Param 'keys'
        $vkList = New-Object System.Collections.ArrayList
        if ($keysParam -is [string]) {
          foreach ($part in ($keysParam -split '\+')) {
            $vk = Resolve-VirtualKey $part
            if ($vk -gt 0) { [void]$vkList.Add([uint16]$vk) }
          }
        } else {
          foreach ($k in $keysParam) {
            $vk = Resolve-VirtualKey ([string]$k)
            if ($vk -gt 0) { [void]$vkList.Add([uint16]$vk) }
          }
        }
        if ($vkList.Count -eq 0) { throw "No valid virtual keys supplied" }
        [JarvisWin32]::SendKeyCombo($vkList.ToArray([uint16]))
        $script:Response.pressed = $true
      }
      'scroll' {
        $res = Invoke-GenericScroll
        $script:Response.scrolled = $res.scrolled
      }
      'mouse_move' {
        $res = Invoke-MouseMove
        $script:Response.x = $res.x
        $script:Response.y = $res.y
      }
      'mouse_click' {
        $res = Invoke-MouseClick
        $script:Response.x = $res.x
        $script:Response.y = $res.y
        $script:Response.clicked = $res.button
      }
      'mouse_drag' {
        $res = Invoke-MouseDrag
        $script:Response.x = $res.x
        $script:Response.y = $res.y
      }
      'mouse_scroll' {
        $res = Invoke-MouseScroll
        $script:Response.scrolled = $res.scrolled
        $script:Response.amount = $res.amount
      }
      'mouse_grid' {
        $res = Invoke-MouseGrid
        $script:Response.cells = $res.cells
        $script:Response.bounds = $res.bounds
      }
      'number_overlay' {
        $res = Invoke-NumberOverlay
        $script:Response.count = $res.count
      }
      'mouse_grid_overlay' {
        $res = Invoke-MouseGridOverlay
        $script:Response.count = $res.count
      }
      'ocr' {
        $ocr = Invoke-WindowOCR ([string](Get-Param 'window'))
        $script:Response.text = $ocr.text
        $script:Response.lines = $ocr.lines
      }
      default { throw "unsupported generic action: $Action" }
    }
  } else {
    throw "unsupported app: $App"
  }
} catch {
  $script:Response = @{ ok = $false; error = $_.Exception.Message }
}

Write-Response
