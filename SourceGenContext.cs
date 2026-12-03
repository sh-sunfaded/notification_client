using System.Text.Json.Serialization;

namespace NotificationClient;

/// <summary>
/// Source-generated JSON metadata. Required for the trimmed self-contained build:
/// reflection-based serialization does not survive PublishTrimmed.
/// </summary>
[JsonSourceGenerationOptions(PropertyNameCaseInsensitive = true)]
[JsonSerializable(typeof(BotResponse))]
[JsonSerializable(typeof(BotNotification))]
[JsonSerializable(typeof(BotChannel))]
[JsonSerializable(typeof(BotAuthor))]
[JsonSerializable(typeof(AppConfig))]
[JsonSerializable(typeof(AppState))]
[JsonSerializable(typeof(HistoryEntry))]
public sealed partial class SourceGenContext : JsonSerializerContext;
