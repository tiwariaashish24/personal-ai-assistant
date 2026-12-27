# LISA desktop automation helper.
# Driven by Go via: powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass
#   -File uia.ps1 -App whatsapp|outlook -Action <action>
# Parameters are passed as a JSON object in the LISA_UIA_PARAMS env var.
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

public static class LisaMouse {
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint flags, uint dx, uint dy, uint data, IntPtr extra);
  public static void Click(int x, int y) {
    LisaWin32.MouseClick(x, y, false, false);
  }
}

public static class LisaWin32 {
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
  [DllImport("user32.dll")] public static extern bool IsZoomed(IntPtr hWnd);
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
  [DllImport("user32.dll")] public static extern int GetSystemMetrics(int nIndex);
  [DllImport("user32.dll")] public static extern uint GetCurrentThreadId();
  [DllImport("user32.dll")] public static extern bool AttachThreadInput(uint idAttach, uint idAttachTo, bool fAttach);
  [DllImport("user32.dll")] public static extern IntPtr FindWindow(string lpClassName, string lpWindowName);

  public const int SM_XVIRTUALSCREEN = 76;
  public const int SM_YVIRTUALSCREEN = 77;
  public const int SM_CXVIRTUALSCREEN = 78;
  public const int SM_CYVIRTUALSCREEN = 79;

  public static void ClampToVirtualScreen(ref int x, ref int y) {
    int vx = GetSystemMetrics(SM_XVIRTUALSCREEN);
    int vy = GetSystemMetrics(SM_YVIRTUALSCREEN);
    int vw = GetSystemMetrics(SM_CXVIRTUALSCREEN);
    int vh = GetSystemMetrics(SM_CYVIRTUALSCREEN);
    if (vw > 0 && vh > 0) {
      if (x < vx) x = vx;
      if (y < vy) y = vy;
      if (x >= vx + vw) x = vx + vw - 1;
      if (y >= vy + vh) y = vy + vh - 1;
    }
  }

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

  static LisaWin32() {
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
    LisaMouse.SetCursorPos(x, y);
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
    ClampToVirtualScreen(ref x, ref y);
    LisaMouse.SetCursorPos(x, y);
  }

