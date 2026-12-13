using System.Collections.Concurrent;
using System.Diagnostics;
using System.Text;
using System.Text.Json;

namespace Floe.Runtime;

/// <summary>A failure reported by the backend, or in reaching it.</summary>
public sealed class FloeException(string code, string message) : Exception(message)
{
    /// <summary>The Go side's floe.Error code; "error" for an ordinary Go error.</summary>
    public string Code { get; } = code;
}

public sealed class FloeOptions
{
    /// <summary>The backend program. By default the FLOE_BACKEND variable, else backend/backend(.exe) beside the application.</summary>
    public string? ExecutablePath { get; set; }

    public IList<string> Arguments { get; } = new List<string>();

    public IDictionary<string, string> Environment { get; } = new Dictionary<string, string>();

    /// <summary>How long the backend's OnStartup may take (database migrations run there).</summary>
    public TimeSpan StartupTimeout { get; set; } = TimeSpan.FromSeconds(60);

    /// <summary>A file naming the backend to run; when it changes, the new one takes over. By default FLOE_DEV_CURRENT.</summary>
    public string? ReloadFile { get; set; }

    /// <summary>Receives each line the backend writes to standard error.</summary>
    public Action<string>? Log { get; set; }
}

/// <summary>
/// The running Go backend. Start one for the life of the application. Events, host requests, <see cref="Exited"/> and
/// <see cref="Reloaded"/> are raised on the thread context that called <see cref="StartAsync"/>, so a UI can touch its controls from them.
/// </summary>
public sealed class FloeBackend : IAsyncDisposable
{
    private readonly FloeOptions _options;
    private readonly SynchronizationContext? _context;
    private readonly ConcurrentDictionary<string, List<Action<byte[]>>> _handlers = new();
    private readonly ConcurrentDictionary<string, Func<JsonElement, Task<object?>>> _hostHandlers = new();
    private readonly SemaphoreSlim _restarting = new(1, 1);
    private readonly CancellationTokenSource _disposed = new();
    private volatile Session _session = null!;

    /// <summary>How the backend's JSON is read and written.</summary>
    public static JsonSerializerOptions Json { get; } = new();

    public string Name { get; private set; } = "";
    public string Version { get; private set; } = "";

    /// <summary>The backend ended on its own. <see cref="RestartAsync"/> starts it again.</summary>
    public event Action<string>? Exited;

    /// <summary>A new backend process has taken over: what the old one held in memory is gone, so read it again.</summary>
    public event Action? Reloaded;

    private FloeBackend(FloeOptions options)
    {
        _options = options;
        _context = SynchronizationContext.Current;
    }

    public static string DefaultExecutablePath()
    {
        var fromEnvironment = System.Environment.GetEnvironmentVariable("FLOE_BACKEND");
        if (!string.IsNullOrEmpty(fromEnvironment)) return fromEnvironment;
        var file = OperatingSystem.IsWindows() ? "backend.exe" : "backend";
        return Path.Combine(AppContext.BaseDirectory, "backend", file);
    }

    public static async Task<FloeBackend> StartAsync(FloeOptions? options = null, CancellationToken cancellationToken = default)
    {
        var backend = new FloeBackend(options ?? new FloeOptions());
        // Under `floe dev` this file names the latest build of the backend.
        var pointer = backend._options.ReloadFile ?? System.Environment.GetEnvironmentVariable("FLOE_DEV_CURRENT");
        var path = ReadPointer(pointer) ?? backend._options.ExecutablePath ?? DefaultExecutablePath();
        backend._session = await backend.ConnectAsync(path, cancellationToken).ConfigureAwait(false);
        if (!string.IsNullOrEmpty(pointer)) _ = Task.Run(() => backend.WatchAsync(pointer, path));
        return backend;
    }

    private static string? ReadPointer(string? pointer)
    {
        try { return string.IsNullOrEmpty(pointer) || !File.Exists(pointer) ? null : File.ReadAllText(pointer).Trim() is { Length: > 0 } path ? path : null; }
        catch (IOException) { return null; }
    }

