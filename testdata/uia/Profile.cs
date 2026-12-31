using System;
using System.IO;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Markup;
using System.Windows.Media;
using System.Windows.Threading;

// A synthetic WPF target for UI-04. Run each case in a fresh scratch directory.
class Profile
{
    [STAThread]
    static void Main()
    {
        if (File.Exists("calls.txt") || File.Exists("saved.txt"))
            Environment.Exit(2);
        var window = (Window)XamlReader.Parse(@"
<Window xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation'
    Title='프로필 설정 · WPF' Width='500' SizeToContent='Height' ResizeMode='NoResize'
    WindowStartupLocation='CenterScreen' FontFamily='Malgun Gothic' FontSize='14'
    Background='White' Foreground='#162A42' UseLayoutRounding='True'>
  <StackPanel Margin='32,24'>
    <TextBlock Text='프로필 설정' FontSize='24' FontWeight='Bold'/>
    <TextBlock Text='다른 사람에게 보이는 이름과 알림을 관리합니다.' Foreground='#50677D' Margin='0,6,0,20'/>
    <TextBlock Text='표시 이름' FontWeight='SemiBold'/>
    <Border Name='field' Margin='0,6,0,16'/>
    <TextBlock Text='비밀번호' FontWeight='SemiBold'/>
    <PasswordBox AutomationProperties.Name='비밀번호' AutomationProperties.AutomationId='password'
        Password='sample' Padding='10,6' BorderBrush='#BACAD8' Margin='0,6,0,16'/>
    <CheckBox Name='notify' AutomationProperties.AutomationId='notify' Content='알림 받기' VerticalContentAlignment='Center'/>
    <Border Background='#F2F6F9' Padding='14,12' Margin='0,20,0,16'>
      <DockPanel>
        <TextBlock Text='저장 상태' Foreground='#50677D'/>
        <TextBlock Name='result' AutomationProperties.AutomationId='result' Text='변경 전' FontWeight='Bold' HorizontalAlignment='Right'/>
      </DockPanel>
    </Border>
    <StackPanel Orientation='Horizontal' HorizontalAlignment='Right'>
      <Button Name='disabled' AutomationProperties.AutomationId='disabled' Content='초기화' IsEnabled='False' Width='88' Height='36'/>
      <Button Name='save' AutomationProperties.AutomationId='save' Content='저장' Width='104' Height='36' Margin='8,0,0,0'
          Background='#214667' Foreground='White' BorderThickness='0'/>
    </StackPanel>
  </StackPanel>
</Window>");
        var field = (Border)window.FindName("field");
        var notify = (CheckBox)window.FindName("notify");
        var result = (TextBlock)window.FindName("result");
        var save = (Button)window.FindName("save");
        field.Child = NameField();
#if MIXED
        notify.IsThreeState = true;
        notify.IsChecked = true;
#endif
#if LONG
        ((TextBox)field.Child).Text = new string('봄', 1600);
        AutomationProperties.SetAutomationId((Button)window.FindName("disabled"), new string('a', 300));
#endif
#if DUPLICATE
        var second = (Button)window.FindName("disabled");
        second.IsEnabled = true;
        second.Content = "저장";
        AutomationProperties.SetAutomationId(second, "save");
        second.Click += delegate { File.AppendAllText("calls.txt", "second\n"); };
#endif
#if REPLACE
        notify.Checked += delegate { field.Child = NameField(); };
#endif
#if TWIN
        notify.Checked += delegate {
            var other = new Button { Content = "저장" };
            AutomationProperties.SetAutomationId(other, "save");
            other.Click += delegate { File.AppendAllText("calls.txt", "wrong window\n"); };
            new Window {
                Owner = window, Title = window.Title, Content = other,
                Width = 190, Height = 100, ShowActivated = false,
                WindowStartupLocation = WindowStartupLocation.CenterOwner
            }.Show();
        };
#endif
        var timer = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(300) };
        save.Click += delegate {
            File.AppendAllText("calls.txt", "save\n");
            save.IsEnabled = false;
#if SLOW
            System.Threading.Thread.Sleep(2600);
#endif
            timer.Start();
        };
        timer.Tick += delegate {
            timer.Stop();
#if FAIL
            result.Text = "저장 실패";
            result.Foreground = Brushes.Firebrick;
#else
#if !FALSE_SUCCESS
            var text = ((TextBox)field.Child).Text;
            File.WriteAllText("saved.txt", text + "\n" + (notify.IsChecked == true ? "on" : "off") + "\n");
#endif
            result.Text = "저장 완료";
            result.Foreground = Brushes.SeaGreen;
#endif
            save.IsEnabled = true;
#if EXIT
            window.Close();
#endif
        };
        new Application().Run(window);
    }

    static TextBox NameField()
    {
        var box = new TextBox { Padding = new Thickness(10, 6, 10, 6), BorderBrush = Brushes.LightSteelBlue };
        AutomationProperties.SetAutomationId(box, "name");
        AutomationProperties.SetName(box, "표시 이름");
        return box;
    }
}
