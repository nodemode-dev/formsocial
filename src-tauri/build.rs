fn main() {
    tauri_build::try_build(
        tauri_build::Attributes::new().app_manifest(tauri_build::AppManifest::new().commands(&["app_ready", "choose_folder", "choose_file", "desktop_entry_status", "desktop_entry_set", "ui_scale_get", "ui_scale_set", "titlebar_get", "titlebar_set", "native_menu_set", "window_store_set"])),
    )
    .expect("failed to run the Tauri build step");
}
