// An animated diagram of how a Floe application works. Put <div data-flow></div> where it should appear.
(() => {
  // id: [x, y, width, title, subtitle]
  const nodes = {
    page:    [50,  90, 340, 'XAML page', 'your controls and event handlers'],
    client:  [50, 200, 340, 'Generated client · FloeDesktop', 'typed methods · windows and dialogs'],
    backend: [50, 310, 340, 'FloeBackend', 'frames, waiting calls, event handlers'],
    code:    [610, 90, 340, 'Your Go code', 'services and business logic'],
    bind:    [610, 200, 340, 'Bindings', 'decode arguments, call, encode'],
    app:     [610, 310, 340, 'floe.App', 'read loop, goroutine per call'],
  };
  const paths = {
    pageDown: 'M150 158V200', clientDown: 'M150 268V310', clientUp: 'M290 310V268', pageUp: 'M290 200V158',
    stdin: 'M390 326H610', stdout: 'M610 362H390',
    goUp1: 'M710 310V268', goUp2: 'M710 200V158', goDown1: 'M850 158V200', goDown2: 'M850 268V310',
  };
  // [lit nodes, path the message takes, what happens, code]
  const scenarios = {
    'Call Go from the UI': [
      [['page'], 'pageDown', 'The person presses a button. Your handler calls a generated method.', 'await services.Greeter.GreetAsync("Ada");'],
      [['client'], 'clientDown', 'The generated client names the method and passes the arguments.', 'InvokeAsync<Greeting>("Greeter.Greet", ["Ada"])'],
      [['backend'], 'stdin', 'A "call" frame goes down the standard input pipe. No port is involved.', '{"t":"call","id":7,"method":"Greeter.Greet"}  ["Ada"]'],
      [['app'], 'goUp1', 'Go reads the frame and starts a goroutine for it, so calls run side by side.', 'go answerCall(ctx, header, body)'],
      [['bind'], 'goUp2', 'The arguments are decoded into Go types and checked.', 'name := "Ada"'],
      [['code'], 'goDown1', 'Your method runs. It returns a value or an error.', 'return Greeting{Message: "Hello, Ada"}, nil'],
      [['app', 'bind'], 'stdout', 'The answer goes back up the standard output pipe with the same id.', '{"t":"result","id":7}  {"message":"Hello, Ada"}'],
      [['backend'], 'clientUp', 'The waiting task completes on the C# side.', 'Greeting greeting = await …'],
      [['page'], 'pageUp', 'Your page shows it.', 'Result.Text = greeting.Message;'],
    ],
    'Send an event from Go': [
      [['code'], 'goDown1', 'Something happens in Go: a file finished, a timer fired.', 'app.Emit("progress", 40)'],
      [['bind', 'app'], 'stdout', 'An "event" frame goes to the UI. Events arrive in the order they were sent.', '{"t":"event","name":"progress"}  40'],
      [['backend'], 'clientUp', 'FloeBackend finds the handlers and posts them to the UI thread.', 'backend.On<int>("progress", p => …)'],
      [['page'], 'pageUp', 'The handler updates a control directly: it is already on the UI thread.', 'Progress.Value = p;'],
    ],
    'Ask the user from Go': [
      [['code'], 'goDown1', 'A method needs an answer before it goes on.', 'button, err := app.ShowMessage(ctx, dialog)'],
      [['bind', 'app'], 'stdout', 'Go sends a "host" request and the method waits.', '{"t":"host","id":1,"method":"dialog.message"}'],
      [['backend'], 'clientUp', 'The request is passed to FloeDesktop on the UI thread.', 'Handle("dialog.message", …)'],
      [['client', 'page'], 'pageUp', 'A native dialog appears. The person chooses a button.', 'ContentDialog.ShowAsync()'],
      [['backend'], 'stdin', 'The choice travels back as a "reply".', '{"t":"reply","id":1}  "Clear"'],
      [['app'], 'goUp1', 'The read loop hands it to the method that was waiting.', 'answer <- reply'],
      [['code'], 'goDown1', 'ShowMessage returns and your code carries on.', 'if button == "Clear" { … }'],
    ],
  };

  const svgNS = 'http://www.w3.org/2000/svg';
  const make = (tag, attributes = {}, text) => {
    const element = document.createElementNS(svgNS, tag);
    for (const [k, v] of Object.entries(attributes)) element.setAttribute(k, v);
    if (text) element.textContent = text;
    return element;
  };
  const html = (tag, className, text) => Object.assign(document.createElement(tag), { className, textContent: text ?? '' });

  for (const root of document.querySelectorAll('[data-flow]')) {
    root.className = 'flow';
    root.replaceChildren(); // the text shown without JavaScript
    const tabs = html('div', 'flow-tabs');
    const scroll = html('div', 'flow-scroll');
    const svg = make('svg', { viewBox: '0 0 1000 420', role: 'img', 'aria-label': 'The C# user interface process and the Go backend process, connected by two pipes' });
    scroll.append(svg);

    for (const [x, label] of [[20, 'UI process · C# and XAML'], [580, 'Backend process · Go']]) {
      svg.append(make('rect', { x, y: 30, width: 400, height: 370, rx: 16, class: 'process' }), make('text', { x: x + 20, y: 62, class: 'process-title' }, label));
    }
    const lines = {};
    for (const [id, d] of Object.entries(paths)) svg.append((lines[id] = make('path', { d, class: 'wire' })));
    svg.append(make('text', { x: 500, y: 316, class: 'pipe' }, 'stdin →'), make('text', { x: 500, y: 386, class: 'pipe' }, '← stdout'));
    const boxes = {};
    for (const [id, [x, y, width, title, subtitle]] of Object.entries(nodes)) {
      const group = make('g', { class: 'node' });
      group.append(make('rect', { x, y, width, height: 68, rx: 10 }), make('text', { x: x + width / 2, y: y + 30, class: 'title' }, title),
        make('text', { x: x + width / 2, y: y + 51, class: 'sub' }, subtitle));
      svg.append((boxes[id] = group));
    }
    const dot = make('circle', { r: 8, class: 'dot' });
    svg.append(dot);

    const caption = html('p', 'flow-caption');
    const code = html('code', 'flow-code');
    const controls = html('div', 'flow-controls');
    const [previous, play, next] = ['‹ Back', 'Pause', 'Next ›'].map(label => controls.appendChild(Object.assign(html('button', 'icon', label), { type: 'button' })));
    const count = controls.appendChild(html('span', 'flow-count'));
    root.append(tabs, scroll, controls, caption, code);

    const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
    let name = Object.keys(scenarios)[0], step = 0, playing = !still, visible = false, started = 0, last = 0;
    const duration = 2800;

    const show = () => {
      const [lit, path, text, sample] = scenarios[name][step];
      for (const [id, box] of Object.entries(boxes)) box.classList.toggle('on', lit.includes(id));
      for (const [id, line] of Object.entries(lines)) line.classList.toggle('on', id === path);
      caption.textContent = `${step + 1}. ${text}`;
      code.textContent = sample;
      count.textContent = `Step ${step + 1} of ${scenarios[name].length}`;
      play.textContent = playing ? 'Pause' : 'Play';
      for (const tab of tabs.children) tab.setAttribute('aria-pressed', tab.textContent === name);
      started = 0;
      place(still ? 1 : 0);
    };
    const place = fraction => {
      const line = lines[scenarios[name][step][1]];
      const at = line.getPointAtLength(line.getTotalLength() * fraction);
      dot.setAttribute('cx', at.x);
      dot.setAttribute('cy', at.y);
    };
    const go = by => { step = (step + by + scenarios[name].length) % scenarios[name].length; show(); };

    for (const title of Object.keys(scenarios)) {
      const tab = Object.assign(html('button', 'icon', title), { type: 'button' });
      tab.onclick = () => { name = title; step = 0; playing = !still; show(); };
      tabs.append(tab);
    }
    previous.onclick = () => { playing = false; go(-1); };
    next.onclick = () => { playing = false; go(1); };
    play.onclick = () => { playing = !playing; started = 0; play.textContent = playing ? 'Pause' : 'Play'; };

    const tick = now => {
      if (!visible) return;
      if (playing) {
        started ||= now;
        const elapsed = now - started;
        const t = Math.min(elapsed / (duration * 0.6), 1);
        place(t * t * (3 - 2 * t));
        if (elapsed > duration) go(1);
      }
      last = requestAnimationFrame(tick);
    };
    new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting;
      cancelAnimationFrame(last);
      started = 0;
      if (visible) last = requestAnimationFrame(tick);
    }).observe(root);
    show();
  }
})();
