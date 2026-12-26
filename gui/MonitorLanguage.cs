using System;
using System.Drawing;
using System.Security;
using Microsoft.Win32;

namespace OpenLBP810
{
    internal static class MonitorLanguage
    {
        private const string SettingsKey = @"Software\OpenLBP810";

        internal static bool LoadRussian()
        {
            try { return (string)Registry.GetValue(@"HKEY_CURRENT_USER\" + SettingsKey, "Language", "en") == "ru"; }
            catch (InvalidCastException) { return false; }
            catch (SecurityException) { return false; }
            catch (UnauthorizedAccessException) { return false; }
            catch (System.IO.IOException) { return false; }
        }

        internal static bool Save(bool russian)
        {
            try
            {
                using (var key = Registry.CurrentUser.CreateSubKey(SettingsKey))
                {
                    if (key == null) return false;
                    key.SetValue("Language", russian ? "ru" : "en", RegistryValueKind.String);
                }
                return true;
            }
            catch (SecurityException) { return false; }
            catch (UnauthorizedAccessException) { return false; }
            catch (System.IO.IOException) { return false; }
        }

        internal static Bitmap Flag(bool russian)
        {
            var flag = new Bitmap(24, 16);
            using (var graphics = Graphics.FromImage(flag))
            {
                graphics.Clear(Color.White);
                if (russian)
                {
                    graphics.FillRectangle(Brushes.RoyalBlue, 0, 5, 24, 6);
                    graphics.FillRectangle(Brushes.Crimson, 0, 11, 24, 5);
                }
                else
                {
                    for (int y = 0; y < 16; y += 4)
                        graphics.FillRectangle(Brushes.Crimson, 0, y, 24, 2);
                    graphics.FillRectangle(Brushes.Navy, 0, 0, 11, 9);
                    for (int y = 1; y < 9; y += 3)
                        for (int x = 1; x < 11; x += 3)
                            graphics.FillRectangle(Brushes.White, x, y, 1, 1);
                }
            }
            return flag;
        }
    }
}
