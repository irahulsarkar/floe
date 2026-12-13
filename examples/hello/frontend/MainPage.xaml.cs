using System.Text.Json;
using Floe.Runtime;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;

namespace Hello;

public sealed partial class MainPage : Page
{
    private readonly Services.Backend _services;

    public MainPage(FloeBackend backend)
    {
        InitializeComponent();
        _services = new Services.Backend(backend);
        // Events arrive on the UI thread. They are dropped with the page: a reload makes a new one.
        IDisposable? clock = null;
        Loaded += async (_, _) =>
        {
            clock = backend.On<string>("clock", time => Clock.Text = time);
            backend.Exited += Show;
            await ShowSystemAsync(backend);
            await RunAsync(() => Task.CompletedTask);
        };
        Unloaded += (_, _) =>
        {
            clock?.Dispose();
            backend.Exited -= Show;
        };
    }

    private async Task ShowSystemAsync(FloeBackend backend)
    {
        using var http = backend.CreateHttpClient();
        using var json = JsonDocument.Parse(await http.GetStringAsync("api/system"));
        var s = json.RootElement;
        SystemInfo.Text = $"{s.GetProperty("go").GetString()} on {s.GetProperty("os").GetString()}/{s.GetProperty("arch").GetString()}";
    }

    private void Show(string problem)
    {
        Problem.Message = problem;
        Problem.IsOpen = true;
    }

    private async void OnNameKeyDown(object sender, KeyRoutedEventArgs e)
    {
        if (e.Key == Windows.System.VirtualKey.Enter) await GreetAsync();
    }

    private async void OnGreet(object sender, RoutedEventArgs e) => await GreetAsync();

    private async void OnClear(object sender, RoutedEventArgs e) => await RunAsync(() => _services.Greeter.ClearAsync());

    private async void OnAbout(object sender, RoutedEventArgs e) => await RunAsync(() => _services.Greeter.AboutAsync());

    private Task GreetAsync() => RunAsync(async () =>
    {
        await _services.Greeter.GreetAsync(NameBox.Text);
        NameBox.Text = "";
    });

    // Does something with the backend, then shows the history as it now is.
    private async Task RunAsync(Func<Task> action)
    {
        Problem.IsOpen = false;
        try
        {
            await action();
            var history = await _services.Greeter.HistoryAsync();
            History.ItemsSource = history?.Select(g => $"{g.Number}.  {g.Message}   {g.At.LocalDateTime:T}").ToList();
        }
        catch (FloeException e)
        {
            Show(e.Message);
        }
    }
}