  public static void MouseClickButton(int x, int y, string button, bool doubleClick) {
    ClampToVirtualScreen(ref x, ref y);
    LisaMouse.SetCursorPos(x, y);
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
    ClampToVirtualScreen(ref fromX, ref fromY);
    ClampToVirtualScreen(ref toX, ref toY);
    LisaMouse.SetCursorPos(fromX, fromY);
    System.Threading.Thread.Sleep(45);
    int sz = Marshal.SizeOf(typeof(INPUT));
    INPUT down = new INPUT { type = INPUT_MOUSE };
    down.U.mi = new MOUSEINPUT { dwFlags = MOUSEEVENTF_LEFTDOWN };
    SendInput(1, new INPUT[] { down }, sz);
    System.Threading.Thread.Sleep(45);
    int steps = 6;
    for (int i = 1; i <= steps; i++) {
      int ix = fromX + ((toX - fromX) * i) / steps;
      int iy = fromY + ((toY - fromY) * i) / steps;
      LisaMouse.SetCursorPos(ix, iy);
      System.Threading.Thread.Sleep(15);
    }
    System.Threading.Thread.Sleep(35);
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

  public static void MouseWheelSmooth(int totalDelta, int steps, int delayMs) {
    if (steps < 1) steps = 1;
    int stepDelta = totalDelta / steps;
    int rem = totalDelta - (stepDelta * steps);
    for (int i = 0; i < steps; i++) {
      int d = stepDelta + (i == steps - 1 ? rem : 0);
      if (d != 0) MouseWheel(d);
      if (i < steps - 1 && delayMs > 0) System.Threading.Thread.Sleep(delayMs);
    }
  }

  public static void MouseHorizontalWheel(int delta) {
    INPUT[] inputs = new INPUT[1];
    inputs[0] = new INPUT { type = INPUT_MOUSE };
    inputs[0].U.mi = new MOUSEINPUT { dwFlags = MOUSEEVENTF_HWHEEL, mouseData = unchecked((uint)delta) };
    SendInput(1, inputs, Marshal.SizeOf(typeof(INPUT)));
  }

  public static void MouseHorizontalWheelSmooth(int totalDelta, int steps, int delayMs) {
    if (steps < 1) steps = 1;
    int stepDelta = totalDelta / steps;
    int rem = totalDelta - (stepDelta * steps);
    for (int i = 0; i < steps; i++) {
      int d = stepDelta + (i == steps - 1 ? rem : 0);
      if (d != 0) MouseHorizontalWheel(d);
      if (i < steps - 1 && delayMs > 0) System.Threading.Thread.Sleep(delayMs);
    }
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
    SendUnicodeText(text, false);
  }

  public static void SendUnicodeText(string text, bool multiline) {
    if (string.IsNullOrEmpty(text)) return;
    var list = new List<INPUT>(text.Length * 4);
    foreach (char c in text) {
      if (c == '\r') continue;
      if (c == '\n') {
        if (multiline) {
          var shiftDown = new INPUT { type = INPUT_KEYBOARD };
          shiftDown.U.ki = new KEYBDINPUT { wVk = 0x10 };
          list.Add(shiftDown);
        }
        var enterDown = new INPUT { type = INPUT_KEYBOARD };
        enterDown.U.ki = new KEYBDINPUT { wVk = 0x0D };
        var enterUp = new INPUT { type = INPUT_KEYBOARD };
        enterUp.U.ki = new KEYBDINPUT { wVk = 0x0D, dwFlags = KEYEVENTF_KEYUP };
        list.Add(enterDown);
        list.Add(enterUp);
        if (multiline) {
          var shiftUp = new INPUT { type = INPUT_KEYBOARD };
          shiftUp.U.ki = new KEYBDINPUT { wVk = 0x10, dwFlags = KEYEVENTF_KEYUP };
          list.Add(shiftUp);
        }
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
    public bool maximized;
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
        maximized = IsZoomed(hWnd),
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

$win32CacheDir = Join-Path $env:TEMP 'lisa-desktop'
if (-not (Test-Path $win32CacheDir)) { New-Item -ItemType Directory -Path $win32CacheDir -Force | Out-Null }
$sha256 = [System.Security.Cryptography.SHA256]::Create()
try {
  $sourceHash = ([System.BitConverter]::ToString($sha256.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($win32Code)))).Replace('-', '').Substring(0, 16)
} finally {
  $sha256.Dispose()
}
$win32Dll = Join-Path $win32CacheDir "LisaWin32_$sourceHash.dll"
if (Test-Path $win32Dll) {
  try {
    Add-Type -Path $win32Dll
  } catch {
    Remove-Item -LiteralPath $win32Dll -Force -ErrorAction SilentlyContinue
    Add-Type -TypeDefinition $win32Code -OutputAssembly $win32Dll
    Add-Type -Path $win32Dll
  }
} else {
  Add-Type -TypeDefinition $win32Code -OutputAssembly $win32Dll
  Add-Type -Path $win32Dll
}

$AE = [System.Windows.Automation.AutomationElement]
$TS = [System.Windows.Automation.TreeScope]
$CT = [System.Windows.Automation.ControlType]

$script:Params = @{}
if ($env:LISA_UIA_PARAMS) {
  try { $script:Params = $env:LISA_UIA_PARAMS | ConvertFrom-Json } catch { $script:Params = @{} }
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
  try {
    $textPattern = $el.GetCurrentPattern([System.Windows.Automation.TextPattern]::Pattern)
    if ($textPattern) {
      $text = [string]$textPattern.DocumentRange.GetText(3000)
      if ($text) { return $text }
    }
  } catch {}
  try { return [string]$el.Current.Name } catch {}
  return ""
}

function Get-Rect($el) {
  try { return $el.Current.BoundingRectangle } catch { return $null }
}

function Invoke-Element($el) {
	$pattern = $null
	try { $pattern = $el.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern) } catch {}
	if ($pattern) {
		try { $pattern.Invoke(); return $true }
		catch { throw 'UIA_ACTION_OUTCOME_UNKNOWN: the accessible action may have been dispatched; inspect the window before retrying' }
	}
  $rect = Get-Rect $el
  if ($rect -and $rect.Width -gt 0 -and $rect.Height -gt 0) {
		try { [LisaMouse]::Click([int]($rect.X + $rect.Width / 2), [int]($rect.Y + $rect.Height / 2)); return $true }
		catch { throw 'UIA_ACTION_OUTCOME_UNKNOWN: the pointer action may have been dispatched; inspect the window before retrying' }
  }
	try { $el.SetFocus() } catch { return $false }
	try { Start-Sleep -Milliseconds 100; [System.Windows.Forms.SendKeys]::SendWait("{ENTER}"); return $true }
	catch { throw 'UIA_ACTION_OUTCOME_UNKNOWN: the keyboard action may have been dispatched; inspect the window before retrying' }
  return $false
}

function Try-InvokeElementPattern($el, $patternId, $method) {
	$pattern = $null
	try { $pattern = $el.GetCurrentPattern($patternId) } catch { return $null }
	if (-not $pattern) { return $null }
	try {
		switch ($method) {
			'uia_selection' { $pattern.Select() }
			'uia_invoke' { $pattern.Invoke() }
			'uia_toggle' { $pattern.Toggle() }
		}
		return @{ method = $method; attempted = $true; verified = $true }
	} catch {
		return @{ method = $method; attempted = $true; verified = $false }
	}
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

function Send-ActionKeyOnce($keys, $description) {
  try { [System.Windows.Forms.SendKeys]::SendWait($keys) }
  catch { throw "UIA_ACTION_OUTCOME_UNKNOWN: $description may have been dispatched; inspect the application before retrying" }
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
    $app = Get-StartApps -ErrorAction Stop | Where-Object { $_.Name -match '(?i)^whatsapp(?: desktop)?$' } | Select-Object -First 1
    if ($app) {
      Start-Process "explorer.exe" -ArgumentList "shell:AppsFolder\$($app.AppID)" -ErrorAction Stop
      return $true
    }
  } catch {}
  return $false
}

function Test-WhatsAppInstalled {
  try {
    if (Get-AppxPackage -ErrorAction Stop | Where-Object { $_.Name -match '(?i)WhatsApp' } | Select-Object -First 1) { return $true }
  } catch {}
  try {
    if (Get-StartApps -ErrorAction Stop | Where-Object { $_.Name -match '(?i)WhatsApp' } | Select-Object -First 1) { return $true }
  } catch {}
  return [bool](Get-Process WhatsApp.Root -ErrorAction SilentlyContinue | Select-Object -First 1)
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
  if ($win) {
    $processName = ''
    try { $processName = (Get-Process -Id ([int]$win.Current.ProcessId) -ErrorAction Stop).ProcessName } catch {}
    $storeProcessExists = [bool](Get-Process WhatsApp.Root -ErrorAction SilentlyContinue | Select-Object -First 1)
    if ($processName -match '(?i)msedge|chrome|firefox') {
      $win = $null
    } elseif ($processName -notmatch '(?i)whatsapp' -and -not ($processName -match '(?i)ApplicationFrameHost' -and $storeProcessExists)) {
      $win = $null
    }
  }
  if (-not $win -and $autoLaunch) {
    Start-WhatsApp | Out-Null
    $win = Wait-ForWindow 'WhatsApp' 12000
    if ($win) {
      $processName = ''
      try { $processName = (Get-Process -Id ([int]$win.Current.ProcessId) -ErrorAction Stop).ProcessName } catch {}
      if ($processName -match '(?i)msedge|chrome|firefox') { $win = $null }
    }
  }
  return $win
}

function Get-WhatsAppUIState($win) {
  if (-not $win) { return @{ state = 'hidden_or_not_visible'; ready = $false; authenticated = $null; note = 'No visible WhatsApp window is available to inspect.' } }
  $labels = New-Object System.Collections.ArrayList
  foreach ($el in (Get-Elements $win $CT::Text $null 500)) {
    try { if ($el.Current.Name) { [void]$labels.Add([string]$el.Current.Name) } } catch {}
  }
  foreach ($el in (Get-Elements $win $CT::Button $null 150)) {
    try { if ($el.Current.Name) { [void]$labels.Add([string]$el.Current.Name) } } catch {}
  }
  $surface = $labels -join "`n"
  if ($surface -match '(?i)scan (?:the )?qr|link with phone number|use whatsapp on your phone|log ?in|sign ?in|verify your number') {
    return @{ state = 'authentication_required'; ready = $false; authenticated = $false; note = 'WhatsApp requires manual authentication.' }
  }
  if ($surface -match '(?i)loading|starting whatsapp|connecting') {
    return @{ state = 'loading'; ready = $false; authenticated = $null; note = 'WhatsApp is still loading.' }
  }
  if (Find-ChatSearchBox $win) {
    return @{ state = 'ready'; ready = $true; authenticated = $true; note = '' }
  }
  return @{ state = 'accessibility_unavailable'; ready = $false; authenticated = $null; note = 'A visible WhatsApp window exists, but its global contact search is not exposed through UI Automation.' }
}

function Find-ChatSearchBox($win) {
  $winRect = Get-Rect $win
  if (-not $winRect -or $winRect.Width -le 0 -or $winRect.Height -le 0) { return $null }
  $maxY = $winRect.Y + ($winRect.Height * 0.42)
  $maxX = $winRect.X + ($winRect.Width * 0.55)
  $edits = Get-Elements $win $CT::Edit $null 120
  foreach ($el in $edits) {
    $rect = Get-Rect $el
    if (-not $rect -or $rect.Height -le 0 -or $rect.X -ge $maxX -or $rect.Y -ge $maxY) { continue }
    $name = ""
    $autoId = ""
    try { $name = [string]$el.Current.Name } catch {}
    try { $autoId = [string]$el.Current.AutomationId } catch {}
    if ($name -match '(?i)type a message|write a message|search (?:this|in) (?:chat|conversation)|messages') { continue }
    if ($name -match '(?i)search|start new chat|new chat' -or $autoId -match '(?i)global.*search|chat.*search|search.*chat') {
      return $el
    }
  }
  # If the app omits the edit's accessible name, accept only the control that
  # Ctrl+F actually focused inside the left chat-list search region.
  try {
    $focused = $AE::FocusedElement
    if ($focused -and $focused.Current.ControlType -eq $CT::Edit) {
      $rect = Get-Rect $focused
      if ($rect -and $rect.Width -gt 0 -and $rect.X -lt $maxX -and $rect.Y -lt $maxY) { return $focused }
    }
  } catch {}
  return $null
}

function Find-MessageBox($win) {
  $winRect = Get-Rect $win
  if (-not $winRect -or $winRect.Width -le 0 -or $winRect.Height -le 0) { return $null }
  $minY = $winRect.Y + ($winRect.Height * 0.55)
  $minX = $winRect.X + ($winRect.Width * 0.35)
  $edits = Get-Elements $win $CT::Edit $null 120
  $best = $null
  $bestY = -1.0
  foreach ($el in $edits) {
    $rect = Get-Rect $el
    if (-not $rect -or $rect.Height -le 0 -or $rect.Y -lt $minY -or $rect.X -lt $minX) { continue }
    $name = ""
    try { $name = [string]$el.Current.Name } catch {}
    if ($name -match '(?i)search') { continue }
    if ($name -match '(?i)message|type a|write') {
      if ($rect.Y -gt $bestY) { $best = $el; $bestY = $rect.Y }
      continue
    }
    if ($rect.Y -gt $bestY) { $best = $el; $bestY = $rect.Y }
  }
  return $best
}

function Read-WhatsAppDraftValue($box) {
  try {
    $valuePattern = $box.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern)
    if ($valuePattern) { return @{ available = $true; value = [string]$valuePattern.Current.Value } }
  } catch {}
  try {
    $textPattern = $box.GetCurrentPattern([System.Windows.Automation.TextPattern]::Pattern)
    if ($textPattern) { return @{ available = $true; value = ([string]$textPattern.DocumentRange.GetText(4000)).TrimEnd("`r", "`n") } }
  } catch {}
  try {
    $name = [string]$box.Current.Name
    if ($name -match '(?i)^(type a message|write a message)$') { return @{ available = $true; value = '' } }
    if ($name) { return @{ available = $true; value = $name } }
  } catch {}
  return @{ available = $false; value = '' }
}

function Normalize-WhatsAppLabel($value) {
  if ($null -eq $value) { return '' }
  return (([string]$value -split '[\r\n]+')[0] -replace '\s+', ' ').Trim().ToLowerInvariant()
}

function Get-WhatsAppActiveChatLabel($win) {
  # The selected row in the chat list may be stale during search. Verify the
  # header in the conversation pane instead.
  $winRect = Get-Rect $win
  if ($winRect) {
    $minX = $winRect.X + ($winRect.Width * 0.42)
    $headers = @()
    foreach ($el in (Get-Elements $win $CT::Text $null 500)) {
      try {
        $rect = Get-Rect $el
        $name = ([string]$el.Current.Name -replace '\s+', ' ').Trim()
        if ($rect -and $rect.X -ge $minX -and $rect.Y -lt ($winRect.Y + $winRect.Height * 0.24) -and $name.Length -gt 1 -and $name.Length -lt 100 -and $name -notmatch '(?i)^(online|last seen|typing|search|video call|voice call|menu|WhatsApp)$') {
          $headers += [pscustomobject]@{ Y = $rect.Y; Name = $name }
        }
      } catch {}
    }
    if ($headers.Count -gt 0) { return ($headers | Sort-Object Y | Select-Object -First 1).Name }
  }
  return ''
}

function Assert-WhatsAppActiveChat($win, $expectedContact) {
  if ([string]::IsNullOrWhiteSpace($expectedContact)) { throw 'A verified WhatsApp conversation is required for this action' }
  $active = Get-WhatsAppActiveChatLabel $win
  if (-not $active -or (Normalize-WhatsAppLabel $active) -ne (Normalize-WhatsAppLabel $expectedContact)) {
    throw "Active WhatsApp conversation could not be verified as '$expectedContact' (detected '$active')"
  }
  return $active
}

function Open-WhatsAppChat($contact, [bool]$select = $true, [int]$choiceIndex = 0, [string]$expectedCandidate = '') {
  if ([string]::IsNullOrWhiteSpace($contact)) { throw "contact is required" }
  $win = Get-WhatsAppWindow $true
  if (-not $win) {
    throw "WhatsApp window did not open in time to search for '$contact'"
  }
  try {
    $hwnd = [IntPtr][int64]$win.Current.NativeWindowHandle
  } catch { throw 'Could not identify the WhatsApp top-level window handle' }
  if ($hwnd -eq [IntPtr]::Zero) { throw 'WhatsApp has no accessible top-level window; no text was entered' }
  if (-not [LisaWin32]::ForceForeground($hwnd)) { throw 'Could not focus the WhatsApp window; no text was entered' }
  if ([LisaWin32]::GetForegroundWindow() -ne $hwnd) { throw 'WhatsApp did not become the foreground window; no text was entered' }
  Start-Sleep -Milliseconds 180

  $box = Find-ChatSearchBox $win
  if (-not $box) {
    # Ctrl+F focuses search bar in WhatsApp Desktop (both UWP and WebView2 builds)
    [LisaWin32]::SendKeyCombo(@(0x11, 0x46))
    Start-Sleep -Milliseconds 350
    $box = Find-ChatSearchBox $win
  }
  if (-not $box) { throw 'WhatsApp global contact search is not exposed; no text was entered' }
  $state = Get-WhatsAppUIState $win
  if (-not $state.ready) { throw "WhatsApp is not ready for contact search: $($state.note)" }
  try { $box.SetFocus() } catch { throw 'Could not focus WhatsApp global contact search; no text was entered' }
  Start-Sleep -Milliseconds 120
  try {
    if (-not $box.Current.HasKeyboardFocus) { throw 'WhatsApp global contact search did not receive keyboard focus' }
  } catch {
    throw 'Could not verify focus in WhatsApp global contact search; no text was entered'
  }
  [LisaWin32]::SendKeyCombo(@(0x11, 0x41)) # Ctrl+A
  [LisaWin32]::SendKeyCombo(@(0x08)) # Backspace clears an old query
  Start-Sleep -Milliseconds 60
  [LisaWin32]::SendUnicodeText($contact)
  $deadline = (Get-Date).AddSeconds(5)

  # Wait for the UI to finish filtering. Never send text to an arbitrary
  # focused control and never choose the first unrelated result.
  $exact = New-Object System.Collections.ArrayList
  $candidates = New-Object System.Collections.ArrayList
  $winRect = Get-Rect $win
  $splitX = if ($winRect -and $winRect.Width -gt 0) { $winRect.X + ($winRect.Width * 0.45) } else { 520.0 }
  $contactRows = New-Object System.Collections.ArrayList
  do {
    $contactRows.Clear()
    foreach ($item in (Get-Elements $win $CT::ListItem $null 160)) {
      try {
        $r = Get-Rect $item
        if (-not $r -or $r.Width -le 0 -or $r.X -ge $splitX) { continue }
        $rowName = ([string]$item.Current.Name -replace '\s+', ' ').Trim()
        $label = (([string]$item.Current.Name -split '[\r\n]+')[0] -replace '\s+', ' ').Trim()
        if ($label -and (Normalize-WhatsAppLabel $label).Contains((Normalize-WhatsAppLabel $contact))) {
          [void]$contactRows.Add(@{ element = $item; label = $label; display = $rowName })
        }
      } catch {}
    }
    if ($contactRows.Count -gt 0) { break }
    Start-Sleep -Milliseconds 150
  } while ((Get-Date) -lt $deadline)

  if ($contactRows.Count -eq 0) {
    return @{ opened = $false; verified = $false; candidates = @(); reason = 'No visible WhatsApp contact or group matched the search' }
  }

  $exactMatches = New-Object System.Collections.ArrayList
  foreach ($match in $contactRows) {
    if ((Normalize-WhatsAppLabel $match.label) -eq (Normalize-WhatsAppLabel $contact)) { [void]$exactMatches.Add($match) }
  }
  $choices = if ($exactMatches.Count -gt 0) { $exactMatches } else { $contactRows }
  $candidateLabels = @()
  for ($i = 0; $i -lt $choices.Count; $i++) { $candidateLabels += ('{0}. {1}' -f ($i + 1), $choices[$i].display) }
  if (-not $select) {
    return @{ opened = $false; verified = $false; candidates = @($candidateLabels | Select-Object -First 10); reason = 'Search completed; no conversation was selected' }
  }
  if (-not [string]::IsNullOrWhiteSpace($expectedCandidate)) {
    $expectedLabel = ($expectedCandidate -replace '^\s*\d+\.\s*', '').Trim()
    $expectedMatches = @($choices | Where-Object { (Normalize-WhatsAppLabel $_.display) -eq (Normalize-WhatsAppLabel $expectedLabel) })
    if ($expectedMatches.Count -ne 1) {
      return @{ opened = $false; verified = $false; candidates = @($candidateLabels | Select-Object -First 10); reason = 'The previously selected contact is no longer a unique visible result; search again and choose a current result' }
    }
    $targetChoice = $expectedMatches[0]
  } elseif ($choiceIndex -gt 0) {
    if ($choiceIndex -gt $choices.Count) {
      return @{ opened = $false; verified = $false; candidates = @($candidateLabels | Select-Object -First 10); reason = 'The selected WhatsApp result number is no longer available; search again' }
    }
    $targetChoice = $choices[$choiceIndex - 1]
  } elseif ($choices.Count -eq 1) {
    $targetChoice = $choices[0]
  } else {
    return @{ opened = $false; verified = $false; candidates = @($candidateLabels | Select-Object -First 10); reason = 'Multiple WhatsApp contacts or groups match; ask the user to choose a result number' }
  }
  $target = $targetChoice.element
  $matchedTitle = $targetChoice.label
  $selected = $false
  $selection = $null
  try { $selection = $target.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern) } catch {}
  if ($selection) {
    try { $selection.Select(); Start-Sleep -Milliseconds 250; $selected = [bool]$selection.Current.IsSelected }
    catch { throw 'UIA_ACTION_OUTCOME_UNKNOWN: WhatsApp conversation selection may have been dispatched; verify the active chat before retrying' }
  } elseif (Invoke-Element $target) {
    Start-Sleep -Milliseconds 300
  }
  $verified = $false
  $active = ''
  $loadDeadline = (Get-Date).AddSeconds(5)
  do {
    Start-Sleep -Milliseconds 150
    $active = Get-WhatsAppActiveChatLabel $win
    $msgBox = Find-MessageBox $win
    $verified = $active -and (Normalize-WhatsAppLabel $active) -eq (Normalize-WhatsAppLabel $matchedTitle) -and [bool]$msgBox
    if ($verified) { break }
  } while ((Get-Date) -lt $loadDeadline)
  return @{ opened = [bool]$verified; verified = [bool]$verified; matched = $active; candidates = @() }
}

function Set-WhatsAppDraft($body, $expectedContact, [bool]$replace = $false) {
  $win = Get-WhatsAppWindow $false
  if (-not $win) { throw 'WhatsApp is not open; open it and select a verified conversation first' }
  $active = Assert-WhatsAppActiveChat $win $expectedContact
  $box = Find-MessageBox $win
  if (-not $box) { throw 'Could not locate the WhatsApp message input' }
  try { $box.SetFocus() } catch { throw 'Could not focus the WhatsApp message input' }
  if (-not $box.Current.HasKeyboardFocus) { throw 'WhatsApp message input did not receive keyboard focus' }
  $before = Read-WhatsAppDraftValue $box
  if (-not $before.available) { throw 'WhatsApp does not expose the current composer value; refusing to overwrite or append blindly' }
  $oldText = [string]$before.value
  $expected = $oldText + $body
  if ($replace) { $expected = $body }
  if ($replace) { [LisaWin32]::SendKeyCombo(@(0x11, 0x41)); Start-Sleep -Milliseconds 60 }
  [LisaWin32]::SendUnicodeText($body, $true)
  Start-Sleep -Milliseconds 180
  $after = Read-WhatsAppDraftValue $box
  $verified = $after.available -and [string]::Equals(([string]$after.value).Replace("`r`n", "`n"), $expected.Replace("`r`n", "`n"), [StringComparison]::Ordinal)
  return @{ drafted = $true; verified = [bool]$verified; conversation = $active }
}

function Replace-WhatsAppDraftText($oldText, $newText, $expectedContact) {
  if ([string]::IsNullOrWhiteSpace($oldText)) { throw 'The exact draft phrase to replace is required' }
  $win = Get-WhatsAppWindow $false
  if (-not $win) { throw 'WhatsApp is not open; no draft was changed' }
  $active = Assert-WhatsAppActiveChat $win $expectedContact
  $box = Find-MessageBox $win
  if (-not $box) { throw 'Could not locate the WhatsApp message input; no draft was changed' }
  try { $box.SetFocus() } catch { throw 'Could not focus the WhatsApp message input; no draft was changed' }
  if (-not $box.Current.HasKeyboardFocus) { throw 'WhatsApp message input did not receive keyboard focus; no draft was changed' }
  $before = Read-WhatsAppDraftValue $box
  if (-not $before.available) { throw 'WhatsApp does not expose the current draft value; no draft was changed' }
  $current = [string]$before.value
  $first = $current.IndexOf($oldText, [StringComparison]::Ordinal)
  if ($first -lt 0) { throw 'The exact phrase was not found in the current WhatsApp draft; no draft was changed' }
  if ($current.IndexOf($oldText, $first + $oldText.Length, [StringComparison]::Ordinal) -ge 0) {
    throw 'The phrase occurs more than once in the WhatsApp draft; specify a unique phrase so the edit is unambiguous'
  }
  $expected = $current.Substring(0, $first) + $newText + $current.Substring($first + $oldText.Length)
  [LisaWin32]::SendKeyCombo(@(0x11, 0x41))
  [LisaWin32]::SendKeyCombo(@(0x08))
  [LisaMouse]::SendUnicodeText($expected, $true)
  Start-Sleep -Milliseconds 180
  $after = Read-WhatsAppDraftValue $box
  $verified = $after.available -and [string]::Equals(([string]$after.value).Replace("`r`n", "`n"), $expected.Replace("`r`n", "`n"), [StringComparison]::Ordinal)
  if (-not $verified) { throw 'WhatsApp draft phrase replacement could not be verified; inspect the draft before retrying' }
  return @{ verified = $true; conversation = $active }
}

function Clear-WhatsAppDraft($expectedContact) {
  $win = Get-WhatsAppWindow $false
  if (-not $win) { throw 'WhatsApp is not open; no draft was cleared' }
  $active = Assert-WhatsAppActiveChat $win $expectedContact
  $box = Find-MessageBox $win
  if (-not $box) { throw 'Could not locate the WhatsApp message input; no draft was cleared' }
  try { $box.SetFocus() } catch { throw 'Could not focus the WhatsApp message input; no draft was cleared' }
  if (-not $box.Current.HasKeyboardFocus) { throw 'WhatsApp message input did not receive keyboard focus; no draft was cleared' }
  $before = Read-WhatsAppDraftValue $box
  if (-not $before.available) { throw 'WhatsApp does not expose the current draft value; no draft was cleared' }
  [LisaWin32]::SendKeyCombo(@(0x11, 0x41))
  [LisaWin32]::SendKeyCombo(@(0x08))
  Start-Sleep -Milliseconds 120
  $after = Read-WhatsAppDraftValue $box
  if (-not $after.available -or -not [string]::IsNullOrEmpty([string]$after.value)) { throw 'WhatsApp draft could not be verified as cleared' }
  return @{ verified = $true; conversation = $active }
}

function Send-WhatsAppText($body, $expectedContact) {
  if ([string]::IsNullOrWhiteSpace($body)) { throw 'Message body is required' }
  $win = Get-WhatsAppWindow $false
  if (-not $win) { throw 'WhatsApp is not open; no message was sent' }
  $active = Assert-WhatsAppActiveChat $win $expectedContact
  $box = Find-MessageBox $win
  if (-not $box) { throw 'Could not locate the WhatsApp message input; no message was sent' }
  try { $box.SetFocus() } catch { throw 'Could not focus the WhatsApp message input; no message was sent' }
  if (-not $box.Current.HasKeyboardFocus) { throw 'WhatsApp message input did not receive keyboard focus; no message was sent' }
  $existing = Read-WhatsAppDraftValue $box
  if (-not $existing.available) { throw 'WhatsApp does not expose the current composer value; refusing to send an unverified draft' }
  $existingDraft = [string]$existing.value
  if ($existingDraft -and -not [string]::Equals($existingDraft, $body, [StringComparison]::Ordinal)) {
    throw 'The WhatsApp composer already contains a different draft; it was preserved and nothing was sent'
  }
  $recent = @(Get-WhatsAppMessages 1)
  if ($recent.Count -gt 0 -and $recent[0].outgoing -and [string]::Equals([string]$recent[0].body, $body, [StringComparison]::Ordinal)) {
    return @{ sent = $false; verified = $false; duplicate = $true; conversation = $active }
  }
  Start-Sleep -Milliseconds 200
  if (-not [string]::Equals($existingDraft, $body, [StringComparison]::Ordinal)) { [LisaWin32]::SendUnicodeText($body, $true) }
  Start-Sleep -Milliseconds 250
  $draft = Read-WhatsAppDraftValue $box
  if (-not $draft.available -or -not [string]::Equals(([string]$draft.value).Replace("`r`n", "`n"), $body.Replace("`r`n", "`n"), [StringComparison]::Ordinal)) { throw 'Exact draft text could not be verified; no message was sent' }
  # Dispatch Enter exactly once. If the post-send UI check is unavailable the
  # caller receives an explicit unverified result and must not auto-retry.
  Send-ActionKeyOnce "{ENTER}" 'WhatsApp message send'
  $sent = $false
  $cleared = $false
  try {
    Start-Sleep -Milliseconds 700
    foreach ($item in (Get-WhatsAppMessages 100)) {
      if ($item.outgoing -and [string]::Equals([string]$item.body, $body, [StringComparison]::Ordinal)) { $sent = $true; break }
    }
    $afterSend = Read-WhatsAppDraftValue $box
    $cleared = $afterSend.available -and [string]::IsNullOrEmpty([string]$afterSend.value)
  } catch {
    # Dispatch already happened. Report an unverified outcome, never a retryable
    # generic error that could cause the caller to send the message again.
  }
  return @{ sent = $true; actionAttempted = $true; verified = [bool]($sent -and $cleared); conversation = $active }
}

function Get-ExactWhatsAppMessageElement($win, $query) {
  if ([string]::IsNullOrWhiteSpace($query)) { throw 'A message search phrase is required' }
  $winRect = Get-Rect $win
  $minX = if ($winRect) { $winRect.X + ($winRect.Width * 0.40) } else { 0 }
  $matches = New-Object System.Collections.ArrayList
  $seen = @{}
  foreach ($el in (Get-Elements $win $CT::Text $null 1200)) {
    try {
      $value = ((Get-ElementValue $el) -replace '\s+', ' ').Trim()
      $rect = Get-Rect $el
      if (-not $value -or -not $rect -or $rect.X -lt $minX -or $value.IndexOf($query, [StringComparison]::OrdinalIgnoreCase) -lt 0) { continue }
      $key = "$([int]$rect.X):$([int]$rect.Y):$([int]$rect.Width):$([int]$rect.Height):$value"
      if ($seen.ContainsKey($key)) { continue }
      $seen[$key] = $true
      [void]$matches.Add($el)
    } catch {}
  }
  if ($matches.Count -ne 1) { throw "Expected one visible message match for '$query', found $($matches.Count); no message action was performed" }
  return $matches[0]
}

function Invoke-WhatsAppMessageMenuAction($win, $messageElement, $actionName) {
  $rect = Get-Rect $messageElement
  if (-not $rect -or $rect.Width -le 0 -or $rect.Height -le 0) { throw 'The target WhatsApp message has no accessible screen bounds' }
  [LisaWin32]::MouseClick([int]($rect.X + $rect.Width / 2), [int]($rect.Y + $rect.Height / 2), $true, $false)
  Start-Sleep -Milliseconds 180
  foreach ($item in (Get-Elements $win $CT::MenuItem $null 80)) {
    try {
      if ($item.Current.Name -match "(?i)^$([regex]::Escape($actionName))$") {
        if (Invoke-Element $item) { Start-Sleep -Milliseconds 250; return $true }
      }
    } catch {
      if ($_.Exception.Message.StartsWith('UIA_ACTION_OUTCOME_UNKNOWN:')) { throw }
    }
  }
  throw "WhatsApp did not expose the '$actionName' message action in its accessible context menu"
}

function Test-WhatsAppQuotedReplyPreview($win, $query, $expectedQuote = '') {
  foreach ($el in (Get-Elements $win $CT::Text $null 1200)) {
    try {
      $value = ((Get-ElementValue $el) -replace '\s+', ' ').Trim()
      if (-not $value -or $value.IndexOf($query, [StringComparison]::OrdinalIgnoreCase) -lt 0) { continue }
      $parent = [System.Windows.Automation.TreeWalker]::ControlViewWalker.GetParent($el)
      for ($depth = 0; $parent -and $depth -lt 6; $depth++) {
        $parentName = [string]$parent.Current.Name
        if ($parentName -match '(?i)replying to|quoted message') {
          if (-not $expectedQuote) { return $true }
          $normalizedExpected = ($expectedQuote -replace '\s+', ' ').Trim()
          $normalizedParent = ($parentName -replace '\s+', ' ').Trim()
          if ([string]::Equals($value, $normalizedExpected, [StringComparison]::Ordinal) -or $normalizedParent.IndexOf($normalizedExpected, [StringComparison]::Ordinal) -ge 0) { return $true }
        }
        $parent = [System.Windows.Automation.TreeWalker]::ControlViewWalker.GetParent($parent)
      }
    } catch {}
  }
  return $false
}

function Prepare-WhatsAppSpecificReply($contact, $query, $body) {
  if ([string]::IsNullOrWhiteSpace($body)) { throw 'Reply text is required' }
  $chat = Open-WhatsAppChat $contact
  if (-not $chat.verified) { throw "Could not verify WhatsApp conversation '$contact'; no reply was staged" }
  $win = Get-WhatsAppWindow $false
  $null = Assert-WhatsAppActiveChat $win $chat.matched
  $message = Get-ExactWhatsAppMessageElement $win $query
  $quotedMessage = ((Get-ElementValue $message) -replace '\s+', ' ').Trim()
  if (-not $quotedMessage) { throw 'The selected WhatsApp message text is not accessible; no reply was staged' }
  Invoke-WhatsAppMessageMenuAction $win $message 'Reply' | Out-Null
  $previewDeadline = (Get-Date).AddSeconds(3)
  $previewVerified = $false
  do {
    $previewVerified = Test-WhatsAppQuotedReplyPreview $win $query $quotedMessage
    if ($previewVerified) { break }
    Start-Sleep -Milliseconds 120
  } while ((Get-Date) -lt $previewDeadline)
  if (-not $previewVerified) { throw 'WhatsApp did not expose a quoted-reply preview for the selected message; no reply was staged' }
  $box = Find-MessageBox $win
  if (-not $box) { throw 'WhatsApp reply input was not available; no reply was staged' }
  try { $box.SetFocus() } catch { throw 'Could not focus WhatsApp reply input; no reply was staged' }
  if (-not $box.Current.HasKeyboardFocus) { throw 'WhatsApp reply input did not receive keyboard focus; no reply was staged' }
  $existing = Read-WhatsAppDraftValue $box
  if (-not $existing.available) { throw 'WhatsApp reply draft could not be read; no reply was staged' }
  if ($existing.value -and -not [string]::Equals([string]$existing.value, $body, [StringComparison]::Ordinal)) {
    throw 'The WhatsApp reply composer contains a different draft; it was preserved and no reply was staged'
  }
  if (-not [string]::Equals([string]$existing.value, $body, [StringComparison]::Ordinal)) {
    [LisaWin32]::SendUnicodeText($body, $true)
  }
  Start-Sleep -Milliseconds 160
  $draft = Read-WhatsAppDraftValue $box
  if (-not $draft.available -or -not [string]::Equals(([string]$draft.value).Replace("`r`n", "`n"), $body.Replace("`r`n", "`n"), [StringComparison]::Ordinal)) {
    throw 'The exact WhatsApp reply draft could not be verified; no reply was sent'
  }
  return @{ verified = $true; conversation = $chat.matched; quotedMessage = $quotedMessage }
}

function Send-WhatsAppPreparedReply($contact, $query, $body, $expectedQuote) {
  $win = Get-WhatsAppWindow $false
  if (-not $win) { throw 'WhatsApp is not open; the prepared reply was not sent' }
  $active = Assert-WhatsAppActiveChat $win $contact
  if (-not (Test-WhatsAppQuotedReplyPreview $win $query $expectedQuote)) { throw 'The quoted message preview changed or disappeared; no reply was sent' }
  $box = Find-MessageBox $win
  if (-not $box) { throw 'WhatsApp reply input disappeared; no reply was sent' }
  try { $box.SetFocus() } catch { throw 'Could not focus WhatsApp reply input; no reply was sent' }
  if (-not $box.Current.HasKeyboardFocus) { throw 'WhatsApp reply input did not receive keyboard focus; no reply was sent' }
  $draft = Read-WhatsAppDraftValue $box
  if (-not $draft.available -or -not [string]::Equals(([string]$draft.value).Replace("`r`n", "`n"), $body.Replace("`r`n", "`n"), [StringComparison]::Ordinal)) {
    throw 'The approved reply no longer matches the WhatsApp composer; no reply was sent'
  }
  $recent = @(Get-WhatsAppMessages 1)
  if ($recent.Count -gt 0 -and $recent[0].outgoing -and [string]::Equals([string]$recent[0].body, $body, [StringComparison]::Ordinal)) {
    return @{ sent = $false; verified = $false; duplicate = $true; conversation = $active }
  }
  Send-ActionKeyOnce '{ENTER}' 'WhatsApp reply send'
  $sent = $false
  $cleared = $false
  try {
    Start-Sleep -Milliseconds 700
    foreach ($item in (Get-WhatsAppMessages 100)) {
      if ($item.outgoing -and [string]::Equals([string]$item.body, $body, [StringComparison]::Ordinal)) { $sent = $true; break }
    }
    $after = Read-WhatsAppDraftValue $box
    $cleared = $after.available -and [string]::IsNullOrEmpty([string]$after.value)
  } catch {
    # Do not turn a post-dispatch readback failure into a retryable send error.
  }
  return @{ sent = $true; actionAttempted = $true; verified = [bool]($sent -and $cleared); conversation = $active }
}

function Invoke-WhatsAppSpecificReply($contact, $query, $body) {
  $chat = Open-WhatsAppChat $contact
  if (-not $chat.verified) { throw "Could not verify WhatsApp conversation '$contact'; no reply was sent" }
  $win = Get-WhatsAppWindow $false
  $null = Assert-WhatsAppActiveChat $win $chat.matched
  $message = Get-ExactWhatsAppMessageElement $win $query
  Invoke-WhatsAppMessageMenuAction $win $message 'Reply' | Out-Null
  $previewDeadline = (Get-Date).AddSeconds(3)
  $previewVerified = $false
  do {
    $previewVerified = Test-WhatsAppQuotedReplyPreview $win $query
    if ($previewVerified) { break }
    Start-Sleep -Milliseconds 120
  } while ((Get-Date) -lt $previewDeadline)
  if (-not $previewVerified) { throw 'WhatsApp did not expose a quoted-reply preview for the selected message; no reply was sent' }
  $box = Find-MessageBox $win
  if (-not $box) { throw 'WhatsApp reply input was not available; no reply was sent' }
  $result = Send-WhatsAppText $body $chat.matched
  return $result
}

function Invoke-WhatsAppForward($sourceContact, $destinationContact, $query) {
  $source = Open-WhatsAppChat $sourceContact
  if (-not $source.verified) { throw "Could not verify source WhatsApp conversation '$sourceContact'; nothing was forwarded" }
  $win = Get-WhatsAppWindow $false
  $null = Assert-WhatsAppActiveChat $win $source.matched
  $message = Get-ExactWhatsAppMessageElement $win $query
  Invoke-WhatsAppMessageMenuAction $win $message 'Forward' | Out-Null
  Start-Sleep -Milliseconds 350

  $search = $null
  foreach ($edit in (Get-Elements $win $CT::Edit $null 200)) {
    try { if ($edit.Current.Name -match '(?i)search') { $search = $edit; break } } catch {}
  }
  if (-not $search) { throw 'WhatsApp forward recipient search was not accessible; nothing was forwarded' }
  $search.SetFocus()
  [LisaWin32]::SendKeyCombo(@(0x11, 0x41))
  [LisaWin32]::SendUnicodeText($destinationContact)
  Start-Sleep -Milliseconds 700
  $rows = New-Object System.Collections.ArrayList
  foreach ($item in (Get-Elements $win $CT::ListItem $null 160)) {
    try {
      $label = (([string]$item.Current.Name -split '[\r\n]+')[0] -replace '\s+', ' ').Trim()
      if ((Normalize-WhatsAppLabel $label) -eq (Normalize-WhatsAppLabel $destinationContact)) { [void]$rows.Add($item) }
    } catch {}
  }
  if ($rows.Count -ne 1) { throw "Could not uniquely verify forward recipient '$destinationContact'; nothing was forwarded" }
  $selection = $rows[0].GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern)
  if (-not $selection) { throw 'Forward recipient row cannot be selected through UI Automation' }
  $selection.Select()
  Start-Sleep -Milliseconds 150
  $next = $null
  foreach ($button in (Get-Elements $win $CT::Button $null 200)) {
    try { if ($button.Current.Name -match '(?i)^(next|forward)$') { $next = $button; break } } catch {}
  }
  if (-not $next -or -not (Invoke-Element $next)) { throw 'WhatsApp did not accept the selected forward recipient' }
  Start-Sleep -Milliseconds 350
  $finalForward = $null
  foreach ($button in (Get-Elements $win $CT::Button $null 200)) {
    try { if ($button.Current.Name -match '(?i)^forward$') { $finalForward = $button; break } } catch {}
  }
  if (-not $finalForward -or -not (Invoke-Element $finalForward)) { throw 'WhatsApp did not expose a final Forward action; the message was not dispatched' }
  $verified = $false
  try {
    Start-Sleep -Milliseconds 700
    $target = Open-WhatsAppChat $destinationContact
    if ($target.verified) {
      foreach ($item in (Get-WhatsAppMessages 100)) {
        if ($item.outgoing -and ([string]$item.body).IndexOf($query, [StringComparison]::OrdinalIgnoreCase) -ge 0) { $verified = $true; break }
      }
    }
  } catch {
    # The final Forward button was dispatched; preserve an uncertain outcome.
  }
  return @{ sent = $true; actionAttempted = $true; verified = [bool]$verified; conversation = $destinationContact }
}

