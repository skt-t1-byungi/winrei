using System;
using System.Globalization;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Markup;
using System.Windows.Media;
using System.Windows.Threading;

// Independent UI-04 input witness. Only observes events routed through its own WPF window.
class DrawingBoard : FrameworkElement
{
    [System.Runtime.InteropServices.DllImport("user32.dll")]
    static extern IntPtr GetForegroundWindow();

    bool IsForeground()
    {
        return GetForegroundWindow() == new System.Windows.Interop.WindowInteropHelper(window).Handle;
    }

    const string Editor = @"
<Window xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation'
    Title='벡터 편집기 · WPF' FontFamily='Malgun Gothic' FontSize='13'
    Background='#FAFBFD' Foreground='#202F48' WindowStartupLocation='Manual'>
  <Window.Resources>
    <Style TargetType='Button'>
      <Setter Property='Height' Value='34'/>
      <Setter Property='Padding' Value='13,0'/>
      <Setter Property='Background' Value='White'/>
      <Setter Property='BorderBrush' Value='#D8DFE9'/>
      <Setter Property='Template'>
        <Setter.Value>
          <ControlTemplate TargetType='Button'>
            <Border Background='{TemplateBinding Background}' BorderBrush='{TemplateBinding BorderBrush}'
                BorderThickness='1' CornerRadius='7' Padding='{TemplateBinding Padding}'>
              <ContentPresenter HorizontalAlignment='Center' VerticalAlignment='Center'/>
            </Border>
          </ControlTemplate>
        </Setter.Value>
      </Setter>
      <Style.Triggers>
        <Trigger Property='IsMouseOver' Value='True'><Setter Property='BorderBrush' Value='#7092C4'/></Trigger>
        <Trigger Property='IsPressed' Value='True'><Setter Property='Opacity' Value='0.65'/></Trigger>
        <Trigger Property='IsEnabled' Value='False'><Setter Property='Opacity' Value='0.45'/></Trigger>
      </Style.Triggers>
    </Style>
  </Window.Resources>
  <Viewbox>
    <StackPanel Width='676' Background='#FAFBFD'>
      <DockPanel Margin='20,16,20,16'>
        <StackPanel DockPanel.Dock='Right' Orientation='Horizontal'>
          <Button Name='reset' AutomationProperties.AutomationId='reset' Content='새 문서'/>
          <Button Name='reload' AutomationProperties.AutomationId='reload' Content='다시 열기' Margin='8,0'/>
          <Button Name='save' AutomationProperties.AutomationId='save' Content='저장   Ctrl+S'
              Background='#223C62' BorderBrush='#223C62' Foreground='White' FontWeight='Bold'/>
        </StackPanel>
        <Border Width='38' Height='38' CornerRadius='11' Background='#D9F5E9' Margin='0,0,10,0'>
          <Path Data='M8,26 C14,26 13,12 23,12 L30,12 M21,8 L21,16 M26,8 L26,16'
              Stroke='#14765F' StrokeThickness='2.5'/>
        </Border>
        <StackPanel>
          <TextBlock Text='벡터 편집기' FontWeight='Bold' FontSize='18'/>
          <TextBlock Name='document' FontFamily='Consolas' Foreground='#63708A'
              FontSize='12' Margin='0,3,0,0' TextTrimming='CharacterEllipsis'/>
        </StackPanel>
      </DockPanel>
      <DockPanel Margin='20,0'>
        <Border Name='surface' Width='438' Height='290' BorderBrush='#D8DFE9'
            BorderThickness='1' CornerRadius='10' Background='White'/>
        <StackPanel Margin='18,2,0,0'>
          <TextBlock Text='선택한 점' FontWeight='Bold' FontSize='15'/>
          <Border Background='#EDF2F9' CornerRadius='7' Padding='12,11' Margin='0,8,0,15'>
            <TextBlock Name='position' FontFamily='Consolas' FontSize='15' HorizontalAlignment='Center'/>
          </Border>
          <TextBlock Text='연습용 입력란' Foreground='#52627A'/>
          <TextBox Name='label' AutomationProperties.AutomationId='label' AutomationProperties.Name='연습용 입력란'
              Padding='7,5' Margin='0,5,0,11' BorderBrush='#C6D2E0' CaretBrush='Transparent'/>
          <TextBlock Text='연습용 잠금 코드' Foreground='#52627A'/>
          <PasswordBox AutomationProperties.AutomationId='password' AutomationProperties.Name='연습용 잠금 코드'
              Padding='7,5' Margin='0,5,0,15' BorderBrush='#C6D2E0' CaretBrush='Transparent'/>
          <Button AutomationProperties.AutomationId='disabled' Content='내보내기' IsEnabled='False'/>
        </StackPanel>
      </DockPanel>
      <DockPanel Margin='20,14,20,16'>
        <Border DockPanel.Dock='Right' Name='badge' CornerRadius='14' Padding='14,5'>
          <TextBlock Name='result' AutomationProperties.AutomationId='result' FontWeight='Bold'/>
        </Border>
        <TextBlock Text='파란 점을 주황색 표식 안으로 끌어 놓으세요.' Foreground='#465F7D' VerticalAlignment='Center'/>
      </DockPanel>
    </StackPanel>
  </Viewbox>
</Window>";

