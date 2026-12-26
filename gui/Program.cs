using System;
using System.Drawing;
using System.Linq;
using System.Threading;
using System.Windows.Forms;

namespace OpenLBP810
{
    internal static class Program
    {
        [STAThread]
        private static void Main(string[] args)
        {
            bool startInTray = args.Contains("--tray");
            bool first;
            using (var open = new EventWaitHandle(false, EventResetMode.AutoReset, @"Local\OpenLBP810.OpenMonitor", out first))
            {
                if (!first)
                {
                    if (!startInTray) open.Set();
                    return;
                }

                Application.EnableVisualStyles();
                Application.SetCompatibleTextRenderingDefault(false);
                RunMonitor(open, startInTray);
            }
        }

        private static void RunMonitor(EventWaitHandle open, bool startInTray)
        {
            using (var form = new MonitorForm())
            using (var ui = new WindowsFormsSynchronizationContext())
            using (var menu = new ContextMenuStrip())
            using (var tray = new NotifyIcon { Icon = form.Icon ?? SystemIcons.Application, Text = "OpenLBP 810", ContextMenuStrip = menu })
            {
                var openItem = menu.Items.Add(form.Local("Open monitor", "Открыть монитор"), null, delegate { form.ShowMonitor(); });
                var exitItem = menu.Items.Add(form.Local("Exit", "Выход"), null, delegate { Application.ExitThread(); });
                form.LanguageChanged += delegate
                {
                    openItem.Text = form.Local("Open monitor", "Открыть монитор");
                    exitItem.Text = form.Local("Exit", "Выход");
                };
                tray.MouseClick += delegate(object sender, MouseEventArgs e)
                {
                    if (e.Button == MouseButtons.Left) form.ShowMonitor();
                };
                form.FormClosing += delegate(object sender, FormClosingEventArgs e)
                {
                    if (e.CloseReason == CloseReason.UserClosing)
                    {
                        e.Cancel = true;
                        form.Hide();
                    }
                };
                form.FormClosed += delegate { Application.ExitThread(); };

                // Post to the UI thread even while the monitor window is hidden.
                var listener = ThreadPool.RegisterWaitForSingleObject(open, delegate
                {
                    try { ui.Post(_ => { if (!form.IsDisposed) form.ShowMonitor(); }, null); }
                    catch (InvalidOperationException) { }
                }, null, Timeout.Infinite, false);
                try
                {
                    tray.Visible = true;
                    if (!startInTray) form.ShowMonitor();
                    Application.Run();
                }
                finally { listener.Unregister(null); }
            }
        }
    }
}