function Invoke-WhatsAppDownloadAttachment($contact, $query, $destination) {
  if ([string]::IsNullOrWhiteSpace($destination)) { throw 'An explicit destination path is required' }
  $destination = [System.IO.Path]::GetFullPath($destination)
  if (Test-Path $destination) { throw "Destination already exists; choose a new path or approve overwrite separately: $destination" }
  $chat = Open-WhatsAppChat $contact
  if (-not $chat.verified) { throw "Could not verify WhatsApp conversation '$contact'; no attachment was downloaded" }
  $win = Get-WhatsAppWindow $false
  $null = Assert-WhatsAppActiveChat $win $chat.matched
  $attachment = Get-ExactWhatsAppMessageElement $win $query
  if (-not (Invoke-Element $attachment)) { throw 'Could not open the selected WhatsApp attachment' }
  Start-Sleep -Milliseconds 450
  $download = $null
  foreach ($button in (Get-Elements $win $CT::Button $null 300)) {
    try { if ($button.Current.Name -match '(?i)download|save as') { $download = $button; break } } catch {}
  }
  if (-not $download) { throw 'WhatsApp did not expose an accessible Download or Save As button' }
  if (-not (Invoke-Element $download)) { throw 'WhatsApp did not accept the Download action' }
  $dialog = Find-Window '(?i)save as|download' 4000
  if (-not $dialog) { throw 'A save dialog did not appear; destination was not verified' }
  $edits = Get-Elements $dialog $CT::Edit $null 40
  if ($edits.Count -eq 0) { throw 'Could not locate the save dialog filename field' }
  Focus-AndType $edits[$edits.Count - 1] $destination | Out-Null
  [System.Windows.Forms.SendKeys]::SendWait('{ENTER}')
  Start-Sleep -Milliseconds 1000
  if (-not (Test-Path $destination) -or (Get-Item $destination).Length -le 0) { return @{ downloaded = $false; verified = $false; path = $destination } }
  return @{ downloaded = $true; verified = $true; path = $destination; conversation = $chat.matched }
}

