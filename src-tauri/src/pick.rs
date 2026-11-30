use tauri::Runtime;
use tauri_plugin_dialog::DialogExt;

fn path_of(picked: Option<tauri_plugin_dialog::FilePath>) -> Option<String> {
    picked
        .and_then(|p| p.into_path().ok())
        .map(|p| p.to_string_lossy().into_owned())
}

#[tauri::command(async)]
pub fn choose_folder<R: Runtime>(app: tauri::AppHandle<R>, title: Option<String>) -> Option<String> {
    let mut dialog = app.dialog().file();
    if let Some(t) = title.filter(|t| !t.trim().is_empty()) {
        dialog = dialog.set_title(t);
    }
    path_of(dialog.blocking_pick_folder())
}

#[tauri::command(async)]
pub fn choose_file<R: Runtime>(
    app: tauri::AppHandle<R>,
    title: Option<String>,
    kind: Option<String>,
    extensions: Option<Vec<String>>,
) -> Option<String> {
    let mut dialog = app.dialog().file();
    if let Some(t) = title.filter(|t| !t.trim().is_empty()) {
        dialog = dialog.set_title(t);
    }
    let exts: Vec<String> = extensions
        .unwrap_or_default()
        .into_iter()
        .map(|e| e.trim_start_matches('.').to_string())
        .filter(|e| !e.is_empty() && e.chars().all(|c| c.is_ascii_alphanumeric()))
        .collect();
    if !exts.is_empty() {
        let refs: Vec<&str> = exts.iter().map(String::as_str).collect();
        dialog = dialog.add_filter(kind.unwrap_or_else(|| "Files".to_string()), &refs);
    }
    path_of(dialog.blocking_pick_file())
}
