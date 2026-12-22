#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

#[cfg(target_os = "linux")]
mod desktop_entry;
mod engine_start;
mod menu;
mod pick;
mod reveal;
#[cfg(target_os = "linux")]
mod system_wayland;
mod titlebar;
mod ui_scale;
mod window_store;

use std::path::PathBuf;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use tauri::webview::{DownloadEvent, NewWindowResponse};
use tauri::{AppHandle, Manager, RunEvent, Runtime, Url, WebviewUrl, WebviewWindowBuilder};
use tauri_plugin_dialog::DialogExt;
use tauri_plugin_opener::OpenerExt;
use tauri_plugin_shell::process::{CommandChild, CommandEvent};
use tauri_plugin_shell::ShellExt;

const READY: &str = "formsocial desktop ready http://127.0.0.1:";
const KEY_LINE: &str = "formsocial-window-key: ";
const PREFERRED_ADDR: &str = "127.0.0.1:8790";
const FALLBACK_LOGICAL: (f64, f64) = (1440.0, 900.0);
const MIN_LOGICAL: (f64, f64) = (1040.0, 680.0);
const SCREEN_FRACTION: f64 = 0.9;
const STOP_WAIT: Duration = Duration::from_secs(8);
const PATH_WAIT: Duration = Duration::from_secs(4);
const PATH_MARK: &str = "__FORMSOCIAL_PATH__";

#[cfg(target_os = "linux")]
const DESKTOP: desktop_entry::Spec = desktop_entry::Spec {
    id: "ai.nodemode.formsocial",
    name: "FormSocial",
    comment: "Social posts for your own accounts, from the FormAI family of apps: one self-hosted app to write each post for eight platforms, voice its video, get it reviewed and publish it.",
    categories: "Network;Office;",
};

#[cfg(target_os = "linux")]
#[tauri::command]
fn desktop_entry_status<R: Runtime>(app: AppHandle<R>, state: tauri::State<'_, desktop_entry::DesktopEntry>) -> desktop_entry::Status {
    desktop_entry::status(&app, &state, &DESKTOP)
}

#[cfg(target_os = "linux")]
#[tauri::command]
fn desktop_entry_set<R: Runtime>(app: AppHandle<R>, on: bool) -> Result<desktop_entry::Outcome, String> {
    desktop_entry::set_enabled(&app, &DESKTOP, on)
}

#[cfg(not(target_os = "linux"))]
#[tauri::command]
fn desktop_entry_status() -> serde_json::Value {
    serde_json::json!({ "outcome": "none", "appimage": false, "enabled": false, "path": "" })
}

#[cfg(not(target_os = "linux"))]
#[tauri::command]
fn desktop_entry_set(on: bool) -> serde_json::Value {
    let _ = on;
    serde_json::json!({ "outcome": "none", "appimage": false, "enabled": false, "path": "" })
}

struct Server {
    child: Mutex<Option<CommandChild>>,
    stopped: Arc<AtomicBool>,
    quitting: AtomicBool,
}

enum Late {
    Closed,
    Address,
    Exit,
}

type ServerStep = Result<CommandEvent, Late>;

fn start_limit(late: &tauri::async_runtime::Sender<ServerStep>, limit: Duration, what: Late) {
    let late = late.clone();
    std::thread::spawn(move || {
        std::thread::sleep(limit);
        let _ = late.blocking_send(Err(what));
    });
}

fn window_key(line: &str) -> Option<String> {
    let key = line.trim().strip_prefix(KEY_LINE)?;
    let ok = key.len() >= 32 && key.bytes().all(|b| b.is_ascii_alphanumeric() || b == b'-' || b == b'_');
    ok.then(|| key.to_string())
}

fn data_dir<R: Runtime>(handle: &AppHandle<R>) -> PathBuf {
    if let Some(dir) = std::env::var_os("FORMSOCIAL_DATA").filter(|v| !v.is_empty()) {
        return PathBuf::from(dir);
    }
    let home = handle.path().home_dir().unwrap_or_else(|_| PathBuf::from("."));
    home.join("FormSocial")
}

pub fn show_data<R: Runtime>(handle: &AppHandle<R>) {
    let _ = handle.opener().open_path(data_dir(handle).to_string_lossy(), None::<&str>);
}

