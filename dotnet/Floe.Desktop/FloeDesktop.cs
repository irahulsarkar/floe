// Windows, dialogs and window lifecycle for a floe application. This is source, compiled into the application,
// because it needs the application's own XAML framework: WinUI 3 on Windows, Uno's Skia renderer elsewhere.
using System.Text.Json;
using Floe.Runtime;
using Microsoft.UI.Windowing;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Windows.Storage.Pickers;

namespace Floe.Desktop;

/// <summary>Carries out what the Go side asks of the UI. Create one, register pages, then call <see cref="Attach"/>.</summary>
public sealed class FloeDesktop
{
    public const string MainWindow = "main";

    private readonly FloeBackend _backend;
    private readonly Dictionary<string, Func<Page>> _pages = new();
    private readonly Dictionary<string, Window> _windows = new();
    private readonly HashSet<string> _closing = new();
    // XAML allows one dialog at a time in a window.
    private readonly SemaphoreSlim _dialog = new(1, 1);
    private bool _quitting;

    public FloeDesktop(FloeBackend backend)
    {
        _backend = backend;
        backend.Handle("window.open", Open);
        backend.Handle("window.title", a => With(a, w => w.Title = Text(a, "title") ?? ""));
        backend.Handle("window.resize", a => With(a, w => w.AppWindow.Resize(new Windows.Graphics.SizeInt32 { Width = Number(a, "width"), Height = Number(a, "height") })));
        backend.Handle("window.minimize", a => With(a, w => Presenter(w).Minimize()));
        backend.Handle("window.maximize", a => With(a, w => Presenter(w).Maximize()));
        backend.Handle("window.restore", a => With(a, w => Presenter(w).Restore()));
        backend.Handle("window.focus", a => With(a, w => w.Activate()));
        backend.Handle("window.close", a => With(a, w => w.Close()));
        backend.Handle("app.quit", _ =>
        {
            _quitting = true;
            // After the reply has gone: closing the last window ends the process.
            var window = _windows.Values.FirstOrDefault();
            window?.DispatcherQueue.TryEnqueue(() => { foreach (var w in _windows.Values.ToList()) w.Close(); });
            return Task.FromResult<object?>(null);
        });
        backend.Handle("dialog.message", Message);
        backend.Handle("dialog.openFile", OpenFile);
        backend.Handle("dialog.saveFile", SaveFile);
        backend.Handle("dialog.pickFolder", PickFolder);
    }

    /// <summary>Names a page so that app.OpenWindow can ask for it.</summary>
    public void RegisterPage(string name, Func<Page> create) => _pages[name] = create;

    /// <summary>Takes charge of a window the application created itself, usually the main one.</summary>
    public void Attach(string id, Window window)
    {
        _windows[id] = window;
        window.AppWindow.Closing += async (_, args) =>
        {
            if (_quitting || _closing.Contains(id)) return;
            args.Cancel = true; // until the Go side has agreed
            if (!await _backend.CanCloseAsync(id)) return;
            _closing.Add(id);
            window.Close();
        };
        window.Closed += async (_, _) =>
        {
            _windows.Remove(id);
            _closing.Remove(id);
            await Tell("floe.window.closed", id);
            if (id == MainWindow)
            {
                _quitting = true;
                foreach (var other in _windows.Values.ToList()) other.Close();
                await _backend.DisposeAsync();
                Application.Current.Exit();
            }
        };
        window.Activated += async (_, args) =>
        {
            if (args.WindowActivationState != WindowActivationState.Deactivated) await Tell("floe.window.focused", id);
        };
    }

    private async Task Tell(string name, string id)
    {
        try { await _backend.EmitAsync(name, id); }
        catch (FloeException) { }
    }

    private Task<object?> Open(JsonElement a)
    {
        var id = Text(a, "id");
        if (string.IsNullOrEmpty(id)) throw new FloeException("bad_request", "A window needs an ID.");
        if (_windows.TryGetValue(id, out var existing))
        {
            existing.Activate();
            return Task.FromResult<object?>(null);
        }
        if (!_pages.TryGetValue(Text(a, "page") ?? "", out var create))
            throw new FloeException("not_found", $"No page is registered as \"{Text(a, "page")}\".");
        var window = new Window { Title = Text(a, "title") ?? "", Content = create() };
        Attach(id, window);
        if (Number(a, "width") > 0 && Number(a, "height") > 0)
            window.AppWindow.Resize(new Windows.Graphics.SizeInt32 { Width = Number(a, "width"), Height = Number(a, "height") });
        window.Activate();
        return Task.FromResult<object?>(null);
    }

