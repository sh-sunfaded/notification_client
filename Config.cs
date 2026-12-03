using System.Text.Json;
using System.Text.Json.Serialization;

namespace NotificationClient;

public sealed record AppConfig(
    [property: JsonPropertyName("base_url")] string BaseUrl = "https://manybot-xi.vercel.app",
    [property: JsonPropertyName("guild_id")] string GuildId = "",
    [property: JsonPropertyName("poll_interval_secs")] int PollIntervalSecs = 45,
    [property: JsonPropertyName("limit")] int Limit = 50,
    [property: JsonPropertyName("state_path")] string StatePath = "~/.local/state/notification_client/state.json",
    [property: JsonPropertyName("history_size")] int HistorySize = 100,
    [property: JsonPropertyName("ignore_bots")] bool IgnoreBots = true,
    [property: JsonPropertyName("storm_threshold")] int StormThreshold = 5,
    [property: JsonPropertyName("app_name")] string AppName = "manybot-notify",
    [property: JsonPropertyName("notify_timeout_ms")] int NotifyTimeoutMs = 0,
    [property: JsonPropertyName("notify_send")] string NotifySendPath = "notify-send",
    [property: JsonPropertyName("browser")] string BrowserPath = "xdg-open");

public static class Config
{
    public static AppConfig Load(string path)
    {
        if (!File.Exists(path))
            throw new FileNotFoundException($"config file not found: {path}", path);

        var json = File.ReadAllText(path);
        var cfg = JsonSerializer.Deserialize(json, SourceGenContext.Default.AppConfig)
            ?? throw new JsonException("config is empty or malformed");

        cfg = cfg with { StatePath = ExpandPath(cfg.StatePath) };
        return Validate(cfg);
    }

    /// <summary>Clamps and normalizes values. Public so the config CLI can report normalizations.</summary>
    public static AppConfig Validate(AppConfig c)
    {
        if (string.IsNullOrWhiteSpace(c.BaseUrl)
            || !Uri.TryCreate(c.BaseUrl, UriKind.Absolute, out var uri)
            || (uri.Scheme != "http" && uri.Scheme != "https"))
            throw new ArgumentException("base_url must be an absolute http(s) URL");

        if (string.IsNullOrWhiteSpace(c.GuildId) || !long.TryParse(c.GuildId, out _))
            throw new ArgumentException("guild_id must be a numeric snowflake");

        return c with
        {
            PollIntervalSecs = Math.Clamp(c.PollIntervalSecs, 10, 3600),
            Limit = Math.Clamp(c.Limit, 1, 100),
            HistorySize = Math.Max(0, c.HistorySize),
            StormThreshold = Math.Max(1, c.StormThreshold),
            NotifyTimeoutMs = Math.Max(0, c.NotifyTimeoutMs),
        };
    }

    public static string ExpandPath(string path)
    {
        if (path == "~") return Environment.GetFolderPath(Environment.SpecialFolder.UserProfile);
        if (path.StartsWith("~/", StringComparison.Ordinal))
        {
            var home = Environment.GetFolderPath(Environment.SpecialFolder.UserProfile);
            return Path.Combine(home, path[2..]);
        }
        return path;
    }
}

/// <summary>
/// Typed CLI editor for config.json: `notification_client config list|get|set`.
/// Only known keys are accepted; values are type-checked and normalized through
/// Config.Validate, so a bad value can never silently break the daemon.
/// </summary>
public static class ConfigCli
{
    private sealed record Setting(string Key, string Type, string Description);

    private static readonly Setting[] Settings =
    [
        new("base_url", "string", "API base URL"),
        new("guild_id", "string", "Discord guild id (snowflake) to watch"),
        new("poll_interval_secs", "int", "poll interval in seconds, clamped 10..3600"),
        new("limit", "int", "max notifications per fetch, clamped 1..100"),
        new("state_path", "path", "cursor/history state file"),
        new("history_size", "int", "history entries kept (0 disables history)"),
        new("ignore_bots", "bool", "suppress bot posts"),
        new("storm_threshold", "int", "bundle into one summary above this count"),
        new("app_name", "string", "notify-send -a name (use it for mako criteria)"),
        new("notify_timeout_ms", "int", "notification lifetime via -t in ms (0 = let mako decide)"),
        new("notify_send", "string", "notify-send command path"),
        new("browser", "string", "command that opens jump URLs"),
    ];

    /// <summary>Entry point for the `config` subcommand. Returns the process exit code.</summary>
    public static int Run(string[] args, string configPath)
    {
        switch (args)
        {
            case ["list"]:
                return List(configPath);
            case ["get", var key]:
                return Get(key, configPath);
            case ["set", var key, var value]:
                return Set(key, value, configPath);
            case ["--help"] or ["-h"] or []:
                PrintUsage();
                return args.Length == 0 ? 2 : 0;
            default:
                Log.Err($"config: unknown subcommand or wrong argument count: {string.Join(' ', args)} (see --help)");
                return 2;
        }
    }

