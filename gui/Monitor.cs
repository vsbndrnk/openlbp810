using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Linq;
using System.Net;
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
        public bool CanRemove { get; set; }
    }

    public sealed class Snapshot
    {
        public string Version { get; set; }
        public Device Device { get; set; }
        public int Active { get; set; }
        public Job[] Jobs { get; set; }
        public string QueueState { get; set; }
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
        private const int IdleRefreshInterval = 1200;
        private const int PrintingRefreshInterval = 100;
        private readonly Timer timer = new Timer { Interval = IdleRefreshInterval };
        private readonly JavaScriptSerializer json = new JavaScriptSerializer();
        private readonly Label statusTitle;
        private readonly Label statusText;
        private readonly Label paper;
        private readonly Label activeName;
        private readonly Label activeTitle;
        private readonly Label activeProgress;
        private readonly Label overview;
        private readonly Label footer;
        private readonly Label empty;
        private readonly Panel statusCard;
        private readonly Panel signal;
        private readonly DataGridView queue;
        private readonly Button pauseResume;
        private readonly Button removeJob;
        private readonly LinkLabel settings;
        private readonly Button languageButton;
        private readonly ContextMenuStrip languageMenu = new ContextMenuStrip();
        private readonly Bitmap englishFlag = MonitorLanguage.Flag(false);
        private readonly Bitmap russianFlag = MonitorLanguage.Flag(true);
        private readonly PageMeter meter = new PageMeter();
        private bool russian = MonitorLanguage.LoadRussian();
        private bool hasStatus;
        private Snapshot lastSnapshot;
        private Task statusRefresh;
        private bool changingQueue;
        private string queueKey;
        internal event EventHandler LanguageChanged;

        internal MonitorForm()
        {
            Text = "OpenLBP 810 — " + Application.ProductVersion;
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
                Dock = DockStyle.Fill, ColumnCount = 3, RowCount = 2,
                Padding = new Padding(14, 4, 14, 4)
            };
            headerLayout.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 52F));
            headerLayout.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100F));
            headerLayout.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 64F));
            headerLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 34F));
            headerLayout.RowStyles.Add(new RowStyle(SizeType.Percent, 100F));
            var mark = new PrinterMark { Anchor = AnchorStyles.Left, Size = new Size(42, 42) };
            headerLayout.Controls.Add(mark, 0, 0);
            headerLayout.SetRowSpan(mark, 2);
            var title = TextLabel("OpenLBP 810", 17F, FontStyle.Bold, Color.White);
            var subtitle = TextLabel("Canon Laser Shot LBP-810", 9F, FontStyle.Regular, Color.FromArgb(176, 210, 235));
            headerLayout.Controls.Add(title, 1, 0);
            headerLayout.Controls.Add(subtitle, 1, 1);
            languageButton = new Button
            {
                Anchor = AnchorStyles.Right, Size = new Size(58, 34), FlatStyle = FlatStyle.Flat,
                ForeColor = Color.White, Text = "▾", TextAlign = ContentAlignment.MiddleRight,
                ImageAlign = ContentAlignment.MiddleLeft, Padding = new Padding(3, 0, 3, 0)
            };
            languageButton.FlatAppearance.BorderColor = subtitle.ForeColor;
            languageButton.FlatAppearance.MouseOverBackColor = Color.FromArgb(27, 62, 92);
            languageMenu.ImageScalingSize = englishFlag.Size;
            languageMenu.Items.Add("English", englishFlag, delegate { SelectLanguage(false); });
            languageMenu.Items.Add("Русский", russianFlag, delegate { SelectLanguage(true); });
            languageButton.Click += delegate { languageMenu.Show(languageButton, 0, languageButton.Height); };
            headerLayout.Controls.Add(languageButton, 2, 0);
            headerLayout.SetRowSpan(languageButton, 2);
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
            statusTitle = TextLabel("", 15F, FontStyle.Bold, Ink);
            statusText = TextLabel("", 10F, FontStyle.Regular, Muted);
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
            activeName = TextLabel("", 13F, FontStyle.Bold, Ink);
            activeTitle = TextLabel("", 9F, FontStyle.Bold, Muted);
            activeProgress = TextLabel("", 10F, FontStyle.Regular, Muted);
            meter.Dock = DockStyle.Fill;
            meter.Margin = new Padding(0, 1, 0, 2);
            activeLayout.Controls.Add(activeTitle, 0, 0);
            activeLayout.Controls.Add(activeName, 0, 1);
            activeLayout.Controls.Add(meter, 0, 2);
            activeLayout.Controls.Add(activeProgress, 0, 3);
            active.Controls.Add(activeLayout);
            layout.Controls.Add(active, 0, 2);

            var history = Card(Color.White);
            var historyLayout = new TableLayoutPanel
            {
                Dock = DockStyle.Fill, ColumnCount = 1, RowCount = 3,
                Padding = new Padding(16, 8, 16, 9)
            };
            historyLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 30F));
            historyLayout.RowStyles.Add(new RowStyle(SizeType.Absolute, 42F));
            historyLayout.RowStyles.Add(new RowStyle(SizeType.Percent, 100F));
            overview = TextLabel("", 12F, FontStyle.Bold, Ink);
            historyLayout.Controls.Add(overview, 0, 0);
            var actions = new FlowLayoutPanel { Dock = DockStyle.Fill, Margin = Padding.Empty, WrapContents = false };
            pauseResume = new Button { AutoSize = true, Padding = new Padding(6, 2, 6, 2), Enabled = false };
            removeJob = new Button { AutoSize = true, Padding = new Padding(6, 2, 6, 2), Enabled = false };
            pauseResume.Click += async delegate
            {
                if (pauseResume.Enabled)
                    await ChangeQueue(lastSnapshot.QueueState == "paused" ? "resume" : "pause");
            };
            removeJob.Click += async delegate
            {
                int selected = SelectedJobID();
                if (removeJob.Enabled && selected != 0)
                    await ChangeQueue("remove?id=" + selected.ToString(System.Globalization.CultureInfo.InvariantCulture));
            };
            actions.Controls.Add(pauseResume);
            actions.Controls.Add(removeJob);
            historyLayout.Controls.Add(actions, 0, 1);
            var content = new Panel { Dock = DockStyle.Fill, Margin = Padding.Empty };
            queue = CreateGrid();
            queue.SelectionChanged += delegate { UpdateQueueActions(); };
            empty = TextLabel("", 10F, FontStyle.Regular, Muted);
            empty.TextAlign = ContentAlignment.MiddleCenter;
            content.Controls.Add(queue);
            content.Controls.Add(empty);
            historyLayout.Controls.Add(content, 0, 2);
            history.Controls.Add(historyLayout);
            layout.Controls.Add(history, 0, 3);

            var strip = new TableLayoutPanel
            {
                Dock = DockStyle.Fill, Margin = Padding.Empty, ColumnCount = 2,
                RowCount = 1, BackColor = Canvas
            };
            strip.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100F));
            strip.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 165F));
            footer = TextLabel("", 9F, FontStyle.Regular, Muted);
            settings = new LinkLabel
            {
                Dock = DockStyle.Fill, LinkColor = Blue,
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
            VisibleChanged += async delegate
            {
                timer.Enabled = Visible;
                if (Visible) await RefreshStatus();
            };
            Disposed += delegate
            {
                timer.Dispose();
                client.Dispose();
                languageMenu.Dispose();
                englishFlag.Dispose();
                russianFlag.Dispose();
            };
            ApplyLanguage();
        }

        internal string Local(string english, string russianText)
        {
            return russian ? russianText : english;
        }

        private void SelectLanguage(bool useRussian)
        {
            if (russian == useRussian) return;
            russian = useRussian;
            ApplyLanguage();
            if (LanguageChanged != null) LanguageChanged(this, EventArgs.Empty);
            if (!MonitorLanguage.Save(russian))
                MessageBox.Show(this, Local("The language preference could not be saved.", "Не удалось сохранить выбранный язык."),
                    "OpenLBP 810", MessageBoxButtons.OK, MessageBoxIcon.Warning);
        }

        private void ApplyLanguage()
        {
            AccessibleName = Local("OpenLBP 810 — Printer monitor", "OpenLBP 810 — монитор принтера");
            languageButton.Image = russian ? russianFlag : englishFlag;
            languageButton.AccessibleName = Local("Change language", "Сменить язык");
            ((ToolStripMenuItem)languageMenu.Items[0]).Checked = !russian;
            ((ToolStripMenuItem)languageMenu.Items[1]).Checked = russian;
            activeTitle.Text = Local("Current job", "Текущее задание");
            settings.Text = Local("Windows printers", "Принтеры Windows");
            meter.AccessibleName = Local("Print progress", "Ход печати");
            queue.AccessibleName = Local("Print jobs", "Задания печати");
            queue.Columns[0].HeaderText = Local("Document", "Документ");
            queue.Columns[1].HeaderText = Local("Status", "Состояние");
            queue.Columns[2].HeaderText = Local("Pages", "Страницы");
            removeJob.Text = Local("Remove selected job", "Удалить выбранное задание");
            UpdateQueueActions();
            queueKey = null;
            if (hasStatus)
            {
                DisplayStatus();
                return;
            }
            Banner(Local("Connecting to the print service…", "Подключение к службе…"),
                Local("Checking printer status.", "Проверяем состояние принтера."), Blue);
            DisplayJob(null);
            overview.Text = Local("Print queue", "Очередь печати");
            DisplayQueue(new Job[0], Local("No jobs in the queue.", "В очереди пока нет заданий."));
            footer.Text = Local("Status updates automatically", "Состояние обновляется автоматически");
        }

        internal void ShowMonitor()
        {
            Show();
            if (WindowState == FormWindowState.Minimized) WindowState = FormWindowState.Normal;
            Activate();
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
                ColumnHeadersHeight = 32, RowTemplate = { Height = 30 }
            };
            table.ColumnHeadersDefaultCellStyle.BackColor = Canvas;
            table.ColumnHeadersDefaultCellStyle.ForeColor = Ink;
            table.ColumnHeadersDefaultCellStyle.Font = new Font("Segoe UI", 9F, FontStyle.Bold);
            table.DefaultCellStyle.ForeColor = Ink;
            table.DefaultCellStyle.SelectionBackColor = Color.FromArgb(218, 237, 251);
            table.DefaultCellStyle.SelectionForeColor = Ink;
            table.AlternatingRowsDefaultCellStyle.BackColor = Color.FromArgb(247, 250, 253);
            table.Columns.Add(new DataGridViewTextBoxColumn { FillWeight = 55, SortMode = DataGridViewColumnSortMode.NotSortable });
            table.Columns.Add(new DataGridViewTextBoxColumn { FillWeight = 30, SortMode = DataGridViewColumnSortMode.NotSortable });
            table.Columns.Add(new DataGridViewTextBoxColumn
            {
                FillWeight = 15, MinimumWidth = 75, SortMode = DataGridViewColumnSortMode.NotSortable,
                DefaultCellStyle = { Alignment = DataGridViewContentAlignment.MiddleCenter }
            });
            return table;
        }

        private Task RefreshStatus()
        {
            if (changingQueue || IsDisposed) return Task.FromResult(0);
            if (statusRefresh == null || statusRefresh.IsCompleted) statusRefresh = ReadStatus();
            return statusRefresh;
        }

        private async Task ReadStatus()
        {
            try
            {
                string payload = await client.GetStringAsync("http://127.0.0.1:18631/status");
                Snapshot snapshot = json.Deserialize<Snapshot>(payload);
                if (!IsDisposed && !changingQueue) Render(snapshot);
            }
            catch (HttpRequestException) { if (!IsDisposed) Render(null); }
            catch (TaskCanceledException) { if (!IsDisposed) Render(null); }
            catch (ArgumentException) { if (!IsDisposed) Render(null); }
            catch (InvalidOperationException) { if (!IsDisposed) Render(null); }
        }

        private async Task ChangeQueue(string action)
        {
            changingQueue = true;
            UpdateQueueActions();
            string error = null;
            try
            {
                if (statusRefresh != null) await statusRefresh;
                if (IsDisposed) return;
                using (var request = new HttpRequestMessage(HttpMethod.Post, "http://127.0.0.1:18631/queue/" + action))
                {
                    request.Headers.Add("X-OpenLBP-Control", "1");
                    using (HttpResponseMessage response = await client.SendAsync(request))
                    {
                        if (response.StatusCode == HttpStatusCode.Conflict)
                            error = Local("The print queue changed. Check its current state and try again.",
                                "Состояние очереди изменилось. Проверьте его и повторите действие.");
                        else
                            response.EnsureSuccessStatusCode();
                    }
                }
            }
            catch (HttpRequestException)
            {
                error = Local("Could not change the print queue.", "Не удалось изменить очередь печати.");
            }
            catch (TaskCanceledException)
            {
                error = Local("The print service did not respond.", "Служба печати не ответила.");
            }
            finally { changingQueue = false; }
            if (IsDisposed) return;
            await RefreshStatus();
            if (IsDisposed) return;
            UpdateQueueActions();
            if (error != null)
                MessageBox.Show(this, error, "OpenLBP 810", MessageBoxButtons.OK, MessageBoxIcon.Warning);
        }

        private void UpdateQueueActions()
        {
            string state = lastSnapshot != null && lastSnapshot.Device != null ? lastSnapshot.QueueState : null;
            pauseResume.Text = state == "paused" || state == "pausing"
                ? Local("Resume printing", "Возобновить печать")
                : Local("Pause printing", "Приостановить печать");
            pauseResume.Enabled = !changingQueue && (state == "running" || state == "paused");
            int selected = SelectedJobID();
            removeJob.Enabled = !changingQueue && state != null && selected != 0 && lastSnapshot.Jobs != null
                && lastSnapshot.Jobs.Any(job => job.ID == selected && job.CanRemove);
        }

        private int SelectedJobID()
        {
            if (queue.SelectedRows.Count != 1) return 0;
            return queue.SelectedRows[0].Tag is int ? (int)queue.SelectedRows[0].Tag : 0;
        }

        internal void Render(Snapshot snapshot)
        {
            lastSnapshot = snapshot;
            hasStatus = true;
            DisplayStatus();
        }

        private void DisplayStatus()
        {
            Snapshot snapshot = lastSnapshot;
            if (snapshot == null || snapshot.Device == null)
            {
                timer.Interval = IdleRefreshInterval;
                RenderUnavailable();
                return;
            }
            Job[] jobs = snapshot.Jobs ?? new Job[0];
            Job active = jobs.FirstOrDefault(job => job.ID == snapshot.Active);
            bool printing = snapshot.Device.State == "printing" || (active != null && active.State == "printing")
                || snapshot.QueueState == "pausing";
            timer.Interval = printing ? PrintingRefreshInterval : IdleRefreshInterval;
            SetPrinterState(snapshot.Device.State);
            paper.Text = snapshot.Device.Paper < 0 ? "" : snapshot.Device.Paper > 0
                ? Local("Paper loaded", "Бумага в лотке") : Local("Paper tray empty", "Бумаги в лотке нет");
            DisplayJob(active);
            int pending = jobs.Count(job => job.ID != snapshot.Active &&
                (job.State == "waiting" || job.State == "queued" || job.State == "receiving"));
            if (snapshot.QueueState == "pausing")
                overview.Text = Local("Print queue · Pausing…", "Очередь печати · Приостанавливается…");
            else if (snapshot.QueueState == "paused")
                overview.Text = Local("Print queue · Paused", "Очередь печати · На паузе");
            else
                overview.Text = pending > 0
                    ? string.Format(Local("Print queue   ·   {0} waiting", "Очередь печати   ·   ожидают {0}"), pending)
                    : Local("Print queue", "Очередь печати");
            DisplayQueue(jobs, Local("No jobs in the queue.", "В очереди пока нет заданий."));
            UpdateQueueActions();
            footer.Text = string.Format(Local("Service {0}", "Служба {0}"), snapshot.Version);
        }

        private void SetPrinterState(string state)
        {
            switch (state)
            {
                case "ready":
                    Banner(Local("Printer ready", "Принтер готов"),
                        Local("You can print from Windows apps.", "Можно отправлять задания из приложений Windows."), Green);
                    break;
                case "printing":
                    Banner(Local("Printing", "Идёт печать"),
                        Local("Page progress updates as the printer responds.", "Состояние листов обновляется по ответам Canon."), Blue);
                    break;
                case "waiting":
                    Banner(Local("Printer busy or warming up", "Принтер занят или готовится"),
                        Local("The job stays queued until the printer is ready.", "Задание остаётся в очереди до готовности принтера."), Blue);
                    break;
                case "jam":
                    Banner(Local("Paper jam", "Замятие бумаги"),
                        Local("Clear the jam. If printing stopped, check which pages came out.", "Устраните замятие. Если задание прервано, проверьте, какие листы вышли."), Red);
                    break;
                case "no-paper":
                    Banner(Local("Out of paper", "Нет бумаги"),
                        Local("Load A4 paper into the printer tray.", "Загрузите бумагу A4 в лоток принтера."), Amber);
                    break;
                case "cover-open":
                    Banner(Local("Cover open", "Крышка открыта"),
                        Local("Close the printer's front cover.", "Закройте переднюю крышку принтера."), Amber);
                    break;
                case "no-cartridge":
                    Banner(Local("Cartridge missing", "Картридж не обнаружен"),
                        Local("Check that the toner cartridge is installed.", "Проверьте, установлен ли картридж."), Amber);
                    break;
                case "offline":
                    Banner(Local("Printer offline", "Принтер недоступен"),
                        Local("Check the printer's power and USB connection.", "Проверьте питание Canon LBP-810 и подключение USB."), Amber);
                    break;
                case "error":
                    Banner(Local("Printer error", "Ошибка принтера"),
                        Local("Check the printer before resending the job.", "Проверьте принтер перед повторной отправкой задания."), Red);
                    break;
                default:
                    Banner(Local("Unknown printer status", "Состояние неизвестно"),
                        Local("Waiting for a response from the Canon LBP-810.", "Ожидаем ответ от Canon LBP-810."), Blue);
                    break;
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
            activeName.Text = active == null ? Local("Nothing is printing", "Пока ничего не печатается") : active.Name;
            if (active == null || active.Total <= 0)
            {
                activeProgress.Text = "";
                meter.SetProgress(0, 0, "");
                return;
            }
            string current = active.CurrentPage > 0
                ? string.Format(Local("Page {0} of {1}     ", "Страница {0} из {1}     "), active.CurrentPage, active.Total)
                : (active.State == "waiting" ? Local("Waiting for printer     ", "Ожидает принтер     ") : "");
            activeProgress.Text = current + string.Format(Local("Printed: {0}     Remaining: {1}", "Напечатано: {0}     Осталось: {1}"),
                active.Printed, active.Remaining);
            meter.SetProgress(active.Printed, active.Total, string.Format(Local("{0} of {1}", "{0} из {1}"), active.Printed, active.Total));
        }

        private void DisplayQueue(Job[] jobs, string emptyMessage)
        {
            queue.Visible = jobs.Length > 0;
            empty.Visible = jobs.Length == 0;
            empty.Text = emptyMessage;
            string key = json.Serialize(jobs);
            if (queueKey == key) return;
            queueKey = key;
            int selected = SelectedJobID();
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
                if (job.ID == selected)
                {
                    queue.CurrentCell = row.Cells[0];
                    row.Selected = true;
                }
            }
            if (firstVisible >= 0 && firstVisible < queue.Rows.Count)
                queue.FirstDisplayedScrollingRowIndex = firstVisible;
            if (!jobs.Any(job => job.ID == selected)) queue.ClearSelection();
        }

        private string JobLabel(Job job)
        {
            switch (job.State)
            {
                case "queued": return Local("Queued", "В очереди");
                case "receiving": return Local("Receiving", "Приём задания");
                case "printing": return Local("Printing", "В работе");
                case "paused": return Local("Paused", "На паузе");
                case "completed": return Local("Printed", "Напечатано");
                case "canceled": return Local("Canceled", "Отменено");
                case "failed": return Local("Printing stopped", "Печать прервана");
                case "waiting":
                    switch (job.WaitReason)
                    {
                        case "media-jam": return Local("Paper jam", "Замятие бумаги");
                        case "media-empty": return Local("Waiting for paper", "Ждёт бумагу");
                        case "door-open": return Local("Cover open", "Открыта крышка");
                        case "connecting-to-device": return Local("Connecting to printer", "Ждёт подключения");
                        case "marker-supply-empty": return Local("Waiting for cartridge", "Ждёт картридж");
                        default: return Local("Waiting for printer", "Ждёт принтер");
                    }
                default: return Local("Unknown", "Неизвестно");
            }
        }

        private void RenderUnavailable()
        {
            Banner(Local("Print service unavailable", "Служба печати недоступна"),
                Local("Check that the OpenLBP 810 service (0.1.2 or later) is running.", "Проверьте, запущена ли служба OpenLBP 810 0.1.2 или новее."), Amber);
            paper.Text = "";
            DisplayJob(null);
            overview.Text = Local("Print queue", "Очередь печати");
            DisplayQueue(new Job[0], Local("Could not load the print queue.", "Не удалось получить очередь от службы."));
            UpdateQueueActions();
            footer.Text = Local("Reconnecting…", "Повторяем подключение…");
        }
    }

    internal sealed class PageMeter : Control
    {
        private int done;
        private int total;

        internal PageMeter()
        {
            DoubleBuffered = true;
        }

        internal void SetProgress(int printed, int pages, string description)
        {
            AccessibleDescription = description;
            if (done == printed && total == pages) return;
            done = printed;
            total = pages;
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
