using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Linq;
using System.Net.Http;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;

namespace OpenLBP810
{
    public sealed class Device
    {
        public string State { get; set; }
        public int Paper { get; set; }
    }

    public sealed class Job
    {
        public int ID { get; set; }
        public string Name { get; set; }
        public string State { get; set; }
        public int Total { get; set; }
        public int Printed { get; set; }
        public int Remaining { get; set; }
        public int CurrentPage { get; set; }
        public string WaitReason { get; set; }
        public string ErrorDetail { get; set; }
    }

    public sealed class Snapshot
    {
        public string Version { get; set; }
        public Device Device { get; set; }
        public int Active { get; set; }
        public Job[] Jobs { get; set; }
    }

    internal static class Program
    {
        [STAThread]
        private static void Main()
        {
            Application.EnableVisualStyles();
            Application.SetCompatibleTextRenderingDefault(false);
            Application.Run(new MonitorForm());
        }
    }

    internal sealed class MonitorForm : Form
    {
        private static readonly Color Ink = Color.FromArgb(21, 39, 61);
        private static readonly Color Muted = Color.FromArgb(81, 102, 127);
        private static readonly Color Navy = Color.FromArgb(12, 31, 53);
        private static readonly Color Blue = Color.FromArgb(18, 110, 179);
        private static readonly Color Green = Color.FromArgb(16, 113, 79);
        private static readonly Color Amber = Color.FromArgb(147, 79, 6);
        private static readonly Color Red = Color.FromArgb(173, 46, 41);
        private static readonly Color Canvas = Color.FromArgb(239, 244, 249);
        private readonly HttpClient client;
        private readonly Timer timer = new Timer { Interval = 1200 };
        private readonly JavaScriptSerializer json = new JavaScriptSerializer();
        private readonly Label statusTitle;
        private readonly Label statusText;
        private readonly Label paper;
        private readonly Label activeName;
        private readonly Label activeProgress;
        private readonly Label overview;
        private readonly Label footer;
        private readonly Label empty;
        private readonly Panel statusCard;
        private readonly Panel signal;
        private readonly DataGridView queue;
        private readonly PageMeter meter = new PageMeter();
        private bool updating;
        private string queueKey;

        internal MonitorForm()
        {
            Text = "OpenLBP 810 — " + Application.ProductVersion;
            AccessibleName = "OpenLBP 810 — монитор принтера";
            StartPosition = FormStartPosition.CenterScreen;
            AutoScaleMode = AutoScaleMode.Dpi;
            Font = new Font("Segoe UI", 10F);
            BackColor = Canvas;
            ForeColor = Ink;
            ClientSize = new Size(850, 615);
            MinimumSize = new Size(670, 500);
            try { Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath); }
            catch (ArgumentException) { }