    private static int List(string configPath)
    {
        var cfg = LoadOrExit(configPath);
        foreach (var s in Settings)
            Console.Out.WriteLine($"{s.Key,-20} {Format(Values(cfg)[s.Key]),-34} # {s.Type}: {s.Description}");
        return 0;
    }

    private static int Get(string key, string configPath)
    {
        if (Settings.All(s => s.Key != key)) { Unknown(key); return 2; }
        var cfg = LoadOrExit(configPath);
        Console.Out.WriteLine(Format(Values(cfg)[key]));
        return 0;
    }

    private static int Set(string key, string value, string configPath)
    {
        if (Settings.All(s => s.Key != key)) { Unknown(key); return 2; }

        AppConfig current;
        try { current = Config.Load(configPath); }
        catch (Exception ex) { Log.Err($"config error: {ex.Message}"); return 2; }

        AppConfig applied;
        try { applied = Apply(current, key, value); }
        catch (FormatException ex) { Log.Err(ex.Message); return 2; }

        AppConfig validated;
        try { validated = Config.Validate(applied); }
        catch (Exception ex) { Log.Err($"config set {key}: {ex.Message}"); return 2; }

        Save(configPath, validated);
        var before = Format(Values(applied)[key]);
        var after = Format(Values(validated)[key]);
        Console.Out.WriteLine($"{key} = {after}");
        if (before != after)
            Log.Info($"note: value normalized from {before} (ranges and formats are enforced)");
        return 0;
    }

    private static void Save(string path, AppConfig cfg)
    {
        var dir = Path.GetDirectoryName(Path.GetFullPath(path));
        if (!string.IsNullOrEmpty(dir)) Directory.CreateDirectory(dir);
        var tmp = path + ".tmp";
        File.WriteAllText(tmp, JsonSerializer.Serialize(cfg, SourceGenContext.Default.AppConfig));
        File.Move(tmp, path, overwrite: true);
    }

    private static AppConfig LoadOrExit(string path)
    {
        try { return Config.Load(path); }
        catch (Exception ex)
        {
            Log.Err($"config error: {ex.Message}");
            Environment.Exit(2);
            throw; // unreachable
        }
    }

    private static Dictionary<string, object?> Values(AppConfig c) => new()
    {
        ["base_url"] = c.BaseUrl,
        ["guild_id"] = c.GuildId,
        ["poll_interval_secs"] = c.PollIntervalSecs,
        ["limit"] = c.Limit,
        ["state_path"] = c.StatePath,
        ["history_size"] = c.HistorySize,
        ["ignore_bots"] = c.IgnoreBots,
        ["storm_threshold"] = c.StormThreshold,
        ["app_name"] = c.AppName,
        ["notify_timeout_ms"] = c.NotifyTimeoutMs,
        ["notify_send"] = c.NotifySendPath,
        ["browser"] = c.BrowserPath,
    };

    private static string Format(object? v)
        => v switch { bool b => b ? "true" : "false", null => "", _ => v.ToString() ?? "" };

    private static AppConfig Apply(AppConfig c, string key, string value) => key switch
    {
        "base_url" => c with { BaseUrl = value },
        "guild_id" => c with { GuildId = value },
        "poll_interval_secs" => c with { PollIntervalSecs = ParseInt(key, value) },
        "limit" => c with { Limit = ParseInt(key, value) },
        "state_path" => c with { StatePath = Config.ExpandPath(value) },
        "history_size" => c with { HistorySize = ParseInt(key, value) },
        "ignore_bots" => c with { IgnoreBots = ParseBool(key, value) },
        "storm_threshold" => c with { StormThreshold = ParseInt(key, value) },
        "app_name" => c with { AppName = value },
        "notify_timeout_ms" => c with { NotifyTimeoutMs = ParseInt(key, value) },
        "notify_send" => c with { NotifySendPath = value },
        "browser" => c with { BrowserPath = value },
        _ => throw new FormatException($"unknown key: {key} (see: notification_client config --help)"),
    };

    private static int ParseInt(string key, string v)
        => int.TryParse(v, out var n) ? n
           : throw new FormatException($"config set {key}: expected an integer, got: {v}");

    private static bool ParseBool(string key, string v)
        => v.ToLowerInvariant() is "true" or "1" or "yes" or "on" ? true
           : v.ToLowerInvariant() is "false" or "0" or "no" or "off" ? false
           : throw new FormatException($"config set {key}: expected true/false, got: {v}");

    private static void Unknown(string key)
        => Log.Err($"unknown key: {key} (see: notification_client config --help)");

    private static void PrintUsage()
    {
        Console.Out.WriteLine("""
            notification_client config - view or edit the config file

            Usage:
              notification_client config list
              notification_client config get <key>
              notification_client config set <key> <value>
              notification_client config --config PATH list   (operate on another config file)

            Keys:
            """);
        foreach (var s in Settings)
            Console.Out.WriteLine($"  {s.Key,-20} {s.Type,-7} {s.Description}");
        Console.Out.WriteLine("""

            Note: `config set` rewrites the file through validation, so values are
            type-checked and clamped. The daemon picks up changes on the next poll.
            """);
    }
}