function Get-WhatsAppMessages($limit) {
  $win = Get-WhatsAppWindow $false
  if (-not $win) { return @() }
  $messages = New-Object System.Collections.ArrayList
  $texts = Get-Elements $win $CT::Text $null 800
  $winRect = Get-Rect $win
  if (-not $winRect -or $winRect.Width -le 0) { return @() }
  $paneLeft = $winRect.X + ($winRect.Width * 0.40)
  $paneCenter = $paneLeft + (($winRect.X + $winRect.Width - $paneLeft) * 0.58)
  $seen = @{}
  $chrome = 'WhatsApp|Search or start|Type a message|Attach|Voice call|Video call|Menu|Archive|Pinned|Muted|Unread'
  foreach ($el in $texts) {
    $value = ""
    try { $value = Get-ElementValue $el } catch {}
    $value = ($value -replace '\s+', ' ').Trim()
    if ($value.Length -lt 1 -or $value.Length -gt 2000) { continue }
    if ($value -match $chrome) { continue }
    if ($value -match '^\d{1,2}:\d{2}\s*(AM|PM)?$' -or $value -match '^\d{1,2}/\d{1,2}/\d{2,4}$') { continue }
    $rect = Get-Rect $el
    if (-not $rect -or ($rect.X + $rect.Width / 2) -lt $paneLeft) { continue }
    $outgoing = $false
    if (($rect.X + $rect.Width / 2) -gt $paneCenter) { $outgoing = $true }
    $key = "$([int]$rect.X):$([int]$rect.Y):$value"
    if ($seen.ContainsKey($key)) { continue }
    $seen[$key] = $true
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
  $chat = Open-WhatsAppChat $contact
  if (-not $chat.verified) { throw "Could not uniquely verify WhatsApp recipient '$contact'; no attachment was sent" }
  $win = Get-WhatsAppWindow
  if (-not $win) { throw 'WhatsApp window disappeared before attachment send' }
  $active = Assert-WhatsAppActiveChat $win $chat.matched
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
  Send-ActionKeyOnce "{ENTER}" 'WhatsApp file picker selection'
  Start-Sleep -Milliseconds 1500
  # Dispatch one send action only. Prefer the accessible button; use Enter if
  # the button is unavailable. Never try the second route after the first.
  $win2 = Get-WhatsAppWindow
  $sendDispatched = $false
  if ($win2) {
    $sendBtn = $null
    foreach ($b in (Get-Elements $win2 $CT::Button $null 300)) {
      $bn = ""
      try { $bn = $b.Current.Name } catch {}
      if ($bn -match '(?i)^send$|send message') { $sendBtn = $b; break }
    }
    if ($sendBtn) { $sendDispatched = [bool](Invoke-Element $sendBtn) }
  }
  if (-not $sendDispatched) {
    Send-ActionKeyOnce "{ENTER}" 'WhatsApp attachment send'
    $sendDispatched = $true
  }
  if (-not $sendDispatched) { throw 'Could not dispatch attachment send' }
  $fileName = [System.IO.Path]::GetFileName($path)
  $verified = $false
  try {
    Start-Sleep -Milliseconds 700
    foreach ($item in (Get-WhatsAppMessages 100)) {
      if ($item.outgoing -and ([string]$item.body).Contains($fileName)) { $verified = $true; break }
    }
  } catch {
    # The attachment send was dispatched; preserve the uncertain result.
  }
  return @{ sent = $true; actionAttempted = $true; verified = [bool]$verified; conversation = $active; fileName = $fileName }
}

function Invoke-WhatsAppCall($contact, $video) {
  $win = Get-WhatsAppWindow $false
  if (-not $win) { throw 'WhatsApp window is unavailable; no call was started' }
  if ($contact) {
    $chat = Open-WhatsAppChat $contact
    if (-not $chat.verified) { throw "Could not uniquely verify WhatsApp contact '$contact'; no call was started" }
    $active = Assert-WhatsAppActiveChat $win $chat.matched
  } else {
    $active = Get-WhatsAppActiveChatLabel $win
    if (-not $active) { throw 'No active WhatsApp conversation could be verified; no call was started' }
  }
  $pattern = if ($video) { '(?i)video call' } else { '(?i)(voice|audio|phone)?\s*call' }
  $button = $null
  foreach ($b in (Get-Elements $win $CT::Button $null 400)) {
    $bn = ""
    try { $bn = $b.Current.Name } catch {}
    if ($bn -match $pattern) { $button = $b; break }
  }
  if (-not $button) { throw "Could not find the WhatsApp call button" }
  if (-not (Invoke-Element $button)) { throw 'WhatsApp did not accept the call-button action' }
  Start-Sleep -Milliseconds 500
  $callActive = $false
  foreach ($candidate in (Get-Elements $win $CT::Button $null 400)) {
    try { if ($candidate.Current.Name -match '(?i)end (voice|video|audio)?\s*call|hang up') { $callActive = $true; break } } catch {}
  }
  return @{ calling = $true; verified = [bool]$callActive; conversation = $active }
}

# ---------- Outlook ----------

function Get-OutlookWindow { return Find-Window '(?i)outlook|inbox' 0 }

function Get-ActiveOutlookApplication {
  try { return [System.Runtime.InteropServices.Marshal]::GetActiveObject('Outlook.Application') }
  catch { return $null }
}

function Get-OutlookSelectedConversationId {
  $application = Get-ActiveOutlookApplication
  if (-not $application) { return '' }
  try {
    $explorer = $application.ActiveExplorer()
    if (-not $explorer -or $explorer.Selection.Count -ne 1) { return '' }
    $selected = $explorer.Selection.Item(1)
    if ($selected.Class -ne 43) { return '' } # olMail
    return [string]$selected.ConversationID
  } catch { return '' }
}

function Get-OutlookItemRecipientAddresses($item) {
  $addresses = New-Object System.Collections.ArrayList
  try {
    $recipients = $item.Recipients
    for ($index = 1; $index -le $recipients.Count; $index++) {
      $recipient = $recipients.Item($index)
      $address = ''
      try { $address = [string]$recipient.Address } catch {}
      try {
        $entry = $recipient.AddressEntry
        if ($entry -and [string]$entry.Type -eq 'EX') {
          $exchangeUser = $entry.GetExchangeUser()
          if ($exchangeUser -and $exchangeUser.PrimarySmtpAddress) { $address = [string]$exchangeUser.PrimarySmtpAddress }
        }
      } catch {}
      if (-not [string]::IsNullOrWhiteSpace($address)) { [void]$addresses.Add($address.Trim().ToLowerInvariant()) }
    }
  } catch {}
  return @($addresses | Sort-Object -Unique)
}

function Get-OutlookSentItemsSnapshot($expectedRecipients, $expectedSubject, $conversationId) {
  $application = Get-ActiveOutlookApplication
  if (-not $application) { return @{ available = $false; ids = @() } }
  try {
    $namespace = $application.GetNamespace('MAPI')
    $sentFolder = $namespace.GetDefaultFolder(5) # olFolderSentMail
    $items = $sentFolder.Items
    $items.Sort('[SentOn]', $true)
    $expected = @($expectedRecipients | ForEach-Object { [string]$_ -split '[;,]' } | ForEach-Object { $_.Trim().ToLowerInvariant() } | Where-Object { $_ } | Sort-Object -Unique)
    $expectedSet = [string]::Join('|', $expected)
    $sentIds = New-Object System.Collections.ArrayList
    $limit = [Math]::Min([int]$items.Count, 100)
    for ($index = 1; $index -le $limit; $index++) {
      try {
        $item = $items.Item($index)
        if ($item.Class -ne 43) { continue } # olMail
        if (-not [string]::IsNullOrWhiteSpace([string]$conversationId)) {
          if (-not [string]::Equals([string]$item.ConversationID, [string]$conversationId, [StringComparison]::Ordinal)) { continue }
        } else {
          if (-not $expected.Count -or -not [string]::Equals(([string]$item.Subject).Trim(), ([string]$expectedSubject).Trim(), [StringComparison]::OrdinalIgnoreCase)) { continue }
          $actualSet = [string]::Join('|', @(Get-OutlookItemRecipientAddresses $item))
          if (-not [string]::Equals($actualSet, $expectedSet, [StringComparison]::Ordinal)) { continue }
        }
        $entryId = [string]$item.EntryID
        if ($entryId) { [void]$sentIds.Add($entryId) }
      } catch {}
    }
    return @{ available = $true; ids = @($sentIds.ToArray()) }
  } catch {
    return @{ available = $false; ids = @() }
  }
}

function Wait-OutlookSentItem($baseline, $expectedRecipients, $expectedSubject, $conversationId, [int]$timeoutMs = 6000) {
  if (-not $baseline.available) { return $false }
  $deadline = (Get-Date).AddMilliseconds([Math]::Max(500, [Math]::Min(10000, $timeoutMs)))
  do {
    $current = Get-OutlookSentItemsSnapshot $expectedRecipients $expectedSubject $conversationId
    if ($current.available) {
      foreach ($entryId in $current.ids) {
        if ($baseline.ids -notcontains [string]$entryId) { return $true }
      }
    }
    Start-Sleep -Milliseconds 400
  } while ((Get-Date) -lt $deadline)
  return $false
}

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
  $sentItemsBefore = Get-OutlookSentItemsSnapshot @($to) $subject ''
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
  if (-not (Set-OutlookField $compose '(?i)^subject' $subject)) { throw "Could not locate the Subject field" }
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
  Send-ActionKeyOnce "^({ENTER})" 'Outlook email send'
  $verified = Wait-OutlookSentItem $sentItemsBefore @($to) $subject '' 6000
  return @{ sent = $true; actionAttempted = $true; verified = [bool]$verified }
}

