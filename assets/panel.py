# The main window: argv[1] is its page, or "check" to find out
# whether GTK and WebKit are installed.
import sys
import gi
gi.require_version('Gtk', '3.0')
try:
    gi.require_version('WebKit2', '4.1')
except ValueError:
    gi.require_version('WebKit2', '4.0')
from gi.repository import Gdk, Gio, GLib, Gtk, WebKit2

if sys.argv[1] == 'check':
    sys.exit(0)


def save(context, download):
    def choose(download, name):
        folder = GLib.get_user_special_dir(GLib.UserDirectory.DIRECTORY_DOWNLOAD) or GLib.get_home_dir()
        dialog = Gtk.FileChooserNative.new(sys.argv[2], app.get_active_window(), Gtk.FileChooserAction.SAVE, None, None)
        dialog.set_do_overwrite_confirmation(True)
        dialog.set_current_folder(folder)
        dialog.set_current_name(name)
        if dialog.run() == Gtk.ResponseType.ACCEPT:
            download.set_allow_overwrite(True)
            download.set_destination(dialog.get_uri())
        else:
            download.cancel()
        dialog.destroy()
        return True
    download.connect('decide-destination', choose)


def show(app):
    if app.get_active_window():
        app.get_active_window().present()
        return
    Gtk.Settings.get_default().set_property('gtk-application-prefer-dark-theme', True)
    window = Gtk.ApplicationWindow(application=app, title='Rock Navigator')
    window.set_icon_name('rock-navigator')
    monitor = Gdk.Display.get_default().get_primary_monitor() or Gdk.Display.get_default().get_monitor(0)
    area = monitor.get_workarea()
    window.set_default_size(min(area.width * 9 // 10, area.height * 13 // 10), area.height * 8 // 10)
    window.set_position(Gtk.WindowPosition.CENTER)
    view = WebKit2.WebView()
    view.set_background_color(Gdk.RGBA(0.03, 0.06, 0.09, 1))
    view.get_context().connect('download-started', save)
    view.connect('context-menu', lambda *_: True)
    view.load_uri(sys.argv[1])
    window.add(view)
    window.show_all()


GLib.set_prgname('rock-navigator')
app = Gtk.Application(application_id='net.scitizen.RockNavigator', flags=Gio.ApplicationFlags.FLAGS_NONE)
app.connect('activate', show)
app.run(None)
