use tauri::menu::{CheckMenuItemBuilder, Menu, MenuBuilder, MenuEvent, MenuItemBuilder, SubmenuBuilder};
use tauri::{AppHandle, Manager, Runtime};

fn item<R: Runtime>(app: &AppHandle<R>, id: &str, label: &str, keys: Option<&str>) -> tauri::Result<tauri::menu::MenuItem<R>> {
    let mut b = MenuItemBuilder::with_id(id, label);
    if let Some(k) = keys {
        b = b.accelerator(k);
    }
    b.build(app)
}

pub fn build<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<Menu<R>> {
    let app_menu = SubmenuBuilder::new(app, "FormSocial")
        .item(&item(app, "cmd:about", "About FormSocial", None)?)
        .separator()
        .item(&item(app, "cmd:preferences", "Settings...", Some("CmdOrCtrl+,"))?)
        .separator()
        .services()
        .separator()
        .hide()
        .hide_others()
        .show_all()
        .separator()
        .quit()
        .build()?;
    let file = SubmenuBuilder::new(app, "File")
        .item(&item(app, "cmd:post-new", "New Post", Some("CmdOrCtrl+Alt+N"))?)
        .item(&item(app, "cmd:post-open", "Open Post...", Some("CmdOrCtrl+O"))?)
        .separator()
        .item(&item(app, "cmd:folders-connect", "Connect a Folder...", None)?)
        .item(&item(app, "cmd:import", "Import...", Some("CmdOrCtrl+I"))?)
        .separator()
        .close_window()
        .build()?;
    let edit = SubmenuBuilder::new(app, "Edit")
        .undo()
        .redo()
        .separator()
        .cut()
        .copy()
        .paste()
        .select_all()
        .build()?;
    let view = SubmenuBuilder::new(app, "View")
        .item(&item(app, "cmd:home", "Home", Some("CmdOrCtrl+Shift+H"))?)
        .item(&item(app, "cmd:go-posts", "Posts", None)?)
        .item(&item(app, "cmd:go-audio", "Audio", None)?)
        .item(&item(app, "cmd:go-review", "Review", None)?)
        .item(&item(app, "cmd:go-publish", "Publish", None)?)
        .item(&item(app, "cmd:go-graph", "Recipes", None)?)
        .separator()
        .item(&item(app, "cmd:toggle-nav", "Show Navigation", Some("CmdOrCtrl+B"))?)
        .item(&item(app, "cmd:toggle-dock", "Terminal and Agents", Some("CmdOrCtrl+J"))?)
        .separator()
        .item(&item(app, "cmd:zoom-in", "Zoom In", Some("CmdOrCtrl+="))?)
        .item(&item(app, "cmd:zoom-out", "Zoom Out", Some("CmdOrCtrl+-"))?)
        .item(&item(app, "cmd:zoom-reset", "Actual Size", Some("CmdOrCtrl+0"))?)
        .separator()
        .item(&item(app, "app:reload", "Reload", Some("CmdOrCtrl+R"))?)
        .fullscreen()
        .build()?;
    let window = SubmenuBuilder::new(app, "Window")
        .minimize()
        .maximize()
        .separator()
        .bring_all_to_front()
        .build()?;
    let help = SubmenuBuilder::new(app, "Help")
        .item(&item(app, "cmd:command-palette", "Find a Command...", Some("CmdOrCtrl+K"))?)
        .item(&item(app, "cmd:shortcuts", "Keyboard Shortcuts", Some("CmdOrCtrl+/"))?)
        .separator()
        .item(&item(app, "app:data", "Show the Data Folder", None)?)
        .build()?;
    MenuBuilder::new(app)
        .items(&[&app_menu, &file, &edit, &view, &window, &help])
        .build()
}

#[derive(serde::Deserialize)]
pub struct Spec {
    #[serde(default)]
    id: Option<String>,
    #[serde(default)]
    label: Option<String>,
    #[serde(default)]
    accel: Option<String>,
    #[serde(default)]
    enabled: Option<bool>,
    #[serde(default)]
    checked: Option<bool>,
    #[serde(default)]
    sep: bool,
    #[serde(default)]
    items: Option<Vec<Spec>>,
}

fn fill<'a, R: Runtime>(app: &'a AppHandle<R>, mut sub: SubmenuBuilder<'a, R, AppHandle<R>>, items: &[Spec]) -> tauri::Result<SubmenuBuilder<'a, R, AppHandle<R>>> {
    for it in items {
        if it.sep {
            sub = sub.separator();
            continue;
        }
        let label = it.label.clone().unwrap_or_default();
        if let Some(children) = &it.items {
            let inner = fill(app, SubmenuBuilder::new(app, &label), children)?.build()?;
            sub = sub.item(&inner);
            continue;
        }
        let Some(id) = &it.id else { continue };
        let cmd = format!("cmd:{id}");
        let enabled = it.enabled.unwrap_or(true);
        if let Some(on) = it.checked {
            let mut b = CheckMenuItemBuilder::with_id(cmd, &label).checked(on).enabled(enabled);
            if let Some(k) = it.accel.as_deref() {
                b = b.accelerator(k);
            }
            sub = sub.item(&b.build(app)?);
        } else {
            let mut b = MenuItemBuilder::with_id(cmd, &label).enabled(enabled);
            if let Some(k) = it.accel.as_deref() {
                b = b.accelerator(k);
            }
            sub = sub.item(&b.build(app)?);
        }
    }
    Ok(sub)
}

pub fn from_specs<R: Runtime>(app: &AppHandle<R>, menus: &[Spec]) -> tauri::Result<Menu<R>> {
    let app_menu = SubmenuBuilder::new(app, "FormSocial")
        .item(&item(app, "cmd:about", "About FormSocial", None)?)
        .separator()
        .item(&item(app, "cmd:preferences", "Settings...", Some("CmdOrCtrl+,"))?)
        .separator()
        .services()
        .separator()
        .hide()
        .hide_others()
        .show_all()
        .separator()
        .quit()
        .build()?;
    let mut bar = MenuBuilder::new(app).item(&app_menu);
    for m in menus {
        let label = m.label.clone().unwrap_or_default();
        let sub = fill(app, SubmenuBuilder::new(app, &label), m.items.as_deref().unwrap_or(&[]))?.build()?;
        bar = bar.item(&sub);
    }
    bar.build()
}

#[tauri::command]
pub fn native_menu_set<R: Runtime>(app: AppHandle<R>, menus: Vec<Spec>) -> Result<(), String> {
    if !cfg!(target_os = "macos") {
        return Ok(());
    }
    let bar = from_specs(&app, &menus).map_err(|e| e.to_string())?;
    app.set_menu(bar).map_err(|e| e.to_string())?;
    Ok(())
}

pub fn handle<R: Runtime>(app: &AppHandle<R>, event: MenuEvent) {
    let id = event.id().as_ref();
    if id == "app:data" {
        crate::show_data(app);
        return;
    }
    let Some(window) = app.get_webview_window("main") else {
        return;
    };
    if let Some(command) = id.strip_prefix("cmd:") {
        let js = format!("window.__formsocialRun && window.__formsocialRun({command:?})");
        let _ = window.eval(js);
        return;
    }
    if id == "app:reload" {
        let _ = window.eval("location.reload()");
    }
}
