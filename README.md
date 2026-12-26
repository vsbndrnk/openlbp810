# OpenCAPT

Прототип печати на Canon LBP-810 под Windows x64. Go отвечает за CLI и чтение PBM. Нативный код использует штатный USBPrint и libcapt.

## Сборка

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

## Проверка с принтером

Подключите один LBP-810 напрямую по USB и включите его. Понадобится бумага A4.

```powershell
.\build\opencapt.exe devices
.\build\opencapt.exe status
.\build\opencapt.exe print .\vendor\libcapt\examples\data\example-1.pbm
```

Если результат печати оказался неопределённым, проверьте принтер перед повторной отправкой.

## Печать из приложений Windows

1. Запустите `.\build\opencapt.exe serve` и оставьте процесс запущенным. Сервер слушает только `127.0.0.1:18631`.
2. Запустите `.\scripts\register-printer.ps1` из PowerShell с правами администратора. Скрипт регистрирует очередь **Canon LBP-810 (OpenCAPT)** через Microsoft IPP Class Driver.
3. Выберите эту очередь в диалоге печати приложения. Текущий режим поддерживает монохромную одностороннюю печать A4 при 600 dpi, один экземпляр и до 32 страниц в задании.

`serve --dry-run` принимает задание из Windows, проверяет растр и выполняет проверку SCoA без отправки по USB. Текущий сервер держит задания в памяти и обрабатывает их по одному. При аппаратной ошибке сервер прерывает задание. Автоматическое возобновление и отдельное окно состояния описаны в спецификации.

Требования к окну состояния, уведомлениям и восстановлению после замятия описаны в [спецификации печати](docs/PRINTING-SPEC.md).

Лицензия сторонней библиотеки находится в `vendor/libcapt/LICENSE`.
