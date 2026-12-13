using System.Diagnostics;
using Floe.Runtime;
using Xunit;

namespace Floe.Runtime.Tests;

/// <summary>Builds testdata/echo once and drives it as a UI would.</summary>
public sealed class EchoProgram
{
    public string Path { get; }

    public EchoProgram()
    {
        var root = AppContext.BaseDirectory;
        while (!File.Exists(System.IO.Path.Combine(root, "go.mod")))
            root = System.IO.Path.GetDirectoryName(root.TrimEnd(System.IO.Path.DirectorySeparatorChar))
                   ?? throw new InvalidOperationException("go.mod not found above the test output");
        Path = System.IO.Path.Combine(AppContext.BaseDirectory, OperatingSystem.IsWindows() ? "echo.exe" : "echo");
        using var build = Process.Start(new ProcessStartInfo("go", ["build", "-o", Path, "./testdata/echo"]) { WorkingDirectory = root })!;
        build.WaitForExit();
        if (build.ExitCode != 0) throw new InvalidOperationException("go build failed");
    }
}

public sealed class BackendTests(EchoProgram program) : IClassFixture<EchoProgram>
{
    private record Point(int x, int y);

    private Task<FloeBackend> Start(Action<FloeOptions>? configure = null)
    {
        var options = new FloeOptions { ExecutablePath = program.Path };
        configure?.Invoke(options);
        return FloeBackend.StartAsync(options);
    }

    [Fact]
    public async Task CallsReturnValuesAndErrors()
    {
        await using var backend = await Start();
        Assert.Equal(("echo", "1.2.3"), (backend.Name, backend.Version));
        Assert.Equal("héllo ₹", await backend.InvokeAsync<string>("Echo.Text", ["héllo ₹"]));
        Assert.Equal(new Point(4, 6), await backend.InvokeAsync<Point>("Echo.Add", [new Point(1, 2), new Point(3, 4)]));
        var error = await Assert.ThrowsAsync<FloeException>(() => backend.InvokeAsync("Echo.Fail", []));
        Assert.Equal(("nope", "not today"), (error.Code, error.Message));
    }

    [Fact]
    public async Task ManyCallsAtOnceKeepTheirAnswers()
    {
        await using var backend = await Start();
        var sent = Enumerable.Range(0, 500).Select(i => $"call {i} " + new string('x', i * 40)).ToArray();
        var got = await Task.WhenAll(sent.Select(s => backend.InvokeAsync<string>("Echo.Text", [s])));
        Assert.Equal(sent, got);
    }

    [Fact]
    public async Task PrintingInTheBackendDoesNotBreakTheProtocol()
    {
        await using var backend = await Start();
        await backend.InvokeAsync("Echo.Noisy", []);
        Assert.Equal("ok", await backend.InvokeAsync<string>("Echo.Text", ["ok"]));
    }

    [Fact]
    public async Task EventsArrive()
    {
        await using var backend = await Start();
        var got = new TaskCompletionSource<int>();
        using var subscription = backend.On<int>("pong", n => got.TrySetResult(n));
        await backend.InvokeAsync("Echo.Ping", [42]);
        Assert.Equal(42, await got.Task.WaitAsync(TimeSpan.FromSeconds(5)));
    }

    [Fact]
    public async Task CancellingACallLeavesTheBackendUsable()
    {
        await using var backend = await Start();
        using var stop = new CancellationTokenSource(TimeSpan.FromMilliseconds(200));
        await Assert.ThrowsAnyAsync<OperationCanceledException>(() => backend.InvokeAsync("Echo.Sleep", [], stop.Token));
        Assert.Equal("still here", await backend.InvokeAsync<string>("Echo.Text", ["still here"]));
    }