    private async Task WatchAsync(string pointer, string current)
    {
        try
        {
            while (true)
            {
                await Task.Delay(300, _disposed.Token).ConfigureAwait(false);
                if (ReadPointer(pointer) is not { } latest || latest == current) continue;
                current = latest;
                try { await SwapAsync(latest, _disposed.Token).ConfigureAwait(false); }
                catch (FloeException e) { _options.Log?.Invoke("reload failed: " + e.Message); }
            }
        }
        catch (OperationCanceledException) { }
    }

    /// <summary>Starts a new backend process and retires the current one, after it has finished what it was doing.</summary>
    public Task RestartAsync(CancellationToken cancellationToken = default) => SwapAsync(_session.Path, cancellationToken);

    private async Task SwapAsync(string path, CancellationToken cancellationToken)
    {
        await _restarting.WaitAsync(cancellationToken).ConfigureAwait(false);
        try
        {
            var old = _session;
            _session = await ConnectAsync(path, cancellationToken).ConfigureAwait(false);
            await old.DisposeAsync().ConfigureAwait(false);
            Post(() => Reloaded?.Invoke());
        }
        finally
        {
            _restarting.Release();
        }
    }

    private async Task<Session> ConnectAsync(string path, CancellationToken cancellationToken)
    {
        if (!File.Exists(path))
            throw new FloeException("not_found", $"The backend program is missing: {path}");

        var start = new ProcessStartInfo(path)
        {
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardInput = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            StandardErrorEncoding = Encoding.UTF8,
        };
        foreach (var argument in _options.Arguments) start.ArgumentList.Add(argument);
        foreach (var (key, value) in _options.Environment) start.Environment[key] = value;
        start.Environment["FLOE_TRANSPORT"] = "stdio";
        start.Environment.Remove("FLOE_GENERATE");

        var process = Process.Start(start) ?? throw new FloeException("start", $"Could not start {path}");
        var session = new Session(this, process, path);
        try
        {
            var hello = await session.Ready.WaitAsync(_options.StartupTimeout, cancellationToken).ConfigureAwait(false);
            if (hello.Protocol != Frames.Version)
                throw new FloeException("protocol", $"The backend speaks protocol {hello.Protocol}, this application speaks {Frames.Version}.");
            Name = hello.Name ?? "";
            Version = hello.Version ?? "";
            return session;
        }
        catch (Exception e)
        {
            await session.DisposeAsync().ConfigureAwait(false);
            if (e is TimeoutException) throw new FloeException("timeout", "The backend did not become ready in time.");
            throw;
        }
    }

    private void Post(Action action)
    {
        if (_context is null) action();
        else _context.Post(_ => action(), null);
    }

    private void Raise(string name, byte[] body)
    {
        if (!_handlers.TryGetValue(name, out var list)) return;
        Action<byte[]>[] handlers;
        lock (list) handlers = list.ToArray();
        foreach (var handler in handlers) Post(() => handler(body));
    }

    /// <summary>Listens for an event sent with app.Emit. Dispose the result to stop.</summary>
    public IDisposable On<T>(string name, Action<T> handler)
    {
        Action<byte[]> raw = body => handler(JsonSerializer.Deserialize<T>(body, Json)!);
        var list = _handlers.GetOrAdd(name, _ => new List<Action<byte[]>>());
        lock (list) list.Add(raw);
        return new Subscription(() => { lock (list) list.Remove(raw); });
    }

    private sealed class Subscription(Action remove) : IDisposable
    {
        public void Dispose() => remove();
    }

    /// <summary>Sends an event to the Go side, where app.On receives it.</summary>
    public Task EmitAsync(string name, object? payload = null) =>
        _session.SendAsync(new Header { Type = "event", Name = name }, JsonSerializer.SerializeToUtf8Bytes(payload, Json));

    /// <summary>Answers requests the Go side makes with app.Host, such as for a dialog. A later handler replaces an earlier one.</summary>
    public void Handle(string method, Func<JsonElement, Task<object?>> handler) => _hostHandlers[method] = handler;

    /// <summary>Asks the Go side whether a window may close. A backend that has stopped cannot object.</summary>
    public async Task<bool> CanCloseAsync(string window)
    {
        try { return await InvokeAsync<bool>("floe.closeRequested", [window]).ConfigureAwait(false); }
        catch (FloeException) { return true; }
    }