    private async Task<object?> Message(JsonElement a)
    {
        var buttons = a.TryGetProperty("buttons", out var b) && b.ValueKind == JsonValueKind.Array
            ? b.EnumerateArray().Select(x => x.GetString() ?? "").ToList() : new List<string>();
        if (buttons.Count == 0) buttons.Add("OK");
        if (buttons.Count > 3) throw new FloeException("bad_request", "A dialog has at most three buttons.");
        var window = Target(a);
        var root = (window.Content as FrameworkElement)?.XamlRoot ?? throw new FloeException("not_ready", "The window is not on screen yet.");
        await _dialog.WaitAsync();
        try
        {
            var dialog = new ContentDialog
            {
                XamlRoot = root,
                Title = Text(a, "title"),
                Content = Text(a, "message"),
                PrimaryButtonText = buttons[0],
                DefaultButton = ContentDialogButton.Primary,
            };
            if (buttons.Count == 2) dialog.CloseButtonText = buttons[1];
            if (buttons.Count == 3) (dialog.SecondaryButtonText, dialog.CloseButtonText) = (buttons[1], buttons[2]);
            return await dialog.ShowAsync() switch
            {
                ContentDialogResult.Primary => buttons[0],
                ContentDialogResult.Secondary => buttons[1],
                // Escape and the close button are the same answer.
                _ => buttons.Count > 1 ? buttons[^1] : "",
            };
        }
        finally { _dialog.Release(); }
    }

    private async Task<object?> OpenFile(JsonElement a)
    {
        var picker = Own(new FileOpenPicker(), a);
        var extensions = Filters(a).SelectMany(f => f.Extensions).ToList();
        foreach (var e in extensions.Count == 0 ? new List<string> { "*" } : extensions) picker.FileTypeFilter.Add(e);
        if (a.TryGetProperty("multiple", out var m) && m.ValueKind == JsonValueKind.True)
            return (await picker.PickMultipleFilesAsync()).Select(f => f.Path).ToList();
        var file = await picker.PickSingleFileAsync();
        return file is null ? new List<string>() : new List<string> { file.Path };
    }

    private async Task<object?> SaveFile(JsonElement a)
    {
        var picker = Own(new FileSavePicker(), a);
        foreach (var (name, extensions) in Filters(a)) picker.FileTypeChoices.Add(name, extensions);
        // The Windows dialog refuses to open without at least one type.
        if (picker.FileTypeChoices.Count == 0) picker.FileTypeChoices.Add("All files", new List<string> { "." });
        picker.SuggestedFileName = Text(a, "fileName") ?? "";
        return (await picker.PickSaveFileAsync())?.Path ?? "";
    }

    private async Task<object?> PickFolder(JsonElement a)
    {
        var picker = Own(new FolderPicker(), a);
        picker.FileTypeFilter.Add("*");
        return (await picker.PickSingleFolderAsync())?.Path ?? "";
    }

    private T Own<T>(T picker, JsonElement a) where T : class
    {
#if WINDOWS
        // A WinUI picker has to be told which window it belongs to.
        WinRT.Interop.InitializeWithWindow.Initialize(picker, WinRT.Interop.WindowNative.GetWindowHandle(Target(a)));
#endif
        return picker;
    }

    private static List<(string Name, List<string> Extensions)> Filters(JsonElement a) =>
        a.TryGetProperty("filters", out var list) && list.ValueKind == JsonValueKind.Array
            ? list.EnumerateArray().Select(f => (Text(f, "name") ?? "Files",
                f.GetProperty("extensions").EnumerateArray().Select(x => x.GetString() ?? "").ToList())).ToList()
            : new();

    private Window Target(JsonElement a)
    {
        var id = Text(a, "window") is { Length: > 0 } w ? w : MainWindow;
        return _windows.TryGetValue(id, out var window) ? window : throw new FloeException("not_found", $"No window \"{id}\" is open.");
    }

    private Task<object?> With(JsonElement a, Action<Window> act)
    {
        var id = Text(a, "id") ?? "";
        if (!_windows.TryGetValue(id, out var window)) throw new FloeException("not_found", $"No window \"{id}\" is open.");
        act(window);
        return Task.FromResult<object?>(null);
    }

    private static OverlappedPresenter Presenter(Window window) =>
        window.AppWindow.Presenter as OverlappedPresenter ?? throw new FloeException("unsupported", "This window cannot do that.");

    private static string? Text(JsonElement a, string name) =>
        a.TryGetProperty(name, out var v) && v.ValueKind == JsonValueKind.String ? v.GetString() : null;

    private static int Number(JsonElement a, string name) =>
        a.TryGetProperty(name, out var v) && v.ValueKind == JsonValueKind.Number ? v.GetInt32() : 0;
}