function Invoke-OutlookReply($body) {
  $win = Get-OutlookWindow
  if (-not $win) { throw "Outlook window is not open; run the open action first" }
  $conversationId = Get-OutlookSelectedConversationId
  $sentItemsBefore = Get-OutlookSentItemsSnapshot $null '' $conversationId
  $replyBtn = $null
  foreach ($b in (Get-Elements $win $CT::Button $null 400)) {
    $bn = ""
    try { $bn = $b.Current.Name } catch {}
    if ($bn -match '(?i)^reply$|reply all') { $replyBtn = $b; break }
  }
  if (-not $replyBtn) {
    # Keyboard fallback: Ctrl+R replies to the selected message.
    Send-ActionKeyOnce "^r" 'Outlook reply compose action'
    Start-Sleep -Milliseconds 1500
  } else {
    Invoke-Element $replyBtn | Out-Null
    Start-Sleep -Milliseconds 1500
  }
  $compose = Wait-ForWindow '(?i)(message|compose|reply)' 8000
  if (-not $compose) { $compose = Get-OutlookWindow }
  if (-not $compose) { throw 'Could not verify the Outlook reply composer; no reply was sent' }
  $bodyEl = $null; $bestArea = -1.0
  foreach ($el in (Get-Elements $compose $CT::Edit $null 300)) {
    $rect = Get-Rect $el
    if ($rect -and ($rect.Width * $rect.Height) -gt $bestArea) { $bodyEl = $el; $bestArea = $rect.Width * $rect.Height }
  }
  if (-not $bodyEl) { throw 'Could not locate the Outlook reply body; no reply was sent' }
  try { $bodyEl.SetFocus() } catch { throw 'Could not focus the Outlook reply body; no reply was sent' }
  Start-Sleep -Milliseconds 200
  Send-Text $body
  Start-Sleep -Milliseconds 400
  Send-ActionKeyOnce "^({ENTER})" 'Outlook reply send'
  $verified = Wait-OutlookSentItem $sentItemsBefore $null '' $conversationId 6000
  return @{ sent = $true; actionAttempted = $true; verified = [bool]$verified }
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
  foreach ($w in ([LisaWin32]::ListOpenWindows())) {
    $pname = if ($procs.ContainsKey([int]$w.pid)) { $procs[[int]$w.pid] } else { "" }
    [void]$list.Add(@{
      hwnd       = $w.hwnd
      pid        = $w.pid
      process    = $pname
      title      = $w.title
      minimized  = $w.minimized
      maximized  = $w.maximized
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
        minimized  = [LisaWin32]::IsIconic($p.MainWindowHandle)
        maximized  = [LisaWin32]::IsZoomed($p.MainWindowHandle)
        foreground = ($p.MainWindowHandle -eq [LisaWin32]::GetForegroundWindow())
        rect       = @{ x = 0; y = 0; width = 0; height = 0 }
      })
    }
  }
  return @($list)
}