    private void Serve(Session session, Header header, byte[] body) => Post(async () =>
    {
        var reply = new Header { Type = "reply", Id = header.Id };
        byte[] data;
        try
        {
            if (!_hostHandlers.TryGetValue(header.Method ?? "", out var handler))
                throw new FloeException("not_found", $"This application cannot do {header.Method}.");
            using var document = JsonDocument.Parse(body);
            data = JsonSerializer.SerializeToUtf8Bytes(await handler(document.RootElement.Clone()), Json);
        }
        catch (Exception e)
        {
            reply.Type = "hosterror";
            reply.Code = e is FloeException f ? f.Code : "error";
            reply.Message = e.Message;
            data = [];
        }
        try { await session.SendAsync(reply, data); }
        catch (FloeException) { }
    });

    /// <summary>Calls a bound Go method. Generated code uses this; call it yourself only for a method chosen at run time.</summary>
    public async Task<T> InvokeAsync<T>(string method, object?[] args, CancellationToken cancellationToken = default)
    {
        var (_, data) = await _session.RequestAsync(new Header { Type = "call", Method = method }, JsonSerializer.SerializeToUtf8Bytes(args, Json), cancellationToken).ConfigureAwait(false);
        return JsonSerializer.Deserialize<T>(data, Json)!;
    }

    public Task InvokeAsync(string method, object?[] args, CancellationToken cancellationToken = default) =>
        _session.RequestAsync(new Header { Type = "call", Method = method }, JsonSerializer.SerializeToUtf8Bytes(args, Json), cancellationToken);

    internal async Task<(int Status, Dictionary<string, string[]> Headers, byte[] Body)> SendHttpAsync(
        string method, string pathAndQuery, Dictionary<string, string[]> headers, byte[] body, CancellationToken cancellationToken)
    {
        var (reply, data) = await _session.RequestAsync(new Header { Type = "http", Method = method, Path = pathAndQuery, Headers = headers }, body, cancellationToken).ConfigureAwait(false);
        return (reply.Status, reply.Headers ?? new(), data);
    }

    /// <summary>An HttpClient whose requests are answered by the backend's HTTP handler, in process. Nothing goes on the network.</summary>
    public HttpClient CreateHttpClient() => new(new FloeHttpHandler(this)) { BaseAddress = new Uri("http://app.localhost/") };

    public async ValueTask DisposeAsync()
    {
        if (_disposed.IsCancellationRequested) return;
        _disposed.Cancel();
        if (_session is { } session) await session.DisposeAsync().ConfigureAwait(false);
    }

    /// <summary>One backend process and the calls waiting on it.</summary>
    private sealed class Session
    {
        private readonly FloeBackend _owner;
        private readonly Process _process;
        private readonly Stream _input;
        private readonly SemaphoreSlim _writing = new(1, 1);
        private readonly ConcurrentDictionary<ulong, TaskCompletionSource<(Header, byte[])>> _pending = new();
        private readonly TaskCompletionSource<Header> _ready = new(TaskCreationOptions.RunContinuationsAsynchronously);
        private readonly Queue<string> _lastLines = new();
        private readonly Task _reading;
        private long _nextId;
        private volatile FloeException? _stopped;
        private volatile bool _retiring;

        public Session(FloeBackend owner, Process process, string path)
        {
            _owner = owner;
            _process = process;
            _input = process.StandardInput.BaseStream;
            Path = path;
            process.ErrorDataReceived += (_, e) =>
            {
                if (e.Data is null) return;
                lock (_lastLines)
                {
                    _lastLines.Enqueue(e.Data);
                    while (_lastLines.Count > 20) _lastLines.Dequeue();
                }
                owner._options.Log?.Invoke(e.Data);
            };
            process.BeginErrorReadLine();
            _reading = Task.Run(ReadLoopAsync, CancellationToken.None);
        }

        public string Path { get; }

        public Task<Header> Ready => _ready.Task;