            var layout = new TableLayoutPanel
            {
                ColumnCount = 1, RowCount = 5, Dock = DockStyle.Fill,
                Padding = new Padding(20, 16, 20, 8), BackColor = Canvas
            };
            layout.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100F));
            layout.RowStyles.Add(new RowStyle(SizeType.Absolute, 72F));
            layout.RowStyles.Add(new RowStyle(SizeType.Absolute, 94F));
            layout.RowStyles.Add(new RowStyle(SizeType.Absolute, 107F));
            layout.RowStyles.Add(new RowStyle(SizeType.Percent, 100F));
            layout.RowStyles.Add(new RowStyle(SizeType.Absolute, 32F));
            Controls.Add(layout);

            var header = Card(Navy);
            var headerLayout = new TableLayoutPanel
            {
                Dock = DockStyle.Fill, ColumnCount = 2, RowCount = 2,
                Padding = new Padding(14, 4, 14, 4)
            };
            headerLayout.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 52F));
            headerLayout.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100F));
            headerLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 34F));
            headerLayout.RowStyles.Add(new RowStyle(SizeType.Percent, 100F));
            var mark = new PrinterMark { Anchor = AnchorStyles.Left, Size = new Size(42, 42) };
            headerLayout.Controls.Add(mark, 0, 0);
            headerLayout.SetRowSpan(mark, 2);
            var title = TextLabel("OpenLBP 810", 17F, FontStyle.Bold, Color.White);
            var subtitle = TextLabel("Canon Laser Shot LBP-810", 9F, FontStyle.Regular, Color.FromArgb(176, 210, 235));
            headerLayout.Controls.Add(title, 1, 0);
            headerLayout.Controls.Add(subtitle, 1, 1);
            header.Controls.Add(headerLayout);
            layout.Controls.Add(header, 0, 0);

            statusCard = Card(Color.White);
            signal = new Panel { Dock = DockStyle.Left, Width = 5, BackColor = Blue };
            var statusLayout = new TableLayoutPanel
            {
                Dock = DockStyle.Fill, ColumnCount = 1, RowCount = 3,
                Padding = new Padding(16, 5, 16, 5)
            };
            statusLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 31F));
            statusLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 23F));
            statusLayout.RowStyles.Add(new RowStyle(SizeType.Percent, 100F));
            statusTitle = TextLabel("Подключение к службе…", 15F, FontStyle.Bold, Ink);
            statusText = TextLabel("Проверяем состояние принтера.", 10F, FontStyle.Regular, Muted);
            paper = TextLabel("", 9F, FontStyle.Regular, Muted);
            statusLayout.Controls.Add(statusTitle, 0, 0);
            statusLayout.Controls.Add(statusText, 0, 1);
            statusLayout.Controls.Add(paper, 0, 2);
            statusCard.Controls.Add(statusLayout);
            statusCard.Controls.Add(signal);
            layout.Controls.Add(statusCard, 0, 1);

            var active = Card(Color.White);
            var activeLayout = new TableLayoutPanel
            {
                Dock = DockStyle.Fill, ColumnCount = 1, RowCount = 4,
                Padding = new Padding(16, 7, 16, 8)
            };
            activeLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 19F));
            activeLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 26F));
            activeLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 10F));
            activeLayout.RowStyles.Add(new RowStyle(SizeType.Percent, 100F));
            activeName = TextLabel("Пока ничего не печатается", 13F, FontStyle.Bold, Ink);
            activeProgress = TextLabel("", 10F, FontStyle.Regular, Muted);
            meter.Dock = DockStyle.Fill;
            meter.Margin = new Padding(0, 1, 0, 2);
            activeLayout.Controls.Add(TextLabel("Текущее задание", 9F, FontStyle.Bold, Muted), 0, 0);
            activeLayout.Controls.Add(activeName, 0, 1);
            activeLayout.Controls.Add(meter, 0, 2);
            activeLayout.Controls.Add(activeProgress, 0, 3);
            active.Controls.Add(activeLayout);
            layout.Controls.Add(active, 0, 2);

            var history = Card(Color.White);
            var historyLayout = new TableLayoutPanel
            {
                Dock = DockStyle.Fill, ColumnCount = 1, RowCount = 2,
                Padding = new Padding(16, 8, 16, 9)
            };
            historyLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 30F));
            historyLayout.RowStyles.Add(new RowStyle(SizeType.Percent, 100F));
            overview = TextLabel("Очередь печати", 12F, FontStyle.Bold, Ink);
            historyLayout.Controls.Add(overview, 0, 0);
            var content = new Panel { Dock = DockStyle.Fill, Margin = Padding.Empty };
            queue = CreateGrid();
            empty = TextLabel("В очереди пока нет заданий.", 10F, FontStyle.Regular, Muted);
            empty.TextAlign = ContentAlignment.MiddleCenter;
            content.Controls.Add(queue);
            content.Controls.Add(empty);
            historyLayout.Controls.Add(content, 0, 1);
            history.Controls.Add(historyLayout);
            layout.Controls.Add(history, 0, 3);

            var strip = new TableLayoutPanel
            {
                Dock = DockStyle.Fill, Margin = Padding.Empty, ColumnCount = 2,
                RowCount = 1, BackColor = Canvas
            };
            strip.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100F));
            strip.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 165F));
            footer = TextLabel("Состояние обновляется автоматически", 9F, FontStyle.Regular, Muted);
            var settings = new LinkLabel
            {
                Dock = DockStyle.Fill, Text = "Принтеры Windows", LinkColor = Blue,
                ActiveLinkColor = Navy, TextAlign = ContentAlignment.MiddleRight
            };
            settings.LinkClicked += delegate
            {
                try { System.Diagnostics.Process.Start("ms-settings:printers"); }
                catch (System.ComponentModel.Win32Exception) { }
            };
            strip.Controls.Add(footer, 0, 0);
            strip.Controls.Add(settings, 1, 0);
            layout.Controls.Add(strip, 0, 4);

            client = new HttpClient(new HttpClientHandler { UseProxy = false, AllowAutoRedirect = false });
            client.Timeout = TimeSpan.FromSeconds(3);
            timer.Tick += async delegate { await RefreshStatus(); };
            Shown += async delegate { timer.Start(); await RefreshStatus(); };
            FormClosed += delegate { timer.Dispose(); client.Dispose(); };
        }

        private static Panel Card(Color background)
        {
            return new Panel { Dock = DockStyle.Fill, BackColor = background, Margin = new Padding(0, 0, 0, 8) };
        }

        private static Label TextLabel(string text, float size, FontStyle style, Color color)
        {
            return new Label
            {
                Text = text, Dock = DockStyle.Fill, AutoEllipsis = true, Margin = Padding.Empty,
                Font = new Font("Segoe UI", size, style), ForeColor = color, TextAlign = ContentAlignment.MiddleLeft
            };
        }

        private static DataGridView CreateGrid()
        {
            var table = new DataGridView
            {
                Dock = DockStyle.Fill, AllowUserToAddRows = false, AllowUserToDeleteRows = false,
                AllowUserToResizeRows = false, AutoSizeColumnsMode = DataGridViewAutoSizeColumnsMode.Fill,
                BorderStyle = BorderStyle.None, CellBorderStyle = DataGridViewCellBorderStyle.SingleHorizontal,
                ColumnHeadersBorderStyle = DataGridViewHeaderBorderStyle.None, EnableHeadersVisualStyles = false,
                BackgroundColor = Color.White, GridColor = Canvas, RowHeadersVisible = false, ReadOnly = true,
                MultiSelect = false, SelectionMode = DataGridViewSelectionMode.FullRowSelect,
                ColumnHeadersHeight = 32, RowTemplate = { Height = 30 }, AccessibleName = "Задания печати"
            };
            table.ColumnHeadersDefaultCellStyle.BackColor = Canvas;
            table.ColumnHeadersDefaultCellStyle.ForeColor = Ink;
            table.ColumnHeadersDefaultCellStyle.Font = new Font("Segoe UI", 9F, FontStyle.Bold);
            table.DefaultCellStyle.ForeColor = Ink;
            table.DefaultCellStyle.SelectionBackColor = Color.FromArgb(218, 237, 251);
            table.DefaultCellStyle.SelectionForeColor = Ink;
            table.AlternatingRowsDefaultCellStyle.BackColor = Color.FromArgb(247, 250, 253);
            table.Columns.Add(new DataGridViewTextBoxColumn { HeaderText = "Документ", FillWeight = 55, SortMode = DataGridViewColumnSortMode.NotSortable });
            table.Columns.Add(new DataGridViewTextBoxColumn { HeaderText = "Состояние", FillWeight = 30, SortMode = DataGridViewColumnSortMode.NotSortable });
            table.Columns.Add(new DataGridViewTextBoxColumn
            {
                HeaderText = "Страницы", FillWeight = 15, MinimumWidth = 75, SortMode = DataGridViewColumnSortMode.NotSortable,
                DefaultCellStyle = { Alignment = DataGridViewContentAlignment.MiddleCenter }
            });
            return table;
        }

        private async Task RefreshStatus()
        {
            if (updating || IsDisposed) return;
            updating = true;
            try
            {
                string payload = await client.GetStringAsync("http://127.0.0.1:18631/status");
                Snapshot snapshot = json.Deserialize<Snapshot>(payload);
                if (!IsDisposed) Render(snapshot);
            }
            catch (HttpRequestException) { if (!IsDisposed) RenderUnavailable(); }
            catch (TaskCanceledException) { if (!IsDisposed) RenderUnavailable(); }
            catch (ArgumentException) { if (!IsDisposed) RenderUnavailable(); }
            catch (InvalidOperationException) { if (!IsDisposed) RenderUnavailable(); }
            finally { updating = false; }
        }

        internal void Render(Snapshot snapshot)
        {
            if (snapshot == null || snapshot.Device == null)
            {
                RenderUnavailable();
                return;
            }
            Job[] jobs = snapshot.Jobs ?? new Job[0];
            Job active = jobs.FirstOrDefault(job => job.ID == snapshot.Active);
            SetPrinterState(snapshot.Device.State);
            paper.Text = snapshot.Device.Paper < 0 ? "" : (snapshot.Device.Paper > 0 ? "Бумага в лотке" : "Бумаги в лотке нет");
            DisplayJob(active);
            int pending = jobs.Count(job => job.ID != snapshot.Active &&
                (job.State == "waiting" || job.State == "queued" || job.State == "receiving"));
            overview.Text = pending > 0 ? "Очередь печати   ·   ожидают " + pending : "Очередь печати";
            DisplayQueue(jobs, "В очереди пока нет заданий.");
            footer.Text = "Служба " + snapshot.Version + "   ·   Обновлено в " + DateTime.Now.ToString("HH:mm:ss");
        }

        private void SetPrinterState(string state)
        {
            switch (state)
            {
                case "ready": Banner("Принтер готов", "Можно отправлять задания из приложений Windows.", Green); break;
                case "printing": Banner("Идёт печать", "Состояние листов обновляется по ответам Canon.", Blue); break;
                case "waiting": Banner("Принтер занят или готовится", "Задание остаётся в очереди до готовности принтера.", Blue); break;
                case "jam": Banner("Замятие бумаги", "Устраните замятие. Если задание прервано, проверьте, какие листы вышли.", Red); break;
                case "no-paper": Banner("Нет бумаги", "Загрузите бумагу A4 в лоток принтера.", Amber); break;
                case "cover-open": Banner("Крышка открыта", "Закройте переднюю крышку принтера.", Amber); break;
                case "no-cartridge": Banner("Картридж не обнаружен", "Проверьте, установлен ли картридж.", Amber); break;
                case "offline": Banner("Принтер недоступен", "Проверьте питание Canon LBP-810 и подключение USB.", Amber); break;
                case "error": Banner("Ошибка принтера", "Проверьте принтер перед повторной отправкой задания.", Red); break;
                default: Banner("Состояние неизвестно", "Ожидаем ответ от Canon LBP-810.", Blue); break;
            }
        }

        private void Banner(string title, string description, Color accent)
        {
            signal.BackColor = accent;
            statusTitle.ForeColor = accent;
            statusTitle.Text = title;
            statusText.Text = description;
        }

        private void DisplayJob(Job active)
        {
            activeName.Text = active == null ? "Пока ничего не печатается" : active.Name;
            if (active == null || active.Total <= 0)
            {
                activeProgress.Text = "";
                meter.SetProgress(0, 0);
                return;
            }
            string current = active.CurrentPage > 0
                ? "Страница " + active.CurrentPage + " из " + active.Total + "     "
                : (active.State == "waiting" ? "Ожидает принтер     " : "");
            activeProgress.Text = current + "Напечатано: " + active.Printed + "     Осталось: " + active.Remaining;
            meter.SetProgress(active.Printed, active.Total);
        }

        private void DisplayQueue(Job[] jobs, string emptyMessage)
        {
            queue.Visible = jobs.Length > 0;
            empty.Visible = jobs.Length == 0;
            empty.Text = emptyMessage;
            string key = json.Serialize(jobs);
            if (queueKey == key) return;
            queueKey = key;
            int selected = queue.CurrentRow != null && queue.CurrentRow.Tag is int ? (int)queue.CurrentRow.Tag : -1;
            int firstVisible = queue.FirstDisplayedScrollingRowIndex;
            queue.Rows.Clear();
            foreach (Job job in jobs)
            {
                string pages = job.Total > 0 ? job.Printed + " / " + job.Total : "—";
                int index = queue.Rows.Add(job.Name, JobLabel(job), pages);
                DataGridViewRow row = queue.Rows[index];
                row.Tag = job.ID;
                row.Cells[0].ToolTipText = job.Name;
                row.Cells[1].ToolTipText = string.IsNullOrEmpty(job.ErrorDetail) ? JobLabel(job) : job.ErrorDetail;
                if (job.State == "failed") row.Cells[1].Style.ForeColor = Red;
                if (job.State == "waiting") row.Cells[1].Style.ForeColor = Amber;
                if (job.ID == selected) queue.CurrentCell = row.Cells[0];
            }
            if (firstVisible >= 0 && firstVisible < queue.Rows.Count)
                queue.FirstDisplayedScrollingRowIndex = firstVisible;
            if (selected < 0) queue.ClearSelection();
        }

        private static string JobLabel(Job job)
        {
            switch (job.State)
            {
                case "queued": return "В очереди";
                case "receiving": return "Приём задания";
                case "printing": return "В работе";
                case "completed": return "Напечатано";
                case "canceled": return "Отменено";
                case "failed": return "Печать прервана";
                case "waiting":
                    switch (job.WaitReason)
                    {
                        case "media-jam": return "Замятие бумаги";
                        case "media-empty": return "Ждёт бумагу";
                        case "door-open": return "Открыта крышка";
                        case "connecting-to-device": return "Ждёт подключения";
                        case "marker-supply-empty": return "Ждёт картридж";
                        default: return "Ждёт принтер";
                    }
                default: return "Неизвестно";
            }
        }

        private void RenderUnavailable()
        {
            Banner("Служба печати недоступна", "Проверьте, запущена ли служба OpenLBP 810 0.1.2 или новее.", Amber);
            paper.Text = "";
            DisplayJob(null);
            overview.Text = "Очередь печати";
            DisplayQueue(new Job[0], "Не удалось получить очередь от службы.");
            footer.Text = "Повторяем подключение…";
        }
    }

    internal sealed class PageMeter : Control
    {
        private int done;
        private int total;

        internal PageMeter()
        {
            DoubleBuffered = true;
            AccessibleName = "Ход печати";
        }

        internal void SetProgress(int printed, int pages)
        {
            if (done == printed && total == pages) return;
            done = printed;
            total = pages;
            AccessibleDescription = printed + " из " + pages;
            Invalidate();
        }

        protected override void OnPaint(PaintEventArgs e)
        {
            using (var track = new SolidBrush(Color.FromArgb(222, 232, 241)))
            using (var fill = new SolidBrush(Color.FromArgb(23, 125, 185)))
            {
                e.Graphics.FillRectangle(track, ClientRectangle);
                if (total > 0)
                    e.Graphics.FillRectangle(fill, 0, 0, Math.Min(Width, Width * done / total), Height);
            }
        }
    }

    internal sealed class PrinterMark : Control
    {
        protected override void OnPaint(PaintEventArgs e)
        {
            e.Graphics.SmoothingMode = SmoothingMode.AntiAlias;
            e.Graphics.ScaleTransform(Width / 42F, Height / 42F);
            using (var fill = new SolidBrush(Color.FromArgb(27, 62, 92)))
            using (var pen = new Pen(Color.FromArgb(112, 220, 247), 1.7F))
            {
                e.Graphics.FillEllipse(fill, 0, 0, 42, 42);
                e.Graphics.DrawRectangle(pen, 13, 9, 16, 10);
                e.Graphics.DrawRectangle(pen, 9, 17, 24, 12);
                e.Graphics.DrawRectangle(pen, 13, 24, 16, 10);
                e.Graphics.DrawLine(pen, 16, 29, 26, 29);
            }
        }
    }
}