function Find-TargetWindowHandle($target) {
  if ([string]::IsNullOrWhiteSpace($target) -or $target -eq 'foreground' -or $target -eq 'active') {
    $fg = [LisaWin32]::GetForegroundWindow()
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
    [void][LisaWin32]::ForceForeground([IntPtr][int64]$win.hwnd)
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
      [void][LisaWin32]::ForceForeground([IntPtr][int64]$win.hwnd)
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
        [void][LisaWin32]::ForceForeground([IntPtr][int64]$win.hwnd)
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
    'focus'    { [void][LisaWin32]::ForceForeground($hwnd) }
    'restore'  { [void][LisaWin32]::ShowWindow($hwnd, 9) }
    'minimize' { [void][LisaWin32]::ShowWindow($hwnd, 6) }
    'maximize' { [void][LisaWin32]::ShowWindow($hwnd, 3); [void][LisaWin32]::ForceForeground($hwnd) }
    'close'    {
      [void][LisaWin32]::PostMessage($hwnd, [LisaWin32]::WM_CLOSE, [IntPtr]::Zero, [IntPtr]::Zero)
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
  Start-Sleep -Milliseconds 120
  if ($action -in @('focus', 'maximize')) {
    if ([LisaWin32]::GetForegroundWindow() -ne $hwnd) { throw "Could not verify foreground focus for '$target'" }
    if ([LisaWin32]::IsIconic($hwnd)) { throw "Window '$target' is still minimized" }
    if ($action -eq 'maximize' -and -not [LisaWin32]::IsZoomed($hwnd)) { throw "Could not verify that '$target' was maximized" }
  } elseif ($action -eq 'restore') {
    if ([LisaWin32]::IsIconic($hwnd) -or -not [LisaWin32]::IsWindowVisible($hwnd)) { throw "Could not verify that '$target' was restored" }
  } elseif ($action -eq 'minimize') {
    if (-not [LisaWin32]::IsIconic($hwnd)) { throw "Could not verify that '$target' was minimized" }
  } elseif ($action -eq 'close') {
    if (Get-OpenWindowsList | Where-Object { $_.hwnd -eq [int64]$win.hwnd }) { throw "Window '$target' remained open after close was requested" }
  }
  if ($action -in @('focus', 'restore', 'minimize', 'maximize')) {
    $win.minimized = [LisaWin32]::IsIconic($hwnd)
    $win.maximized = [LisaWin32]::IsZoomed($hwnd)
    $win.foreground = ([LisaWin32]::GetForegroundWindow() -eq $hwnd)
    $win.visible = [LisaWin32]::IsWindowVisible($hwnd)
    $script:Response.windowVerified = $true
  }
  return $win
}

function Get-UIElementsSummary($target, [int]$max = 120) {
  $winInfo = Find-TargetWindowHandle $target
  if (-not $winInfo) { throw "No open window matching '$target'" }
  $aeWin = Get-AutomationWindowForHandle $winInfo
  if (-not $aeWin) { throw "UI Automation unavailable for window '$($winInfo.title)'" }
  $items = New-Object System.Collections.ArrayList
  $namedPanes = New-Object System.Collections.ArrayList
  $all = $aeWin.FindAll($TS::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
  foreach ($el in $all) {
    if ($items.Count -ge $max) { break }
    try {
      $ct = $el.Current.ControlType.ProgrammaticName -replace '^ControlType\.', ''
      $isPaneFallback = $ct -eq 'Pane'
      if ($ct -notin @('Button','Edit','MenuItem','ListItem','TabItem','ComboBox','CheckBox','RadioButton','Hyperlink','Document','Text','Pane')) { continue }
      $name = ($el.Current.Name -replace '\s+', ' ').Trim()
      $autoId = [string]$el.Current.AutomationId
      if (-not $name -and -not $autoId -and $ct -ne 'Edit') { continue }
      $rect = $el.Current.BoundingRectangle
      if ($rect.IsEmpty -or $rect.Width -le 0 -or $rect.Height -le 0) { continue }
      $index = $items.Count + 1
      if ($isPaneFallback) {
        if ($namedPanes.Count -ge $max) { continue }
        $index = $namedPanes.Count + 1
      }
      $summary = @{
        index        = $index
        name         = $name
        automationId = $autoId
        controlType  = $ct
        x            = [int]$rect.X
        y            = [int]$rect.Y
        width        = [int]$rect.Width
        height       = [int]$rect.Height
      }
      if ($isPaneFallback) { [void]$namedPanes.Add($summary) }
      else { [void]$items.Add($summary) }
    } catch {}
  }
  # Some accessibility providers expose a named, bounded Pane for each visible
  # control instead of its semantic Button/Edit/Text type. Use those only as a
  # last-resort visual/context fallback; action dispatch still requires an
  # explicitly supported interactive control type.
  $visibleItems = if ($items.Count -gt 0) { @($items) } else { @($namedPanes) }
  return @{ window = $winInfo; elements = $visibleItems }
}

function Find-UIElementsSummary($target, $name, $role, $automationId, [int]$max = 25) {
  $res = Get-UIElementsSummary $target 800
  $items = New-Object System.Collections.ArrayList
  foreach ($item in $res.elements) {
    if ($name -and ([string]$item.name -notmatch [regex]::Escape($name))) { continue }
    if ($role -and -not [string]::Equals([string]$item.controlType, $role, [StringComparison]::OrdinalIgnoreCase)) { continue }
    if ($automationId -and -not [string]::Equals([string]$item.automationId, $automationId, [StringComparison]::Ordinal)) { continue }
    $item.index = $items.Count + 1
    [void]$items.Add($item)
    if ($items.Count -ge $max) { break }
  }
  return @{ window = $res.window; elements = @($items) }
}

function Get-VisibleAccessibleText($target, [int]$max = 100) {
  $winInfo = Find-TargetWindowHandle $target
  if (-not $winInfo) { throw "No active or matching window found" }
  $aeWin = Get-AutomationWindowForHandle $winInfo
  if (-not $aeWin) { throw "UI Automation unavailable for window '$($winInfo.title)'" }
  $items = New-Object System.Collections.ArrayList
  $seen = @{}
  foreach ($el in (Get-Elements $aeWin $null $null 1200)) {
    try {
      if ($el.Current.IsOffscreen) { continue }
      $value = ((Get-ElementValue $el) -replace '\s+', ' ').Trim()
      if (-not $value -or $value.Length -gt 3000 -or $seen.ContainsKey($value)) { continue }
      $seen[$value] = $true
      [void]$items.Add($value)
      if ($items.Count -ge $max) { break }
    } catch {}
  }
  return @{ window = $winInfo; text = (@($items) -join "`n") }
}

function Get-SelectedAccessibleText($target) {
  $winInfo = Find-TargetWindowHandle $target
  if (-not $winInfo) { return '' }
  try {
    $focused = $AE::FocusedElement
    if (-not $focused -or $focused.Current.ProcessId -ne [int]$winInfo.pid) { return '' }
    $pattern = $focused.GetCurrentPattern([System.Windows.Automation.TextPattern]::Pattern)
    if (-not $pattern) { return '' }
    $ranges = $pattern.GetSelection()
    foreach ($range in $ranges) {
      $selected = ([string]$range.GetText(1000) -replace '\s+', ' ').Trim()
      if ($selected) { return $selected.Substring(0, [Math]::Min(1000, $selected.Length)) }
    }
  } catch {}
  return ''
}

function Select-AccessibleText($target, $text) {
  if ([string]::IsNullOrWhiteSpace($text)) { throw 'text is required' }
  $winInfo = Find-TargetWindowHandle $target
  if (-not $winInfo) { throw "No active or matching window found" }
  $aeWin = Get-AutomationWindowForHandle $winInfo
  if (-not $aeWin) { throw "UI Automation unavailable for window '$($winInfo.title)'" }
  foreach ($el in (Get-Elements $aeWin $null $null 1200)) {
    try {
      $pattern = $el.GetCurrentPattern([System.Windows.Automation.TextPattern]::Pattern)
      if (-not $pattern) { continue }
      $range = $pattern.DocumentRange.FindText($text, $false, $false)
      if (-not $range) { continue }
      $range.Select()
      $selected = [string]$range.GetText(-1)
      if ($selected -ceq $text) { return @{ selected = $selected; verified = $true } }
    } catch {}
  }
  throw 'Could not select the exact text through UI Automation TextPattern.'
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
  $role = [string](Get-Param 'role')
  $autoId = [string](Get-Param 'automationId')
  $index = [int](Get-Param 'index' 0)
  $useOcr = [bool](Get-Param 'useOcr' $true)
  $button = ([string](Get-Param 'button' '')).ToLowerInvariant()
  $rightClick = [bool](Get-Param 'rightClick' $false)
  if (-not $button) { $button = if ($rightClick) { 'right' } else { 'left' } }
  if ($button -notin @('left', 'right', 'middle')) { throw "Unsupported mouse button '$button'" }
  $rightClick = ($button -eq 'right')
  $doubleClick = [bool](Get-Param 'doubleClick' $false)

  $winInfo = Find-TargetWindowHandle $targetWin
  if (-not $winInfo) { throw "No active or matching window found" }
  [void][LisaWin32]::ForceForeground([IntPtr][int64]$winInfo.hwnd)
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
        if ($role -and -not [string]::Equals(($ct.ProgrammaticName -replace '^ControlType\.', ''), $role, [StringComparison]::OrdinalIgnoreCase)) { continue }
        if ($autoId) {
          if ($el.Current.AutomationId -eq $autoId) { [void]$matches.Add($el) }
          continue
        }
        $elName = ''
        $elHelp = ''
        $elId = ''
        try { $elName = [string]$el.Current.Name } catch {}
        try { $elHelp = [string]$el.Current.HelpText } catch {}
        try { $elId = [string]$el.Current.AutomationId } catch {}
        if ($esc -and (($elName -match "(?i)$esc") -or ($elHelp -match "(?i)$esc") -or ($elId -match "(?i)$esc"))) {
          if ($ct -in @($CT::Button, $CT::MenuItem, $CT::ListItem, $CT::TabItem, $CT::Hyperlink, $CT::CheckBox, $CT::RadioButton, $CT::ComboBox, $CT::Edit, $CT::Document, $CT::Image, $CT::DataItem, $CT::TreeItem)) {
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
      if (-not $chosen.Current.IsEnabled) { throw "UI element '$($chosen.Current.Name)' is disabled" }
      # Prefer a semantic UIA action only for standard single left-click.
      if ($button -eq 'left' -and -not $doubleClick) {
        foreach ($candidate in @(
          @{ id = [System.Windows.Automation.SelectionItemPattern]::Pattern; method = 'uia_selection' },
          @{ id = [System.Windows.Automation.InvokePattern]::Pattern; method = 'uia_invoke' },
          @{ id = [System.Windows.Automation.TogglePattern]::Pattern; method = 'uia_toggle' }
        )) {
          $action = Try-InvokeElementPattern $chosen $candidate.id $candidate.method
          if ($action) {
            return @{ method = $action.method; clicked = [string]$chosen.Current.Name; verified = $action.verified; actionAttempted = $action.attempted }
          }
        }
      }
      $rect = Get-Rect $chosen
      if ($rect -and $rect.Width -gt 0 -and $rect.Height -gt 0) {
        try {
          [LisaWin32]::MouseClickButton([int]($rect.X + $rect.Width / 2), [int]($rect.Y + $rect.Height / 2), $button, $doubleClick)
          return @{ method = "uia_mouse_${button}" + $(if ($doubleClick) { '_double' } else { '' }); clicked = [string]$chosen.Current.Name; verified = $false; actionAttempted = $true }
        } catch {
          return @{ method = "uia_mouse_${button}"; clicked = [string]$chosen.Current.Name; verified = $false; actionAttempted = $true }
        }
      }
      if ($button -eq 'left' -and -not $doubleClick) {
        try {
          if (Invoke-Element $chosen) {
            return @{ method = 'uia_fallback'; clicked = [string]$chosen.Current.Name; verified = $false; actionAttempted = $true }
          }
        } catch {
          if ($_.Exception.Message.StartsWith('UIA_ACTION_OUTCOME_UNKNOWN:')) {
            return @{ method = 'uia_fallback'; clicked = [string]$chosen.Current.Name; verified = $false; actionAttempted = $true }
          }
          throw
        }
      }
    }
  }

  # Windows OCR fallback when UI Automation tree doesn't expose element
  if ($useOcr -and $name) {
    $ocrRes = Invoke-WindowOCR $targetWin
    $esc = [regex]::Escape($name)
    foreach ($line in $ocrRes.lines) {
      if ($line.text -match "(?i)$esc") {
        try {
          [LisaWin32]::MouseClickButton([int]($line.x + $line.width / 2), [int]($line.y + $line.height / 2), $button, $doubleClick)
          return @{ method = "ocr_${button}" + $(if ($doubleClick) { '_double' } else { '' }); clicked = $line.text; verified = $false; actionAttempted = $true }
        } catch {
          return @{ method = "ocr_${button}"; clicked = $line.text; verified = $false; actionAttempted = $true }
        }
      }
    }
  }
  throw "Could not locate clickable element '$name'"
}

function Invoke-GenericType {
  $targetWin = [string](Get-Param 'window')
  $elementName = [string](Get-Param 'element')
  $automationId = [string](Get-Param 'automationId')
  $text = [string](Get-Param 'text')
  $submit = [bool](Get-Param 'submit' $false)
  $clear = [bool](Get-Param 'clear' $false)
  $expectedHwnd = [int64](Get-Param 'expectedHwnd' 0)
  if ([string]::IsNullOrEmpty($text)) { throw "text is required" }

  $targetElement = $null
  $lookupTarget = if ($targetWin) { $targetWin } else { 'foreground' }
  $winInfo = Find-TargetWindowHandle $lookupTarget
  if (-not $winInfo) { throw "No active or matching window found" }
  if ($expectedHwnd -gt 0 -and [int64]$winInfo.hwnd -ne $expectedHwnd) {
    throw "The active application changed; dictated text was not entered"
  }
  if ($targetWin) {
    [void][LisaWin32]::ForceForeground([IntPtr][int64]$winInfo.hwnd)
    Start-Sleep -Milliseconds 120
  }
  $aeWin = Get-AutomationWindowForHandle $winInfo
  if ($elementName -or $automationId) {
    $all = $aeWin.FindAll($TS::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
    $esc = if ($elementName) { [regex]::Escape($elementName) } else { '' }
    $fallbackCandidate = $null
    foreach ($el in $all) {
      try {
        if ($automationId) {
          if ($el.Current.AutomationId -eq $automationId) { $targetElement = $el; break }
          continue
        }
        $ct = $el.Current.ControlType
        if ($ct -notin @($CT::Edit, $CT::Document, $CT::ComboBox)) { continue }
        $elName = ''
        $elHelp = ''
        $elId = ''
        try { $elName = [string]$el.Current.Name } catch {}
        try { $elHelp = [string]$el.Current.HelpText } catch {}
        try { $elId = [string]$el.Current.AutomationId } catch {}
        if (($elName -match "(?i)$esc") -or ($elHelp -match "(?i)$esc") -or ($elId -match "(?i)$esc")) {
          if ($ct -eq $CT::Edit) { $targetElement = $el; break }
          if (-not $fallbackCandidate) { $fallbackCandidate = $el }
        }
      } catch {}
    }
    if (-not $targetElement -and $fallbackCandidate) { $targetElement = $fallbackCandidate }
    if (($elementName -or $automationId) -and -not $targetElement) {
      throw "Could not locate the requested text input '$elementName' in '$($winInfo.title)'"
    }
    try { $targetElement.SetFocus() } catch {
      $rect = Get-Rect $targetElement
      if ($rect -and $rect.Width -gt 0 -and $rect.Height -gt 0) {
        [LisaWin32]::MouseClickButton([int]($rect.X + $rect.Width / 2), [int]($rect.Y + $rect.Height / 2), 'left', $false)
        Start-Sleep -Milliseconds 100
      } else {
        throw "Could not focus the requested text input"
      }
    }
    Start-Sleep -Milliseconds 80
    if (-not $targetElement.Current.HasKeyboardFocus) {
      $rect = Get-Rect $targetElement
      if ($rect -and $rect.Width -gt 0 -and $rect.Height -gt 0) {
        [LisaWin32]::MouseClickButton([int]($rect.X + $rect.Width / 2), [int]($rect.Y + $rect.Height / 2), 'left', $false)
        Start-Sleep -Milliseconds 100
      }
    }
    if (-not $targetElement.Current.HasKeyboardFocus) { throw "The requested text input did not receive keyboard focus" }
  } else {
    try { $targetElement = [System.Windows.Automation.AutomationElement]::FocusedElement } catch {}
  }
  if ($expectedHwnd -gt 0) {
    if (-not $targetElement) { throw "No accessible text input has keyboard focus; dictated text was not entered" }
    try {
      $controlHwnd = [int64]$targetElement.Current.NativeWindowHandle
      if ($controlHwnd -gt 0 -and $controlHwnd -ne $expectedHwnd) {
        throw "The focused text field belongs to a different application; dictated text was not entered"
      }
      $controlName = [string]$targetElement.Current.ControlType.ProgrammaticName
      if ($controlName -notmatch 'Edit|Document|ComboBox') {
        throw "The focused control is not an editable text field; dictated text was not entered"
      }
      if (-not $targetElement.Current.HasKeyboardFocus) {
        throw "The text field is not focused; dictated text was not entered"
      }
    } catch {
      throw "The focused text field could not be verified; dictated text was not entered"
    }
  }
  $before = if ($targetElement) { Get-ElementValue $targetElement } else { '' }
  Start-Sleep -Milliseconds 80
  if ($expectedHwnd -gt 0 -and [int64][LisaWin32]::GetForegroundWindow() -ne $expectedHwnd) {
    throw "The active application changed; dictated text was not entered"
  }
  if ($expectedHwnd -gt 0) {
    try {
      $focusedNow = [System.Windows.Automation.AutomationElement]::FocusedElement
      $originalRuntimeId = (($targetElement.GetRuntimeId() | ForEach-Object { [string]$_ }) -join ',')
      $currentRuntimeId = if ($focusedNow) { (($focusedNow.GetRuntimeId() | ForEach-Object { [string]$_ }) -join ',') } else { '' }
      if ($currentRuntimeId -ne $originalRuntimeId) { throw "The focused text field changed; dictated text was not entered" }
    } catch {
      throw "The focused text field changed; dictated text was not entered"
    }
  }
  if ($clear) {
    [LisaWin32]::SendKeyCombo(@(0x11, 0x41)) # Ctrl+A
    Start-Sleep -Milliseconds 30
    [LisaWin32]::SendKeyCombo(@(0x08)) # Backspace
    Start-Sleep -Milliseconds 30
  }
  # Foreground voice typing uses Shift+Enter for line breaks so a transcript
  # containing a newline can never submit a chat or mail message.
  [LisaWin32]::SendUnicodeText($text, ($expectedHwnd -gt 0))
  if ($submit) {
    Start-Sleep -Milliseconds 60
    [LisaWin32]::SendKeyCombo(@(0x0D))
  }
  $verified = $false
  if ($targetElement) {
    Start-Sleep -Milliseconds 100
    $after = Get-ElementValue $targetElement
    $verified = $after.EndsWith($text, [StringComparison]::Ordinal) -or ($after -eq ($before + $text)) -or ($clear -and ($after -eq $text))
  }
  $detail = if ($verified) { 'target value contains the typed text' } else { 'input was dispatched; target value was not readable for verification' }
  return @{ typed = $text.Length; method = 'send_input'; verified = $verified; detail = $detail }
}

function Find-ScrollablePattern($aeWin) {
  if (-not $aeWin) { return $null }
  try {
    $focused = [System.Windows.Automation.AutomationElement]::FocusedElement
    $node = $focused
    for ($depth = 0; $depth -lt 8 -and $node; $depth++) {
      try {
        $p = $node.GetCurrentPattern([System.Windows.Automation.ScrollPattern]::Pattern)
        if ($p -and ($p.Current.VerticallyScrollable -or $p.Current.HorizontallyScrollable)) { return $p }
      } catch {}
      try { $node = [System.Windows.Automation.TreeWalker]::ControlViewWalker.GetParent($node) } catch { break }
    }
  } catch {}
  try {
    $all = $aeWin.FindAll($TS::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
    $checked = 0
    foreach ($el in $all) {
      if ($checked++ -gt 200) { break }
      try {
        $p = $el.GetCurrentPattern([System.Windows.Automation.ScrollPattern]::Pattern)
        if ($p -and ($p.Current.VerticallyScrollable -or $p.Current.HorizontallyScrollable)) { return $p }
      } catch {}
    }
  } catch {}
  return $null
}

function Invoke-GenericScroll {
  $targetWin = [string](Get-Param 'window')
  $direction = ([string](Get-Param 'direction' 'down')).ToLowerInvariant()
  $amount = [int](Get-Param 'amount' 5)
  $smooth = [bool](Get-Param 'smooth' $false)
  $speed = ([string](Get-Param 'speed' 'normal')).ToLowerInvariant()
  if ($amount -lt 1) { $amount = 5 }
  if ($amount -gt 50) { $amount = 50 }
  if ($direction -notin @('up', 'down', 'left', 'right', 'top', 'bottom')) {
    throw "Unsupported scroll direction '$direction'"
  }

  $lookupTarget = if ($targetWin) { $targetWin } else { 'foreground' }
  $winInfo = Find-TargetWindowHandle $lookupTarget
  if (-not $winInfo) { throw "No active or matching window found to scroll" }
  $hwnd = [IntPtr][int64]$winInfo.hwnd
  if ($targetWin) {
    [void][LisaWin32]::ForceForeground($hwnd)
    Start-Sleep -Milliseconds 80
  }

  $aeWin = Get-AutomationWindowForHandle $winInfo
  $scrollPattern = Find-ScrollablePattern $aeWin
  if ($scrollPattern) {
    $beforeV = -1.0; $beforeH = -1.0
    try { $beforeV = [double]$scrollPattern.Current.VerticalScrollPercent } catch {}
    try { $beforeH = [double]$scrollPattern.Current.HorizontalScrollPercent } catch {}
    try {
      $sa = [System.Windows.Automation.ScrollAmount]
      switch ($direction) {
        'top' { if ($scrollPattern.Current.VerticallyScrollable) { $scrollPattern.SetScrollPercent(-1, 0) } }
        'bottom' { if ($scrollPattern.Current.VerticallyScrollable) { $scrollPattern.SetScrollPercent(-1, 100) } }
        'up' { if ($scrollPattern.Current.VerticallyScrollable) { $scrollPattern.Scroll($sa::NoAmount, $(if ($amount -ge 4) { $sa::LargeDecrement } else { $sa::SmallDecrement })) } }
        'down' { if ($scrollPattern.Current.VerticallyScrollable) { $scrollPattern.Scroll($sa::NoAmount, $(if ($amount -ge 4) { $sa::LargeIncrement } else { $sa::SmallIncrement })) } }
        'left' { if ($scrollPattern.Current.HorizontallyScrollable) { $scrollPattern.Scroll($(if ($amount -ge 4) { $sa::LargeDecrement } else { $sa::SmallDecrement }), $sa::NoAmount) } }
        'right' { if ($scrollPattern.Current.HorizontallyScrollable) { $scrollPattern.Scroll($(if ($amount -ge 4) { $sa::LargeIncrement } else { $sa::SmallIncrement }), $sa::NoAmount) } }
      }
      Start-Sleep -Milliseconds 80
      $afterV = $beforeV; $afterH = $beforeH
      try { $afterV = [double]$scrollPattern.Current.VerticalScrollPercent } catch {}
      try { $afterH = [double]$scrollPattern.Current.HorizontalScrollPercent } catch {}
      $changed = ($afterV -ne $beforeV) -or ($afterH -ne $beforeH)
      if ($changed) {
        return @{ scrolled = $direction; amount = $amount; method = 'uia_scroll_pattern'; verified = $true; detail = 'scroll position changed' }
      }
    } catch {}
  }

  # Ensure cursor is inside the target window so MOUSEEVENTF_WHEEL/HWHEEL targets it,
  # not whatever window happens to sit under the pointer.
  $rect = New-Object LisaWin32+RECT
  if ([LisaWin32]::GetWindowRect($hwnd, [ref]$rect)) {
    $cx = [int](($rect.Left + $rect.Right) / 2)
    $cy = [int](($rect.Top + $rect.Bottom) / 2)
    [LisaWin32]::MouseMove($cx, $cy)
    Start-Sleep -Milliseconds 30
  }

  $steps = if ($smooth -or $speed -eq 'slow') { [Math]::Max(3, [Math]::Min(12, $amount)) } else { 1 }
  $delayMs = switch ($speed) {
    'slow' { 45 }
    'fast' { 10 }
    default { 20 }
  }
  $multiplier = switch ($speed) {
    'slow' { 80 }
    'fast' { 180 }
    default { 120 }
  }
  $totalDelta = $multiplier * $amount

  switch ($direction) {
    'top' { [LisaWin32]::SendKeyCombo(@(0x11, 0x24)) }    # Ctrl+Home
    'bottom' { [LisaWin32]::SendKeyCombo(@(0x11, 0x23)) } # Ctrl+End
    'up' { if ($steps -gt 1) { [LisaWin32]::MouseWheelSmooth($totalDelta, $steps, $delayMs) } else { [LisaWin32]::MouseWheel($totalDelta) } }
    'down' { if ($steps -gt 1) { [LisaWin32]::MouseWheelSmooth(-$totalDelta, $steps, $delayMs) } else { [LisaWin32]::MouseWheel(-$totalDelta) } }
    'left' { if ($steps -gt 1) { [LisaWin32]::MouseHorizontalWheelSmooth(-$totalDelta, $steps, $delayMs) } else { [LisaWin32]::MouseHorizontalWheel(-$totalDelta) } }
    'right' { if ($steps -gt 1) { [LisaWin32]::MouseHorizontalWheelSmooth($totalDelta, $steps, $delayMs) } else { [LisaWin32]::MouseHorizontalWheel($totalDelta) } }
  }

  $verified = $false
  $detail = 'scroll input dispatched to target window'
  if ($scrollPattern) {
    Start-Sleep -Milliseconds 80
    try {
      $afterV2 = [double]$scrollPattern.Current.VerticalScrollPercent
      $afterH2 = [double]$scrollPattern.Current.HorizontalScrollPercent
      if ($afterV2 -ne $beforeV -or $afterH2 -ne $beforeH) {
        $verified = $true
        $detail = 'scroll position verified via UI Automation'
      }
    } catch {}
  }
  return @{ scrolled = $direction; amount = $amount; method = 'send_input'; verified = $verified; detail = $detail }
}

function Invoke-MouseMove {
  $x = [int](Get-Param 'x' 0)
  $y = [int](Get-Param 'y' 0)
  $relative = [bool](Get-Param 'relative' $false)
  if ($relative) {
    $point = [LisaWin32]::GetMousePosition()
    $x = $point.X + $x
    $y = $point.Y + $y
  }
  [LisaWin32]::MouseMove($x, $y)
  $point = [LisaWin32]::GetMousePosition()
  return @{ x = $point.X; y = $point.Y }
}

function Invoke-MouseClick {
  $x = [int](Get-Param 'x' 0)
  $y = [int](Get-Param 'y' 0)
  $button = ([string](Get-Param 'button' 'left')).ToLowerInvariant()
  if ($button -notin @('left', 'right', 'middle')) { throw "Unsupported mouse button '$button'" }
  $doubleClick = [bool](Get-Param 'doubleClick' $false)
  [LisaWin32]::MouseClickButton($x, $y, $button, $doubleClick)
  $point = [LisaWin32]::GetMousePosition()
  return @{ x = $point.X; y = $point.Y; button = $button }
}

function Invoke-MouseDrag {
  $fromX = [int](Get-Param 'fromX' 0)
  $fromY = [int](Get-Param 'fromY' 0)
  $toX = [int](Get-Param 'toX' 0)
  $toY = [int](Get-Param 'toY' 0)
  [LisaWin32]::MouseDrag($fromX, $fromY, $toX, $toY)
  $point = [LisaWin32]::GetMousePosition()
  return @{ x = $point.X; y = $point.Y }
}

function Invoke-MouseScroll {
  $direction = ([string](Get-Param 'direction' 'down')).ToLowerInvariant()
  $amount = [int](Get-Param 'amount' 5)
  $smooth = [bool](Get-Param 'smooth' $false)
  $speed = ([string](Get-Param 'speed' 'normal')).ToLowerInvariant()
  if ($amount -lt 1) { $amount = 5 }
  if ($amount -gt 50) { $amount = 50 }
  $steps = if ($smooth -or $speed -eq 'slow') { [Math]::Max(3, [Math]::Min(12, $amount)) } else { 1 }
  $delayMs = switch ($speed) { 'slow' { 45 }; 'fast' { 10 }; default { 20 } }
  $multiplier = switch ($speed) { 'slow' { 80 }; 'fast' { 180 }; default { 120 } }
  $totalDelta = $multiplier * $amount
  switch ($direction) {
    'top' { [LisaWin32]::SendKeyCombo(@(0x11, 0x24)) }
    'bottom' { [LisaWin32]::SendKeyCombo(@(0x11, 0x23)) }
    'up' { if ($steps -gt 1) { [LisaWin32]::MouseWheelSmooth($totalDelta, $steps, $delayMs) } else { [LisaWin32]::MouseWheel($totalDelta) } }
    'down' { if ($steps -gt 1) { [LisaWin32]::MouseWheelSmooth(-$totalDelta, $steps, $delayMs) } else { [LisaWin32]::MouseWheel(-$totalDelta) } }
    'left' { if ($steps -gt 1) { [LisaWin32]::MouseHorizontalWheelSmooth(-$totalDelta, $steps, $delayMs) } else { [LisaWin32]::MouseHorizontalWheel(-$totalDelta) } }
    'right' { if ($steps -gt 1) { [LisaWin32]::MouseHorizontalWheelSmooth($totalDelta, $steps, $delayMs) } else { [LisaWin32]::MouseHorizontalWheel($totalDelta) } }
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
        $started = Start-WhatsApp
        $win = Wait-ForWindow 'WhatsApp' 12000
        $proc = Get-Process WhatsApp.Root -ErrorAction SilentlyContinue | Select-Object -First 1
        $webWindow = Get-OpenWindowsList | Where-Object { $_.title -match '(?i)whatsapp' -and $_.process -match '(?i)msedge|chrome|firefox' } | Select-Object -First 1
        $script:Response.running = [bool]($win -or $webWindow -or $proc)
        $script:Response.installed = Test-WhatsAppInstalled
        $script:Response.visible = [bool]$win
        if ($win) {
          $script:Response.adapter = 'desktop'
          $script:Response.window = $win.Current.Name
          $state = Get-WhatsAppUIState $win
          $script:Response.state = $state.state; $script:Response.ready = $state.ready; $script:Response.authenticated = $state.authenticated; $script:Response.note = $state.note
        }
        elseif ($webWindow) { $script:Response.window = $webWindow.title; $script:Response.adapter = 'web'; $script:Response.visible = $true; $script:Response.state = 'web_detected'; $script:Response.ready = $false; $script:Response.note = 'WhatsApp Web is visible; no Desktop-to-Web switching was performed.' }
        elseif ($proc) { $script:Response.state = 'hidden_or_not_visible'; $script:Response.ready = $false; $script:Response.note = 'WhatsApp process exists, but its window is hidden or unavailable.' }
        elseif (-not $started) { throw 'WhatsApp Desktop and WhatsApp Web could not be launched' }
        else { throw 'WhatsApp launch was requested but no WhatsApp window or process could be verified' }
      }
      'status' {
        $win = Get-WhatsAppWindow $false
        $proc = Get-Process WhatsApp.Root -ErrorAction SilentlyContinue
        $webWindow = Get-OpenWindowsList | Where-Object { $_.title -match '(?i)whatsapp' -and $_.process -match '(?i)msedge|chrome|firefox' } | Select-Object -First 1
        $script:Response.running = [bool]($win -or $webWindow -or $proc)
        $script:Response.installed = Test-WhatsAppInstalled
        $script:Response.visible = [bool]($win -or $webWindow)
        if ($win) {
          $script:Response.adapter = 'desktop'
          $script:Response.window = $win.Current.Name
          $state = Get-WhatsAppUIState $win
          $script:Response.state = $state.state; $script:Response.ready = $state.ready; $script:Response.authenticated = $state.authenticated; $script:Response.note = $state.note
        }
        elseif ($webWindow) { $script:Response.window = $webWindow.title; $script:Response.adapter = 'web'; $script:Response.state = 'web_detected'; $script:Response.ready = $false; $script:Response.note = 'WhatsApp Web is visible but not selected as the active adapter.' }
        elseif ($proc) { $script:Response.state = 'hidden_or_not_visible'; $script:Response.ready = $false; $script:Response.note = 'Its process exists, but its window is hidden or unavailable.' }
        elseif (-not $script:Response.installed) { $script:Response.state = 'not_installed'; $script:Response.ready = $false }
        else { $script:Response.state = 'not_running'; $script:Response.ready = $false }
      }
      'search' {
        $contact = [string](Get-Param 'contact')
        if (-not $contact) { throw "contact is required" }
        $choiceIndex = [int](Get-Param 'candidateIndex' 0)
        $expectedCandidate = [string](Get-Param 'expectedCandidate' '')
        $chatRes = Open-WhatsAppChat $contact $true $choiceIndex $expectedCandidate
        $script:Response.chat = $contact
        $script:Response.verified = [bool]$chatRes.verified
        if ($chatRes.matched) { $script:Response.matched = $chatRes.matched }
        if ($chatRes.candidates) { $script:Response.candidates = @($chatRes.candidates) }
        if ($chatRes.reason) { $script:Response.reason = $chatRes.reason }
      }
      'search_contacts' {
        $contact = [string](Get-Param 'contact')
        if (-not $contact) { throw 'contact query is required' }
        $chatRes = Open-WhatsAppChat $contact $false
        $script:Response.query = $contact
        $script:Response.verified = $true
        $script:Response.candidates = @($chatRes.candidates)
        $script:Response.reason = $chatRes.reason
      }
      'verify_chat' {
        $win = Get-WhatsAppWindow $false
        if (-not $win) { throw 'No visible WhatsApp window is available' }
        $contact = [string](Get-Param 'contact')
        $active = Get-WhatsAppActiveChatLabel $win
        if (-not $active) { throw 'The active WhatsApp conversation header is not accessible' }
        if ($contact -and (Normalize-WhatsAppLabel $active) -ne (Normalize-WhatsAppLabel $contact)) { throw "Active WhatsApp header '$active' does not match '$contact'" }
        if (-not (Find-MessageBox $win)) { throw 'The active WhatsApp conversation composer is not available' }
        $script:Response.verified = $true
        $script:Response.conversation = $active
      }
      'read' {
        $limit = [int](Get-Param 'limit' 20)
        if ($limit -lt 1) { $limit = 20 }; if ($limit -gt 100) { $limit = 100 }
        $contact = [string](Get-Param 'contact')
        if ($contact) {
          $chatRes = Open-WhatsAppChat $contact
          if (-not $chatRes.verified) { throw "Could not verify WhatsApp conversation '$contact'; no messages were read" }
        }
        $win = Get-WhatsAppWindow $false
        if (-not $win) { throw 'WhatsApp is not open' }
        $active = Get-WhatsAppActiveChatLabel $win
        if (-not $active) { throw 'No active WhatsApp conversation could be identified' }
        if ($contact -and (Normalize-WhatsAppLabel $active) -ne (Normalize-WhatsAppLabel $contact)) { throw "Active conversation '$active' does not match '$contact'" }
        $script:Response.conversation = $active
        $script:Response.verified = $true
        $script:Response.messages = @(Get-WhatsAppMessages $limit)
      }
      'get_last_message' {
        $contact = [string](Get-Param 'contact')
        if ($contact) {
          $chatRes = Open-WhatsAppChat $contact
          if (-not $chatRes.verified) { throw "Could not verify WhatsApp conversation '$contact'; no messages were read" }
        }
        $win = Get-WhatsAppWindow $false
        if (-not $win) { throw 'WhatsApp is not open' }
        $active = Get-WhatsAppActiveChatLabel $win
        if (-not $active) { throw 'No active WhatsApp conversation could be identified' }
        $script:Response.conversation = $active
        $script:Response.verified = $true
        $script:Response.messages = @(Get-WhatsAppMessages 1)
      }
      'get_draft' {
        $win = Get-WhatsAppWindow $false
        if (-not $win) { throw 'WhatsApp is not open' }
        $contact = [string](Get-Param 'contact')
        $active = Get-WhatsAppActiveChatLabel $win
        if (-not $active) { throw 'No active WhatsApp conversation could be identified' }
        if ($contact -and (Normalize-WhatsAppLabel $active) -ne (Normalize-WhatsAppLabel $contact)) { throw "Active conversation '$active' does not match '$contact'" }
        $box = Find-MessageBox $win
        if (-not $box) { throw 'The WhatsApp message composer is not accessible' }
        $script:Response.conversation = $active
        $draft = Read-WhatsAppDraftValue $box
        if (-not $draft.available) { throw 'WhatsApp composer value is not accessible' }
        $script:Response.draft = $draft.value
        $script:Response.verified = $true
      }
      { $_ -in @('send', 'send_message') } {
        $body = [string](Get-Param 'body')
        if (-not $body) { throw "body is required" }
        $contact = [string](Get-Param 'contact')
        if (-not $contact) { throw 'contact is required; no message was sent' }
        $chatRes = Open-WhatsAppChat $contact
        if (-not $chatRes.verified) { throw "Could not uniquely verify WhatsApp recipient '$contact'; no message was sent" }
        $result = Send-WhatsAppText $body $chatRes.matched
        $script:Response.sent = [bool]$result.sent
        $script:Response.actionAttempted = [bool]$result.actionAttempted
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'reply' {
        $body = [string](Get-Param 'body')
        if (-not $body) { throw "body is required" }
        $contact = [string](Get-Param 'contact')
        if (-not $contact) { throw 'contact is required; select or identify the current recipient first' }
        $result = Send-WhatsAppText $body $contact
        $script:Response.sent = [bool]$result.sent
        $script:Response.actionAttempted = [bool]$result.actionAttempted
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'reply_to_message' {
        $body = [string](Get-Param 'body')
        $contact = [string](Get-Param 'contact')
        $query = [string](Get-Param 'query')
        if (-not $body -or -not $contact -or -not $query) { throw 'contact, query, and body are required' }
        $result = Invoke-WhatsAppSpecificReply $contact $query $body
        $script:Response.sent = [bool]$result.sent
        $script:Response.actionAttempted = [bool]$result.actionAttempted
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'prepare_reply_to_message' {
        $body = [string](Get-Param 'body')
        $contact = [string](Get-Param 'contact')
        $query = [string](Get-Param 'query')
        if (-not $body -or -not $contact -or -not $query) { throw 'contact, query, and body are required' }
        $result = Prepare-WhatsAppSpecificReply $contact $query $body
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
        $script:Response.quotedMessage = $result.quotedMessage
      }
      'send_prepared_reply' {
        $body = [string](Get-Param 'body')
        $contact = [string](Get-Param 'contact')
        $query = [string](Get-Param 'query')
        $quotedMessage = [string](Get-Param 'quotedMessage')
        if (-not $body -or -not $contact -or -not $query -or -not $quotedMessage) { throw 'contact, query, quotedMessage, and body are required' }
        $result = Send-WhatsAppPreparedReply $contact $query $body $quotedMessage
        $script:Response.sent = [bool]$result.sent
        $script:Response.actionAttempted = [bool]$result.actionAttempted
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      { $_ -in @('draft', 'write_message') } {
        $body = [string](Get-Param 'body')
        $contact = [string](Get-Param 'contact')
        if (-not $body -or -not $contact) { throw 'contact and body are required' }
        $chatRes = Open-WhatsAppChat $contact
        if (-not $chatRes.verified) { throw "Could not verify WhatsApp conversation '$contact'" }
        $result = Set-WhatsAppDraft $body $chatRes.matched $false
        $script:Response.drafted = [bool]$result.drafted
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'edit_draft' {
        $body = [string](Get-Param 'body')
        $contact = [string](Get-Param 'contact')
        if (-not $body -or -not $contact) { throw 'contact and body are required' }
        $chatRes = Open-WhatsAppChat $contact
        if (-not $chatRes.verified) { throw "Could not verify WhatsApp conversation '$contact'" }
        $result = Set-WhatsAppDraft $body $chatRes.matched $true
        $script:Response.drafted = [bool]$result.drafted
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'replace_draft_text' {
        $contact = [string](Get-Param 'contact')
        $oldText = [string](Get-Param 'query')
        $newText = [string](Get-Param 'body')
        if (-not $contact -or [string]::IsNullOrWhiteSpace($oldText)) { throw 'contact and query containing the exact old phrase are required' }
        $result = Replace-WhatsAppDraftText $oldText $newText $contact
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'clear_draft' {
        $contact = [string](Get-Param 'contact')
        if (-not $contact) { throw 'contact is required to clear a draft' }
        $result = Clear-WhatsAppDraft $contact
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'search_messages' {
        $contact = [string](Get-Param 'contact')
        $query = [string](Get-Param 'query')
        if (-not $contact -or -not $query) { throw 'contact and query are required' }
        $chatRes = Open-WhatsAppChat $contact
        if (-not $chatRes.verified) { throw "Could not verify WhatsApp conversation '$contact'" }
        $limit = [int](Get-Param 'limit' 100)
        if ($limit -lt 1) { $limit = 20 }; if ($limit -gt 100) { $limit = 100 }
        $messages = @(Get-WhatsAppMessages $limit | Where-Object { ([string]$_.body).IndexOf($query, [StringComparison]::OrdinalIgnoreCase) -ge 0 })
        $script:Response.conversation = $chatRes.matched
        $script:Response.verified = $true
        $script:Response.scope = 'currently accessible messages only'
        $script:Response.messages = $messages
      }
      'verify_send' {
        $contact = [string](Get-Param 'contact')
        $body = [string](Get-Param 'body')
        if (-not $contact -or -not $body) { throw 'contact and body are required for send verification' }
        $win = Get-WhatsAppWindow $false
        if (-not $win) { throw 'No visible WhatsApp window is available for send verification' }
        $active = Assert-WhatsAppActiveChat $win $contact
        $found = $false
        foreach ($item in (Get-WhatsAppMessages 100)) {
          if ($item.outgoing -and [string]::Equals([string]$item.body, $body, [StringComparison]::Ordinal)) { $found = $true; break }
        }
        $box = Find-MessageBox $win
        $draft = if ($box) { Read-WhatsAppDraftValue $box } else { @{ available = $false; value = '' } }
        $cleared = $draft.available -and [string]::IsNullOrEmpty([string]$draft.value)
        $script:Response.conversation = $active
        $script:Response.verified = [bool]($found -and $cleared)
        $script:Response.sent = [bool]$found
        $script:Response.composerCleared = [bool]$cleared
      }
      'forward' {
        $sourceContact = [string](Get-Param 'sourceContact')
        $destinationContact = [string](Get-Param 'contact')
        $query = [string](Get-Param 'query')
        if (-not $sourceContact -or -not $destinationContact -or -not $query) { throw 'source_contact, contact, and query are required' }
        $result = Invoke-WhatsAppForward $sourceContact $destinationContact $query
        $script:Response.sent = [bool]$result.sent
        $script:Response.actionAttempted = [bool]$result.actionAttempted
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'download_attachment' {
        $contact = [string](Get-Param 'contact')
        $query = [string](Get-Param 'query')
        $destination = [string](Get-Param 'path')
        if (-not $contact -or -not $query -or -not $destination) { throw 'contact, query, and path are required' }
        $result = Invoke-WhatsAppDownloadAttachment $contact $query $destination
        $script:Response.downloaded = [bool]$result.downloaded
        $script:Response.verified = [bool]$result.verified
        $script:Response.path = $result.path
        $script:Response.conversation = $result.conversation
      }
      'send_file' {
        $path = [string](Get-Param 'path')
        if (-not $path) { throw "path is required" }
        $contact = [string](Get-Param 'contact')
        $result = Invoke-WhatsAppFileSend $contact $path
        $script:Response.sent = [bool]$result.sent
        $script:Response.actionAttempted = [bool]$result.actionAttempted
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
      }
      'call' {
        $contact = [string](Get-Param 'contact')
        $video = [bool](Get-Param 'video' $false)
        $result = Invoke-WhatsAppCall $contact $video
        $script:Response.calling = [bool]$result.calling
        $script:Response.actionAttempted = $true
        $script:Response.verified = [bool]$result.verified
        $script:Response.conversation = $result.conversation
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
        $script:Response.running = [bool]$win
        $script:Response.window = [bool]$win
        if (-not $win) { throw 'Outlook launch was requested but its window could not be verified' }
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
        $result = Invoke-OutlookCompose $to $subject $body
        $script:Response.sent = [bool]$result.sent
        $script:Response.actionAttempted = [bool]$result.actionAttempted
        $script:Response.verified = [bool]$result.verified
      }
      'reply' {
        $body = [string](Get-Param 'body')
        if (-not $body) { throw "body is required" }
        $result = Invoke-OutlookReply $body
        $script:Response.sent = [bool]$result.sent
        $script:Response.actionAttempted = [bool]$result.actionAttempted
        $script:Response.verified = [bool]$result.verified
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
      'find_ui' {
        $max = [int](Get-Param 'max' 25)
        if ($max -lt 1) { $max = 25 }; if ($max -gt 100) { $max = 100 }
        $res = Find-UIElementsSummary ([string](Get-Param 'window')) ([string](Get-Param 'name')) ([string](Get-Param 'role')) ([string](Get-Param 'automationId')) $max
        $script:Response.window = $res.window
        $script:Response.elements = $res.elements
      }
      'read_visible_text' {
        $max = [int](Get-Param 'max' 100)
        if ($max -lt 1) { $max = 100 }; if ($max -gt 300) { $max = 300 }
        $res = Get-VisibleAccessibleText ([string](Get-Param 'window')) $max
        $script:Response.window = $res.window
        $script:Response.text = $res.text
      }
      'observe_context' {
        $target = [string](Get-Param 'window')
        $max = [int](Get-Param 'max' 60)
        if ($max -lt 1) { $max = 60 }; if ($max -gt 60) { $max = 60 }
        $exactMatches = @(Get-OpenWindowsList | Where-Object {
          [string]::Equals([string]$_.title, $target, [StringComparison]::OrdinalIgnoreCase)
        })
        if ($exactMatches.Count -eq 0) { throw 'The selected window is no longer open.' }
        if ($exactMatches.Count -gt 1) { throw 'The selected window title is ambiguous; choose a uniquely named window.' }
        $ui = Get-UIElementsSummary $target $max
        $visible = Get-VisibleAccessibleText $target 60
        $script:Response.window = $ui.window
        $script:Response.elements = $ui.elements
        $visibleText = [string]$visible.text
        if ($visibleText.Length -gt 6000) { $visibleText = $visibleText.Substring(0, 6000) }
        $script:Response.visibleText = $visibleText
        $script:Response.selectedText = Get-SelectedAccessibleText $target
        try {
          if ($ui.window.minimized -or $ui.window.rect.width -le 20 -or $ui.window.rect.height -le 20) {
            throw 'The selected window is minimized or does not have visible bounds.'
          }
          $ocr = Invoke-WindowOCR $target
          $ocrText = [string]$ocr.text
          if ($ocrText.Length -gt 6000) { $ocrText = $ocrText.Substring(0, 6000) }
          $script:Response.ocrText = $ocrText
        } catch {
          # OCR availability depends on Windows OCR components and language
          # packs. Keep UIA context usable and never log the screen text.
          $script:Response.ocrText = ''
          $script:Response.ocrError = 'Windows OCR is unavailable for this capture.'
        }
      }
      'select_text' {
        $res = Select-AccessibleText ([string](Get-Param 'window')) ([string](Get-Param 'text'))
        $script:Response.selected = $res.selected
        $script:Response.verified = $res.verified
      }
      'click' {
        $res = Invoke-GenericClick
        $script:Response.method = $res.method
        $script:Response.clicked = $res.clicked
        $script:Response.verified = $res.verified
      }
      'select' {
        $res = Invoke-GenericClick
        $script:Response.method = $res.method
        $script:Response.selected = $res.clicked
        $script:Response.verified = $res.verified
      }
      'type' {
        $res = Invoke-GenericType
        $script:Response.typed = $res.typed
        $script:Response.method = $res.method
        $script:Response.verified = $res.verified
        $script:Response.detail = $res.detail
      }
      'press_keys' {
        $winTarget = [string](Get-Param 'window')
        $expectedHwnd = [int64](Get-Param 'expectedHwnd' 0)
        if ($expectedHwnd -gt 0 -and [int64][LisaWin32]::GetForegroundWindow() -ne $expectedHwnd) {
          throw "The active application changed; shortcut was not sent"
        }
        if ($winTarget) {
          $winInfo = Find-TargetWindowHandle $winTarget
          if ($winInfo) { [void][LisaWin32]::ForceForeground([IntPtr][int64]$winInfo.hwnd); Start-Sleep -Milliseconds 80 }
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
        if ($expectedHwnd -gt 0 -and [int64][LisaWin32]::GetForegroundWindow() -ne $expectedHwnd) {
          throw "The active application changed; shortcut was not sent"
        }
        [LisaWin32]::SendKeyCombo($vkList.ToArray([uint16]))
        $script:Response.pressed = $true
      }
      'scroll' {
        $res = Invoke-GenericScroll
        $script:Response.scrolled = $res.scrolled
        $script:Response.amount = $res.amount
        $script:Response.method = $res.method
        $script:Response.verified = $res.verified
        $script:Response.detail = $res.detail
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
