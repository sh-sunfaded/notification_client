namespace NotificationClient;

public static class Program
{
    private const string ApiKeyEnv = "NOTIFICATION_CLIENT_API_KEY";
    private const string KeyFileEnv = "NOTIFICATION_CLIENT_KEY_FILE";

    public static async Task<int> Main(string[] args)
    {
        string configPath = Config.ExpandPath("~/.config/notification_client/config.json");
        bool dryRun = false, once = false;
        int? history = null;

        // `config` subcommand: typed editor for config.json. It may appear anywhere
        // among the arguments; a --config PATH pair (anywhere) retargets the file.
        int cfgCmd = Array.IndexOf(args, "config");
        if (cfgCmd >= 0)
        {
            var rest = new List<string>();
            for (int i = 0; i < args.Length; i++)
            {
                if (i == cfgCmd) continue;
                if (args[i] == "--config" && i + 1 < args.Length) { configPath = args[++i]; }
                else rest.Add(args[i]);
            }
            return ConfigCli.Run(rest.ToArray(), configPath);
        }

        for (int i = 0; i < args.Length; i++)
        {
            switch (args[i])
            {
                case "--config" when i + 1 < args.Length: configPath = args[++i]; break;
                case "--dry-run": dryRun = true; break;
                case "--once": once = true; break;
                case "--history" when i + 1 < args.Length && int.TryParse(args[i + 1], out var n): history = n; i++; break;
                case "--history": history = 20; break;
                case "--help" or "-h":
                    Console.Out.WriteLine("""
                        notification_client - poll the manybot API and show notifications via mako.

                        Usage:
                          notification_client [--config PATH] [--dry-run] [--once] [--history [N]]
                          notification_client config get <key> | config set <key> <value> | config list

                        Options:
                          --config PATH   config file (default: ~/.config/notification_client/config.json)
                          --dry-run       print notifications to stdout instead of calling notify-send
                          --once          poll a single time, then exit
                          --history [N]   print the last N entries from the local history, then exit (default 20)
                          config          view or edit the config file (see: notification_client config --help)

                        Environment:
                          NOTIFICATION_CLIENT_API_KEY    the mbk_... API key (value)
                          NOTIFICATION_CLIENT_KEY_FILE   path to a file containing the key (systemd LoadCredential)
                        """);
                    return 0;
                default:
                    Log.Err($"unknown argument: {args[i]} (see --help)");
                    return 2;
            }
        }

        AppConfig config;
        try { config = Config.Load(configPath); }
        catch (Exception ex)
        {
            Log.Err($"config error: {ex.Message}");
            return 2;
        }

        if (history is int count)
        {
            PrintHistory(config, count);
            return 0;
        }

        var apiKey = ResolveApiKey();
        if (string.IsNullOrWhiteSpace(apiKey))
        {
            Log.Err($"no API key: set {ApiKeyEnv} (value) or {KeyFileEnv} (path to a credential file)");
            return 2;
        }

        using var cts = new CancellationTokenSource();
        Console.CancelKeyPress += (_, e) => { e.Cancel = true; cts.Cancel(); };

        using var client = new BotClient(config, apiKey);
        var state = StateStore.Load(config.StatePath) ?? new AppState();
        var notifier = new Notifier(config, dryRun);

        Log.Info($"starting: guild={config.GuildId} poll={config.PollIntervalSecs}s baseline={(state.BaselineDone ? "done" : "pending")}");

        TimeSpan backoff = TimeSpan.Zero;
        while (true)
        {
            var transient = false;
            try
            {
                var resp = await client.FetchAsync(state.NextAfter, config.Limit, cts.Token);
                if (!resp.Ok)
                {
                    Log.Err($"API error: {resp.Error ?? "unknown"}");
                    transient = true;
                }
                else
                {
                    backoff = TimeSpan.Zero;
                    var notes = OrderNotifications(resp.Notifications);

                    if (!state.BaselineDone)
                    {
                        state.NextAfter = resp.NextAfter ?? LastId(notes, state.NextAfter);
                        state.BaselineDone = true;
                        Log.Info($"baseline set: next_after={state.NextAfter} ({notes.Count} notifications suppressed)");
                    }
                    else
                    {
                        var shown = config.IgnoreBots ? notes.Where(x => !x.Author.Bot).ToList() : notes;
                        notifier.ShowBatch(shown);
                        state.NextAfter = resp.NextAfter ?? LastId(notes, state.NextAfter);
                    }

                    AppendHistory(state, notes, config.HistorySize);
                    StateStore.Save(config.StatePath, state);
                    Log.Info($"poll ok: {notes.Count} new, next_after={state.NextAfter}");
                }
            }
            catch (BotAuthException ex)
            {
                Log.Err($"fatal: {ex.Message}");
                notifier.ShowFatal($"API key rejected: {ex.Message}. The daemon has stopped.");
                await notifier.DrainAsync();
                return 0; // deliberate stop: do not let systemd restart-loop on a dead key
            }
            catch (OperationCanceledException) { break; }
            catch (Exception ex)
            {
                Log.Err($"error: {ex.Message}");
                transient = true;
            }

            if (once) break;

            var delay = transient
                ? backoff = backoff == TimeSpan.Zero
                    ? TimeSpan.FromSeconds(30)
                    : TimeSpan.FromTicks(Math.Min(backoff.Ticks * 2, TimeSpan.FromMinutes(10).Ticks))
                : TimeSpan.FromSeconds(config.PollIntervalSecs);

            try { await Task.Delay(delay, cts.Token); }
            catch (OperationCanceledException) { break; }
        }

        await notifier.DrainAsync();
        Log.Info("stopped");
        return 0;
    }

