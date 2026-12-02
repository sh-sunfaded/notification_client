using System.Text.Json;

namespace NotificationClient;

public static class StateStore
{
    private static readonly JsonSerializerOptions JsonOpts = Json.Options;

    public static AppState? Load(string path)
    {
        try
        {
            if (!File.Exists(path)) return null;
            var json = File.ReadAllText(path);
            return JsonSerializer.Deserialize<AppState>(json, JsonOpts);
        }
        catch (Exception ex)
        {
            Log.Err($"state file unreadable, re-baselining: {ex.Message}");
            return null;
        }
    }

    /// <summary>Atomic save: write to a temp file in the same directory, then rename.</summary>
    public static void Save(string path, AppState state)
    {
        var dir = Path.GetDirectoryName(Path.GetFullPath(path));
        if (!string.IsNullOrEmpty(dir)) Directory.CreateDirectory(dir);

        var tmp = path + ".tmp";
        File.WriteAllText(tmp, JsonSerializer.Serialize(state, JsonOpts));
        File.Move(tmp, path, overwrite: true);
    }
}