        private async Task ReadLoopAsync()
        {
            var reason = "The backend has stopped.";
            try
            {
                var output = _process.StandardOutput.BaseStream;
                while (await Frames.ReadAsync(output, CancellationToken.None).ConfigureAwait(false) is var (header, body))
                {
                    switch (header.Type)
                    {
                        case "ready":
                            _ready.TrySetResult(header);
                            break;
                        case "fatal":
                            reason = header.Message ?? reason;
                            _ready.TrySetException(new FloeException("startup", reason));
                            break;
                        case "event":
                            _owner.Raise(header.Name ?? "", body);
                            break;
                        case "host":
                            _owner.Serve(this, header, body);
                            break;
                        default:
                            if (_pending.TryRemove(header.Id, out var waiting)) waiting.TrySetResult((header, body));
                            break;
                    }
                }
            }
            catch (Exception e)
            {
                reason = e.Message;
            }

            // Give standard error a moment to arrive: it usually says why.
            try { await _process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(2)).ConfigureAwait(false); }
            catch (TimeoutException) { }
            catch (InvalidOperationException) { }

            string tail;
            lock (_lastLines) tail = string.Join(System.Environment.NewLine, _lastLines);
            var failure = new FloeException("stopped", tail.Length == 0 ? reason : reason + System.Environment.NewLine + tail);
            _stopped = failure;
            _ready.TrySetException(failure);
            foreach (var id in _pending.Keys)
                if (_pending.TryRemove(id, out var waiting)) waiting.TrySetException(failure);
            if (!_retiring) _owner.Post(() => _owner.Exited?.Invoke(failure.Message));
        }

        public async Task SendAsync(Header header, byte[] body)
        {
            var frame = Frames.Encode(header, body);
            await _writing.WaitAsync().ConfigureAwait(false);
            try
            {
                // A frame is never cancelled half written: that would break every call after it.
                await _input.WriteAsync(frame).ConfigureAwait(false);
                await _input.FlushAsync().ConfigureAwait(false);
            }
            catch (Exception e) when (e is IOException or ObjectDisposedException)
            {
                throw _stopped ?? new FloeException("stopped", "The backend has stopped.");
            }
            finally
            {
                _writing.Release();
            }
        }

        public async Task<(Header, byte[])> RequestAsync(Header header, byte[] body, CancellationToken cancellationToken)
        {
            cancellationToken.ThrowIfCancellationRequested();
            if (_stopped is { } stopped) throw stopped;
            header.Id = (ulong)Interlocked.Increment(ref _nextId);
            var waiting = new TaskCompletionSource<(Header, byte[])>(TaskCreationOptions.RunContinuationsAsynchronously);
            _pending[header.Id] = waiting;
            try
            {
                await SendAsync(header, body).ConfigureAwait(false);
                // The read loop may have ended between the check above and the line that registered this call.
                if (_stopped is { } gone) waiting.TrySetException(gone);
                var (reply, data) = await waiting.Task.WaitAsync(cancellationToken).ConfigureAwait(false);
                if (reply.Type == "error")
                    throw new FloeException(reply.Code ?? "error", reply.Message ?? "The backend reported an error.");
                return (reply, data);
            }
            catch (OperationCanceledException) when (cancellationToken.IsCancellationRequested)
            {
                _ = CancelAsync(header.Id);
                throw;
            }
            finally
            {
                _pending.TryRemove(header.Id, out _);
            }
        }

        private async Task CancelAsync(ulong id)
        {
            try { await SendAsync(new Header { Type = "cancel", Id = id }, []).ConfigureAwait(false); }
            catch (FloeException) { }
        }

        public async ValueTask DisposeAsync()
        {
            if (_retiring) return;
            _retiring = true;
            try
            {
                if (!_process.HasExited)
                {
                    try
                    {
                        await SendAsync(new Header { Type = "shutdown" }, []).ConfigureAwait(false);
                        _process.StandardInput.Close();
                    }
                    catch (Exception e) when (e is FloeException or IOException) { }
                    try { await _process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(8)).ConfigureAwait(false); }
                    catch (TimeoutException) { _process.Kill(entireProcessTree: true); }
                }
                await _reading.WaitAsync(TimeSpan.FromSeconds(3)).ConfigureAwait(false);
            }
            catch (TimeoutException) { }
            finally
            {
                _process.Dispose();
            }
        }
    }
}