    [Fact]
    public async Task HttpClientReachesTheGoHandler()
    {
        await using var backend = await Start();
        using var http = backend.CreateHttpClient();
        var bytes = new byte[8 << 20];
        Random.Shared.NextBytes(bytes);
        var response = await http.PostAsync("api/items?q=a%20b", new ByteArrayContent(bytes) { Headers = { { "Content-Type", "application/octet-stream" } } });
        Assert.Equal(200, (int)response.StatusCode);
        Assert.Equal("/api/items?q=a%20b", response.Headers.GetValues("X-Path").Single());
        Assert.Equal("application/octet-stream", response.Content.Headers.ContentType!.MediaType);
        Assert.Equal(bytes, await response.Content.ReadAsByteArrayAsync());
    }

    [Fact]
    public async Task AFailedStartupSaysWhy()
    {
        var error = await Assert.ThrowsAsync<FloeException>(() => Start(o => o.Environment["ECHO_FAIL"] = "1"));
        Assert.Contains("could not open the database", error.Message);
    }

    [Fact]
    public async Task ABackendThatDiesFailsTheCallAndSaysSo()
    {
        await using var backend = await Start();
        var exited = new TaskCompletionSource<string>();
        backend.Exited += reason => exited.TrySetResult(reason);
        var error = await Assert.ThrowsAsync<FloeException>(() => backend.InvokeAsync("Echo.Die", []));
        Assert.Equal("stopped", error.Code);
        Assert.Contains("dying on purpose", await exited.Task.WaitAsync(TimeSpan.FromSeconds(5)));
    }

    [Fact]
    public async Task TheBackendCanAskTheUi()
    {
        await using var backend = await Start();
        backend.Handle("dialog.message", args => Task.FromResult<object?>("pressed " + args.GetProperty("title").GetString()));
        Assert.Equal("pressed Delete?", await backend.InvokeAsync<string>("Echo.Ask", ["Delete?"]));

        backend.Handle("dialog.message", _ => throw new FloeException("busy", "a dialog is open"));
        var error = await Assert.ThrowsAsync<FloeException>(() => backend.InvokeAsync("Echo.Ask", ["again"]));
        Assert.Contains("a dialog is open", error.Message);
    }

    [Fact]
    public async Task EventsReachTheBackend()
    {
        await using var backend = await Start();
        var got = new TaskCompletionSource<string>();
        using var subscription = backend.On<string>("noted", s => got.TrySetResult(s));
        await backend.EmitAsync("note", "hi");
        Assert.Equal("hi", await got.Task.WaitAsync(TimeSpan.FromSeconds(5)));
        Assert.True(await backend.CanCloseAsync("main"));
    }

    [Fact]
    public async Task ChangingTheReloadFileSwapsTheProcessAndKeepsSubscriptions()
    {
        var pointer = System.IO.Path.Combine(AppContext.BaseDirectory, $"current-{Guid.NewGuid():N}");
        var second = program.Path + ".2" + (OperatingSystem.IsWindows() ? ".exe" : "");
        File.Copy(program.Path, second, overwrite: true);
        File.WriteAllText(pointer, program.Path);
        await using var backend = await Start(o => o.ReloadFile = pointer);
        var reloaded = new TaskCompletionSource();
        backend.Reloaded += () => reloaded.TrySetResult();
        var got = new TaskCompletionSource<int>();
        using var subscription = backend.On<int>("pong", n => got.TrySetResult(n));
        var before = await backend.InvokeAsync<int>("Echo.PID", []);

        File.WriteAllText(pointer, second);
        await reloaded.Task.WaitAsync(TimeSpan.FromSeconds(15));

        Assert.NotEqual(before, await backend.InvokeAsync<int>("Echo.PID", []));
        await backend.InvokeAsync("Echo.Ping", [7]);
        Assert.Equal(7, await got.Task.WaitAsync(TimeSpan.FromSeconds(5)));
        File.Delete(pointer);
    }

    [Fact]
    public async Task ADeadBackendCanBeRestarted()
    {
        await using var backend = await Start();
        await Assert.ThrowsAsync<FloeException>(() => backend.InvokeAsync("Echo.Die", []));
        await backend.RestartAsync();
        Assert.Equal("back", await backend.InvokeAsync<string>("Echo.Text", ["back"]));
    }
}
