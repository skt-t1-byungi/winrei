using System;
using System.Windows;
using System.Windows.Controls;

class Program
{
    [STAThread]
    static void Main()
    {
        new Application().Run(new Window
        {
            Title = "WPF sample",
            Width = 480,
            Height = 280,
            Content = new TextBlock
            {
                Text = "wpf-A · 테스트",
                FontSize = 28,
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center
            }
        });
    }
}
