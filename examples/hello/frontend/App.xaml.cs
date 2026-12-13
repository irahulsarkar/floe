using Floe.Desktop;
using Floe.Runtime;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace Hello;

public partial class App : Application
{
    private Window? _window;
    private FloeBackend? _backend;

    public App() => InitializeComponent();

    protected override async void OnLaunched(LaunchActivatedEventArgs args)
    {
        _window = new Window { Title = "Hello" };
        _window.Content = new ProgressRing { IsActive = true, Width = 48, Height = 48 };
        _window.Activate();

        try
        {
            _backend = await FloeBackend.StartAsync(new FloeOptions { Log = Console.Error.WriteLine });
            // Lets the Go side open windows and dialogs, and ask before a window closes.
            var desktop = new FloeDesktop(_backend);
            desktop.RegisterPage("about", () => new Page
            {
                Content = new TextBlock { Text = $"{_backend.Name} {_backend.Version}", Margin = new Thickness(24) },
            });
            desktop.Attach(FloeDesktop.MainWindow, _window);

            void Show() => _window.Content = new MainPage(_backend);
            // `floe dev` swaps the backend as you edit it: show what the new one knows.
            _backend.Reloaded += Show;
            Show();
        }
        catch (FloeException e)
        {
            _window.Content = new TextBlock { Text = e.Message, Margin = new Thickness(24), TextWrapping = TextWrapping.Wrap };
        }
    }
}
