using System.Text.Json;

namespace NotificationClient;

public static class StateStore
{
    public static AppState? Load(string path)
    {
        try
        {
            if (!File.Exists(path)) return null;
            var json = File.ReadAllText(path);
            return JsonSerializer.Deserialize(json, SourceGenContext.Default.AppState);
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
        File.WriteAllText(tmp, JsonSerializer.Serialize(state, SourceGenContext.Default.AppState));
        File.Move(tmp, path, overwrite: true);
    }
}