fn login_path() -> Option<String> {
    let shell = std::env::var("SHELL").ok().filter(|s| s.starts_with('/')).unwrap_or_else(|| "/bin/zsh".to_string());
    let (tx, rx) = std::sync::mpsc::channel();
    std::thread::spawn(move || {
        let out = std::process::Command::new(shell)
            .args(["-l", "-c", &format!("printf '{PATH_MARK}%s' \"$PATH\"")])
            .stdin(std::process::Stdio::null())
            .stderr(std::process::Stdio::null())
            .output();
        let _ = tx.send(out);
    });
    let out = rx.recv_timeout(PATH_WAIT).ok()?.ok()?;
    let text = String::from_utf8_lossy(&out.stdout);
    let path = text.rsplit(PATH_MARK).next()?.trim().to_string();
    (!path.is_empty()).then_some(path)
}

fn program_path<R: Runtime>(handle: &AppHandle<R>) -> String {
    if cfg!(windows) {
        return std::env::var("PATH").unwrap_or_default();
    }
    let mut parts: Vec<String> = Vec::new();
    let mut add = |p: String| {
        if !p.is_empty() && !parts.contains(&p) {
            parts.push(p);
        }
    };
    for p in login_path().unwrap_or_default().split(':') {
        add(p.to_string());
    }
    for p in std::env::var("PATH").unwrap_or_default().split(':') {
        add(p.to_string());
    }
    let home = handle.path().home_dir().unwrap_or_default();
    for p in ["/opt/homebrew/bin", "/opt/homebrew/sbin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"] {
        add(p.to_string());
    }
    for rel in [".local/bin", ".npm-global/bin", ".bun/bin", ".cargo/bin", "go/bin"] {
        add(home.join(rel).to_string_lossy().into_owned());
    }
    parts.join(":")
}

fn is_local(url: &Url, port: u16) -> bool {
    matches!(url.scheme(), "http" | "ws")
        && matches!(url.host_str(), Some("127.0.0.1") | Some("localhost"))
        && url.port() == Some(port)
}

fn open_outside<R: Runtime>(handle: &AppHandle<R>, url: &Url) {
    if matches!(url.scheme(), "http" | "https" | "mailto") {
        let _ = handle.opener().open_url(url.as_str(), None::<&str>);
    }
}

fn file_name(url: &Url) -> String {
    url.path_segments()
        .and_then(|mut s| s.next_back().map(|v| v.to_string()))
        .filter(|v| !v.is_empty())
        .unwrap_or_else(|| "download".to_string())
}

fn free_name(dir: &std::path::Path, name: &str) -> PathBuf {
    let first = dir.join(name);
    if !first.exists() {
        return first;
    }
    let (stem, ext) = match name.rfind('.') {
        Some(i) if i > 0 => (&name[..i], &name[i..]),
        _ => (name, ""),
    };
    (2..1000)
        .map(|n| dir.join(format!("{stem} ({n}){ext}")))
        .find(|p| !p.exists())
        .unwrap_or(first)
}

fn close_splash<R: Runtime>(handle: &AppHandle<R>) {
    if let Some(splash) = handle.get_webview_window("splash") {
        let _ = splash.close();
    }
}

