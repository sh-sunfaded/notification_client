using System.Text.Json.Serialization;

namespace NotificationClient;

/// <summary>
/// Contract types for the manybot notification API.
/// Spec: GET /api/v1/guilds/{guild_id}/notifications?limit=N[&after=cursor]
/// Auth: Authorization: Bearer mbk_xxx
/// </summary>
public sealed record BotResponse(
    [property: JsonPropertyName("ok")] bool Ok,
    [property: JsonPropertyName("error")] string? Error,
    [property: JsonPropertyName("guild_id")] string? GuildId,
    [property: JsonPropertyName("mode")] string? Mode,
    [property: JsonPropertyName("notifications")] IReadOnlyList<BotNotification>? Notifications,
    [property: JsonPropertyName("next_after")] string? NextAfter);

public sealed record BotNotification(
    [property: JsonPropertyName("id")] string Id,
    [property: JsonPropertyName("channel")] BotChannel Channel,
    [property: JsonPropertyName("message_id")] string MessageId,
    [property: JsonPropertyName("author")] BotAuthor Author,
    [property: JsonPropertyName("content")] string Content,
    [property: JsonPropertyName("is_for_you")] bool IsForYou,
    [property: JsonPropertyName("jump_url")] string? JumpUrl,
    [property: JsonPropertyName("created_at")] DateTimeOffset CreatedAt);

public sealed record BotChannel(
    [property: JsonPropertyName("id")] string Id,
    [property: JsonPropertyName("name")] string Name);

public sealed record BotAuthor(
    [property: JsonPropertyName("id")] string Id,
    [property: JsonPropertyName("name")] string Name,
    [property: JsonPropertyName("avatar_url")] string? AvatarUrl,
    [property: JsonPropertyName("bot")] bool Bot);

public sealed record HistoryEntry(
    [property: JsonPropertyName("id")] string Id,
    [property: JsonPropertyName("channel")] string Channel,
    [property: JsonPropertyName("author")] string Author,
    [property: JsonPropertyName("content")] string Content,
    [property: JsonPropertyName("jump_url")] string JumpUrl,
    [property: JsonPropertyName("created_at")] DateTimeOffset CreatedAt);

public sealed class AppState
{
    [JsonPropertyName("next_after")] public string? NextAfter { get; set; }
    [JsonPropertyName("baseline_done")] public bool BaselineDone { get; set; }
    [JsonPropertyName("history")] public List<HistoryEntry> History { get; set; } = [];
}