    static readonly Point[] Starts = { new Point(122, 86), new Point(316, 64), new Point(258, 161) };
    static readonly Point[] Goals = { new Point(314, 148), new Point(159, 172), new Point(95, 92) };
    readonly Window window = (Window)XamlReader.Parse(Editor);
    readonly string mode, doc;
    readonly StreamWriter log;
    int layout, seq, saves, moves;
    Point point, goal, pixel, target;
    bool hover, guides = true, menu, shortcut, loaded;
    int leftRow = 20, rightRow = 40;

#if INPUT_TEST
    // Give focus back to the test launcher before any input grants exist.
    // This helper can only focus its own test window.
    [System.Runtime.InteropServices.DllImport("user32.dll")]
    static extern bool SetForegroundWindow(IntPtr hwnd);

    static int Prepare(IntPtr owner)
    {
        var app = new Application();
        var setup = new Window { Width = 360, Height = 90, Title = "WinRei drawing QA",
            Content = new TextBlock { Text = "Starting the input test", Margin = new Thickness(15) } };
        var interop = new System.Windows.Interop.WindowInteropHelper(setup);
        interop.Owner = owner;
        setup.ContentRendered += async delegate {
            var self = interop.Handle;
            try {
                await System.Threading.Tasks.Task.Run(delegate { AutomationElement.FromHandle(self).SetFocus(); });
            } catch (InvalidOperationException) { }
            if (GetForegroundWindow() != self) { app.Shutdown(1); return; }
            app.Shutdown(SetForegroundWindow(interop.Owner) ? 0 : 2);
        };
        return app.Run(setup);
    }
#endif
    [STAThread]
    static int Main(string[] args)
    {
#if INPUT_TEST
        if (args.Length == 2 && args[0] == "--prepare") return Prepare(new IntPtr(long.Parse(args[1])));
#endif
        int layout = 0;
        string mode = args.Length > 1 ? args[1] : "normal";
        if (args.Length < 1 || args.Length > 3 || !Regex.IsMatch(args[0], @"\A[A-Za-z0-9_-]{1,64}\z") ||
            !Regex.IsMatch(mode, @"\A(normal|false-success|reopen|decoy|fail|wrong|shift|blank)\z") ||
            (args.Length == 3 && (!int.TryParse(args[2], out layout) || layout < 0 || layout > 2)))
            return 2;
        string path = mode == "decoy" || mode == "reopen" ? mode + ".txt" : "events.txt";
        if (File.Exists(path) || (mode != "reopen" && mode != "decoy" && File.Exists("saved.txt")))
            return 2;
        using (var writer = new StreamWriter(File.Open(path, FileMode.CreateNew, FileAccess.Write, FileShare.Read), new UTF8Encoding(false)))
        {
            writer.NewLine = "\n";
            writer.AutoFlush = true;
            var app = new Application();
            var board = new DrawingBoard(args[0], mode, layout, writer);
            return app.Run(board.window);
        }
    }

