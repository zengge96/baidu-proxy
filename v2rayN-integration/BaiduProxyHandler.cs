using ServiceLib.Models;

namespace ServiceLib.Handler;

public class BaiduProxyHandler
{
    private static BaiduProxyHandler? _instance;
    private static BaiduProxyHandler Instance => _instance ??= new BaiduProxyHandler();

    private Process? _proxyProcess;
    private string _exePath = "";
    private string _currentHost = "cloudnproxy.baidu.com";
    private int _currentPort = 1082;
    private static bool _enabled = false;

    public static void SetExePath(string path)
    {
        Instance._exePath = path;
    }

    public static void SetEnabled(bool enabled)
    {
        _enabled = enabled;
        if (!enabled)
        {
            Stop();
        }
    }

    public static bool IsEnabled() => _enabled;

    public static void SetHost(string host)
    {
        Instance._currentHost = host;
        if (_enabled && IsRunning())
        {
            Instance.Restart();
        }
    }

    public static void SetPort(int port) => Instance._currentPort = port;
    public static string GetHost() => Instance._currentHost;
    public static int GetPort() => Instance._currentPort;

    public static bool IsRunning()
    {
        try
        {
            return Instance._proxyProcess != null && !Instance._proxyProcess.HasExited;
        }
        catch { return false; }
    }

    public static void Start()
    {
        if (!_enabled || string.IsNullOrEmpty(Instance._exePath)) return;
        if (IsRunning()) return;

        try
        {
            var startInfo = new ProcessStartInfo
            {
                FileName = Instance._exePath,
                Arguments = $"--host {Instance._currentHost} --port {Instance._currentPort}",
                UseShellExecute = false,
                RedirectStandardOutput = true,
                RedirectStandardError = true,
                CreateNoWindow = true,
                WorkingDirectory = Path.GetDirectoryName(Instance._exePath) ?? ""
            };

            Instance._proxyProcess = Process.Start(startInfo);
        }
        catch (Exception ex)
        {
            Logging.Log($"[BaiduProxy] Failed to start: {ex.Message}");
        }
    }

    public static void Stop()
    {
        try
        {
            if (Instance._proxyProcess != null && !Instance._proxyProcess.HasExited)
            {
                Instance._proxyProcess.Kill();
                Instance._proxyProcess.WaitForExit(5000);
                Instance._proxyProcess.Dispose();
                Instance._proxyProcess = null;
            }
        }
        catch (Exception ex)
        {
            Logging.Log($"[BaiduProxy] Failed to stop: {ex.Message}");
        }
    }

    private void Restart()
    {
        Stop();
        Thread.Sleep(500);
        Start();
    }
}