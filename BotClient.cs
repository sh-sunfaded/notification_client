using System.Net;
using System.Text.Json;

namespace NotificationClient;

/// <summary>401/403: the API key is invalid, expired or revoked. The daemon should stop.</summary>
public sealed class BotAuthException(string message) : Exception(message);

/// <summary>Transient transport/API failure. Retry with backoff.</summary>
public sealed class BotApiException(string message) : Exception(message);

public sealed class BotClient : IDisposable
{
    private static readonly JsonSerializerOptions JsonOpts = Json.Options;

    private readonly HttpClient _http = new();
    private readonly string _guildId;

    public BotClient(AppConfig config, string apiKey)
    {
        _guildId = config.GuildId;
        _http.BaseAddress = new Uri(config.BaseUrl.TrimEnd('/') + "/");
        _http.Timeout = TimeSpan.FromSeconds(20);
        _http.DefaultRequestHeaders.Authorization =
            new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer", apiKey);
    }

    public async Task<BotResponse> FetchAsync(string? after, int limit, CancellationToken ct)
    {
        var url = $"api/v1/guilds/{_guildId}/notifications?limit={limit}";
        if (!string.IsNullOrEmpty(after))
            url += $"&after={Uri.EscapeDataString(after)}";

        using var resp = await _http.GetAsync(url, ct);
        var body = await resp.Content.ReadAsStringAsync(ct);

        if (resp.StatusCode == HttpStatusCode.Unauthorized)
            throw new BotAuthException("401 Unauthorized (API key is missing or invalid)");
        if (resp.StatusCode == HttpStatusCode.Forbidden)
            throw new BotAuthException("403 Forbidden (API key expired or revoked)");
        if (!resp.IsSuccessStatusCode)
            throw new BotApiException($"HTTP {(int)resp.StatusCode}: {Truncate(body, 300)}");

        var parsed = JsonSerializer.Deserialize<BotResponse>(body, JsonOpts)
            ?? throw new BotApiException("response body is empty");
        return parsed;
    }

    private static string Truncate(string s, int max)
        => s.Length <= max ? s : s[..max] + "...";

    public void Dispose() => _http.Dispose();
}