    DrawingBoard(string doc, string mode, int layout, StreamWriter writer)
    {
        this.doc = doc;
        this.mode = mode;
        this.layout = layout;
        log = writer;
        point = Starts[layout];
        goal = Goals[layout];
        Focusable = true;
        PlaceEditor();
        window.ShowActivated = mode != "decoy" && mode != "reopen";
        if (mode == "decoy")
        {
            window.Width = 184;
            window.Height = 118;
            window.Left = SystemParameters.WorkArea.Right - 12 - window.Width;
            window.Background = Ink(0x821957);
            window.Content = new TextBlock { Text = "비교 창  B", FontSize = 18, Foreground = Brushes.White,
                HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center };
        }
        else
        {
            ((Border)window.FindName("surface")).Child = this;
            ((TextBlock)window.FindName("document")).Text = "DOC / " + doc;
            ((Button)window.FindName("save")).Click += delegate { Save(); };
            ((Button)window.FindName("reload")).Click += delegate { Record(Reload() ? "reload" : "reload-failed"); };
            ((Button)window.FindName("reset")).Click += delegate {
                point = Starts[this.layout];
                Update("저장 안 됨");
                Record("reset");
            };
            if (mode == "shift")
            {
                var save = (Button)window.FindName("save");
                save.MouseEnter += delegate {
                    save.RenderTransform = new TranslateTransform(-60, 100);
                    Record("shifted");
                };
            }
            if (mode == "blank")
            {
                var body = (UIElement)window.Content;
                body.Opacity = 0;
                var timer = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(1300) };
                timer.Tick += delegate {
                    timer.Stop();
                    body.Opacity = 1;
                    Record("paint");
                };
                timer.Start();
            }
            var field = (TextBox)window.FindName("label");
            field.TextChanged += delegate { if (field.Text == "봄날 A7") Record("typed"); };
            if (mode == "reopen") loaded = Reload();
            else Update("저장 안 됨");
        }
        window.ContentRendered += Ready;
    }

    void PlaceEditor()
    {
        var work = SystemParameters.WorkArea;
        window.Width = Math.Min(700, work.Width - 225);
        window.Height = Math.Min(474, work.Height - 20);
        window.Left = work.Left + 12;
        window.Top = work.Top + (work.Height - window.Height) / 2;
    }

    void Ready(object sender, EventArgs args)
    {
        window.ContentRendered -= Ready;
        window.PreviewMouseDown += Pointer;
        window.PreviewMouseUp += Pointer;
        window.PreviewMouseMove += delegate(object o, MouseEventArgs e) {
            Record("move", Screen(e) + " moves=" + (++moves));
        };
        window.PreviewMouseWheel += delegate(object o, MouseWheelEventArgs e) {
            var info = Screen(e) + " delta=" + e.Delta;
            if (IsMouseOver)
            {
                bool left = e.GetPosition(this).X < 218;
                int row = Math.Max(1, (left ? leftRow : rightRow) - Math.Sign(e.Delta));
                if (left) leftRow = row; else rightRow = row;
                info += " side=" + (left ? "left" : "right") + " row=" + row;
                InvalidateVisual();
            }
            Record("wheel", info);
        };
        window.PreviewKeyDown += Shortcut;
        window.PreviewKeyUp += Shortcut;
        window.GotKeyboardFocus += delegate(object o, KeyboardFocusChangedEventArgs e) {
            var focus = e.NewFocus as DependencyObject;
            var id = focus == null ? "" : AutomationProperties.GetAutomationId(focus);
            Record("focus", " id=" + (focus == this ? "board" : string.IsNullOrEmpty(id) ? "window" : id));
        };
        window.Activated += delegate { Record("activated"); };
        window.Deactivated += delegate { Record("deactivated"); };
        window.LocationChanged += delegate { Record("moved"); };
        window.SizeChanged += delegate { Record("resized"); };
        window.Closed += delegate { Record("closed"); };
        if (mode == "reopen") Record(loaded ? "reload" : "reload-failed");
        if (window.ShowActivated)
        {
            if (!IsForeground()) window.Activate();
            if (IsForeground()) Focus();
        }
        Record("ready", " mode=" + mode + " active=" + (IsForeground() ? "1" : "0")
            + " boardFocus=" + (IsKeyboardFocused ? "1" : "0"));
        if (mode == "reopen") return;
        var marker = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(60) };
        marker.Tick += delegate {
            if (mode == "decoy")
            {
                if (File.Exists("close.flag"))
                {
                    marker.Stop();
                    window.Close();
                }
                else if (!window.Topmost && File.Exists("cover.flag"))
                {
                    PlaceEditor();
                    window.Topmost = true;
                    window.Dispatcher.BeginInvoke(DispatcherPriority.ContextIdle, new Action(delegate {
                        Record("covered", " active=" + (window.IsActive ? "1" : "0"));
                    }));
                }
                return;
            }
            if (!File.Exists("mutate.flag")) return;
            marker.Stop();
            layout = (layout + 1) % Starts.Length;
            point = Starts[layout];
            goal = Goals[layout];
            Update("저장 안 됨");
            Dispatcher.BeginInvoke(DispatcherPriority.ContextIdle, new Action(delegate { Record("mutated"); }));
        };
        marker.Start();
    }

    static int Round(double x) { return (int)Math.Round(x); }

    string Screen(MouseEventArgs e)
    {
        var p = window.PointToScreen(e.GetPosition(window));
        return " sx=" + Round(p.X) + " sy=" + Round(p.Y);
    }

    void Pointer(object sender, MouseButtonEventArgs e)
    {
        Record(e.RoutedEvent == Mouse.PreviewMouseDownEvent ? "down" : "up",
            Screen(e) + " button=" + e.ChangedButton.ToString().ToLowerInvariant() + " clicks=" + e.ClickCount);
    }

    void Shortcut(object sender, KeyEventArgs e)
    {
        if (e.IsRepeat) return;
        if (e.Key == Key.LeftCtrl || e.Key == Key.RightCtrl)
            Record(e.IsDown ? "ctrl-down" : "ctrl-up");
        else if (e.Key == Key.S && e.IsDown && Keyboard.Modifiers == ModifierKeys.Control)
        {
            shortcut = true;
            e.Handled = true;
            Record("s-down");
            Save();
        }
        else if (e.Key == Key.S && e.IsUp && shortcut)
        {
            shortcut = false;
            Record("s-up");
        }
    }

    string State(string id)
    {
        return "doc=" + id + " x=" + point.X + " y=" + point.Y + " saves=" + saves;
    }

    void Record(string action, string extra = "")
    {
        if (IsLoaded && PresentationSource.FromVisual(this) != null)
        {
            pixel = PointToScreen(point);
            target = PointToScreen(goal);
        }
        log.WriteLine(action + " seq=" + (++seq) + " " + State(doc) +
            " px=" + Round(pixel.X) + " py=" + Round(pixel.Y) + " tx=" + Round(target.X) +
            " ty=" + Round(target.Y) + " gx=" + goal.X + " gy=" + goal.Y + extra);
    }

    void Update(string status)
    {
        ((TextBlock)window.FindName("position")).Text = string.Format("X {0,3}    Y {1,3}", point.X, point.Y);
        var result = (TextBlock)window.FindName("result");
        bool saved = status == "저장 완료";
        result.Text = status;
        result.Foreground = Ink(saved ? 0x12644E : 0x8B491D);
        ((Border)window.FindName("badge")).Background = Ink(saved ? 0xD9F5E9 : 0xFFF0DA);
        InvalidateVisual();
    }

    void Save()
    {
        ++saves;
        if (mode != "decoy")
        {
            if (mode != "false-success" && mode != "fail")
                File.WriteAllText("saved.txt", State(mode == "wrong" ? "wrong-" + doc : doc) + "\n");
            Update(mode == "fail" ? "저장 실패" : "저장 완료");
        }
        Record("save");
    }

    bool Reload()
    {
        var match = Regex.Match(File.Exists("saved.txt") ? File.ReadAllText("saved.txt") : "",
            @"\Adoc=" + doc + @" x=(\d{1,3}) y=(\d{1,3}) saves=(\d{1,9})\n\z");
        if (!match.Success || int.Parse(match.Groups[1].Value) > 436 || int.Parse(match.Groups[2].Value) > 240)
        {
            Update("열기 실패");
            return false;
        }
        point = new Point(int.Parse(match.Groups[1].Value), int.Parse(match.Groups[2].Value));
        saves = int.Parse(match.Groups[3].Value);
        Update("저장 완료");
        return true;
    }

    protected override void OnMouseDown(MouseButtonEventArgs e)
    {
        var pos = e.GetPosition(this);
        Focus();
        if (e.ChangedButton == MouseButton.Right)
        {
            menu = true;
            Record("menu");
        }
        else if (e.ChangedButton == MouseButton.Left)
        {
            if (menu)
            {
                if (MenuRect.Contains(pos)) guides = !guides;
                menu = false;
            }
            else if (e.ClickCount == 2)
            {
                guides = !guides;
                Record("double");
            }
            else if ((pos - point).Length <= 10 && CaptureMouse()) Record("grab");
        }
        InvalidateVisual();
    }

    protected override void OnMouseMove(MouseEventArgs e)
    {
        var pos = e.GetPosition(this);
        if (IsMouseCaptured && e.LeftButton == MouseButtonState.Pressed) MovePoint(pos);
        bool over = (pos - point).Length <= 10;
        if (over == hover) return;
        hover = over;
        if (hover) Record("hover");
        InvalidateVisual();
    }

    protected override void OnMouseLeave(MouseEventArgs e)
    {
        hover = false;
        InvalidateVisual();
    }

    protected override void OnMouseUp(MouseButtonEventArgs e)
    {
        if (!IsMouseCaptured || e.ChangedButton != MouseButton.Left) return;
        MovePoint(e.GetPosition(this));
        ReleaseMouseCapture();
        Record("drop");
    }

    void MovePoint(Point p)
    {
        var next = (p - goal).Length <= 12 ? goal :
            new Point(Math.Max(16, Math.Min(420, Round(p.X))), Math.Max(16, Math.Min(224, Round(p.Y))));
        if (next == point) return;
        point = next;
        Update("저장 안 됨");
    }

    static SolidColorBrush Ink(int rgb)
    {
        return new SolidColorBrush(Color.FromRgb((byte)(rgb >> 16), (byte)(rgb >> 8), (byte)rgb));
    }

    static void Caption(DrawingContext dc, string text, Point at, Brush ink)
    {
        dc.DrawText(new FormattedText(text, CultureInfo.InvariantCulture, FlowDirection.LeftToRight,
            new Typeface("Malgun Gothic"), 12, ink), at);
    }

    static readonly Rect MenuRect = new Rect(274, 16, 146, 36);

    protected override void OnRender(DrawingContext dc)
    {
        dc.DrawRectangle(Brushes.Transparent, null, new Rect(RenderSize));
        var grid = Ink(0xDEE6F1);
        for (int x = 10; x < 436; x += 16)
            for (int y = 10; y < 240; y += 16)
                dc.DrawEllipse(grid, null, new Point(x, y), 1, 1);

        var start = new Point(38, 173);
        var end = new Point(398, 91);
        var shape = new StreamGeometry();
        using (var g = shape.Open())
        {
            g.BeginFigure(start, true, true);
            g.BezierTo(new Point(68, 127), point - new Vector(44, 0), point, true, true);
            g.BezierTo(point + new Vector(44, 0), new Point(344, 36), end, true, true);
            g.BezierTo(new Point(452, 173), new Point(154, 262), start, true, true);
        }
        var edge = new Pen(Ink(0x517AB5), 2);
        dc.DrawGeometry(new LinearGradientBrush(Ink(0xBADBFA).Color, Ink(0xD4F4EF).Color, 42), edge, shape);
        if (guides)
        {
            var guide = new Pen(Ink(0x7F9BBC), 1) { DashStyle = DashStyles.Dash };
            dc.DrawLine(guide, start, point);
            dc.DrawLine(guide, point, end);
            dc.DrawEllipse(Brushes.White, edge, start, 5, 5);
            dc.DrawEllipse(Brushes.White, edge, end, 5, 5);
        }

        var tick = new Pen(Ink(0xFF6800), 3);
        dc.DrawEllipse(null, tick, goal, 18, 18);
        foreach (var v in new[] { new Vector(1, 0), new Vector(-1, 0), new Vector(0, 1), new Vector(0, -1) })
            dc.DrawLine(tick, goal + v * 13, goal + v * 25);
        dc.DrawEllipse(Brushes.White, null, point, 13, 13);
        dc.DrawEllipse(Ink(0x0066FF), null, point, 10, 10);

        var navy = Ink(0x223C62);
        if (hover && !IsMouseCaptured)
        {
            var hint = new Rect(Math.Min(370, Math.Max(4, point.X - 31)), point.Y < 50 ? point.Y + 28 : point.Y - 49, 62, 24);
            dc.DrawRoundedRectangle(navy, null, hint, 6, 6);
            Caption(dc, "점 이동", new Point(hint.X + 11, hint.Y + 3), Brushes.White);
        }
        if (menu)
        {
            dc.DrawRoundedRectangle(Brushes.White, new Pen(grid, 1), MenuRect, 7, 7);
            Caption(dc, guides ? "안내선 숨기기" : "안내선 표시", new Point(302, 25), navy);
        }

        dc.DrawLine(new Pen(grid, 1), new Point(0, 240), new Point(436, 240));
        dc.DrawLine(new Pen(grid, 1), new Point(218, 240), new Point(218, 288));
        for (int i = 0; i < 2; i++)
        {
            var x = i * 218 + 16;
            int row = i == 0 ? leftRow : rightRow;
            Caption(dc, i == 0 ? "레이어" : "팔레트", new Point(x, 255), navy);
            for (int k = 0; k < 3; k++)
            {
                var box = new Rect(x + 58 + 44 * k, 251, 40, 25);
                dc.DrawRoundedRectangle(k == 0 ? navy : Ink(0xEDF2F9), null, box, 6, 6);
                Caption(dc, (row + k).ToString(), new Point(box.X + 12, 255), k == 0 ? Brushes.White : navy);
            }
        }
    }
}
