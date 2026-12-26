# Canon LBP-810 driver for Windows 11 x64 | OpenLBP 810

OpenLBP 810 is for home and small-office users who want to keep using a USB-connected Canon LBP-810 on Windows 11 x64 (64-bit). It lets you print from familiar Windows apps through the built-in Microsoft IPP Class Driver.

[Инструкция на русском](#инструкция-на-русском)

## What you can do

- Print from Windows applications such as Word, Chrome, and PDF viewers.
- See printer status, queued jobs, and page progress in the Windows notification area.
- Pause and resume the queue, or remove a selected job while printing is paused.
- Switch the monitor and its tray menu between English and Russian.

The current release supports single-copy, single-sided monochrome A4 printing at 600 dpi, with up to 32 pages per job.

## Download and install on Windows 11 x64

[Download OpenLBP 810 v0.1.8 (.exe)](https://github.com/vsbndrnk/openlbp810/releases/download/v0.1.8/OpenLBP810-Setup-0.1.8-x64.exe) · [SHA-256 checksum](https://github.com/vsbndrnk/openlbp810/releases/download/v0.1.8/OpenLBP810-Setup-0.1.8-x64.exe.sha256) · [Latest release](https://github.com/vsbndrnk/openlbp810/releases/latest)

1. Run the setup file and approve the Windows administrator prompt. The installer sets up the local print service, registers the printer queue, and configures the tray monitor to start when you sign in.
2. Connect the Canon LBP-810 directly by USB and turn it on. You can connect it before or after setup.
3. Print a document from a Windows app and select **Canon LBP-810 (OpenLBP 810)**. If you are upgrading an existing installation, the installer keeps your existing queue name.

## Tray monitor and print queue

Click the **OpenLBP 810** icon in the Windows notification area to open the monitor. If the icon is hidden, click **Show hidden icons** next to the clock. The window shows the printer status, the active job, and other queued jobs. Use **Pause printing** to pause at a page boundary. Once the queue shows **Paused**, select a job and use **Remove selected job**, or choose **Resume printing** to continue.

Screenshots from OpenLBP 810 v0.1.8 using example print jobs.

**Tray menu** with **Open monitor** and **Exit**.

![OpenLBP 810 tray menu with Open monitor and Exit](docs/screenshots/tray-menu.png)

**Printing** with page progress, one queued job, and a completed job.

![OpenLBP 810 print monitor showing an active job and a second job in the queue](docs/screenshots/queue-printing.png)

**Paused queue** with a selected job and the resume and remove controls.

![OpenLBP 810 paused print queue with Resume printing and Remove selected job controls](docs/screenshots/queue-paused.png)

## Инструкция на русском

Печать на Canon LBP-810 под Windows x64. Служба Go принимает задания Windows по IPP, а нативный адаптер передаёт их принтеру через USBPrint и libcapt.

### Установка на Windows 11 x64

Запустите `OpenLBP810-Setup-0.1.8-x64.exe`, подтвердите запрос Windows и пройдите мастер. Он установит фоновую службу OpenLBP 810 и зарегистрирует очередь через встроенный Microsoft IPP Class Driver. При новой установке она называется **Canon LBP-810 (OpenLBP 810)**. При обновлении установщик сохраняет существующее имя очереди, в том числе **Canon LBP-810 (OpenCAPT)**.

Монитор запускается в трее после установки и при входе в Windows. Щёлкните значок **OpenLBP 810**, чтобы увидеть состояние Canon, очередь, текущую страницу и счётчики листов. Если значок скрыт, откройте меню **↑** рядом с часами. Крестик скрывает окно, а пункт **Exit** (**Выход**) в меню значка завершает монитор. Служба печати продолжает работать. Язык по умолчанию английский. Флажок справа вверху переключает окно и меню трея между **English** и **Русский**. Выбор сохраняется для текущего пользователя Windows.

В мониторе можно приостановить печать, возобновить очередь и удалить выбранное задание. Чтобы удалить задание, которое печатается, дождитесь состояния **Paused** (**На паузе**), выберите его в очереди и нажмите **Remove selected job** (**Удалить выбранное задание**). При возобновлении служба начнёт с первого оставшегося задания.

Удаление доступно в **Параметрах → Приложения → Установленные приложения**. Дождитесь окончания печати перед обновлением или удалением. Мастер удаляет очередь, если она была создана им при установке.

### Сборка

Нужны Go, MinGW-w64 GCC с C++23, CMake 3.21+ и Ninja. Команды запускаются из корня проекта в PowerShell. После клонирования проекта получите закреплённую версию libcapt.

```powershell
git submodule update --init
```

```powershell
.\scripts\build.ps1
.\build\opencapt.exe devices
.\build\opencapt.exe print --dry-run .\vendor\libcapt\examples\data\example-1.pbm
```

Режим dry-run проверяет одну бинарную страницу PBM P4 и сравнивает растр после сжатия и распаковки SCoA. USB в этом режиме не используется.

Для сборки мастера также нужны Inno Setup 6 и Python с Pillow.

```powershell
.\scripts\package.ps1 -Version 0.1.8
```

Сценарий и исходники оформления находятся в [installer](installer/). Установщик и его SHA-256 появятся в `build/installer/`.

### Структура проекта

- `cmd/opencapt` содержит CLI и службу. `ipp.go` разбирает запросы, `ipp_attributes.go` описывает возможности принтера, `queue.go` запускает задания.
- `capt_windows.go` связывает службу и CLI с адаптером в `native/`. Там находятся общий путь отправки через CAPT и USB-транспорт.
- `gui/` содержит монитор WinForms. Он получает состояние из `monitor.go` через локальный `GET /status`.

### Проверка с принтером

Подключите один LBP-810 напрямую по USB и включите его. Понадобится бумага A4.

```powershell
.\build\opencapt.exe devices
.\build\opencapt.exe status
.\build\opencapt.exe print .\vendor\libcapt\examples\data\example-1.pbm
```

Если результат печати оказался неопределённым, проверьте принтер перед повторной отправкой.

### Печать из приложений Windows

1. Запустите `.\build\opencapt.exe serve` и оставьте процесс запущенным. Сервер слушает только `127.0.0.1:18631`.
2. Запустите `.\scripts\register-printer.ps1` из PowerShell с правами администратора. Скрипт использует существующую очередь OpenLBP 810 или OpenCAPT либо создаёт новую через Microsoft IPP Class Driver.
3. Выберите эту очередь в диалоге печати приложения. Текущий режим поддерживает монохромную одностороннюю печать A4 при 600 dpi, один экземпляр и до 32 страниц в задании.

`serve --dry-run` принимает задание из Windows, проверяет растр и выполняет проверку SCoA без отправки по USB. Сервер держит до четырёх заданий в памяти и обрабатывает их по очереди. Если принтер не готов до начала печати, задание ждёт и запускается автоматически при готовности. Автоматическое восстановление уже начатой печати после замятия описано в спецификации и ещё не реализовано.

Требования к окну состояния, уведомлениям и восстановлению после замятия описаны в [спецификации печати](docs/PRINTING-SPEC.md).

Лицензия сторонней библиотеки находится в `vendor/libcapt/LICENSE`.
