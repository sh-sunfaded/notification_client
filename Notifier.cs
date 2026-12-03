using System.Diagnostics;
using System.Text;

namespace NotificationClient;

/// <summary>
/// Displays notifications by delegating to notify-send (libnotify), which talks to
/// the org.freedesktop.Notifications daemon (mako). With -A, notify-send blocks until
/// the notification is closed and prints the chosen action key; "open" launches the
/// jump_url through the configured browser command. When notify_timeout_ms > 0, -t
/// is passed so the notification expires after that many milliseconds; 0 leaves the
/// lifetime to the notification server (mako default-timeout).
/// </summary>
public sealed class Notifier
{
    private readonly AppConfig _config;
    private readonly bool _dryRun;
    private readonly List<Task> _inflight = [];
    private bool _warned;

    public Notifier(AppConfig config, bool dryRun)
    {
        _config = config;
        _dryRun = dryRun;
    }

    /// <summary>Show a batch of new notifications (fire-and-forget, never blocks the poll loop).</summary>
    public void ShowBatch(IReadOnlyList<BotNotification> notes)
    {
        if (notes.Count == 0) return;

        if (notes.Count > _config.StormThreshold)
        {
            var perChannel = string.Join(", ",
                notes.GroupBy(n => n.Channel.Name)
                     .Select(g => $"#{g.Key} x{g.Count()}"));
            Spawn(_config.AppName, $"{notes.Count} new notifications ({perChannel})", null, 0);
            return;
        }

        // Stagger launches so mako shows notifications in arrival order
        // without serializing their lifetimes.
        for (var i = 0; i < notes.Count; i++)
        {
            var n = notes[i];
            Spawn($"#{n.Channel.Name}", $"{n.Author.Name}: {SingleLine(n.Content)}", n.JumpUrl, i * 150);
        }
    }

    /// <summary>Best-effort fatal error notification (used before deliberate shutdown).</summary>
    public void ShowFatal(string message)
        => Spawn("notification_client", message, null, 0);

    private void Spawn(string summary, string body, string? jumpUrl, int staggerMs)
    {
        lock (_inflight)
        {
            _inflight.RemoveAll(t => t.IsCompleted);
            _inflight.Add(Task.Run(() => RunAsync(summary, body, jumpUrl, staggerMs)));
        }
    }

    private async Task RunAsync(string summary, string body, string? jumpUrl, int staggerMs)
    {
        if (_dryRun)
        {
            if (staggerMs > 0) await Task.Delay(staggerMs);
            Console.Out.WriteLine($"[notify] {summary} | {body}");
            return;
        }

        try
        {
            var psi = new ProcessStartInfo
            {
                FileName = _config.NotifySendPath,
                UseShellExecute = false,
                RedirectStandardOutput = true,
                RedirectStandardError = true,
            };
            psi.ArgumentList.Add("-a");
            psi.ArgumentList.Add(_config.AppName);
            psi.ArgumentList.Add("-u");
            psi.ArgumentList.Add("normal");
            if (_config.NotifyTimeoutMs > 0)
            {
                psi.ArgumentList.Add("-t");
                psi.ArgumentList.Add(_config.NotifyTimeoutMs.ToString());
            }
            if (!string.IsNullOrEmpty(jumpUrl))
            {
                psi.ArgumentList.Add("-A");
                psi.ArgumentList.Add("open=Open");
            }
            psi.ArgumentList.Add(summary);
            psi.ArgumentList.Add(body);

            using var p = Process.Start(psi);
            if (p is null) return;

            var action = await p.StandardOutput.ReadLineAsync();
            await p.WaitForExitAsync();

            if (action is "open" && !string.IsNullOrEmpty(jumpUrl))
                OpenUrl(jumpUrl);
        }
        catch (Exception ex)
        {
            if (!_warned)
            {
                Log.Err($"notify-send failed: {ex.Message} (is libnotify installed and on PATH?)");
                _warned = true;
            }
        }
    }

    private void OpenUrl(string url)
    {
        try
        {
            Process.Start(new ProcessStartInfo
            {
                FileName = _config.BrowserPath,
                Arguments = url,
                UseShellExecute = false,
            });
        }
        catch (Exception ex)
        {
            if (!_warned)
            {
                Log.Err($"failed to open browser ({_config.BrowserPath}): {ex.Message}");
                _warned = true;
            }
        }
    }

    /// <summary>Wait for inflight notifications (used by --once and on shutdown).</summary>
    public async Task DrainAsync()
    {
        Task[] pending;
        lock (_inflight) pending = _inflight.ToArray();
        try { await Task.WhenAll(pending); }
        catch { /* already logged inside RunAsync */ }
    }

    private static string SingleLine(string s)
    {
        var sb = new StringBuilder();
        foreach (var ch in s.ReplaceLineEndings(" "))
        {
            if (char.IsControl(ch)) continue;
            sb.Append(ch);
            if (sb.Length >= 200) { sb.Append("..."); break; }
        }
        return sb.ToString();
    }
}

public static class Log
{
    public static void Info(string msg) => Console.Error.WriteLine($"[{DateTimeOffset.Now:yyyy-MM-dd HH:mm:ss}] {msg}");
    public static void Err(string msg) => Console.Error.WriteLine($"[{DateTimeOffset.Now:yyyy-MM-dd HH:mm:ss}] ERROR {msg}");
}
