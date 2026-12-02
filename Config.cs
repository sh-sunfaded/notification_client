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
    [property: JsonPropertyName("notify_send")] string NotifySendPath = "notify-send",
    [property: JsonPropertyName("browser")] string BrowserPath = "xdg-open");

public static class Config
{
    public static AppConfig Load(string path)
    {
        if (!File.Exists(path))
            throw new FileNotFoundException($"config file not found: {path}", path);

        var json = File.ReadAllText(path);
        var cfg = JsonSerializer.Deserialize<AppConfig>(json, Json.Options)
            ?? throw new JsonException("config is empty or malformed");

        cfg = cfg with { StatePath = ExpandPath(cfg.StatePath) };
        return Validate(cfg);
    }

    private static AppConfig Validate(AppConfig c)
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

public static class Json
{
    public static readonly JsonSerializerOptions Options = new()
    {
        PropertyNameCaseInsensitive = true,
        DefaultIgnoreCondition = JsonIgnoreCondition.Never,
    };
}