    private static string? ResolveApiKey()
    {
        var key = Environment.GetEnvironmentVariable(ApiKeyEnv);
        if (!string.IsNullOrWhiteSpace(key)) return key.Trim();

        var keyFile = Environment.GetEnvironmentVariable(KeyFileEnv);
        if (!string.IsNullOrWhiteSpace(keyFile) && File.Exists(keyFile))
            return File.ReadAllText(keyFile).Trim();

        return null;
    }

    private static List<BotNotification> OrderNotifications(IReadOnlyList<BotNotification>? notes)
    {
        var list = notes?.ToList() ?? [];
        list.Sort((a, b) =>
        {
            var c = a.CreatedAt.CompareTo(b.CreatedAt);
            return c != 0 ? c : CompareIds(a.Id, b.Id);
        });
        return list;
    }

    private static int CompareIds(string x, string y)
    {
        if (long.TryParse(x, out var lx) && long.TryParse(y, out var ly))
            return lx.CompareTo(ly);
        return string.CompareOrdinal(x, y);
    }

    private static string? LastId(IReadOnlyList<BotNotification> notes, string? fallback)
        => notes.Count > 0 ? notes[^1].Id : fallback;

    private static void AppendHistory(AppState state, IReadOnlyList<BotNotification> notes, int size)
    {
        if (size <= 0) return;
        foreach (var n in notes)
            state.History.Add(new HistoryEntry(
                Id: n.Id,
                Channel: n.Channel.Name,
                Author: n.Author.Name,
                Content: n.Content,
                JumpUrl: n.JumpUrl ?? "",
                CreatedAt: n.CreatedAt));
        if (state.History.Count > size)
            state.History.RemoveRange(0, state.History.Count - size);
    }

    private static void PrintHistory(AppConfig config, int n)
    {
        var state = StateStore.Load(config.StatePath);
        if (state is null || state.History.Count == 0)
        {
            Console.Out.WriteLine("(no history)");
            return;
        }
        var take = state.History.TakeLast(n).Reverse();
        foreach (var e in take)
            Console.Out.WriteLine($"{e.CreatedAt:yyyy-MM-dd HH:mm:ss} #{e.Channel} {e.Author}: {e.Content}");
    }
}