fn focus_main<R: Runtime>(handle: &AppHandle<R>) {
    if let Some(window) = handle.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

fn open_main<R: Runtime>(handle: &AppHandle<R>, port: u16, key: &str) -> tauri::Result<()> {
    let url: Url = format!("http://127.0.0.1:{port}/desktop/enter?key={key}").parse().expect("loopback url");
    let (width, height) = handle
        .primary_monitor()
        .ok()
        .flatten()
        .map(|m| {
            let size = m.size();
            let scale = m.scale_factor();
            (
                (size.width as f64 / scale * SCREEN_FRACTION).max(MIN_LOGICAL.0),
                (size.height as f64 / scale * SCREEN_FRACTION).max(MIN_LOGICAL.1),
            )
        })
        .unwrap_or(FALLBACK_LOGICAL);
    let nav = handle.clone();
    let popup = handle.clone();
    let downloads = handle.path().download_dir().unwrap_or_else(|_| data_dir(handle));
    let finished = handle.clone();
    let window = WebviewWindowBuilder::new(handle, "main", WebviewUrl::External(url))
        .title("FormSocial")
        .initialization_script(window_store::script(handle, &format!("http://127.0.0.1:{port}")))
        .initialization_script(titlebar::script(handle))
        .decorations(titlebar::decorated(handle))
        .inner_size(width, height)
        .min_inner_size(MIN_LOGICAL.0, MIN_LOGICAL.1)
        .center()
        .visible(reveal::BUILD_VISIBLE)
        .background_color(reveal::BACKGROUND)
        .disable_drag_drop_handler()
        .on_navigation(move |url| {
            if is_local(url, port) || matches!(url.scheme(), "about" | "blob" | "data") {
                return true;
            }
            open_outside(&nav, url);
            false
        })
        .on_new_window(move |url, _features| {
            open_outside(&popup, &url);
            NewWindowResponse::Deny
        })
        .on_download(move |_webview, event| match event {
            DownloadEvent::Requested { url, destination } => {
                let name = destination
                    .file_name()
                    .map(|n| n.to_string_lossy().into_owned())
                    .filter(|n| !n.is_empty())
                    .unwrap_or_else(|| file_name(&url));
                let _ = std::fs::create_dir_all(&downloads);
                *destination = free_name(&downloads, &name);
                true
            }
            DownloadEvent::Finished { path, success, .. } => {
                if success {
                    if let Some(path) = path {
                        let _ = finished.opener().reveal_item_in_dir(path);
                    }
                }
                true
            }
            _ => true,
        })
        .build()?;
    reveal::conceal(&window);
    Ok(())
}

fn fail<R: Runtime>(handle: &AppHandle<R>, text: &str) {
    let quit = handle.clone();
    handle.dialog().message(text).title("FormSocial").show(move |_| {
        close_splash(&quit);
        quit.exit(1);
    });
}

fn fail_start<R: Runtime>(handle: &AppHandle<R>, failure: engine_start::Failure, tail: &engine_start::Tail) {
    let lines = tail.lines();
    let log = handle.path().app_log_dir().ok().and_then(|folder| engine_start::keep(&folder, &lines));
    fail(handle, &engine_start::message(&failure, &lines, log.as_deref()));
}

fn start<R: Runtime>(handle: AppHandle<R>) {
    let dir = data_dir(&handle);
    if let Err(err) = std::fs::create_dir_all(&dir) {
        fail(&handle, &format!("FormSocial could not create its data folder {}: {err}", dir.display()));
        return;
    }
    let path = program_path(&handle);
    let spawned = handle.shell().sidecar("formsocial-server").map(|cmd| {
        cmd.args(["serve"])
            .current_dir(&dir)
            .env("FORMSOCIAL_DESKTOP", "1")
            .env("FORMSOCIAL_DATA", dir.as_os_str())
            .env("FORMSOCIAL_ADDR", PREFERRED_ADDR)
            .env("PATH", &path)
            .spawn()
    });
    let (mut rx, child) = match spawned {
        Ok(Ok(pair)) => pair,
        Ok(Err(err)) | Err(err) => {
            fail_start(&handle, engine_start::Failure::NotStarted(err.to_string()), &engine_start::Tail::default());
            return;
        }
    };
    let server = handle.state::<Server>();
    server.child.lock().unwrap().replace(child);
    let stopped = server.stopped.clone();
    tauri::async_runtime::spawn(async move {
        let (tx, mut steps) = tauri::async_runtime::channel::<ServerStep>(64);
        let late = tx.clone();
        tauri::async_runtime::spawn(async move {
            while let Some(event) = rx.recv().await {
                if matches!(event, CommandEvent::Terminated(_)) {
                    stopped.store(true, Ordering::SeqCst);
                }
                let _ = tx.send(Ok(event)).await;
            }
            let _ = tx.send(Err(Late::Closed)).await;
        });
        start_limit(&late, engine_start::ADDRESS_WAIT, Late::Address);
        let mut port: Option<u16> = None;
        let mut key: Option<String> = None;
        let mut tail = engine_start::Tail::default();
        let mut ended: Option<engine_start::Failure> = None;
        while let Some(step) = steps.recv().await {
            let quitting = || handle.state::<Server>().quitting.load(Ordering::SeqCst);
            let text = match step {
                Ok(CommandEvent::Stdout(bytes)) | Ok(CommandEvent::Stderr(bytes)) => String::from_utf8_lossy(&bytes).into_owned(),
                Ok(CommandEvent::Terminated(exit)) => {
                    if quitting() {
                        return;
                    }
                    if port.is_some() {
                        fail(&handle, "The FormSocial server stopped unexpectedly. Open FormSocial again to continue; your work is saved.");
                        return;
                    }
                    ended = Some(engine_start::Failure::Stopped(exit.code));
                    start_limit(&late, engine_start::EXIT_WAIT, Late::Exit);
                    continue;
                }
                Ok(_) => continue,
                Err(Late::Address) if port.is_some() || ended.is_some() => continue,
                Err(Late::Address) => {
                    if !quitting() {
                        fail_start(&handle, engine_start::Failure::TimedOut, &tail);
                    }
                    return;
                }
                Err(Late::Closed) | Err(Late::Exit) => {
                    if port.is_none() && !quitting() {
                        fail_start(&handle, ended.take().unwrap_or(engine_start::Failure::Stopped(None)), &tail);
                    }
                    return;
                }
            };
            for line in text.lines() {
                if port.is_none() {
                    if let Some(found) = window_key(line) {
                        if key.is_none() {
                            key = Some(found);
                        }
                        continue;
                    }
                    tail.push(line);
                }
                if port.is_some() || ended.is_some() {
                    continue;
                }
                let Some(rest) = line.trim().strip_prefix(READY) else { continue };
                let Ok(found) = rest.trim_end_matches('/').parse::<u16>() else { continue };
                port = Some(found);
                let Some(key) = key.as_deref() else {
                    fail_start(&handle, engine_start::Failure::Window("the server gave no key for its window".to_string()), &tail);
                    return;
                };
                if let Err(err) = open_main(&handle, found, key) {
                    fail_start(&handle, engine_start::Failure::Window(err.to_string()), &engine_start::Tail::default());
                    return;
                }
            }
        }
    });
}

fn stop_server<R: Runtime>(handle: &AppHandle<R>) {
    let server = handle.state::<Server>();
    server.quitting.store(true, Ordering::SeqCst);
    let Some(child) = server.child.lock().unwrap().take() else { return };
    #[cfg(unix)]
    let pid = child.pid();
    #[cfg(unix)]
    let _ = std::process::Command::new("kill").args(["-TERM", &pid.to_string()]).status();
    #[cfg(not(unix))]
    let _ = child.kill();
    let started = Instant::now();
    while !server.stopped.load(Ordering::SeqCst) && started.elapsed() < STOP_WAIT {
        std::thread::sleep(Duration::from_millis(50));
    }
    #[cfg(unix)]
    if !server.stopped.load(Ordering::SeqCst) {
        let _ = std::process::Command::new("kill").args(["-KILL", &pid.to_string()]).status();
    }
}

fn main() {
    #[cfg(target_os = "linux")]
    system_wayland::use_system_wayland();
    reveal::mark_launch();
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _argv, _cwd| focus_main(app)))
        .plugin(tauri_plugin_shell::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_opener::init())
        .manage(Server {
            child: Mutex::new(None),
            stopped: Arc::new(AtomicBool::new(false)),
            quitting: AtomicBool::new(false),
        })
        .on_menu_event(menu::handle)
        .on_page_load(|webview, _| ui_scale::apply(webview))
        .invoke_handler(tauri::generate_handler![
            reveal::app_ready,
            pick::choose_folder,
            pick::choose_file,
            desktop_entry_status,
            desktop_entry_set,
            ui_scale::ui_scale_get,
            ui_scale::ui_scale_set,
            titlebar::titlebar_get,
            titlebar::titlebar_set,
            menu::native_menu_set,
            window_store::window_store_set
        ])
        .setup(|app| {
            #[cfg(target_os = "linux")]
            {
                app.manage(desktop_entry::DesktopEntry::default());
                desktop_entry::sync(app.handle(), &DESKTOP);
            }
            reveal::round_splash(app.handle());
            if cfg!(target_os = "macos") {
                let bar = menu::build(app.handle())?;
                app.set_menu(bar)?;
            }
            start(app.handle().clone());
            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("the FormSocial desktop app failed to build");

    app.run(|handle, event| {
        if let RunEvent::Exit = event {
            stop_server(handle);
        }
    });
}
